// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newSecurityTestHandler(t *testing.T, allowedHosts ...string) http.Handler {
	t.Helper()
	database, err := db.Open(filepath.Join(t.TempDir(), "ui.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })

	handler, err := newUIServer(database, "", 8080, allowedHosts)
	require.NoError(t, err)
	return handler
}

func doRequest(handler http.Handler, method, host, path string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(`{"key":"mcp_instructions","value":"x"}`))
	req.Host = host
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestUIHostCheck(t *testing.T) {
	handler := newSecurityTestHandler(t, "whack.test")

	for _, host := range []string{"localhost", "LocalHost:8080", "127.0.0.1:9000", "[::1]", "[::1]:8080", "whack.test:443"} {
		assert.Equal(t, http.StatusOK, doRequest(handler, "GET", host, "/api/configs", nil).Code, host)
	}

	for _, host := range []string{"", "example.com", "localhost.example.com", "127.0.0.1.example.com:8080", "sub.whack.test"} {
		for _, path := range []string{"/", "/api/configs"} {
			rec := doRequest(handler, "GET", host, path, nil)
			assert.Equal(t, http.StatusForbidden, rec.Code, host+path)
			assert.Contains(t, rec.Body.String(), "is not allowed")
			assert.Equal(t, host != "", strings.Contains(rec.Body.String(), "--allow-host"), host)
		}
	}
}

func TestUICrossOriginWrites(t *testing.T) {
	handler := newSecurityTestHandler(t)
	writes := []struct{ method, path string }{
		{"POST", "/api/configs"},
		{"POST", "/api/projects"},
		{"PUT", "/api/projects/1"},
		{"DELETE", "/api/projects/1"},
		{"POST", "/api/tasks"},
		{"PUT", "/api/tasks/1"},
		{"PATCH", "/api/tasks/1"},
		{"DELETE", "/api/tasks/1"},
		{"DELETE", "/api/tasks/cleanup?projectId=1"},
	}
	foreign := []map[string]string{
		{"Sec-Fetch-Site": "cross-site", "Origin": "https://example.com"},
		{"Sec-Fetch-Site": "same-site", "Origin": "http://localhost:3000"},
		{"Origin": "https://example.com"},
		{"Origin": "null"},
	}
	for _, w := range writes {
		for _, headers := range foreign {
			rec := doRequest(handler, w.method, "localhost:8080", w.path, headers)
			assert.Equal(t, http.StatusForbidden, rec.Code, "%s %s %v", w.method, w.path, headers)
			assert.Contains(t, rec.Body.String(), "cross-origin request")
		}
	}

	for _, headers := range []map[string]string{
		nil, // not a browser
		{"Sec-Fetch-Site": "same-origin", "Origin": "http://localhost:8080"},
		{"Origin": "http://localhost:8080"},
	} {
		rec := doRequest(handler, "POST", "localhost:8080", "/api/configs", headers)
		assert.Equal(t, http.StatusNoContent, rec.Code, "%v", headers)
	}
}

// A reverse proxy may pass Host through or rewrite it to the target.
func TestUIWritesBehindProxy(t *testing.T) {
	handler := newSecurityTestHandler(t, "whack.test")
	for _, c := range []struct {
		host    string
		headers map[string]string
	}{
		{"whack.test", map[string]string{"Origin": "http://whack.test"}},
		{"whack.test", map[string]string{"Origin": "https://whack.test", "Sec-Fetch-Site": "same-origin"}},
		{"localhost:8080", map[string]string{"Origin": "https://whack.test", "Sec-Fetch-Site": "same-origin"}},
	} {
		rec := doRequest(handler, "POST", c.host, "/api/configs", c.headers)
		assert.Equal(t, http.StatusNoContent, rec.Code, "%s %v", c.host, c.headers)
	}
}

func TestUISecurityHeaders(t *testing.T) {
	handler := newSecurityTestHandler(t)
	for _, host := range []string{"localhost", "example.com"} {
		rec := doRequest(handler, "GET", host, "/", nil)
		assert.Equal(t, contentSecurityPolicy, rec.Header().Get("Content-Security-Policy"))
		assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
		assert.Equal(t, "off", rec.Header().Get("X-DNS-Prefetch-Control"))
		assert.Equal(t, "DENY", rec.Header().Get("X-Frame-Options"))
	}
}

func TestUIRefusesLargeBody(t *testing.T) {
	handler := newSecurityTestHandler(t)
	body := `{"key":"mcp_instructions","value":"` + strings.Repeat("a", maxBodyMiB<<20) + `"}`
	req := httptest.NewRequest("POST", "http://localhost/api/configs", strings.NewReader(body))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
	assert.Contains(t, rec.Body.String(), "request body is too large")
}

func TestParseAllowedHosts(t *testing.T) {
	hosts, err := parseAllowedHosts([]string{"whack.test", "[fd00::1]", "fd00::2"})
	require.NoError(t, err)
	assert.Equal(t, []string{"whack.test", "fd00::1", "fd00::2"}, hosts)

	for _, value := range []string{"", "[]", "whack.test:8080", "http://whack.test", "*.test", "a b", "a.test,b.test"} {
		_, err := parseAllowedHosts([]string{value})
		assert.Error(t, err, value)
	}
}

func TestListenLoopback(t *testing.T) {
	listeners, err := listenLoopback(0)
	require.NoError(t, err)
	defer func() {
		for _, l := range listeners {
			_ = l.Close()
		}
	}()

	var port string
	for _, l := range listeners {
		addr, ok := l.Addr().(*net.TCPAddr)
		require.True(t, ok)
		assert.True(t, addr.IP.IsLoopback(), addr.String())
		_, p, err := net.SplitHostPort(addr.String())
		require.NoError(t, err)
		if port != "" {
			assert.Equal(t, port, p)
		}
		port = p
	}

	if len(listeners) == 2 {
		t.Run("IPv6PortInUse", func(t *testing.T) {
			busy, err := net.Listen("tcp6", "[::1]:0")
			require.NoError(t, err)
			defer func() { _ = busy.Close() }()
			addr, ok := busy.Addr().(*net.TCPAddr)
			require.True(t, ok)

			got, err := listenLoopback(addr.Port)
			assert.Error(t, err)
			assert.Empty(t, got)
		})
	}
}

func TestListenLoopbackPortHeldOnAllInterfaces(t *testing.T) {
	busy, err := net.Listen("tcp", ":0")
	require.NoError(t, err)
	defer func() { _ = busy.Close() }()
	addr, ok := busy.Addr().(*net.TCPAddr)
	require.True(t, ok)

	got, err := listenLoopback(addr.Port)
	assert.ErrorContains(t, err, "address already in use")
	assert.Empty(t, got)
}

// Only the paths that return without serving.
func TestUICommand(t *testing.T) {
	useDatabase(t, filepath.Join(t.TempDir(), "ui.db"))

	run := func(args ...string) (string, error) {
		defer func() {
			allow := uiCmd.Flags().Lookup("allow-host")
			slice, ok := allow.Value.(pflag.SliceValue)
			require.True(t, ok)
			require.NoError(t, slice.Replace(nil))
			port := uiCmd.Flags().Lookup("port")
			require.NoError(t, port.Value.Set(port.DefValue))
			allow.Changed, port.Changed = false, false
		}()
		out := &bytes.Buffer{}
		rootCmd.SetOut(out)
		rootCmd.SetErr(out)
		rootCmd.SetArgs(append([]string{"ui"}, args...))
		err := rootCmd.Execute()
		return out.String(), err
	}

	busy, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = busy.Close() }()
	addr, ok := busy.Addr().(*net.TCPAddr)
	require.True(t, ok)
	port := strconv.Itoa(addr.Port)

	out, err := run("--port", port, "--allow-host", "a:1")
	assert.ErrorContains(t, err, `invalid --allow-host "a:1"`)
	assert.NotContains(t, out, "Starting UI")

	out, err = run("--port", port)
	assert.ErrorContains(t, err, "address already in use")
	assert.NotContains(t, out, "Starting UI")
}

func TestServe(t *testing.T) {
	listeners, err := listenLoopback(0)
	require.NoError(t, err)

	done := make(chan error, 1)
	go func() { done <- serve(listeners, newSecurityTestHandler(t)) }()

	for _, l := range listeners {
		resp, err := http.Get("http://" + l.Addr().String() + "/api/configs")
		require.NoError(t, err)
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	}

	require.NoError(t, listeners[0].Close())
	assert.Error(t, <-done)
}
