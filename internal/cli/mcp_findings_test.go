// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"context"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFindings(t *testing.T) {
	testDbPath := filepath.Join(t.TempDir(), "findings.db")
	database, err := db.Open(testDbPath)
	require.NoError(t, err)
	defer database.Close()

	history := db.NewHistoryStore(database)
	taskStore := db.NewTaskStore(database, history)
	p, err := db.NewProjectStore(database, history).Create("Test Project", "p1")
	require.NoError(t, err)
	task, err := taskStore.Create(p.ID, "Task", "Desc", "", "")
	require.NoError(t, err)
	taskID := float64(task.ID)
	store := db.NewFindingStore(database)

	call := func(handler server.ToolHandlerFunc, args map[string]any) (string, bool) {
		req := mcp.CallToolRequest{}
		if args != nil {
			req.Params.Arguments = args
		}
		result, err := handler(context.Background(), req)
		require.NoError(t, err)
		return result.Content[0].(mcp.TextContent).Text, result.IsError
	}

	t.Run("rejects missing arguments", func(t *testing.T) {
		for _, handler := range []server.ToolHandlerFunc{
			addFindingHandler(store), listFindingsHandler(store), updateFindingHandler(store), updateTaskHandler(taskStore),
		} {
			_, isError := call(handler, nil)
			assert.True(t, isError)
		}
		_, isError := call(addFindingHandler(store), map[string]any{"taskId": taskID, "role": "reviewer"})
		assert.True(t, isError)
	})

	t.Run("add, update and list", func(t *testing.T) {
		text, isError := call(addFindingHandler(store), map[string]any{
			"taskId": taskID, "role": "reviewer", "kind": "blocker", "where": "a.go Foo", "what": "broken",
		})
		require.False(t, isError, text)
		assert.Contains(t, text, "B1")

		text, isError = call(updateFindingHandler(store), map[string]any{
			"taskId": taskID, "id": "b1", "role": "reviewer", "userQuestion": "intended?",
		})
		require.False(t, isError, text)

		text, isError = call(listFindingsHandler(store), map[string]any{"taskId": taskID, "needsUser": true})
		require.False(t, isError, text)
		assert.Contains(t, text, `"where": "a.go Foo"`)
		assert.Contains(t, text, `"assignee": "coder"`)
		assert.Contains(t, text, `"userQuestion": "intended?"`)

		text, _ = call(listFindingsHandler(store), map[string]any{"taskId": taskID, "needsUser": false})
		assert.Equal(t, "No matching findings.", text)
	})

	t.Run("add without where", func(t *testing.T) {
		text, isError := call(addFindingHandler(store), map[string]any{
			"taskId": taskID, "role": "reviewer", "kind": "question", "what": "in scope?",
		})
		require.False(t, isError, text)

		f, err := store.Get(task.ID, "Q1")
		require.NoError(t, err)
		assert.Empty(t, f.Location)
	})

	t.Run("update_task writes only given fields", func(t *testing.T) {
		text, isError := call(updateTaskHandler(taskStore), map[string]any{"taskId": taskID, "status": "review"})
		require.False(t, isError, text)

		got, err := taskStore.Get(task.ID)
		require.NoError(t, err)
		assert.Equal(t, "review", string(got.Status))
		assert.Equal(t, "Task", got.Name)
		assert.Equal(t, "Desc", got.Description)
	})

	t.Run("agent findings command", func(t *testing.T) {
		oldDbPath := viper.GetString("database")
		viper.Set("database", testDbPath)
		defer viper.Set("database", oldDbPath)

		b := bytes.NewBufferString("")
		rootCmd.SetOut(b)
		rootCmd.SetArgs([]string{"agent", "findings", strconv.FormatInt(int64(task.ID), 10)})
		require.NoError(t, rootCmd.Execute())

		assert.Contains(t, b.String(), "1 waiting on you")
		assert.Contains(t, b.String(), "B1 blocker: open, NEEDS YOU")
		assert.Contains(t, b.String(), "Assignee: coder")
		assert.Contains(t, b.String(), "Question: intended?")
	})
}
