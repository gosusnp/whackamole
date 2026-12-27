// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProjectDirCommands(t *testing.T) {
	useDatabase(t, filepath.Join(t.TempDir(), "directories.db"))
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	require.NoError(t, os.Mkdir(filepath.Join(dir, "sub"), 0o755))
	t.Chdir(dir)

	run := func(args ...string) (string, error) {
		b := bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetErr(b)
		rootCmd.SetArgs(args)
		err := rootCmd.Execute()
		return b.String(), err
	}

	_, err = run("project", "add", "Test", "-k", "d1")
	require.NoError(t, err)

	// Settings that need a directory say so while there is none.
	const notInEffect = "Not in effect yet: d1 has no allowed directory."
	out, err := run("project", "checker-mode", "d1", "auto")
	require.NoError(t, err)
	assert.Contains(t, out, notInEffect)
	for _, args := range [][]string{
		{"project", "checker-mode", "d1"},
		{"project", "command", "add", "d1", "make ci", "--desc", "All checks"},
		{"project", "command", "list", "d1"},
	} {
		out, err = run(args...)
		require.NoError(t, err)
		assert.Contains(t, out, notInEffect, args)
	}
	out, err = run("project", "dir", "list", "d1")
	require.NoError(t, err)
	assert.Contains(t, out, "No directories for d1")
	out, err = run("project", "show", "d1")
	require.NoError(t, err)
	assert.Contains(t, out, "none")

	// The current directory by default, and a relative one is resolved.
	out, err = run("project", "dir", "add", "d1")
	require.NoError(t, err)
	assert.Contains(t, out, "Added to d1: "+dir+"\n")
	out, err = run("project", "dir", "add", "d1", "sub")
	require.NoError(t, err)
	assert.Contains(t, out, "Added to d1: "+filepath.Join(dir, "sub")+"\n")

	out, err = run("project", "checker-mode", "d1", "auto")
	require.NoError(t, err)
	assert.NotContains(t, out, notInEffect)
	out, err = run("project", "show", "d1")
	require.NoError(t, err)
	assert.Contains(t, out, filepath.Join(dir, "sub"))

	out, err = run("project", "dir", "rm", "d1", "sub")
	require.NoError(t, err)
	assert.Contains(t, out, "Removed from d1: ")
	out, err = run("project", "dir", "list", "d1")
	require.NoError(t, err)
	assert.Equal(t, dir+"\n", out)

	_, err = run("project", "dir", "add", "d1", "")
	assert.ErrorContains(t, err, "absolute path")
}
