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

	tasks := NewTaskStore(database)
	project, err := NewProjectStore(database).Create("Test", "p1")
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

func TestAgentTaskWritesWithFindings(t *testing.T) {
	database, err := Open(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })

	tasks, findings, sessions := NewTaskStore(database), NewFindingStore(database), NewSessionStore(database)
	project, err := NewProjectStore(database).Create("Test", "p1")
	require.NoError(t, err)
	task, err := tasks.Create(project.ID, "name", "", "", types.TaskStatusInProgress)
	require.NoError(t, err)
	_, err = sessions.Register(task.ID, types.RoleCoder, coderSession, "")
	require.NoError(t, err)
	_, err = sessions.Register(task.ID, types.RoleReviewer, reviewerSession, "")
	require.NoError(t, err)

	add := func() types.FindingID {
		f, err := findings.Add(task.ID, NewFinding{Role: types.RoleReviewer, Kind: types.FindingKindBlocker, What: "x", SessionID: reviewerSession})
		require.NoError(t, err)
		return f.ID
	}
	update := func(id types.FindingID, in FindingUpdate) {
		in.SessionID = reviewerSession
		if in.Role == types.RoleCoder {
			in.SessionID = coderSession
		}
		_, err := findings.Update(task.ID, id, in)
		require.NoError(t, err)
	}
	refused := func(ids string) {
		t.Helper()
		for _, status := range []any{"review", "Re_view", types.TaskStatusReview} {
			_, err := tasks.PatchByAgent(task.ID, map[string]any{"name": "renamed", "status": status})
			assert.ErrorContains(t, err, "finding(s) "+ids+" not closed", status)
			assert.ErrorIs(t, err, ErrConflict)
		}
		_, err := tasks.CloseByAgent(task.ID, "done")
		assert.ErrorContains(t, err, "finding(s) "+ids+" not closed")

		got, err := tasks.Get(task.ID)
		require.NoError(t, err)
		assert.Equal(t, "name", got.Name)
		assert.Equal(t, types.TaskStatusInProgress, got.Status)
	}

	first, second := add(), add()
	refused("B1, B2")

	// Fixed is not settled until the owner closes it.
	update(first, FindingUpdate{Role: types.RoleCoder, State: types.FindingStateFixed})
	refused("B1, B2")
	update(first, FindingUpdate{Role: types.RoleReviewer, State: types.FindingStateClosed})
	refused("B2")

	// Other statuses and fields are not gated.
	_, err = tasks.PatchByAgent(task.ID, map[string]any{"status": "blocked"})
	require.NoError(t, err)
	_, err = tasks.PatchByAgent(task.ID, map[string]any{"status": "inProgress", "description": "d"})
	require.NoError(t, err)

	// A question waiting on the user settles it, until answered.
	update(second, FindingUpdate{Role: types.RoleReviewer, UserQuestion: "ok?"})
	_, err = tasks.PatchByAgent(task.ID, map[string]any{"status": "review"})
	require.NoError(t, err)
	_, err = tasks.CloseByAgent(task.ID, "completed")
	require.NoError(t, err)

	_, err = tasks.PatchByAgent(task.ID, map[string]any{"status": "inProgress"})
	require.NoError(t, err)
	update(second, FindingUpdate{Role: types.RoleReviewer, UserAnswer: "yes"})
	refused("B2")

	// Abandoning the task is allowed, as is the user's own change.
	_, err = tasks.CloseByAgent(task.ID, "closed")
	require.NoError(t, err)
	_, err = tasks.Patch(task.ID, map[string]any{"status": "review"})
	require.NoError(t, err)
}
