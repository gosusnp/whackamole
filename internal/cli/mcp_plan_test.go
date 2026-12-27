// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlanTools(t *testing.T) {
	database, err := db.Open(filepath.Join(t.TempDir(), "plan.db"))
	require.NoError(t, err)
	defer database.Close()

	history := db.NewHistoryStore(database)
	tasks := db.NewTaskStore(database, history)
	p, err := db.NewProjectStore(database, history).Create("Test Project", "p1")
	require.NoError(t, err)
	task, err := tasks.Create(p.ID, "Task", "Desc", "", "")
	require.NoError(t, err)
	taskID := float64(task.ID)
	sessions := db.NewSessionStore(database, db.NewHistoryStore(database))
	_, err = sessions.Register(task.ID, types.RoleCoder, "coder-session", "")
	require.NoError(t, err)
	store := db.NewPlanStore(database, history)
	coder := callerSession{id: "coder-session"}

	call := func(handler server.ToolHandlerFunc, args map[string]any) (string, bool) {
		req := mcp.CallToolRequest{}
		req.Params.Arguments = args
		result, err := handler(context.Background(), req)
		require.NoError(t, err)
		return result.Content[0].(mcp.TextContent).Text, result.IsError
	}

	// Missing arguments are refused, not read as empty.
	for _, handler := range []server.ToolHandlerFunc{
		setStepsHandler(store, coder), updateStepHandler(store, coder), reportDoneHandler(store, coder),
	} {
		_, isError := call(handler, map[string]any{})
		assert.True(t, isError)
	}
	_, isError := call(setStepsHandler(store, coder), map[string]any{"taskId": taskID, "steps": []any{"a"}})
	assert.True(t, isError)

	text, isError := call(setStepsHandler(store, coder),
		map[string]any{"taskId": taskID, "steps": []any{"Store", "UI"}, "reviewers": []any{"reviewer"}})
	require.False(t, isError, text)
	assert.Equal(t, "1. [doing] Store\n2. [todo] UI\n", text)

	_, isError = call(updateStepHandler(store, coder), map[string]any{"taskId": taskID, "step": 1.5, "status": "done"})
	assert.True(t, isError)
	text, isError = call(updateStepHandler(store, coder), map[string]any{"taskId": taskID, "step": float64(1), "status": "done"})
	require.False(t, isError, text)
	assert.Equal(t, "1. [done] Store\n2. [doing] UI\n", text)

	text, _ = call(showTaskHandler(tasks, sessions), map[string]any{"taskId": taskID})
	assert.Contains(t, text, "Steps:\n1. [done] Store\n2. [doing] UI\nAgents:\n  reviewer: review: expected\n")

	// Moving to review warns about the steps left, and only then.
	text, _ = call(updateTaskHandler(tasks), map[string]any{"taskId": taskID, "status": "inProgress"})
	assert.NotContains(t, text, "Steps not done")
	text, isError = call(updateTaskHandler(tasks), map[string]any{"taskId": taskID, "status": "review"})
	require.False(t, isError, text)
	assert.Contains(t, text, "Steps not done: 2.")
	// A review only planned is not one that is pending.
	assert.NotContains(t, text, "Reviews not reported done")

	// A review asked for and not reported is warned about, until it is.
	require.NoError(t, store.RecordOpened(task.ID, coder.id, types.RoleReviewer, types.PurposeReview, ""))
	text, _ = call(updateTaskHandler(tasks), map[string]any{"taskId": taskID, "status": "review"})
	assert.Contains(t, text, "Reviews not reported done: reviewer.")

	_, err = sessions.Register(task.ID, types.RoleReviewer, "reviewer-session", "")
	require.NoError(t, err)
	text, isError = call(reportDoneHandler(store, callerSession{id: "reviewer-session"}), map[string]any{"taskId": taskID})
	require.False(t, isError, text)
	text, _ = call(updateTaskHandler(tasks), map[string]any{"taskId": taskID, "status": "review"})
	assert.NotContains(t, text, "Reviews not reported done")
}
