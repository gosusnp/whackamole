// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeDockerSocket replaces the lookup, as tests run without Docker.
func fakeDockerSocket(t *testing.T, socket string, err error) {
	t.Helper()
	real := findDockerSocket
	findDockerSocket = func() (string, error) { return socket, err }
	t.Cleanup(func() { findDockerSocket = real })
}

func TestResolveSocket(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no Unix sockets to create")
	}
	// Not t.TempDir: a socket's path must be short.
	dir, err := os.MkdirTemp("", "w")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	dir, err = filepath.EvalSymlinks(dir)
	require.NoError(t, err)

	_, err = resolveSocket("linux", dir)
	assert.ErrorIs(t, err, errNotMacOS)
	_, err = resolveSocket("darwin", filepath.Join(dir, "none"))
	assert.ErrorContains(t, err, "is Docker running")
	// A directory would allow every socket under it.
	_, err = resolveSocket("darwin", dir)
	assert.ErrorContains(t, err, "not a socket")

	socket := filepath.Join(dir, "d.sock")
	listener, err := net.Listen("unix", socket)
	if errors.Is(err, os.ErrPermission) {
		t.Skip("cannot create a socket here, as in a sandbox")
	}
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	link := filepath.Join(dir, "link")
	require.NoError(t, os.Symlink(socket, link))

	// The sandbox matches the real path, not the link.
	got, err := resolveSocket("darwin", link)
	require.NoError(t, err)
	assert.Equal(t, socket, got)

	// One that sandboxed code can replace is refused.
	fakeDockerSocket(t, socket, nil)
	_, err = checkerSocket([]string{dir})
	assert.ErrorContains(t, err, "which checkers can write")
	got, err = checkerSocket([]string{t.TempDir()})
	require.NoError(t, err)
	assert.Equal(t, socket, got)
}

func TestDockerSocketSettings(t *testing.T) {
	parse := func(sandbox types.Sandbox, socket string) (deny []any, network, env map[string]any) {
		raw, err := checkerSettings(t.Context(), t.TempDir(), types.RoleReviewer, nil, sandbox, socket)
		require.NoError(t, err)
		var settings map[string]any
		require.NoError(t, json.Unmarshal([]byte(raw), &settings))
		deny = settings["permissions"].(map[string]any)["deny"].([]any)
		if s, ok := settings["sandbox"].(map[string]any); ok {
			network = s["network"].(map[string]any)
		}
		env, _ = settings["env"].(map[string]any)
		return deny, network, env
	}

	// Off by default: no socket, and nothing about docker.
	deny, network, env := parse(types.Sandbox{Enabled: true}, "")
	assert.NotContains(t, deny, "Bash(docker *)")
	assert.NotContains(t, network, "allowUnixSockets")
	assert.NotContains(t, env, "DOCKER_HOST")

	on := types.Sandbox{Enabled: true, DockerSocket: true, SandboxEntries: types.SandboxEntries{
		Env: []types.EnvVar{{Name: "DOCKER_HOST", Value: "tcp://elsewhere"}},
	}}
	deny, network, env = parse(on, "/s/docker.sock")
	assert.Subset(t, deny, []any{"Bash(docker *)", "Bash(docker-compose *)"})
	assert.Equal(t, []any{"/s/docker.sock"}, network["allowUnixSockets"])
	assert.Equal(t, false, network["allowAllUnixSockets"])
	// A project variable cannot send testcontainers elsewhere.
	assert.Equal(t, "unix:///s/docker.sock", env["DOCKER_HOST"])
	assert.Equal(t, "/var/run/docker.sock", env["TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE"])

	// Without a socket, docker stays denied.
	deny, network, _ = parse(on, "")
	assert.Contains(t, deny, "Bash(docker *)")
	assert.NotContains(t, network, "allowUnixSockets")
}

func TestDockerSocketGrant(t *testing.T) {
	database, err := db.Open(filepath.Join(t.TempDir(), "grant.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	history := db.NewHistoryStore(database)
	projects := db.NewProjectStore(database, history)
	project, err := projects.Create("App", "app")
	require.NoError(t, err)
	assert.False(t, project.CheckerDockerSocket)
	_, err = projects.SetCheckerDockerSocket(project.ID, true)
	require.NoError(t, err)
	task, err := db.NewTaskStore(database, history).CreateByAgent(project.ID, "work", "", "", "")
	require.NoError(t, err)
	dir := t.TempDir()
	grantor := testGrantor(database)

	// Outside the allowed directories it is kept back, and said to be.
	given, err := grantor.forTask(task.ID, types.RoleReviewer, dir)
	require.NoError(t, err)
	assert.False(t, given.sandbox.DockerSocket)
	assert.NotEmpty(t, given.withheld)

	_, err = db.NewDirectoryStore(database).Add(project.ID, dir)
	require.NoError(t, err)
	given, err = grantor.forTask(task.ID, types.RoleReviewer, dir)
	require.NoError(t, err)
	assert.True(t, given.sandbox.DockerSocket)
	assert.Contains(t, given.sandboxSummary(), "Docker socket: on")

	// A checker starts without Docker, and the caller is told why.
	sandboxCheck := checkSandbox
	checkSandbox = func() error { return nil }
	t.Cleanup(func() { checkSandbox = sandboxCheck })
	fakeDockerSocket(t, "", errors.New("is Docker running?"))
	var withheld []string
	_, note, err := roleFlags(t.Context(), grantor, task.ID, types.RoleReviewer, dir, &withheld)
	require.NoError(t, err)
	assert.Contains(t, note, "no Docker access: is Docker running?")
	assert.Contains(t, given.sandboxSummary(), "Docker socket: on, but checkers get no Docker access")

	// A socket that is found reaches the checker's settings.
	socket := filepath.Join(t.TempDir(), "docker.sock")
	fakeDockerSocket(t, socket, nil)
	flags, _, err := roleFlags(t.Context(), grantor, task.ID, types.RoleReviewer, dir, &withheld)
	require.NoError(t, err)
	assert.Contains(t, flags[len(flags)-1], `"allowUnixSockets":["`+socket+`"]`)

	// Not one in a directory the project lets checkers write.
	_, err = db.NewSandboxStore(database).Add(project.ID, types.SandboxEntries{
		WriteDirs: []types.DirectoryPath{types.DirectoryPath(filepath.Dir(socket))},
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(socket, nil, 0o600))
	flags, note, err = roleFlags(t.Context(), grantor, task.ID, types.RoleReviewer, dir, &withheld)
	require.NoError(t, err)
	assert.Contains(t, note, "which checkers can write")
	assert.NotContains(t, flags[len(flags)-1], "allowUnixSockets")
}

func TestProjectDockerSocketCommand(t *testing.T) {
	useDatabase(t, filepath.Join(t.TempDir(), "docker-socket.db"))
	t.Chdir(t.TempDir())
	fakeDockerSocket(t, "", errors.New("is Docker running?"))
	run := func(args ...string) (string, error) {
		b := bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetErr(b)
		rootCmd.SetArgs(args)
		err := rootCmd.Execute()
		return b.String(), err
	}
	_, err := run("project", "add", "Test", "-k", "tc")
	require.NoError(t, err)

	out, err := run("project", "docker-socket", "tc")
	require.NoError(t, err)
	assert.Contains(t, out, "checkers: off")

	out, err = run("project", "docker-socket", "tc", "on")
	require.NoError(t, err)
	assert.Contains(t, out, "full access to your user account")
	assert.Contains(t, out, "no Docker access: is Docker running?")
	out, err = run("project", "sandbox", "show", "tc")
	require.NoError(t, err)
	assert.Contains(t, out, "Docker socket: not available: is Docker running?")

	// Both together are warned of, whichever is turned on last.
	out, err = run("project", "checker-mode", "tc", "auto")
	require.NoError(t, err)
	assert.Contains(t, out, autoWithDockerSocket)
	out, err = run("project", "docker-socket", "tc", "on")
	require.NoError(t, err)
	assert.Contains(t, out, autoWithDockerSocket)

	// Turning the sandbox back on makes a socket set earlier live, so it warns.
	_, err = run("project", "sandbox", "off", "tc")
	require.NoError(t, err)
	out, err = run("project", "sandbox", "on", "tc")
	require.NoError(t, err)
	assert.Contains(t, out, "full access to your user account")
	assert.Contains(t, out, autoWithDockerSocket)

	out, err = run("project", "docker-socket", "tc", "off")
	require.NoError(t, err)
	assert.Contains(t, out, "keep the Docker socket")

	_, err = run("project", "docker-socket", "tc", "maybe")
	assert.ErrorContains(t, err, "expected on or off")
}

func TestAutoModeWarningWhereDockerSocketCannotApply(t *testing.T) {
	p := &types.Project{CheckerSandbox: true}
	fakeDockerSocket(t, "", errNotMacOS)
	assert.False(t, dockerSocketCanApply(p))
	// A missing socket may appear later.
	fakeDockerSocket(t, "", errors.New("is Docker running?"))
	assert.True(t, dockerSocketCanApply(p))
	p.CheckerSandbox = false
	assert.False(t, dockerSocketCanApply(p))
}

func TestDockerSocketAPI(t *testing.T) {
	database, err := db.Open(filepath.Join(t.TempDir(), "ui.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	projects := db.NewProjectStore(database, db.NewHistoryStore(database))
	_, err = projects.Create("App", "app")
	require.NoError(t, err)
	fakeDockerSocket(t, "", errors.New("is Docker running?"))

	mux := http.NewServeMux()
	registerSandboxHandlers(mux, projects, db.NewSandboxStore(database), "")
	put := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("PUT", "/api/projects/1/sandbox", strings.NewReader(body)))
		return w
	}

	w := put(`{"dockerSocket":true}`)
	require.Equal(t, http.StatusOK, w.Code)
	var got sandboxResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.True(t, got.DockerSocket)
	assert.Equal(t, "is Docker running?", got.DockerSocketUnavailable)

	// One setting at a time.
	assert.Equal(t, http.StatusBadRequest, put(`{"dockerSocket":true,"enabled":true}`).Code)
}
