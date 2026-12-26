// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package db

import (
	"path/filepath"
	"testing"

	"github.com/gosusnp/whackamole/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAgentTaskWrites(t *testing.T) {
	database, err := Open(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })

	history := NewHistoryStore(database)
	tasks := NewTaskStore(database, history)
	project, err := NewProjectStore(database, history).Create("Test", "p1")
	require.NoError(t, err)

	finishing := []types.TaskStatus{"completed", "closed", "done", "DONE", "Com_pleted", "Closed"}

	t.Run("cannot create a finished task", func(t *testing.T) {
		for _, status := range finishing {
			_, err := tasks.CreateByAgent(project.ID, "x", "", "", status)
			assert.ErrorContains(t, err, "so none was created", status)
		}
		all, err := tasks.ListByProject(project.ID, true)
		require.NoError(t, err)
		assert.Empty(t, all)
	})

	task, err := tasks.CreateByAgent(project.ID, "name", "", "", "")
	require.NoError(t, err)

	t.Run("cannot finish a task, and writes none of the other fields", func(t *testing.T) {
		for _, status := range finishing {
			for _, value := range []any{string(status), status} {
				_, err := tasks.PatchByAgent(task.ID, map[string]any{"name": "renamed", "status": value})
				assert.ErrorContains(t, err, "use close_task", status)
			}
		}
		got, err := tasks.Get(task.ID)
		require.NoError(t, err)
		assert.Equal(t, "name", got.Name)
		assert.Equal(t, types.TaskStatusNotStarted, got.Status)
	})

	t.Run("closes and reopens", func(t *testing.T) {
		got, err := tasks.CloseByAgent(task.ID, "done")
		require.NoError(t, err)
		assert.Equal(t, types.TaskStatusCompleted, got.Status)

		got, err = tasks.PatchByAgent(task.ID, map[string]any{"status": "inProgress"})
		require.NoError(t, err)
		assert.Equal(t, types.TaskStatusInProgress, got.Status)
	})

	t.Run("close sets only finished statuses", func(t *testing.T) {
		for _, status := range []types.TaskStatus{"review", "", "nope"} {
			_, err := tasks.CloseByAgent(task.ID, status)
			assert.Error(t, err, status)
		}
		got, err := tasks.Get(task.ID)
		require.NoError(t, err)
		assert.Equal(t, types.TaskStatusInProgress, got.Status)
	})

	t.Run("close reports a missing task", func(t *testing.T) {
		_, err := tasks.CloseByAgent(task.ID+100, "closed")
		assert.ErrorContains(t, err, "task not found")
	})
}
