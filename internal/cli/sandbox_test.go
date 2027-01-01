// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSandboxedCheckerSettings(t *testing.T) {
	dir := t.TempDir()

	parse := func(sandbox types.Sandbox) map[string]any {
		raw, _, err := checkerSettings(t.Context(), dir, types.RoleReviewer, nil, sandbox, "")
		require.NoError(t, err)
		var settings map[string]any
		require.NoError(t, json.Unmarshal([]byte(raw), &settings))
		return settings
	}

	// Off, nothing about the sandbox is set.
	off := parse(types.Sandbox{})
	assert.NotContains(t, off, "sandbox")
	assert.NotContains(t, off, "hooks")

	on := parse(types.Sandbox{Enabled: true, SandboxEntries: types.SandboxEntries{
		Hosts: []string{"example.com"}, Env: []types.EnvVar{{Name: "GOCACHE", Value: "/c"}},
	}})
	sandbox := on["sandbox"].(map[string]any)
	assert.Equal(t, false, sandbox["autoAllowBashIfSandboxed"])
	assert.Equal(t, false, sandbox["allowUnsandboxedCommands"])
	assert.Equal(t, true, sandbox["failIfUnavailable"])
	assert.Equal(t, []any{"example.com"}, sandbox["network"].(map[string]any)["allowedDomains"])
	assert.Equal(t, "/c", on["env"].(map[string]any)["GOCACHE"])
	// Edit rules would stop sandboxed builds writing: a hook takes their place.
	for _, rule := range on["permissions"].(map[string]any)["deny"].([]any) {
		assert.NotContains(t, rule, "Edit(")
	}
	raw, err := json.Marshal(on["hooks"])
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"matcher":"Edit|Write|NotebookEdit"`)
	assert.Contains(t, string(raw), `exit 2`)
	assert.Equal(t, false, on["disableAllHooks"])
}

func TestProjectSandboxCommands(t *testing.T) {
	useDatabase(t, filepath.Join(t.TempDir(), "sandbox.db"))
	t.Chdir(t.TempDir())

	run := func(args ...string) (string, error) {
		// A flag's values outlive a run of rootCmd.
		for _, cmd := range []*cobra.Command{projectSandboxAddCmd, projectSandboxRmCmd} {
			cmd.Flags().VisitAll(func(f *pflag.Flag) {
				// Not --help.
				if v, ok := f.Value.(pflag.SliceValue); ok {
					require.NoError(t, v.Replace(nil))
				}
			})
		}
		b := bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetErr(b)
		rootCmd.SetArgs(args)
		err := rootCmd.Execute()
		return b.String(), err
	}
	_, err := run("project", "add", "Test", "-k", "s1")
	require.NoError(t, err)

	out, err := run("project", "sandbox", "show", "s1")
	require.NoError(t, err)
	assert.Contains(t, out, "Sandbox: on")
	assert.Contains(t, out, "Repository settings: ignored")
	assert.Contains(t, out, "Blocked from reading")
	assert.Contains(t, out, "  ~/.npmrc\n")
	assert.Contains(t, out, "Also blocked: .env, .env.*, .envrc")
	assert.NotContains(t, out, "can still read these")

	// A risky value is stored, with a warning.
	out, err = run("project", "sandbox", "add", "s1", "--host", "*", "--write", "cache", "--env", "A=b,c")
	require.NoError(t, err)
	assert.Contains(t, out, "Warning: host")
	assert.Contains(t, out, "env    A=b,c")

	// A variable to add needs a value.
	_, err = run("project", "sandbox", "add", "s1", "--env", "B")
	assert.ErrorContains(t, err, "NAME=VALUE")

	_, err = run("project", "sandbox", "rm", "s1", "--host", "*", "--write", "cache", "--env", "A")
	require.NoError(t, err)
	out, err = run("project", "sandbox", "show", "s1")
	require.NoError(t, err)
	assert.NotContains(t, out, "  host")
	assert.NotContains(t, out, "  env")

	// A relative read path is resolved.
	out, err = run("project", "sandbox", "add", "s1", "--read", "mod")
	require.NoError(t, err)
	cwd, err := os.Getwd()
	require.NoError(t, err)
	assert.Contains(t, out, "read   "+db.ResolveExisting(filepath.Join(cwd, "mod")))

	_, err = run("project", "docker-socket", "s1", "on")
	require.NoError(t, err)

	// Turning it off says what is lost, and what saved settings do then.
	out, err = run("project", "sandbox", "off", "s1")
	require.NoError(t, err)
	assert.Contains(t, out, "unsandboxed")
	assert.Contains(t, out, "hooks run")
	assert.Contains(t, out, "No effect while the sandbox is off: the saved paths")
	assert.Contains(t, out, "Docker socket: on. No effect while the sandbox is off")

	// Everywhere that shows the settings says which have no effect.
	out, err = run("project", "sandbox", "show", "s1")
	require.NoError(t, err)
	assert.Contains(t, out, "Added. No effect while the sandbox is off:")
	assert.Contains(t, out, "Docker socket: on. No effect while the sandbox is off")
	assert.Contains(t, out, "loaded in the allowed directories, as the sandbox is off (saved: ignore)")
	assert.NotContains(t, out, "a read path names it")
	assert.NotContains(t, out, "commands can read")
	out, err = run("project", "show", "s1")
	require.NoError(t, err)
	assert.Contains(t, out, "on (no effect while the sandbox is off)")
	out, err = run("project", "sandbox", "add", "s1", "--host", "example.com")
	require.NoError(t, err)
	assert.Contains(t, out, "No effect while the sandbox is off: saved for when it is on.")
	assert.NotContains(t, out, "This applies to checkers")
	// Auto mode turned on after the sandbox was turned off warns too.
	out, err = run("project", "checker-mode", "s1", "auto")
	require.NoError(t, err)
	assert.Contains(t, out, autoUnsandboxed)

	// Said once, with the socket turned on.
	out, err = run("project", "docker-socket", "s1", "on")
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(out, "No effect while the sandbox is off"))
	assert.Contains(t, out, "Saved for when the sandbox is on.")
	out, err = run("project", "docker-socket", "s1", "off")
	require.NoError(t, err)
	assert.Contains(t, out, "in the allowed directories can reach Docker whatever this is set to")
	_, err = run("project", "sandbox", "rm", "s1", "--read", "mod")
	require.NoError(t, err)
	out, err = run("project", "sandbox", "show", "s1")
	require.NoError(t, err)
	assert.Contains(t, out, "can still read these")
	out, err = run("project", "sandbox", "repo-settings", "s1", "load")
	require.NoError(t, err)
	assert.Contains(t, out, "loaded in the allowed directories, as the sandbox is off (saved: load)")
	assert.Contains(t, out, "can then get around it")
	_, err = run("project", "sandbox", "repo-settings", "s1", "maybe")
	assert.Error(t, err)
}

func TestSandboxAPI(t *testing.T) {
	database, err := db.Open(filepath.Join(t.TempDir(), "ui.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	projects := db.NewProjectStore(database)
	_, err = projects.Create("App", "app")
	require.NoError(t, err)

	mux := http.NewServeMux()
	registerSandboxHandlers(mux, projects, db.NewSandboxStore(database), "")
	call := func(method, target, body string) (int, sandboxResponse) {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, target, strings.NewReader(body)))
		var got sandboxResponse
		if w.Code < 300 {
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
		}
		return w.Code, got
	}

	code, got := call("GET", "/api/projects/1/sandbox", "")
	assert.Equal(t, http.StatusOK, code)
	assert.True(t, got.Enabled)

	code, got = call("POST", "/api/projects/1/sandbox/entries", `{"hosts":["*"]}`)
	assert.Equal(t, http.StatusCreated, code)
	assert.Equal(t, []string{"*"}, got.Hosts)
	assert.Len(t, got.Warnings, 1)

	code, got = call("DELETE", "/api/projects/1/sandbox/entries?host=*", "")
	assert.Equal(t, http.StatusOK, code)
	assert.Empty(t, got.Hosts)

	code, got = call("POST", "/api/projects/1/sandbox/entries", `{"readPaths":["/no/such"]}`)
	assert.Equal(t, http.StatusCreated, code)
	assert.Equal(t, []types.ReadPath{"/no/such"}, got.ReadPaths)
	code, got = call("DELETE", "/api/projects/1/sandbox/entries?read=/no/such", "")
	assert.Equal(t, http.StatusOK, code)
	assert.Empty(t, got.ReadPaths)

	code, got = call("PUT", "/api/projects/1/sandbox", `{"enabled":false}`)
	assert.Equal(t, http.StatusOK, code)
	assert.False(t, got.Enabled)

	// Refusals answer with the status of their kind.
	for body, want := range map[string]int{`{}`: 400, `{"enabled":true,"repoSettings":true}`: 400} {
		code, _ = call("PUT", "/api/projects/1/sandbox", body)
		assert.Equal(t, want, code, body)
	}
	code, _ = call("POST", "/api/projects/1/sandbox/entries", `{"hosts":["a b"]}`)
	assert.Equal(t, http.StatusBadRequest, code)
	code, _ = call("GET", "/api/projects/9/sandbox", "")
	assert.Equal(t, http.StatusNotFound, code)
}

func TestDiagnosticPrompts(t *testing.T) {
	// A checker on a doctor's task checks the sandbox, not a change.
	rules, err := crewPrompt(types.RoleReviewer, true)
	require.NoError(t, err)
	assert.Contains(t, rules, "## Checking the sandbox")
	assert.NotContains(t, rules, "## Checkers")
	assert.NotContains(t, rules, "**Findings**")

	// Only the doctor is told how to change the sandbox.
	for _, role := range types.Roles {
		rules, err := crewPrompt(role, false)
		require.NoError(t, err)
		assert.Equal(t, role == types.RoleDoctor, strings.Contains(rules, "whack project sandbox"), role)
	}
}

func TestCheckSandboxDirs(t *testing.T) {
	assert.NoError(t, checkSandboxDirs([]string{t.TempDir()}))
	// Writing a folder that holds home would reach all of it.
	assert.ErrorContains(t, checkSandboxDirs([]string{filepath.Dir(homeDir())}), "home directory")
}

func TestCheckerSettingsCopiesTheRepositorysRules(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".claude"), 0o700))
	write := func(name, content string) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, ".claude", name), []byte(content), 0o600))
	}
	write("settings.json", `{"permissions": {
		"allow": ["Bash(curl *)"],
		"deny": ["Read(./.env)", "Read(/secrets/**)", "Read(//etc/x)", "Edit(./**)", "Write", 4],
		"ask": ["Bash(make deploy)"]}, "env": {"A": "b"}}`)
	write("settings.local.json", `{"permissions": {"deny": ["WebFetch", "Read(./.env)"]}}`)

	rules := func(sandbox types.Sandbox) (allow, deny, ask []string) {
		raw, _, err := checkerSettings(t.Context(), dir, types.RoleReviewer, nil, sandbox, "")
		require.NoError(t, err)
		var settings struct {
			Permissions struct{ Allow, Deny, Ask []string }
		}
		require.NoError(t, json.Unmarshal([]byte(raw), &settings))
		return settings.Permissions.Allow, settings.Permissions.Deny, settings.Permissions.Ask
	}

	allow, deny, ask := rules(types.Sandbox{Enabled: true})
	// What restricts is copied, with /path still meaning the same folder.
	assert.Subset(t, deny, []string{"Read(./.env)", "Read(/" + dir + "/secrets/**)", "Read(//etc/x)", "WebFetch"})
	assert.Equal(t, []string{"Bash(make deploy)"}, ask)
	// Edit rules would stop builds writing, and nothing that allows is copied.
	assert.NotContains(t, deny, "Edit(./**)")
	assert.NotContains(t, deny, "Write")
	assert.NotContains(t, allow, "Bash(curl *)")

	// With the repository's settings loaded, Claude Code applies them itself.
	_, deny, ask = rules(types.Sandbox{Enabled: true, RepoSettings: true})
	assert.NotContains(t, deny, "Read(./.env)")
	assert.Empty(t, ask)

	// An empty file holds no rules, and does not stop a checker.
	write("settings.json", "\n")
	_, deny, _ = rules(types.Sandbox{Enabled: true})
	assert.Contains(t, deny, "WebFetch")

	// Nothing but a regular file is read.
	require.NoError(t, os.Remove(filepath.Join(dir, ".claude", "settings.json")))
	require.NoError(t, os.Symlink(os.DevNull, filepath.Join(dir, ".claude", "settings.json")))
	_, _, err = checkerSettings(t.Context(), dir, types.RoleReviewer, nil, types.Sandbox{Enabled: true}, "")
	assert.ErrorContains(t, err, "not a regular file")
	require.NoError(t, os.Remove(filepath.Join(dir, ".claude", "settings.json")))

	write("settings.json", `{`)
	_, _, err = checkerSettings(t.Context(), dir, types.RoleReviewer, nil, types.Sandbox{Enabled: true}, "")
	assert.ErrorContains(t, err, "cannot read the deny rules")
}
