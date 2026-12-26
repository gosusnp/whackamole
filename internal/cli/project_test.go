// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProjectCommands(t *testing.T) {
	// Setup temp DB
	tmpFile, err := os.CreateTemp("", "whack_cli_test_*.db")
	require.NoError(t, err)
	testDbPath := tmpFile.Name()
	tmpFile.Close()
	defer os.Remove(testDbPath)

	useDatabase(t, testDbPath)

	t.Run("Add", func(t *testing.T) {
		b := bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetErr(b)
		rootCmd.SetArgs([]string{"project", "add", "Test Project", "-k", "p1"})

		err := rootCmd.Execute()
		assert.NoError(t, err)
		assert.Contains(t, b.String(), "Project created: Test Project (p1)\n")
	})

	t.Run("AddInvalidKey", func(t *testing.T) {
		b := bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetErr(b)
		rootCmd.SetArgs([]string{"project", "add", "Test Project 2", "-k", "Invalid Key"})

		err := rootCmd.Execute()
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "must be lowercase, alphanumeric, and may contain dashes")
	})

	t.Run("List", func(t *testing.T) {
		b := bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetErr(b)
		rootCmd.SetArgs([]string{"project", "list"})

		err := rootCmd.Execute()
		assert.NoError(t, err)
		assert.Contains(t, b.String(), "p1")
		assert.Contains(t, b.String(), "Test Project")
	})

	t.Run("Show", func(t *testing.T) {
		b := bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetErr(b)
		rootCmd.SetArgs([]string{"project", "show", "p1"})

		err := rootCmd.Execute()
		assert.NoError(t, err)
		assert.Contains(t, b.String(), "Key:")
		assert.Contains(t, b.String(), "p1")
		assert.Contains(t, b.String(), "Name:")
		assert.Contains(t, b.String(), "Test Project")
	})

	t.Run("CheckerMode", func(t *testing.T) {
		run := func(args ...string) (string, error) {
			b := bytes.NewBufferString("")
			rootCmd.SetOut(b)
			rootCmd.SetErr(b)
			rootCmd.SetArgs(append([]string{"project"}, args...))
			err := rootCmd.Execute()
			return b.String(), err
		}

		out, err := run("checker-mode", "p1")
		require.NoError(t, err)
		assert.Contains(t, out, "Checkers of p1: default")

		_, err = run("checker-mode", "p1", "bypassPermissions")
		assert.ErrorContains(t, err, "expected default or auto")

		out, err = run("checker-mode", "p1", "auto")
		require.NoError(t, err)
		assert.Contains(t, out, "now use auto mode")

		out, err = run("show", "p1")
		require.NoError(t, err)
		assert.Regexp(t, `Checker Mode:\s+auto`, out)

		out, err = run("checker-mode", "p1", "default")
		require.NoError(t, err)
		assert.Contains(t, out, "now ask before")
	})

	t.Run("Rm", func(t *testing.T) {
		b := bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetErr(b)
		rootCmd.SetArgs([]string{"project", "rm", "p1"})

		err := rootCmd.Execute()
		assert.NoError(t, err)
		assert.Contains(t, b.String(), "Project p1 removed")
	})

	t.Run("ListEmpty", func(t *testing.T) {
		b := bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetErr(b)
		rootCmd.SetArgs([]string{"project", "list"})

		err := rootCmd.Execute()
		assert.NoError(t, err)
		assert.Contains(t, b.String(), "No projects found")
	})
}
