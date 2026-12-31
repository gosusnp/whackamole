// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/gosusnp/whackamole/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCredentialRules(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	t.Setenv("HOME", home)
	cwd := t.TempDir()
	rule := func(path string) string { return "Read(/" + path + ")" }

	// Files and directories are blocked whether they exist or not.
	rules, readable, err := credentialRules(t.Context(), cwd, nil)
	require.NoError(t, err)
	assert.Contains(t, rules, rule(filepath.Join(home, ".npmrc")))
	assert.Contains(t, rules, rule(filepath.Join(home, ".ssh", "**")))
	assert.Empty(t, readable)

	// Every checker gets them, sandboxed or not.
	for _, sandbox := range []types.Sandbox{{}, {Enabled: true}} {
		settings, _, err := checkerSettings(t.Context(), cwd, types.RoleReviewer, nil, sandbox, "")
		require.NoError(t, err)
		assert.Contains(t, settings, rule(filepath.Join(home, ".npmrc")))
	}

	// A link is blocked under both names, even to a file not there yet.
	elsewhere, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	require.NoError(t, os.Symlink(elsewhere, filepath.Join(home, ".config")))
	rules, _, err = credentialRules(t.Context(), cwd, nil)
	require.NoError(t, err)
	assert.Contains(t, rules, rule(filepath.Join(home, ".config", "gh")))
	assert.Contains(t, rules, rule(filepath.Join(elsewhere, "gh")))

	// A path holding the checkout stays readable, or the checker could not work.
	inside := filepath.Join(home, ".password-store", "repo")
	require.NoError(t, os.MkdirAll(inside, 0o700))
	rules, readable, err = credentialRules(t.Context(), inside, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"~/.password-store"}, readable)
	assert.NotContains(t, rules, rule(filepath.Join(home, ".password-store")))

	// Another worktree lifts no block: its entry is easy to forge.
	repo := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q"},
		{"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "init"},
		{"worktree", "add", "-q", filepath.Join(home, ".aws", "tree")},
	} {
		_, err := runGit(t.Context(), repo, args...)
		require.NoError(t, err)
	}
	rules, readable, err = credentialRules(t.Context(), repo, nil)
	require.NoError(t, err)
	assert.Empty(t, readable)
	assert.Contains(t, rules, rule(filepath.Join(home, ".aws")))

	// Nor does a checkout that git is told is elsewhere.
	_, err = runGit(t.Context(), repo, "config", "core.worktree", filepath.Join(home, ".aws"))
	require.NoError(t, err)
	rules, readable, err = credentialRules(t.Context(), repo, nil)
	require.NoError(t, err)
	assert.Empty(t, readable)
	assert.Contains(t, rules, rule(filepath.Join(home, ".aws")))

	// A link to a device holds nothing, and blocking it would break commands.
	require.NoError(t, os.Symlink(os.DevNull, filepath.Join(home, ".zsh_history")))
	rules, _, err = credentialRules(t.Context(), cwd, nil)
	require.NoError(t, err)
	assert.NotContains(t, rules, rule(os.DevNull))
	assert.NotContains(t, rules, rule(filepath.Join(home, ".zsh_history")))

	// Without a home directory nothing can be blocked, so nothing starts.
	t.Setenv("HOME", "")
	_, _, err = credentialRules(t.Context(), cwd, nil)
	assert.ErrorContains(t, err, "home directory is unknown")
}

func TestEnvRules(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	t.Setenv("HOME", home)
	repo, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	other := filepath.Join(t.TempDir(), "tree")
	for _, args := range [][]string{
		{"init", "-q"},
		{"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "init"},
		{"worktree", "add", "-q", other},
	} {
		_, err := runGit(t.Context(), repo, args...)
		require.NoError(t, err)
	}
	other, err = filepath.EvalSymlinks(other)
	require.NoError(t, err)

	deny, allowRead := envRules(t.Context(), repo)
	for _, root := range []string{home, repo, other} {
		for _, name := range []string{".env", ".env.*", ".envrc"} {
			assert.Contains(t, deny, "Read(/"+root+"/**/"+name+")")
		}
	}
	assert.Contains(t, allowRead, home+"/**/.env.example")
	assert.Contains(t, allowRead, repo+"/**/.env.example")
	// Another worktree only adds rules.
	assert.NotContains(t, allowRead, other+"/**/.env.example")

	settings, _, err := checkerSettings(t.Context(), repo, types.RoleReviewer, nil, types.Sandbox{Enabled: true}, "")
	require.NoError(t, err)
	assert.Contains(t, settings, `"allowRead":[`)
}

func TestCheckerSettingsReadPaths(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	t.Setenv("HOME", home)
	for _, name := range []string{".npmrc", ".netrc", "cache/x", "app/.env"} {
		path := filepath.Join(home, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		require.NoError(t, os.WriteFile(path, nil, 0o600))
	}
	cache, npmrc, env := filepath.Join(home, "cache"), filepath.Join(home, ".npmrc"), filepath.Join(home, "app", ".env")
	sandbox := types.Sandbox{Enabled: true, SandboxEntries: types.SandboxEntries{
		ReadPaths: []types.ReadPath{types.ReadPath(cache), types.ReadPath(npmrc), types.ReadPath(env)},
	}}
	settings := func() string {
		got, _, err := checkerSettings(t.Context(), t.TempDir(), types.RoleReviewer, nil, sandbox, "")
		require.NoError(t, err)
		return got
	}
	var parsed struct {
		Permissions struct{ Allow, Deny []string }
		Sandbox     struct {
			Filesystem struct{ AllowRead []string }
		}
	}

	require.NoError(t, json.Unmarshal([]byte(settings()), &parsed))
	assert.Contains(t, parsed.Permissions.Allow, "Read(/"+cache+"/**)")
	// The named credential is no longer denied; the others are.
	assert.NotContains(t, parsed.Permissions.Deny, "Read(/"+npmrc+")")
	assert.Contains(t, parsed.Permissions.Deny, "Read(/"+filepath.Join(home, ".netrc")+")")
	assert.Contains(t, parsed.Sandbox.Filesystem.AllowRead, npmrc)
	// A .env keeps its deny rules, and only commands get it.
	assert.Contains(t, parsed.Permissions.Deny, "Read(/"+home+"/**/.env)")
	assert.Contains(t, parsed.Sandbox.Filesystem.AllowRead, env)
	assert.NotContains(t, parsed.Sandbox.Filesystem.AllowRead, cache)

	// Without the sandbox the list does nothing.
	sandbox.Enabled = false
	parsed.Permissions.Allow, parsed.Permissions.Deny = nil, nil
	require.NoError(t, json.Unmarshal([]byte(settings()), &parsed))
	assert.NotContains(t, parsed.Permissions.Allow, "Read(/"+cache+"/**)")
	assert.Contains(t, parsed.Permissions.Deny, "Read(/"+npmrc+")")
}
