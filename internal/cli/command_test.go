// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProjectCommandCommands(t *testing.T) {
	oldDbPath := getDBPath(rootCmd)
	viper.Set("database", filepath.Join(t.TempDir(), "commands.db"))
	defer viper.Set("database", oldDbPath)

	run := func(args ...string) (string, error) {
		// Flag values outlive a run of rootCmd.
		desc := projectCommandAddCmd.Flags().Lookup("desc")
		require.NoError(t, desc.Value.Set(""))
		desc.Changed = false
		role := projectCommandAddCmd.Flags().Lookup("role")
		require.NoError(t, role.Value.(interface{ Replace([]string) error }).Replace(nil))

		b := bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetErr(b)
		rootCmd.SetArgs(args)
		err := rootCmd.Execute()
		return b.String(), err
	}

	_, err := run("project", "add", "Test", "-k", "p1")
	require.NoError(t, err)

	out, err := run("project", "command", "list", "p1")
	require.NoError(t, err)
	assert.Equal(t, "No commands for p1.\n", out)

	out, err = run("project", "command", "add", "p1", "make ci", "--desc", "All checks")
	require.NoError(t, err)
	assert.Contains(t, out, "Added to p1: make ci (all roles)")

	out, err = run("project", "command", "add", "p1", "make test", "--desc", "Tests", "--role", "reviewer", "--role", "ux")
	require.NoError(t, err)
	assert.Contains(t, out, "(reviewer, ux)")
	assert.Contains(t, out, "Run without asking by: reviewer, ux.")

	out, err = run("project", "command", "add", "p1", "make fmt-check", "--desc", "Format", "--role", "coder")
	require.NoError(t, err)
	assert.Contains(t, out, "gives it no new permission")

	_, err = run("project", "command", "add", "p1", "make lint")
	assert.ErrorContains(t, err, `"desc" not set`)

	out, err = run("project", "command", "list", "p1")
	require.NoError(t, err)
	assert.Contains(t, out, "make ci")
	assert.Contains(t, out, "reviewer, ux")

	_, err = run("project", "command", "add", "p1", "make ci && ls", "--desc", "x")
	assert.ErrorContains(t, err, "may only hold")

	out, err = run("project", "command", "rm", "p1", "make ci")
	require.NoError(t, err)
	assert.Contains(t, out, "Removed from p1: make ci")

	// A command written to the database by hand is listed as not used.
	database, err := db.Open(getDBPath(rootCmd))
	require.NoError(t, err)
	defer database.Close()
	_, err = database.Exec("INSERT INTO project_commands (project_id, command, description) " +
		"SELECT id, 'a && b', 'x' FROM projects WHERE key = 'p1'")
	require.NoError(t, err)
	out, err = run("project", "command", "list", "p1")
	require.NoError(t, err)
	assert.Contains(t, out, `Not used: "a && b"`)

	_, err = run("project", "command", "list", "nope")
	assert.ErrorContains(t, err, "project not found")
}

func TestCommandsPrompt(t *testing.T) {
	commands := []types.ProjectCommand{{Command: "make ci", Description: "All checks"}}

	checker, err := commandsPrompt(types.RoleReviewer, commands)
	require.NoError(t, err)
	assert.Contains(t, checker, "- `make ci`: All checks\n")
	assert.Contains(t, checker, "without a prompt")

	coder, err := commandsPrompt(types.RoleCoder, commands)
	require.NoError(t, err)
	assert.Contains(t, coder, "gives you no permission")

	settings, err := checkerSettings(t.Context(), t.TempDir(), commands)
	require.NoError(t, err)
	assert.Contains(t, settings, `"Bash(make ci)"`)
}
