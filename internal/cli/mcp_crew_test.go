// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeClaude lists agents.json, and on --bg logs its arguments and replaces the
// list with after.json.
const fakeClaude = `#!/bin/sh
if [ "$1" = agents ]; then
	cat "$FAKE_DIR/agents.json"
	exit
fi
printf '%s\n' "$@" >> "$FAKE_DIR/calls"
echo "${CLAUDE_CODE_MESSAGING_TOKEN:-unset}" > "$FAKE_DIR/token"
pwd > "$FAKE_DIR/pwd"
if [ -f "$FAKE_DIR/fail" ]; then
	echo "no conversation found" >&2
	exit 1
fi
cp "$FAKE_DIR/after.json" "$FAKE_DIR/agents.json"
`

func TestOpenCrew(t *testing.T) {
	coderSession := claudeSession{SessionID: "coder-session", Name: "my coder", PID: 1}
	reviewer := claudeSession{SessionID: "reviewer-session", Name: "p1-1-reviewer", PID: 2}
	stopped := claudeSession{SessionID: "reviewer-session", Name: "p1-1-reviewer"}

	type fixture struct {
		dir      string
		sessions *db.SessionStore
		open     func(caller types.SessionID, roles ...any) (string, bool)
	}

	setup := func(t *testing.T) fixture {
		database, err := db.Open(filepath.Join(t.TempDir(), "crew.db"))
		require.NoError(t, err)
		t.Cleanup(func() { _ = database.Close() })

		history := db.NewHistoryStore(database)
		p, err := db.NewProjectStore(database, history).Create("Test Project", "p1")
		require.NoError(t, err)
		_, err = db.NewTaskStore(database, history).Create(p.ID, "Task", "Desc", "", "")
		require.NoError(t, err)

		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "claude"), []byte(fakeClaude), 0o755))
		t.Setenv("FAKE_DIR", dir)
		t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
		t.Setenv("CLAUDE_CODE_MESSAGING_TOKEN", "parent-token")

		sessions := db.NewSessionStore(database)
		_, err = sessions.Register(1, types.RoleCoder, "coder-session", dir)
		require.NoError(t, err)

		handlers := map[types.SessionID]func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error){}
		open := func(caller types.SessionID, roles ...any) (string, bool) {
			if handlers[caller] == nil {
				handlers[caller] = openCrewHandler(sessions, callerSession{id: caller, cwd: dir})
			}
			req := mcp.CallToolRequest{}
			req.Params.Arguments = map[string]any{"taskId": float64(1), "roles": roles}
			result, err := handlers[caller](context.Background(), req)
			require.NoError(t, err)
			return result.Content[0].(mcp.TextContent).Text, result.IsError
		}
		return fixture{dir: dir, sessions: sessions, open: open}
	}

	list := func(t *testing.T, f fixture, file string, sessions ...claudeSession) {
		data, err := json.Marshal(append([]claudeSession{}, sessions...))
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(f.dir, file), data, 0o600))
	}
	read := func(f fixture, file string) string {
		data, _ := os.ReadFile(filepath.Join(f.dir, file))
		return string(data)
	}

	t.Run("starts once, then reuses", func(t *testing.T) {
		f := setup(t)
		list(t, f, "agents.json", coderSession)
		list(t, f, "after.json", coderSession, reviewer)

		text, isError := f.open("coder-session", "reviewer", "reviewer")
		require.False(t, isError, text)
		assert.Contains(t, text, `started in the background, message "p1-1-reviewer"`)

		calls := read(f, "calls")
		assert.Contains(t, calls, "--bg\n-n\np1-1-reviewer\n--permission-mode\ndefault\n")
		assert.Contains(t, calls, `The coder is the session "my coder".`)
		assert.Contains(t, calls, `call register_session with taskId 1 and role "reviewer"`)
		assert.NotContains(t, calls, "skip-permissions")
		assert.Equal(t, "unset\n", read(f, "token"))

		crew, err := f.sessions.List(1)
		require.NoError(t, err)
		require.Len(t, crew, 2)
		assert.Equal(t, types.SessionID("reviewer-session"), crew[1].SessionID)

		text, isError = f.open("coder-session", "reviewer")
		require.False(t, isError, text)
		assert.Contains(t, text, "already running")
		assert.Equal(t, calls, read(f, "calls"))
	})

	t.Run("starts ux beside the reviewer", func(t *testing.T) {
		f := setup(t)
		ux := claudeSession{SessionID: "ux-session", Name: "p1-1-ux", PID: 3}
		list(t, f, "agents.json", coderSession)
		list(t, f, "after.json", coderSession, ux)

		text, isError := f.open("coder-session", "ux")
		require.False(t, isError, text)
		assert.Contains(t, text, `message "p1-1-ux"`)
		assert.Contains(t, read(f, "calls"), `call register_session with taskId 1 and role "ux"`)

		_, isError = f.open("ux-session", "reviewer")
		assert.True(t, isError)
	})

	t.Run("wakes a stopped session", func(t *testing.T) {
		f := setup(t)
		_, err := f.sessions.Register(1, types.RoleReviewer, "reviewer-session", f.dir)
		require.NoError(t, err)
		list(t, f, "agents.json", stopped)
		list(t, f, "after.json", reviewer)

		text, isError := f.open("coder-session", "reviewer")
		require.False(t, isError, text)
		assert.Contains(t, text, "woken")
		assert.Equal(t, "--bg\n--resume\nreviewer-session\n", read(f, "calls"))
	})

	t.Run("does not replace a session that cannot be woken", func(t *testing.T) {
		f := setup(t)
		_, err := f.sessions.Register(1, types.RoleReviewer, "reviewer-session", f.dir)
		require.NoError(t, err)
		list(t, f, "agents.json")
		require.NoError(t, os.WriteFile(filepath.Join(f.dir, "fail"), nil, 0o600))

		text, isError := f.open("coder-session", "reviewer")
		assert.True(t, isError)
		assert.Contains(t, text, "no conversation found")
		assert.Contains(t, text, "whack agent release 1 reviewer")
		assert.NotContains(t, read(f, "calls"), "-n\n")
	})

	t.Run("does not duplicate a session found by name", func(t *testing.T) {
		f := setup(t)
		list(t, f, "agents.json", reviewer)

		text, isError := f.open("coder-session", "reviewer")
		require.False(t, isError, text)
		assert.Contains(t, text, "not registered yet")

		_, err := f.sessions.Register(1, types.RoleReviewer, "old-session", f.dir)
		require.NoError(t, err)
		text, isError = f.open("coder-session", "reviewer")
		require.False(t, isError, text)
		assert.Contains(t, text, "not the registered session")
		assert.Empty(t, read(f, "calls"))
	})

	t.Run("guardrails", func(t *testing.T) {
		f := setup(t)
		list(t, f, "agents.json")

		for _, tc := range []struct {
			caller types.SessionID
			roles  []any
			want   string
		}{
			{"coder-session", []any{}, "roles cannot be empty"},
			{"coder-session", []any{"architecture"}, "invalid role"},
			{"coder-session", []any{"reviewer", "coder"}, "cannot be started"},
			{"other-session", []any{"reviewer"}, "not the registered coder"},
		} {
			text, isError := f.open(tc.caller, tc.roles...)
			assert.True(t, isError, tc.want)
			assert.Contains(t, text, tc.want)
		}
		assert.Empty(t, read(f, "calls"))
	})
}
