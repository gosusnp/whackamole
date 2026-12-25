// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"os"
	"testing"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTaskCommands(t *testing.T) {
	// Setup temp DB
	tmpFile, err := os.CreateTemp("", "whack_task_cli_test_*.db")
	require.NoError(t, err)
	testDbPath := tmpFile.Name()
	tmpFile.Close()
	defer os.Remove(testDbPath)

	// Save original database and restore after
	oldDbPath := getDBPath(rootCmd)
	viper.Set("database", testDbPath)
	defer func() {
		viper.Set("database", oldDbPath)
	}()

	// Need a project first
	{
		b := bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetErr(b)
		rootCmd.SetArgs([]string{"project", "add", "Test Project", "-k", "p1"})
		err := rootCmd.Execute()
		require.NoError(t, err)
	}

	setup := func() {
		viper.Reset()
		viper.Set("database", testDbPath)
		_ = rootCmd.PersistentFlags().Set("project", "")
		rootCmd.PersistentFlags().Lookup("project").Changed = false
		// Note: We need to re-initialize config/bindings because viper.Reset() cleared them
		initConfig()
	}

	t.Run("Add", func(t *testing.T) {
		setup()
		b := bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetErr(b)
		rootCmd.SetArgs([]string{"task", "add", "Test Task", "--project", "p1", "--desc", "My Task"})

		err := rootCmd.Execute()
		assert.NoError(t, err)
		assert.Contains(t, b.String(), "Task created")
		assert.Contains(t, b.String(), "Test Task")
	})

	t.Run("List", func(t *testing.T) {
		setup()
		b := bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetErr(b)
		rootCmd.SetArgs([]string{"task", "list", "-p", "p1"})

		err := rootCmd.Execute()
		assert.NoError(t, err)
		assert.Contains(t, b.String(), "Test Task")
	})

	t.Run("Show", func(t *testing.T) {
		setup()
		b := bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetErr(b)
		rootCmd.SetArgs([]string{"task", "show", "1", "-p", "p1"})

		err := rootCmd.Execute()
		assert.NoError(t, err)
		assert.Contains(t, b.String(), "ID:")
		assert.Contains(t, b.String(), "Name:")
		assert.Contains(t, b.String(), "Test Task")
		assert.Regexp(t, `(?s)^ID:.*Created At:.*Updated At:`, b.String())
	})

	t.Run("Update", func(t *testing.T) {
		setup()
		b := bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetErr(b)
		rootCmd.SetArgs([]string{"task", "update", "1", "-p", "p1", "--status", "inProgress"})

		err := rootCmd.Execute()
		assert.NoError(t, err)
		assert.Contains(t, b.String(), "Task 1 updated")
	})

	t.Run("UpdateOnlyPassedFields", func(t *testing.T) {
		setup()
		run := func(args ...string) (string, error) {
			// Cobra keeps flags marked as changed between executions.
			taskUpdateCmd.Flags().VisitAll(func(f *pflag.Flag) { f.Changed = false })
			b := bytes.NewBufferString("")
			rootCmd.SetOut(b)
			rootCmd.SetErr(b)
			rootCmd.SetArgs(args)
			err := rootCmd.Execute()
			return b.String(), err
		}

		_, err := run("task", "update", "1", "--name", "Renamed")
		require.NoError(t, err)
		out, err := run("task", "show", "1")
		require.NoError(t, err)
		assert.Contains(t, out, "Renamed")
		assert.Contains(t, out, "My Task")

		_, err = run("task", "update", "1", "--desc", "")
		require.NoError(t, err)
		out, err = run("task", "show", "1")
		require.NoError(t, err)
		assert.NotContains(t, out, "My Task")

		_, err = run("task", "update", "1", "--type", "bug")
		require.NoError(t, err)
		out, err = run("task", "show", "1")
		require.NoError(t, err)
		assert.Regexp(t, `Type:\s+bug`, out)

		out, err = run("task", "update", "1")
		require.NoError(t, err)
		assert.Equal(t, "Nothing to update.\n", out)

		_, err = run("task", "update", "999")
		assert.ErrorContains(t, err, "task not found: 999")
	})

	t.Run("Rm", func(t *testing.T) {
		setup()
		b := bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetErr(b)
		rootCmd.SetArgs([]string{"task", "rm", "1", "-p", "p1"})

		err := rootCmd.Execute()
		assert.NoError(t, err)
		assert.Contains(t, b.String(), "Task 1 removed")
	})

	t.Run("ListMissingProject", func(t *testing.T) {
		setup()
		b := bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetErr(b)
		rootCmd.SetArgs([]string{"task", "list"})

		err := rootCmd.Execute()
		if assert.Error(t, err) {
			assert.Contains(t, err.Error(), "project key is required")
		}
	})

	t.Run("ListEmptyProject", func(t *testing.T) {
		setup()
		// Re-add p1 if it was removed
		{
			rootCmd.SetArgs([]string{"project", "add", "Test Project", "-k", "p1"})
			_ = rootCmd.Execute()
		}

		b := bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetErr(b)
		rootCmd.SetArgs([]string{"task", "list", "--project", "p1"})

		err := rootCmd.Execute()
		assert.NoError(t, err)
		assert.Contains(t, b.String(), "No unfinished tasks found for project Test Project.")

		// Test with --all
		b = bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetErr(b)
		rootCmd.SetArgs([]string{"task", "list", "--project", "p1", "--all"})
		err = rootCmd.Execute()
		assert.NoError(t, err)
		assert.Contains(t, b.String(), "No tasks found for project Test Project.")
	})

	t.Run("ListEmpty", func(t *testing.T) {
		setup()
		b := bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetErr(b)
		rootCmd.SetArgs([]string{"task", "list", "--project", "nonexistent"})

		err := rootCmd.Execute()
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "project not found with key: nonexistent")
	})

	t.Run("UseConfigProject", func(t *testing.T) {
		setup()
		viper.Set("project", "p1")
		// Re-add p1 since it was deleted in Rm test
		{
			rootCmd.SetArgs([]string{"project", "add", "Test Project", "-k", "p1"})
			_ = rootCmd.Execute()
		}

		b := bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetErr(b)
		rootCmd.SetArgs([]string{"task", "add", "Task with config project"})

		err := rootCmd.Execute()
		assert.NoError(t, err)
		assert.Contains(t, b.String(), "Task created")
	})

	t.Run("ClearFinished", func(t *testing.T) {
		setup()
		// Re-add p1 if it was removed
		{
			rootCmd.SetArgs([]string{"project", "add", "Test Project", "-k", "p1"})
			_ = rootCmd.Execute()
		}

		// Add multiple tasks
		// Task 1: inProgress
		{
			b := bytes.NewBufferString("")
			rootCmd.SetOut(b)
			rootCmd.SetArgs([]string{"task", "add", "Active", "-p", "p1", "-s", "inProgress"})
			_ = rootCmd.Execute()
		}
		// Task 2: completed
		{
			b := bytes.NewBufferString("")
			rootCmd.SetOut(b)
			rootCmd.SetArgs([]string{"task", "add", "Done", "-p", "p1", "-s", "completed"})
			_ = rootCmd.Execute()
		}

		// Check count before
		{
			b := bytes.NewBufferString("")
			rootCmd.SetOut(b)
			rootCmd.SetArgs([]string{"task", "list", "-p", "p1", "-a"})
			_ = rootCmd.Execute()
			assert.Contains(t, b.String(), "Active")
			assert.Contains(t, b.String(), "Done")
		}

		// Run clear-finished
		{
			b := bytes.NewBufferString("")
			rootCmd.SetOut(b)
			rootCmd.SetArgs([]string{"task", "clear-finished", "-p", "p1"})
			err := rootCmd.Execute()
			assert.NoError(t, err)
			assert.Contains(t, b.String(), "Cleared finished tasks for project Test Project")
		}

		// Check count after - only Active should remain
		{
			b := bytes.NewBufferString("")
			rootCmd.SetOut(b)
			rootCmd.SetArgs([]string{"task", "list", "-p", "p1", "-a"})
			_ = rootCmd.Execute()
			assert.Contains(t, b.String(), "Active")
			assert.NotContains(t, b.String(), "Done")
		}
	})
}
