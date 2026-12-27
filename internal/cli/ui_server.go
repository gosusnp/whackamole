// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"fmt"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The UI has no authentication: these checks and the loopback listeners are
// what keep other machines and other web pages out.

// contentSecurityPolicy keeps the page to what the UI itself serves. Inline
// styles are allowed: Radix adds style elements while running.
const contentSecurityPolicy = "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self'; " +
	"object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

var loopbackHosts = []string{"localhost", "127.0.0.1", "::1"}

// secureUIHandler refuses requests for unknown hosts (DNS rebinding) and
// cross-origin writes, forbids framing the UI, and limits what the page can
// make the browser fetch.
// GET, HEAD and OPTIONS are not checked for origin, so those routes must not
// change state (docs/architecture.md, Web UI, has the one exception).
func secureUIHandler(next http.Handler, port int, allowedHosts []string) http.Handler {
	crossOrigin := http.NewCrossOriginProtection()
	crossOrigin.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		msg := "forbidden: cross-origin request"
		if origin := r.Header.Get("Origin"); origin != "" {
			msg += fmt.Sprintf(" from %q", origin)
		}
		http.Error(w, msg, http.StatusForbidden)
	}))
	protected := crossOrigin.Handler(next)
	hosts := slices.Concat(loopbackHosts, allowedHosts)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// Looking up a link's hostname before any click can carry data out.
		w.Header().Set("X-DNS-Prefetch-Control", "off")
		w.Header().Set("X-Frame-Options", "DENY")

		name := hostName(r.Host)
		if !slices.ContainsFunc(hosts, func(h string) bool { return strings.EqualFold(h, name) }) {
			// The name comes from the request, so do not build a command from it.
			msg := fmt.Sprintf("forbidden: host %q is not allowed; open http://localhost:%d", name, port)
			if name != "" {
				msg += ". If you set up this name yourself, restart with --allow-host <name>, which gives anyone who can reach it full access"
			}
			http.Error(w, msg, http.StatusForbidden)
			return
		}
		protected.ServeHTTP(w, r)
	})
}

// hostName returns the host of a Host header, without its port or IPv6 brackets.
func hostName(hostport string) string {
	if host, _, err := net.SplitHostPort(hostport); err == nil {
		return host
	}
	return trimBrackets(hostport)
}

func trimBrackets(host string) string {
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		return host[1 : len(host)-1]
	}
	return host
}

// parseAllowedHosts checks the --allow-host values, which are bare host names.
func parseAllowedHosts(values []string) ([]string, error) {
	hosts := make([]string, 0, len(values))
	for _, value := range values {
		host := trimBrackets(value)
		_, _, err := net.SplitHostPort(value)
		if err == nil || host == "" || strings.ContainsAny(host, "/*, ") {
			return nil, fmt.Errorf("invalid --allow-host %q: expected one host name without scheme, port or wildcard; repeat the flag for more", value)
		}
		hosts = append(hosts, host)
	}
	return hosts, nil
}

// listenLoopback listens on both loopback addresses, so that localhost cannot
// reach another program whichever address it resolves to. IPv6 is skipped only
// where the machine has none.
func listenLoopback(port int) ([]net.Listener, error) {
	// macOS lets a loopback listener shadow a program listening on all
	// interfaces, so ask whether something already answers.
	for _, host := range []string{"127.0.0.1", "::1"} {
		addr := net.JoinHostPort(host, strconv.Itoa(port))
		if conn, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
			_ = conn.Close()
			return nil, fmt.Errorf("listen %s: address already in use; stop the other program or choose another port with --port", addr)
		}
	}

	v4, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return nil, err
	}

	probe, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		return []net.Listener{v4}, nil
	}
	_ = probe.Close()

	// The port chosen for IPv4, in case the requested one is 0.
	_, actual, err := net.SplitHostPort(v4.Addr().String())
	if err != nil {
		_ = v4.Close()
		return nil, err
	}
	v6, err := net.Listen("tcp6", net.JoinHostPort("::1", actual))
	if err != nil {
		_ = v4.Close()
		return nil, err
	}
	return []net.Listener{v4, v6}, nil
}

// serve serves handler on all listeners until one of them fails.
func serve(listeners []net.Listener, handler http.Handler) error {
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	defer func() { _ = server.Close() }()

	errs := make(chan error, len(listeners))
	for _, l := range listeners {
		go func() { errs <- server.Serve(l) }()
	}
	return <-errs
}
