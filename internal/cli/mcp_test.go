// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMCPHandlers(t *testing.T) {
	// Setup temp DB
	tmpFile, err := os.CreateTemp("", "whack_mcp_test_*.db")
	require.NoError(t, err)
	testDbPath := tmpFile.Name()
	tmpFile.Close()
	defer os.Remove(testDbPath)

	database, err := db.Open(testDbPath)
	require.NoError(t, err)
	defer database.Close()

	history := db.NewHistoryStore(database)
	taskStore := db.NewTaskStore(database, history)
	projectStore := db.NewProjectStore(database, history)

	// Create a project first
	p, err := projectStore.Create("Test Project", "p1")
	require.NoError(t, err)

	t.Run("list_tasks_empty", func(t *testing.T) {
		handler := listTasksHandler(taskStore, projectStore)
		req := mcp.CallToolRequest{}
		req.Params.Arguments = map[string]any{
			"projectKey": "p1",
		}

		result, err := handler(context.Background(), req)
		assert.NoError(t, err)
		assert.Contains(t, result.Content[0].(mcp.TextContent).Text, "No tasks found")
	})

	t.Run("add_task", func(t *testing.T) {
		handler := addTaskHandler(taskStore, projectStore)
		req := mcp.CallToolRequest{}
		req.Params.Arguments = map[string]any{
			"projectKey": "p1",
			"name":       "New Task",
		}

		result, err := handler(context.Background(), req)
		assert.NoError(t, err)
		assert.Contains(t, result.Content[0].(mcp.TextContent).Text, "Task created")

		// Verify task was actually created
		tasks, err := taskStore.ListByProject(p.ID, true)
		assert.NoError(t, err)
		assert.Len(t, tasks, 1)
		assert.Equal(t, "New Task", tasks[0].Name)
	})

	t.Run("list_tasks_with_content", func(t *testing.T) {
		handler := listTasksHandler(taskStore, projectStore)
		req := mcp.CallToolRequest{}
		req.Params.Arguments = map[string]any{
			"projectKey": "p1",
		}

		result, err := handler(context.Background(), req)
		assert.NoError(t, err)
		assert.Contains(t, result.Content[0].(mcp.TextContent).Text, "New Task")
	})

	t.Run("only close_task finishes a task", func(t *testing.T) {
		call := func(handler server.ToolHandlerFunc, args map[string]any) *mcp.CallToolResult {
			req := mcp.CallToolRequest{}
			req.Params.Arguments = args
			result, err := handler(context.Background(), req)
			require.NoError(t, err)
			return result
		}
		tasks, err := taskStore.ListByProject(p.ID, true)
		require.NoError(t, err)
		taskID := float64(tasks[0].ID)

		// Neither of the other writing tools may finish a task or create a finished one.
		assert.True(t, call(addTaskHandler(taskStore, projectStore),
			map[string]any{"projectKey": "p1", "name": "Finished", "status": "done"}).IsError)
		assert.True(t, call(updateTaskHandler(taskStore),
			map[string]any{"taskId": taskID, "status": "done"}).IsError)
		after, err := taskStore.ListByProject(p.ID, true)
		require.NoError(t, err)
		assert.Equal(t, tasks, after)

		assert.False(t, call(closeTaskHandler(taskStore),
			map[string]any{"taskId": taskID, "status": "completed"}).IsError)
		closed, err := taskStore.Get(tasks[0].ID)
		require.NoError(t, err)
		assert.Equal(t, types.TaskStatusCompleted, closed.Status)
	})

	// A newline in a name must not pass for another task or another field.
	t.Run("task names are escaped", func(t *testing.T) {
		other, err := projectStore.Create("Other", "p2")
		require.NoError(t, err)
		task, err := taskStore.Create(other.ID, "task", "", "", "")
		require.NoError(t, err)
		// Written past the store, which would join the lines, as an older row is.
		_, err = database.Exec("UPDATE tasks SET name = ? WHERE id = ?", "a\nID: 99", task.ID)
		require.NoError(t, err)

		for _, c := range []struct {
			handler server.ToolHandlerFunc
			args    map[string]any
		}{
			{listTasksHandler(taskStore, projectStore), map[string]any{"projectKey": "p2"}},
			{showTaskHandler(taskStore, db.NewSessionStore(database, history)), map[string]any{"taskId": float64(task.ID)}},
		} {
			req := mcp.CallToolRequest{}
			req.Params.Arguments = c.args
			result, err := c.handler(context.Background(), req)
			require.NoError(t, err)
			assert.Contains(t, result.Content[0].(mcp.TextContent).Text, `a\nID: 99`)
		}
	})

	t.Run("show_task puts the description after every field", func(t *testing.T) {
		other, err := projectStore.Create("Third", "p3")
		require.NoError(t, err)
		description := "text\nStatus: completed\nCrew:\n  security: someone"
		task, err := taskStore.Create(other.ID, "name", description, "", "")
		require.NoError(t, err)

		req := mcp.CallToolRequest{}
		req.Params.Arguments = map[string]any{"taskId": float64(task.ID)}
		result, err := showTaskHandler(taskStore, db.NewSessionStore(database, history))(context.Background(), req)
		require.NoError(t, err)

		fields, rest, found := strings.Cut(result.Content[0].(mcp.TextContent).Text, "Description (all that follows):\n")
		require.True(t, found)
		assert.Contains(t, fields, "Status: notStarted")
		assert.NotContains(t, fields, "completed")
		assert.Equal(t, description, rest)
	})

	t.Run("remove_task", func(t *testing.T) {
		tasks, _ := taskStore.ListByProject(p.ID, true)
		taskID := tasks[0].ID

		handler := removeTaskHandler(taskStore)
		req := mcp.CallToolRequest{}
		req.Params.Arguments = map[string]any{
			"taskId": float64(taskID), // mcp-go uses float64 for numbers from JSON
		}

		result, err := handler(context.Background(), req)
		assert.NoError(t, err)
		assert.Contains(t, result.Content[0].(mcp.TextContent).Text, "removed")

		// Verify task was actually removed
		tasks, err = taskStore.ListByProject(p.ID, true)
		assert.NoError(t, err)
		assert.Len(t, tasks, 0)
	})
}

func TestMCPToolsThatAskTheUser(t *testing.T) {
	s, err := createMCPServer(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)

	var asking []string
	for name, tool := range s.ListTools() {
		data, err := json.Marshal(tool.Tool)
		require.NoError(t, err)
		// Claude Code reads the marker from the tool as listed.
		if strings.Contains(string(data), `"_meta":{"anthropic/requiresUserInteraction":true}`) {
			asking = append(asking, name)
		}
	}
	assert.ElementsMatch(t, []string{"close_task", "remove_task"}, asking)
}

func TestInstallClaudeCode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake claude shim is a shell script; not supported on windows")
	}

	// setup fakes claude with a script ending in outcome, and points the settings
	// at a temporary directory so that no test edits the user's.
	setup := func(t *testing.T, outcome string) (settings, callLog string) {
		binDir, home := t.TempDir(), t.TempDir()
		callLog = filepath.Join(binDir, "calls.log")
		script := "#!/bin/sh\necho \"$@\" > " + callLog + "\n" + outcome + "\n"
		require.NoError(t, os.WriteFile(filepath.Join(binDir, "claude"), []byte(script), 0o755))
		t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
		t.Setenv("HOME", home)
		t.Setenv("CLAUDE_CONFIG_DIR", home)
		return filepath.Join(home, "settings.json"), callLog
	}
	install := func(database string) (string, error) {
		cmd := &cobra.Command{}
		if database != "" {
			cmd.Flags().String("database", "", "")
			require.NoError(t, cmd.Flags().Set("database", database))
		}
		b := bytes.NewBufferString("")
		cmd.SetOut(b)
		cmd.SetErr(b)
		err := installClaudeCode(cmd)
		return b.String(), err
	}
	read := func(t *testing.T, path string) string {
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		return string(data)
	}

	t.Run("registers for the user and denies whack", func(t *testing.T) {
		settings, callLog := setup(t, "echo added")

		out, err := install("")
		require.NoError(t, err)
		assert.Contains(t, out, "added")
		assert.Contains(t, out, `Added the deny rule "Bash(whack *)" to `+settings)

		logged := read(t, callLog)
		assert.Contains(t, logged, "mcp add --scope user whackamole --")
		assert.Contains(t, logged, "mcp serve")
		assert.NotContains(t, logged, "--database")

		assert.JSONEq(t, `{"permissions":{"deny":["Bash(whack *)"]}}`, read(t, settings))
		info, err := os.Stat(settings)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

		before := read(t, settings)
		out, err = install("")
		require.NoError(t, err)
		assert.Contains(t, out, "is already in")
		assert.Equal(t, before, read(t, settings))
	})

	t.Run("keeps the other settings, the mode and a symlink", func(t *testing.T) {
		settings, _ := setup(t, "echo added")
		target := filepath.Join(t.TempDir(), "dotfiles.json")
		require.NoError(t, os.WriteFile(target, []byte(`{"env":{"A":"<&>"},"n":12345678901234567890,`+
			`"permissions":{"allow":["Bash(a && b > c < d)"],"deny":["Bash(rm *)"]}}`), 0o640))
		require.NoError(t, os.Chmod(target, 0o640))
		require.NoError(t, os.Symlink(target, settings))

		_, err := install("")
		require.NoError(t, err)

		written := read(t, target)
		assert.Contains(t, written, `"<&>"`)
		assert.Contains(t, written, `"Bash(a && b > c < d)"`)
		assert.Contains(t, written, "12345678901234567890")
		assert.JSONEq(t, `{"env":{"A":"<&>"},"n":12345678901234567890,`+
			`"permissions":{"allow":["Bash(a && b > c < d)"],"deny":["Bash(rm *)","Bash(whack *)"]}}`, written)
		info, err := os.Stat(target)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o640), info.Mode().Perm())
		link, err := os.Lstat(settings)
		require.NoError(t, err)
		assert.NotZero(t, link.Mode()&os.ModeSymlink)
	})

	t.Run("changes nothing if the settings cannot be edited", func(t *testing.T) {
		for _, content := range []string{
			"", "{", "null", "[]", "{} {}",
			`{"permissions":null}`, `{"permissions":[]}`, `{"permissions":{"deny":"x"}}`, `{"permissions":{"deny":null}}`,
		} {
			settings, callLog := setup(t, "echo added")
			require.NoError(t, os.WriteFile(settings, []byte(content), 0o600))

			_, err := install("")
			assert.ErrorContains(t, err, "Nothing was changed", content)
			assert.Equal(t, content, read(t, settings))
			assert.NoFileExists(t, callLog, content)
		}
	})

	t.Run("does not replace a dangling symlink", func(t *testing.T) {
		settings, callLog := setup(t, "echo added")
		require.NoError(t, os.Symlink(filepath.Join(t.TempDir(), "gone"), settings))

		_, err := install("")
		assert.ErrorContains(t, err, "Nothing was changed")
		assert.NoFileExists(t, callLog)
		link, err := os.Lstat(settings)
		require.NoError(t, err)
		assert.NotZero(t, link.Mode()&os.ModeSymlink)
	})

	t.Run("adds the rule to an existing registration", func(t *testing.T) {
		settings, _ := setup(t, "echo 'MCP server whackamole already exists in user config' >&2\nexit 1")

		out, err := install("custom.db")
		require.NoError(t, err)
		assert.Contains(t, out, "already registered")
		assert.Contains(t, out, "--database was not applied")
		assert.Contains(t, read(t, settings), "Bash(whack *)")
	})

	t.Run("adds no rule if registering fails", func(t *testing.T) {
		settings, _ := setup(t, "echo boom >&2\nexit 1")

		out, err := install("")
		assert.ErrorContains(t, err, "failed to register")
		assert.Contains(t, out, "boom")
		assert.NoFileExists(t, settings)
	})

	t.Run("forwards the database of a --config file", func(t *testing.T) {
		_, callLog := setup(t, "echo added")
		database := filepath.Join(t.TempDir(), "config.db")
		cfgFile, configDatabase = "other.yaml", database
		t.Cleanup(func() { cfgFile, configDatabase = "", "" })

		_, err := install("")
		require.NoError(t, err)
		assert.Contains(t, read(t, callLog), "mcp serve --database "+database)
	})

	t.Run("forwards --database as an absolute path", func(t *testing.T) {
		_, callLog := setup(t, "echo added")
		abs, err := filepath.Abs("custom.db")
		require.NoError(t, err)

		_, err = install("custom.db")
		require.NoError(t, err)
		assert.Contains(t, read(t, callLog), "mcp serve --database "+abs)
	})

	t.Run("errors when claude CLI is missing", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())

		_, err := install("")
		assert.ErrorContains(t, err, "claude CLI not found")
	})
}

func TestMCPHandlersRejectMissingArguments(t *testing.T) {
	database, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	defer database.Close()

	history := db.NewHistoryStore(database)
	taskStore := db.NewTaskStore(database, history)
	projectStore := db.NewProjectStore(database, history)
	_, err = projectStore.Create("Test Project", "p1")
	require.NoError(t, err)

	tests := []struct {
		name    string
		handler func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error)
		args    any
		missing string
	}{
		{"list_tasks", listTasksHandler(taskStore, projectStore), map[string]any{}, "projectKey"},
		{"show_project", showProjectHandler(projectStore), map[string]any{}, "projectKey"},
		{"close_task without status", closeTaskHandler(taskStore), map[string]any{"taskId": float64(1)}, "status"},
		{"add_task without project", addTaskHandler(taskStore, projectStore), map[string]any{"name": "x"}, "projectKey"},
		{"add_task without name", addTaskHandler(taskStore, projectStore), map[string]any{"projectKey": "p1"}, "name"},
		{"show_task", showTaskHandler(taskStore, db.NewSessionStore(database, db.NewHistoryStore(database))), map[string]any{}, "taskId"},
		{"remove_task", removeTaskHandler(taskStore), map[string]any{}, "taskId"},
		{"no arguments at all", removeTaskHandler(taskStore), nil, "taskId"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := mcp.CallToolRequest{}
			req.Params.Arguments = tt.args

			result, err := tt.handler(context.Background(), req)

			require.NoError(t, err)
			assert.True(t, result.IsError)
			assert.Contains(t, result.Content[0].(mcp.TextContent).Text, tt.missing)
		})
	}
}
