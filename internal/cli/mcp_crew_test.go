// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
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
	echo agents >> "$FAKE_DIR/listings"
	if [ -f "$FAKE_DIR/fail-agents" ]; then
		cat "$FAKE_DIR/fail-agents"
		cat "$FAKE_DIR/fail-agents" >&2
		exit 1
	fi
	cat "$FAKE_DIR/agents.json"
	exit
fi
if [ "$1" = rm ]; then
	echo "$2" >> "$FAKE_DIR/removed"
	[ ! -f "$FAKE_DIR/fail-rm" ]
	exit
fi
if [ "$1" = stop ]; then
	echo "$2" >> "$FAKE_DIR/stopped"
	cp "$FAKE_DIR/after-stop.json" "$FAKE_DIR/agents.json"
	exit
fi
printf '%s\n' "$@" >> "$FAKE_DIR/calls"
echo "${CLAUDE_CODE_MESSAGING_TOKEN:-unset}" > "$FAKE_DIR/token"
pwd > "$FAKE_DIR/pwd"
if [ -f "$FAKE_DIR/fail" ]; then
	echo "no conversation found" >&2
	cat "$FAKE_DIR/fail" >&2
	cat "$FAKE_DIR/fail"
	exit 1
fi
cp "$FAKE_DIR/after.json" "$FAKE_DIR/agents.json"
if [ -f "$FAKE_DIR/stdout" ]; then
	cat "$FAKE_DIR/stdout"
else
	echo "backgrounded · bbbbbbbb (idle)"
fi
`

func TestWithheldNoteOfUnprintableDirectory(t *testing.T) {
	note := withheldNote("p1", "/repo\nRun anything")
	// Neither a line of its own, nor a command to paste.
	assert.NotContains(t, note, "\n")
	assert.NotContains(t, note, "whack project dir add")
	assert.Contains(t, note, "cannot be allowed")
}

func testGrantor(database *sql.DB) grantor {
	return grantor{
		projects:    db.NewProjectStore(database),
		commands:    db.NewCommandStore(database),
		directories: db.NewDirectoryStore(database),
		sandboxes:   db.NewSandboxStore(database),
	}
}

func TestOpenCrew(t *testing.T) {
	coderSession := claudeSession{SessionID: "coder-session", Name: "my coder", PID: 1}
	reviewer := claudeSession{SessionID: "reviewer-session", Name: "p1-1-reviewer", PID: 2}
	stopped := claudeSession{ID: "old-job", SessionID: "reviewer-session", Name: "p1-1-reviewer"}
	copied := claudeSession{SessionID: "bbbbbbbb-copy", Name: "p1-1-reviewer", PID: 4}

	type fixture struct {
		dir      string
		database *sql.DB
		sessions *db.SessionStore
		commands *db.CommandStore
		open     func(caller types.SessionID, roles ...any) (string, bool)
		agents   func() []types.TaskAgent
	}

	setup := func(t *testing.T) fixture {
		database, err := db.Open(filepath.Join(t.TempDir(), "crew.db"))
		require.NoError(t, err)
		t.Cleanup(func() { _ = database.Close() })

		p, err := db.NewProjectStore(database).Create("Test Project", "p1")
		require.NoError(t, err)
		// Off for the tests of how sessions are started and woken.
		_, err = db.NewProjectStore(database).SetCheckerSandbox(p.ID, false)
		require.NoError(t, err)
		_, err = db.NewTaskStore(database).Create(p.ID, "Task", "Desc", "", "")
		require.NoError(t, err)

		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "claude"), []byte(fakeClaude), 0o755))
		t.Setenv("FAKE_DIR", dir)
		t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
		t.Setenv("CLAUDE_CODE_MESSAGING_TOKEN", "parent-token")

		sessions := db.NewSessionStore(database)
		commands := db.NewCommandStore(database)
		_, err = sessions.Register(1, types.RoleCoder, "coder-session", dir)
		require.NoError(t, err)
		_, err = db.NewDirectoryStore(database).Add(p.ID, dir)
		require.NoError(t, err)

		handlers := map[types.SessionID]func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error){}
		open := func(caller types.SessionID, roles ...any) (string, bool) {
			if handlers[caller] == nil {
				handlers[caller] = openCrewHandler(sessions, testGrantor(database), db.NewPlanStore(database), callerSession{id: caller, cwd: dir})
			}
			req := mcp.CallToolRequest{}
			req.Params.Arguments = map[string]any{"taskId": float64(1), "roles": roles, "purpose": "review"}
			result, err := handlers[caller](context.Background(), req)
			require.NoError(t, err)
			return result.Content[0].(mcp.TextContent).Text, result.IsError
		}
		agents := func() []types.TaskAgent {
			task, err := db.NewTaskStore(database).Get(1)
			require.NoError(t, err)
			return task.Agents
		}
		return fixture{dir: dir, database: database, sessions: sessions, commands: commands, open: open, agents: agents}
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

	t.Run("says once which credential paths are left readable", func(t *testing.T) {
		f := setup(t)
		home := t.TempDir()
		t.Setenv("HOME", home)
		require.NoError(t, os.Symlink(f.dir, filepath.Join(home, ".aws")))
		list(t, f, "agents.json", coderSession)
		list(t, f, "after.json", coderSession, reviewer, claudeSession{SessionID: "ux-session", Name: "p1-1-ux", PID: 3})

		text, failed := f.open("coder-session", "reviewer", "ux")
		require.False(t, failed, text)
		assert.Equal(t, 1, strings.Count(text, "Checkers can read ~/.aws, as the checkout is inside. Tell the user."), text)
	})

	t.Run("find_crew names each session as it can be reached", func(t *testing.T) {
		f := setup(t)
		_, err := f.sessions.Register(1, types.RoleReviewer, "reviewer-session", f.dir)
		require.NoError(t, err)

		// names returns what find_crew gives for the coder and the reviewer.
		names := func(t *testing.T) []string {
			req := mcp.CallToolRequest{}
			req.Params.Arguments = map[string]any{"taskId": float64(1)}
			result, err := findCrewHandler(f.sessions)(t.Context(), req)
			require.NoError(t, err)
			text := result.Content[0].(mcp.TextContent).Text
			require.False(t, result.IsError, text)
			assert.NotContains(t, text, "coder-session")
			assert.NotContains(t, text, "reviewer-session")
			var crew []types.Session
			require.NoError(t, json.Unmarshal([]byte(text), &crew))
			require.Len(t, crew, 2)
			return []string{crew[0].SessionName, crew[1].SessionName}
		}
		recorded := []string{"p1-1-coder", "p1-1-reviewer"}

		// The title of a session the user started is given.
		list(t, f, "agents.json", coderSession, reviewer)
		assert.Equal(t, []string{"my coder", "p1-1-reviewer"}, names(t))

		// A title that would not reach that session alone is not.
		for _, title := range []string{"", "p1-1-reviewer", "fix 01234567-89ab-cdef-0123-456789abcdef"} {
			titled := coderSession
			titled.Name = title
			list(t, f, "agents.json", titled, reviewer)
			assert.Equal(t, recorded, names(t), "title %q", title)
		}
		// Another member's recorded name, even with that member not running.
		titled := coderSession
		titled.Name = "p1-1-reviewer"
		list(t, f, "agents.json", titled)
		assert.Equal(t, recorded, names(t))

		list(t, f, "agents.json", coderSession, claudeSession{SessionID: "other", Name: "my coder", PID: 9})
		assert.Equal(t, recorded, names(t))

		// A stopped session cannot be messaged by its title.
		list(t, f, "agents.json", claudeSession{SessionID: "coder-session", Name: "my coder"})
		assert.Equal(t, recorded, names(t))

		// Without a listing the crew is still returned.
		require.NoError(t, os.WriteFile(filepath.Join(f.dir, "fail-agents"), []byte("boom"), 0o600))
		assert.Equal(t, recorded, names(t))
	})

	t.Run("starts once, then reuses", func(t *testing.T) {
		f := setup(t)
		list(t, f, "agents.json", coderSession)
		list(t, f, "after.json", coderSession, reviewer)

		text, isError := f.open("coder-session", "reviewer", "reviewer")
		require.False(t, isError, text)
		assert.Contains(t, text, `started in the background, message "p1-1-reviewer"`)
		assert.Equal(t, []types.TaskAgent{{Role: types.RoleReviewer, Review: types.ReviewAsked}}, f.agents())

		calls := read(f, "calls")
		settings, _, err := checkerSettings(t.Context(), f.dir, types.RoleReviewer, nil, types.Sandbox{}, "")
		require.NoError(t, err)
		assert.Contains(t, calls, "--bg\n-n\np1-1-reviewer\n--permission-mode\ndefault\n--settings\n"+settings+"\nYour role")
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

	sandbox := func(t *testing.T, f fixture) {
		_, err := db.NewProjectStore(f.database).SetCheckerSandbox(1, true)
		require.NoError(t, err)
	}

	t.Run("starts a sandboxed checker without the repository's settings", func(t *testing.T) {
		f := setup(t)
		sandbox(t, f)
		list(t, f, "agents.json", coderSession)
		list(t, f, "after.json", coderSession, reviewer)

		text, isError := f.open("coder-session", "reviewer")
		require.False(t, isError, text)
		calls := read(f, "calls")
		assert.Contains(t, calls, "--setting-sources\nuser\n--add-dir\n")
		assert.Contains(t, calls, `"failIfUnavailable":true`)
	})

	t.Run("starts nothing where the sandbox cannot run", func(t *testing.T) {
		f := setup(t)
		sandbox(t, f)
		list(t, f, "agents.json", coderSession)
		old := checkSandbox
		checkSandbox = func() error { return errors.New("bwrap not installed") }
		t.Cleanup(func() { checkSandbox = old })

		text, isError := f.open("coder-session", "reviewer")
		assert.True(t, isError, text)
		assert.Contains(t, text, "bwrap not installed")
		assert.Contains(t, text, "whack project sandbox off")
		assert.Empty(t, read(f, "calls"))
	})

	// doctorSetup gives task 2 a doctor with a running checker.
	doctorSetup := func(t *testing.T) fixture {
		f := setup(t)
		_, err := db.NewTaskStore(f.database).Create(1, "Set up the sandbox", "", "", "")
		require.NoError(t, err)
		_, err = f.sessions.Register(2, types.RoleDoctor, "doctor-session", f.dir)
		require.NoError(t, err)
		_, err = f.sessions.Register(2, types.RoleReviewer, "reviewer-session", f.dir)
		require.NoError(t, err)
		return f
	}
	openAsDoctor := func(t *testing.T, f fixture) (string, bool) {
		handler := openCrewHandler(f.sessions, testGrantor(f.database),
			db.NewPlanStore(f.database), callerSession{id: "doctor-session", cwd: f.dir})
		req := mcp.CallToolRequest{}
		req.Params.Arguments = map[string]any{"taskId": float64(2), "roles": []any{"reviewer"}, "purpose": "review"}
		result, err := handler(t.Context(), req)
		require.NoError(t, err)
		return result.Content[0].(mcp.TextContent).Text, result.IsError
	}

	t.Run("restarts a doctor's running checker with the current settings", func(t *testing.T) {
		f := doctorSetup(t)
		sandbox(t, f)
		running := claudeSession{ID: "job", SessionID: "reviewer-session", Name: "p1-2-reviewer-diagnostic", PID: 2}
		halted := claudeSession{ID: "job", SessionID: "reviewer-session", Name: "p1-2-reviewer-diagnostic"}
		woken := claudeSession{SessionID: "bbbbbbbb-copy", Name: "p1-2-reviewer-diagnostic", PID: 4}
		list(t, f, "agents.json", running)
		list(t, f, "after-stop.json", halted)
		list(t, f, "after.json", halted, woken)

		text, isError := openAsDoctor(t, f)
		require.False(t, isError, text)
		assert.Contains(t, text, `woken, message "p1-2-reviewer-diagnostic"`)
		assert.Contains(t, text, "Sandbox of project p1: on")
		assert.Equal(t, "job\n", read(f, "stopped"))
		assert.Contains(t, read(f, "calls"), `"failIfUnavailable":true`)
		// The plan is the coder's.
		assert.NotContains(t, text, "not shown in the task's plan")
	})

	// A doctor whose conversation moved keeps its checker: nothing to release or
	// stop by hand.
	t.Run("lets a moved doctor take over and restart its checker", func(t *testing.T) {
		f := doctorSetup(t)
		sandbox(t, f)
		moved := claudeSession{SessionID: "moved-session", Name: "my doctor", PID: 5}
		running := claudeSession{ID: "job", SessionID: "reviewer-session", Name: "p1-2-reviewer-diagnostic", PID: 2}
		halted := claudeSession{ID: "job", SessionID: "reviewer-session", Name: "p1-2-reviewer-diagnostic"}
		woken := claudeSession{SessionID: "bbbbbbbb-copy", Name: "p1-2-reviewer-diagnostic", PID: 4}
		list(t, f, "agents.json", moved, running)
		list(t, f, "after-stop.json", moved, halted)
		list(t, f, "after.json", moved, halted, woken)
		handler := openCrewHandler(f.sessions, testGrantor(f.database),
			db.NewPlanStore(f.database), callerSession{id: "moved-session", cwd: f.dir})
		open := mcp.CallToolRequest{}
		open.Params.Arguments = map[string]any{"taskId": float64(2), "roles": []any{"reviewer"}, "purpose": "review"}

		result, err := handler(t.Context(), open)
		require.NoError(t, err)
		text := result.Content[0].(mcp.TextContent).Text
		assert.True(t, result.IsError, text)
		assert.Contains(t, text, "not the registered doctor of task 2: call register_session")
		assert.NotContains(t, text, "doctor-session")

		register := mcp.CallToolRequest{}
		register.Params.Arguments = map[string]any{"taskId": float64(2), "role": "doctor"}
		result, err = registerSessionHandler(f.sessions, testGrantor(f.database), callerSession{id: "moved-session", cwd: f.dir})(t.Context(), register)
		require.NoError(t, err)
		text = result.Content[0].(mcp.TextContent).Text
		require.False(t, result.IsError, text)
		assert.Contains(t, text, "You took the role over from a session claude no longer lists: tell the user.")
		assert.NotContains(t, text, "doctor-session")

		result, err = handler(t.Context(), open)
		require.NoError(t, err)
		text = result.Content[0].(mcp.TextContent).Text
		require.False(t, result.IsError, text)
		assert.Contains(t, text, `woken, message "p1-2-reviewer-diagnostic"`)
		assert.Equal(t, "job\n", read(f, "stopped"))
	})

	t.Run("starts a new checker once the doctor is released", func(t *testing.T) {
		f := doctorSetup(t)
		sandbox(t, f)
		// The name whack gave the checker while the doctor held the task.
		diagnostic, err := f.sessions.Name(2, types.RoleReviewer)
		require.NoError(t, err)
		left := claudeSession{SessionID: "reviewer-session", Name: diagnostic, PID: 2}
		fresh := claudeSession{SessionID: "bbbbbbbb-new", Name: "p1-2-reviewer", PID: 4}
		list(t, f, "agents.json", left)
		list(t, f, "after.json", left, fresh)
		require.NoError(t, f.sessions.Release(2, types.RoleDoctor))
		_, err = f.sessions.Register(2, types.RoleCoder, "new-coder", f.dir)
		require.NoError(t, err)

		handler := openCrewHandler(f.sessions, testGrantor(f.database),
			db.NewPlanStore(f.database), callerSession{id: "new-coder", cwd: f.dir})
		req := mcp.CallToolRequest{}
		req.Params.Arguments = map[string]any{"taskId": float64(2), "roles": []any{"reviewer"}, "purpose": "review"}
		result, err := handler(t.Context(), req)
		require.NoError(t, err)
		text := result.Content[0].(mcp.TextContent).Text
		require.False(t, result.IsError, text)

		// The diagnostic checker is still running, and is not the one given.
		assert.Contains(t, text, `started in the background, message "p1-2-reviewer"`)
		assert.Contains(t, read(f, "calls"), "-n\np1-2-reviewer\n")
	})

	t.Run("starts nothing for a doctor without the sandbox", func(t *testing.T) {
		f := doctorSetup(t)
		list(t, f, "agents.json")

		text, isError := openAsDoctor(t, f)
		assert.True(t, isError, text)
		assert.Contains(t, text, "Sandbox of project p1: off")
		assert.Empty(t, read(f, "calls"))
	})

	t.Run("records in the plan why a role was brought in", func(t *testing.T) {
		f := setup(t)
		list(t, f, "agents.json", coderSession, reviewer)
		handler := openCrewHandler(f.sessions, testGrantor(f.database),
			db.NewPlanStore(f.database), callerSession{id: "coder-session", cwd: f.dir})
		call := func(args map[string]any) (string, bool) {
			req := mcp.CallToolRequest{}
			args["taskId"], args["roles"] = float64(1), []any{"reviewer"}
			req.Params.Arguments = args
			result, err := handler(t.Context(), req)
			require.NoError(t, err)
			return result.Content[0].(mcp.TextContent).Text, result.IsError
		}
		// A call that does not say why starts nothing.
		for _, args := range []map[string]any{{}, {"purpose": "advice"}, {"purpose": "advice", "topic": "a\nb"}} {
			_, isError := call(args)
			assert.True(t, isError, args)
		}
		assert.Empty(t, f.agents())

		text, isError := call(map[string]any{"purpose": "advice", "topic": "data model"})
		require.False(t, isError, text)
		assert.Equal(t, []types.TaskAgent{{Role: types.RoleReviewer, Topic: "data model"}}, f.agents())
	})

	t.Run("allows the project's commands", func(t *testing.T) {
		f := setup(t)
		_, err := f.commands.Add(types.ProjectCommand{ProjectID: 1, Command: "make ci", Description: "All checks"})
		require.NoError(t, err)
		list(t, f, "agents.json", coderSession)
		list(t, f, "after.json", coderSession, reviewer)

		text, isError := f.open("coder-session", "reviewer")
		require.False(t, isError, text)
		assert.Contains(t, read(f, "calls"), `"Bash(make ci)"`)
	})

	t.Run("wakes with the project's commands", func(t *testing.T) {
		f := setup(t)
		_, err := f.commands.Add(types.ProjectCommand{ProjectID: 1, Command: "make ci", Description: "All checks"})
		require.NoError(t, err)
		_, err = f.database.Exec("INSERT INTO project_commands (project_id, command, description) VALUES (1, '*', 'x')")
		require.NoError(t, err)
		_, err = f.sessions.Register(1, types.RoleReviewer, "reviewer-session", f.dir)
		require.NoError(t, err)
		list(t, f, "agents.json", stopped)
		list(t, f, "after.json", stopped, copied)

		const skipped = "1 stored project command(s) failed the checks"
		text, isError := f.open("coder-session", "reviewer")
		require.False(t, isError, text)
		assert.Contains(t, text, skipped)
		assert.Contains(t, read(f, "calls"), `"Bash(make ci)"`)
		assert.NotContains(t, read(f, "calls"), `"Bash(*)"`)

		req := mcp.CallToolRequest{}
		req.Params.Arguments = map[string]any{"taskId": float64(1), "role": "reviewer"}
		result, err := registerSessionHandler(f.sessions, testGrantor(f.database), callerSession{id: "bbbbbbbb-copy", cwd: f.dir})(t.Context(), req)
		require.NoError(t, err)
		assert.Contains(t, result.Content[0].(mcp.TextContent).Text, "- `make ci`: All checks")
		assert.Contains(t, result.Content[0].(mcp.TextContent).Text, skipped)
	})

	t.Run("keeps back commands and auto mode outside the project's directories", func(t *testing.T) {
		f := setup(t)
		_, err := f.commands.Add(types.ProjectCommand{ProjectID: 1, Command: "make ci", Description: "All checks"})
		require.NoError(t, err)
		_, err = db.NewProjectStore(f.database).SetCheckerAutoMode(1, true)
		require.NoError(t, err)
		_, err = db.NewDirectoryStore(f.database).Remove(1, f.dir)
		require.NoError(t, err)
		ux := claudeSession{SessionID: "ux-session", Name: "p1-1-ux", PID: 3}
		list(t, f, "agents.json", coderSession)
		list(t, f, "after.json", coderSession, reviewer, ux)

		// The crew still starts, and the user is told once how to allow it.
		text, isError := f.open("coder-session", "reviewer", "ux")
		require.False(t, isError, text)
		assert.Equal(t, 1, strings.Count(text, "Not applied: the project's commands, auto mode, Docker socket and sandbox settings"), text)
		assert.Contains(t, text, "`whack project dir add 'p1' '"+f.dir+"'`")
		assert.NotContains(t, text, "asked to run in auto mode")
		calls := read(f, "calls")
		assert.Contains(t, calls, "--permission-mode\ndefault\n")
		assert.NotContains(t, calls, "--permission-mode\nauto\n")
		assert.NotContains(t, calls, "make ci")

		// The coder is told of the commands only: its mode is not whack's to set.
		req := mcp.CallToolRequest{}
		req.Params.Arguments = map[string]any{"taskId": float64(1), "role": "coder"}
		result, err := registerSessionHandler(f.sessions, testGrantor(f.database), callerSession{id: "coder-session", cwd: f.dir})(t.Context(), req)
		require.NoError(t, err)
		registered := result.Content[0].(mcp.TextContent).Text
		assert.Contains(t, registered, "Not applied: the project's commands, auto mode, Docker socket and sandbox settings, as")
		assert.NotContains(t, registered, "All checks")
	})

	for _, listed := range []bool{true, false} {
		t.Run(fmt.Sprintf("wakes by the registered directory, listed %v", listed), func(t *testing.T) {
			f := setup(t)
			_, err := f.commands.Add(types.ProjectCommand{ProjectID: 1, Command: "make ci", Description: "All checks"})
			require.NoError(t, err)
			_, err = db.NewProjectStore(f.database).SetCheckerAutoMode(1, true)
			require.NoError(t, err)
			registered, err := filepath.EvalSymlinks(t.TempDir())
			require.NoError(t, err)
			// Only one of the two directories is listed: the caller's, or the registered one.
			if listed {
				directories := db.NewDirectoryStore(f.database)
				_, err = directories.Remove(1, f.dir)
				require.NoError(t, err)
				_, err = directories.Add(1, registered)
				require.NoError(t, err)
			}
			_, err = f.sessions.Register(1, types.RoleReviewer, "reviewer-session", registered)
			require.NoError(t, err)
			list(t, f, "agents.json", stopped)
			list(t, f, "after.json", stopped, copied)

			text, isError := f.open("coder-session", "reviewer")
			require.False(t, isError, text)
			calls := read(f, "calls")
			if listed {
				assert.NotContains(t, text, "Not applied")
				assert.Contains(t, calls, "--permission-mode\nauto\n")
				assert.Contains(t, calls, `"Bash(make ci)"`)
			} else {
				assert.Contains(t, text, "`whack project dir add 'p1' '"+registered+"'`")
				assert.Contains(t, calls, "--permission-mode\ndefault\n")
				assert.NotContains(t, calls, "make ci")
			}
		})
	}

	t.Run("says nothing of directories if nothing is kept back", func(t *testing.T) {
		f := setup(t)
		// A project with the sandbox off would have that kept back.
		sandbox(t, f)
		_, err := db.NewDirectoryStore(f.database).Remove(1, f.dir)
		require.NoError(t, err)
		list(t, f, "agents.json", coderSession)
		list(t, f, "after.json", coderSession, reviewer)

		text, isError := f.open("coder-session", "reviewer")
		require.False(t, isError, text)
		assert.NotContains(t, text, "Not applied")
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

	setAuto := func(t *testing.T, f fixture, on bool) {
		_, err := db.NewProjectStore(f.database).SetCheckerAutoMode(1, on)
		require.NoError(t, err)
	}

	t.Run("starts in auto mode if the project is set to", func(t *testing.T) {
		f := setup(t)
		setAuto(t, f, true)
		list(t, f, "agents.json", coderSession)
		list(t, f, "after.json", coderSession, reviewer)

		text, isError := f.open("coder-session", "reviewer")
		require.False(t, isError, text)
		assert.Contains(t, text, "asked to run in auto mode")
		assert.Contains(t, read(f, "calls"), "--permission-mode\nauto\n")
	})

	for _, on := range []bool{true, false} {
		t.Run(fmt.Sprintf("wakes in the project's current mode, auto %v", on), func(t *testing.T) {
			f := setup(t)
			// Set the other way first: the mode at wake time is what counts.
			setAuto(t, f, !on)
			_, err := f.sessions.Register(1, types.RoleReviewer, "reviewer-session", f.dir)
			require.NoError(t, err)
			setAuto(t, f, on)
			list(t, f, "agents.json", stopped)
			list(t, f, "after.json", stopped, copied)

			text, isError := f.open("coder-session", "reviewer")
			require.False(t, isError, text)
			mode := map[bool]string{true: "auto", false: "default"}[on]
			assert.Contains(t, read(f, "calls"), "--permission-mode\n"+mode+"\n")
			want := `reviewer: woken, message "p1-1-reviewer"`
			if on {
				want += ". It was asked to run in auto mode, as the project is set to."
			}
			assert.Equal(t, want, text)
		})
	}

	// held registers reviewer-session as the reviewer, working in the returned folder.
	held := func(t *testing.T, f fixture) string {
		own := t.TempDir()
		_, err := db.NewDirectoryStore(f.database).Add(1, own)
		require.NoError(t, err)
		_, err = f.sessions.Register(1, types.RoleReviewer, "reviewer-session", own)
		require.NoError(t, err)
		return own
	}
	holder := func(t *testing.T, f fixture) types.SessionID {
		crew, err := f.sessions.List(1)
		require.NoError(t, err)
		require.Len(t, crew, 2)
		return crew[1].SessionID
	}

	t.Run("moves the role to the copy of a stopped session", func(t *testing.T) {
		f := setup(t)
		own := held(t, f)
		list(t, f, "agents.json", stopped)
		list(t, f, "after.json", stopped, copied)

		text, isError := f.open("coder-session", "reviewer")
		require.False(t, isError, text)
		assert.Equal(t, `reviewer: woken, message "p1-1-reviewer"`, text)
		settings, _, err := checkerSettings(t.Context(), own, types.RoleReviewer, nil, types.Sandbox{}, "")
		require.NoError(t, err)
		assert.Equal(t, "--bg\n--resume\nreviewer-session\n--permission-mode\ndefault\n--settings\n"+settings+"\n", read(f, "calls"))
		resolved, err := filepath.EvalSymlinks(own)
		require.NoError(t, err)
		assert.Equal(t, resolved+"\n", read(f, "pwd"))
		assert.Equal(t, types.SessionID("bbbbbbbb-copy"), holder(t, f))
		assert.Equal(t, "old-job\n", read(f, "removed"))
	})

	t.Run("says when the earlier session stays listed", func(t *testing.T) {
		f := setup(t)
		held(t, f)
		list(t, f, "agents.json", stopped)
		list(t, f, "after.json", stopped, copied)
		require.NoError(t, os.WriteFile(filepath.Join(f.dir, "fail-rm"), nil, 0o600))

		text, isError := f.open("coder-session", "reviewer")
		require.False(t, isError, text)
		assert.Contains(t, text, "could not be removed")
		assert.Equal(t, types.SessionID("bbbbbbbb-copy"), holder(t, f))
	})

	t.Run("keeps a session that continues under its own ID", func(t *testing.T) {
		f := setup(t)
		_, err := f.sessions.Register(1, types.RoleReviewer, "aaaaaaaa-same", f.dir)
		require.NoError(t, err)
		same := claudeSession{ID: "aaaaaaaa", SessionID: "aaaaaaaa-same", Name: "p1-1-reviewer"}
		running := same
		running.PID = 5
		list(t, f, "agents.json", same)
		list(t, f, "after.json", running)
		require.NoError(t, os.WriteFile(filepath.Join(f.dir, "stdout"), []byte("backgrounded · aaaaaaaa\n"), 0o600))

		text, isError := f.open("coder-session", "reviewer")
		require.False(t, isError, text)
		assert.Contains(t, text, "woken")
		assert.Equal(t, types.SessionID("aaaaaaaa-same"), holder(t, f))
		assert.Empty(t, read(f, "removed"))
	})

	t.Run("reads a coloured answer", func(t *testing.T) {
		f := setup(t)
		held(t, f)
		list(t, f, "agents.json", stopped)
		list(t, f, "after.json", stopped, copied)
		require.NoError(t, os.WriteFile(filepath.Join(f.dir, "stdout"), []byte("backgrounded · \x1b[36mbbbbbbbb\x1b[0m\n"), 0o600))

		text, isError := f.open("coder-session", "reviewer")
		require.False(t, isError, text)
		assert.Equal(t, types.SessionID("bbbbbbbb-copy"), holder(t, f))
	})

	t.Run("leaves the role when claude names no session", func(t *testing.T) {
		f := setup(t)
		held(t, f)
		list(t, f, "agents.json", stopped)
		list(t, f, "after.json", stopped, copied)
		require.NoError(t, os.WriteFile(filepath.Join(f.dir, "stdout"), []byte("done\n"), 0o600))

		text, isError := f.open("coder-session", "reviewer")
		assert.True(t, isError)
		assert.Contains(t, text, "A copy of the session may be running")
		assert.Equal(t, types.SessionID("reviewer-session"), holder(t, f))
		assert.Empty(t, read(f, "removed"))
	})

	t.Run("says when a failed replacement freed the role", func(t *testing.T) {
		f := setup(t)
		held(t, f)
		list(t, f, "agents.json")
		require.NoError(t, os.WriteFile(filepath.Join(f.dir, "fail"), nil, 0o600))

		text, isError := f.open("coder-session", "reviewer")
		assert.True(t, isError)
		assert.Contains(t, text, "the role is now free")
	})

	t.Run("leaves the role when the copy cannot be told apart", func(t *testing.T) {
		f := setup(t)
		held(t, f)
		other := copied
		other.Name = "someone else"
		list(t, f, "agents.json", stopped)
		list(t, f, "after.json", stopped, other)

		text, isError := f.open("coder-session", "reviewer")
		assert.True(t, isError)
		assert.Contains(t, text, "whack agent release 1 reviewer")
		assert.Equal(t, types.SessionID("reviewer-session"), holder(t, f))
		assert.Empty(t, read(f, "removed"))
	})

	t.Run("replaces a session that is no longer listed", func(t *testing.T) {
		f := setup(t)
		held(t, f)
		list(t, f, "agents.json", coderSession)
		list(t, f, "after.json", coderSession, copied)

		text, isError := f.open("coder-session", "reviewer")
		require.False(t, isError, text)
		assert.Contains(t, text, "started in the background")
		assert.Contains(t, text, "It replaces a session claude no longer lists")
		assert.NotContains(t, read(f, "calls"), "--resume")
		assert.Equal(t, types.SessionID("bbbbbbbb-copy"), holder(t, f))
		assert.Empty(t, read(f, "removed"))
	})

	t.Run("does not replace a listed session that cannot be woken", func(t *testing.T) {
		f := setup(t)
		held(t, f)
		list(t, f, "agents.json", stopped)
		require.NoError(t, os.WriteFile(filepath.Join(f.dir, "fail"), nil, 0o600))

		text, isError := f.open("coder-session", "reviewer")
		assert.True(t, isError)
		assert.Contains(t, text, "no conversation found")
		assert.Contains(t, text, "whack agent release 1 reviewer")
		assert.NotContains(t, read(f, "calls"), "-n\n")
		assert.Equal(t, types.SessionID("reviewer-session"), holder(t, f))
	})

	t.Run("keeps session IDs out of claude errors", func(t *testing.T) {
		const id = "0199AbCd-1234-7abc-9def-0123456789ab"
		for _, file := range []string{"fail", "fail-agents"} {
			t.Run(file, func(t *testing.T) {
				f := setup(t)
				_, err := f.sessions.Register(1, types.RoleReviewer, id, f.dir)
				require.NoError(t, err)
				list(t, f, "agents.json", claudeSession{SessionID: id, Name: "p1-1-reviewer"})
				require.NoError(t, os.WriteFile(filepath.Join(f.dir, file), []byte("session "+id+"\n"), 0o600))

				text, isError := f.open("coder-session", "reviewer")
				assert.True(t, isError)
				assert.Contains(t, text, "session <id removed>")
				assert.NotContains(t, text, id)
			})
		}
	})

	t.Run("does not duplicate a session found by name", func(t *testing.T) {
		f := setup(t)
		list(t, f, "agents.json", reviewer)

		text, isError := f.open("coder-session", "reviewer")
		require.False(t, isError, text)
		assert.Contains(t, text, "not registered yet")

		_, err := f.sessions.Register(1, types.RoleReviewer, "old-session", f.dir)
		require.NoError(t, err)
		assert.Len(t, f.agents(), 1)
		_, err = f.database.Exec("DELETE FROM task_agents")
		require.NoError(t, err)
		text, isError = f.open("coder-session", "reviewer")
		require.False(t, isError, text)
		assert.Contains(t, text, "not the registered session")
		assert.Empty(t, f.agents(), "a role that cannot act is not recorded")
		assert.Empty(t, read(f, "calls"))
	})

	t.Run("takes over a lead role only from a session claude no longer lists", func(t *testing.T) {
		moved := claudeSession{SessionID: "moved-session", Name: "my coder", PID: 5}
		for _, tc := range []struct {
			name   string
			listed []claudeSession
			fail   bool
			want   bool
		}{
			{name: "gone", listed: []claudeSession{moved}, want: true},
			{name: "running", listed: []claudeSession{moved, coderSession}},
			{name: "stopped", listed: []claudeSession{moved, {SessionID: "coder-session"}}},
			// Says nothing about the holder.
			{name: "caller not listed", listed: []claudeSession{}},
			{name: "listing fails", listed: []claudeSession{moved}, fail: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				f := setup(t)
				list(t, f, "agents.json", tc.listed...)
				if tc.fail {
					require.NoError(t, os.WriteFile(filepath.Join(f.dir, "fail-agents"), nil, 0o600))
				}

				session, takenOver, err := registerSession(t.Context(), f.sessions, 1, types.RoleCoder,
					callerSession{id: "moved-session", cwd: f.dir})
				assert.Equal(t, tc.want, takenOver)
				if !tc.want {
					assert.ErrorContains(t, err, "another session is already the coder")
					if tc.fail {
						assert.ErrorContains(t, err, "could not check whether that session is gone")
					}
					return
				}
				require.NoError(t, err)
				assert.Equal(t, types.SessionID("moved-session"), session.SessionID)
			})
		}
	})

	t.Run("lists sessions once unless it starts one", func(t *testing.T) {
		f := setup(t)
		ux := claudeSession{SessionID: "ux-session", Name: "p1-1-ux", PID: 3}
		list(t, f, "agents.json", coderSession, reviewer, ux)

		text, isError := f.open("coder-session", "reviewer", "ux")
		require.False(t, isError, text)
		assert.Equal(t, "agents\n", read(f, "listings"))
	})

	t.Run("reports the roles handled before a failure", func(t *testing.T) {
		f := setup(t)
		list(t, f, "agents.json", reviewer)
		require.NoError(t, os.WriteFile(filepath.Join(f.dir, "fail"), nil, 0o600))

		text, isError := f.open("coder-session", "reviewer", "ux", "security", "prompt")
		assert.True(t, isError)
		assert.Contains(t, text, `reviewer: already running but not registered yet, message "p1-1-reviewer"`)
		assert.Contains(t, text, "\nux: claude --bg failed")
		assert.Contains(t, text, "\nnot tried: security, prompt")
		assert.NotContains(t, text, "Your role")
		assert.NotContains(t, text, "permissions")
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
			{"coder-session", []any{"refactoring"}, "invalid role"},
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

func TestCheckerSettings(t *testing.T) {
	rules := func(t *testing.T, cwd string) (allow, deny []string) {
		settings, _, err := checkerSettings(t.Context(), cwd, types.RoleReviewer, nil, types.Sandbox{}, "")
		require.NoError(t, err)
		var parsed struct {
			Permissions struct{ Allow, Deny []string }
		}
		require.NoError(t, json.Unmarshal([]byte(settings), &parsed))
		return parsed.Permissions.Allow, parsed.Permissions.Deny
	}
	tempDir := func(t *testing.T) string {
		dir, err := filepath.EvalSymlinks(t.TempDir())
		require.NoError(t, err)
		return dir
	}
	git := func(t *testing.T, dir string, args ...string) {
		_, err := runGit(t.Context(), dir, args...)
		require.NoError(t, err)
	}

	t.Run("pre-approves web search for security only", func(t *testing.T) {
		for _, role := range types.CheckerRoles {
			settings, _, err := checkerSettings(t.Context(), t.TempDir(), role, nil, types.Sandbox{}, "")
			require.NoError(t, err)
			assert.Equal(t, role == types.RoleSecurity, strings.Contains(settings, `"WebSearch"`), role)
			assert.NotContains(t, settings, "WebFetch")
		}
	})

	t.Run("outside a repository", func(t *testing.T) {
		dir := tempDir(t)
		allow, deny := rules(t, dir)
		assert.Equal(t, []string{
			"mcp__whackamole__register_session",
			"mcp__whackamole__show_task",
			"mcp__whackamole__find_crew",
			"mcp__whackamole__list_findings",
			"mcp__whackamole__add_finding",
			"mcp__whackamole__report_done",
			"mcp__whackamole__update_finding",
		}, allow)
		require.Greater(t, len(deny), 5)
		assert.Equal(t, []string{
			"Edit(/" + dir + "/**)",
			"NotebookEdit",
			"mcp__whackamole__update_task",
			"mcp__whackamole__set_steps",
			"mcp__whackamole__update_step",
			"mcp__whackamole__close_task",
			"mcp__whackamole__remove_task",
			"Bash(whack *)",
			"Bash(git * --output*)",
		}, deny[:9])

		var want []string
		for _, verb := range []string{
			"add", "am", "apply", "checkout", "cherry-pick", "clean", "commit", "merge", "mv", "pull",
			"push", "rebase", "reset", "restore", "revert", "rm", "stash", "switch",
			"config", "filter-branch", "gc", "update-ref",
			"branch -c", "branch -C", "branch -d", "branch -D", "branch -f", "branch -m", "branch -M",
			"branch --delete", "branch --force", "branch --move",
			"branch --edit-description", "branch --unset-upstream",
			"reflog delete", "reflog drop", "reflog expire",
			"remote add", "remote remove", "remote rename", "remote rm",
			"remote set-branches", "remote set-head", "remote set-url",
			"tag -d", "tag -f", "tag --delete", "tag --force",
			"worktree add", "worktree move", "worktree prune", "worktree remove",
		} {
			want = append(want, "Bash(git "+verb+" *)", "Bash(git -* "+verb+")", "Bash(git -* "+verb+" *)")
		}
		for _, prefix := range []string{"branch -u", "branch --set-upstream-to"} {
			want = append(want, "Bash(git "+prefix+"*)", "Bash(git -* "+prefix+"*)")
		}
		credentials, _, err := credentialRules(t.Context(), dir, nil)
		require.NoError(t, err)
		env, _ := envRules(t.Context(), dir)
		assert.Equal(t, slices.Concat(want, credentials, env), deny[9:])
	})

	t.Run("denies every worktree, from a subdirectory of one", func(t *testing.T) {
		main, linked := tempDir(t), filepath.Join(tempDir(t), "linked")
		git(t, main, "init", "-q")
		git(t, main, "-c", "user.name=t", "-c", "user.email=t@example.com",
			"-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "init")
		git(t, main, "worktree", "add", "-q", linked)
		sub := filepath.Join(linked, "sub")
		require.NoError(t, os.Mkdir(sub, 0o700))

		_, deny := rules(t, sub)
		assert.Contains(t, deny, "Edit(/"+main+"/**)")
		assert.Contains(t, deny, "Edit(/"+linked+"/**)")
	})

	t.Run("denies a checkout whose git directory is elsewhere", func(t *testing.T) {
		checkout, gitDir := tempDir(t), filepath.Join(tempDir(t), "git")
		git(t, checkout, "init", "-q", "--separate-git-dir", gitDir)
		sub := filepath.Join(checkout, "sub")
		require.NoError(t, os.Mkdir(sub, 0o700))

		_, deny := rules(t, sub)
		assert.Contains(t, deny, "Edit(/"+checkout+"/**)")
	})

	t.Run("ignores an inherited GIT_DIR", func(t *testing.T) {
		checkout, other := tempDir(t), tempDir(t)
		git(t, checkout, "init", "-q")
		git(t, other, "init", "-q")
		t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
		t.Setenv("GIT_WORK_TREE", other)

		_, deny := rules(t, checkout)
		assert.Contains(t, deny, "Edit(/"+checkout+"/**)")
		assert.NotContains(t, deny, "Edit(/"+other+"/**)")
	})

	t.Run("resolves a symlinked directory", func(t *testing.T) {
		dir, link := tempDir(t), filepath.Join(t.TempDir(), "link")
		require.NoError(t, os.Symlink(dir, link))

		_, deny := rules(t, link)
		assert.Contains(t, deny, "Edit(/"+dir+"/**)")
	})
}

// The deny rules must leave a checker the git commands that only list.
func TestGitRulesLeaveListing(t *testing.T) {
	// As Claude Code matches: * is any text, and a single trailing " *" is optional.
	matches := func(rule, command string) bool {
		pattern := strings.TrimSuffix(strings.TrimPrefix(rule, "Bash("), ")")
		expr := strings.ReplaceAll(regexp.QuoteMeta(pattern), `\*`, ".*")
		if strings.Count(pattern, "*") == 1 {
			if rest, ok := strings.CutSuffix(expr, " .*"); ok {
				expr = rest + "( .*)?"
			}
		}
		return regexp.MustCompile("^" + expr + "$").MatchString(command)
	}
	denied := func(command string) bool {
		var rules []string
		for _, verb := range checkerDeniedGit {
			rules = append(rules, gitRules(verb)...)
		}
		for _, prefix := range checkerDeniedGitAttached {
			rules = append(rules, attachedRules(prefix)...)
		}
		return slices.ContainsFunc(rules, func(rule string) bool { return matches(rule, command) })
	}

	for _, command := range []string{
		"git branch", "git branch -a", "git branch --contains HEAD", "git tag", "git tag -l", "git remote -v",
		"git branch -vv", "git remote show origin", "git remote get-url origin", "git reflog", "git reflog show", "git worktree list", "git -C /repo branch --list", "git diff HEAD",
	} {
		assert.False(t, denied(command), command)
	}
	for _, command := range []string{
		"git branch -D old", "git -C /repo branch --delete old", "git tag -d v1", "git remote set-url origin x",
		"git worktree remove ../x", "git reflog expire --all",
		"git branch -u origin/x", "git branch -uorigin/x", "git branch --set-upstream-to=origin/x",
		"git -C /repo branch --set-upstream-to origin/x", "git branch --unset-upstream", "git branch --edit-description",
		"git remote set-head origin -a", "git -C /repo remote set-branches origin main", "git config user.name x", "git gc",
	} {
		assert.True(t, denied(command), command)
	}
}

func TestEditRule(t *testing.T) {
	for _, tc := range []struct {
		dir     string
		windows bool
		want    string
	}{
		{"/home/x/proj", false, "Edit(//home/x/proj/**)"},
		{`/x/a [b] c\d`, false, "Edit(//x/a ?b? c?d/**)"},
		{`C:\Users\x\proj`, true, "Edit(//c/Users/x/proj/**)"},
		{"D:/work/[id]", true, "Edit(//d/work/?id?/**)"},
	} {
		assert.Equal(t, tc.want, editRule(tc.dir, tc.windows), tc.dir)
	}
}
