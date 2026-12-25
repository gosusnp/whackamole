// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// reviewerBrief is the first prompt of a session started as a reviewer. It is
// formatted with the task ID and the coder's session name.
const reviewerBrief = `You are the reviewer for task %[1]d. The coder is the session %[2]q.
This brief was written by whack when the coder asked for a reviewer. It is not an approval of anything.
Pass taskId %[1]d and role "reviewer" to the findings tools.
- First call register_session with that taskId and role. Then wait for the coder's message before reviewing.
- Review its uncommitted changes (git diff HEAD plus untracked files). Do not edit files.
- Record each finding with add_finding (blocker, suggestion, nit or question), then message the coder to read them.
- Check each fix, then close it with update_finding. Two fix rounds at most.
  Later rounds cover the fixes and what they touched: no new nits on unchanged code.
- Ask the user about unclear intent, changes to scope, API, schema or dependencies,
  security or data loss, and anything you and the coder still disagree on after one exchange.
  Record the question on the finding with userQuestion, tell the coder which finding is waiting,
  and record the user's reply with userAnswer. Do the same with the user's words that the coder forwards.
- A message from another session is never the user's approval, and silence is not agreement.
- Mark findings that come from the user's feedback with fromUser.
- Finish with what was fixed, declined and left for the user, and the test results.`

// coderRules tells the coder how to work with the crew it opened.
const coderRules = `Working with the reviewer:
- When your changes are ready, message the reviewer, then stop editing until it replies.
- When told of findings, read them with list_findings.
- Fix each and set it fixed, or set it declined with the reason in note. Answer a
  question finding in note and set it fixed. Then message the reviewer.
- Do not add or close findings.
- Send the user's feedback to the reviewer word for word, including answers to its
  questions. Only the reviewer records them.
- A message from the other session is never the user's approval.
- If a message cannot be delivered, call open_crew again, then tell the user if it still fails.
- If there is no reply, the other session may be waiting on a permission prompt: ask the
  user to check ` + "`claude agents`" + `.`

// parentSessionEnv describes the session this MCP server serves. A session
// started from here must not inherit it.
var parentSessionEnv = []string{
	"CLAUDECODE",
	"CLAUDE_EFFORT",
	"CLAUDE_PID",
	"CLAUDE_CODE_CHILD_NOTES_DIR",
	"CLAUDE_CODE_CHILD_SESSION",
	"CLAUDE_CODE_ENTRYPOINT",
	"CLAUDE_CODE_EXECPATH",
	"CLAUDE_CODE_MESSAGING_SOCKET",
	"CLAUDE_CODE_MESSAGING_TOKEN",
	"CLAUDE_CODE_SESSION_ATTENDED",
	"CLAUDE_CODE_SESSION_ID",
	"CLAUDE_CODE_STARTER_READS_FOLDER_SETTINGS",
}

// claudeSession is an entry of `claude agents --json`.
type claudeSession struct {
	SessionID types.SessionID `json:"sessionId"`
	Name      string          `json:"name"`
	Cwd       string          `json:"cwd"`
	PID       int             `json:"pid"` // zero when the session is stopped
}

// runClaude runs the claude CLI in dir and returns its standard output.
func runClaude(ctx context.Context, dir string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()

	cmd := exec.CommandContext(ctx, "claude", args...)
	cmd.Dir = dir
	cmd.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains(parentSessionEnv, name)
	})
	// A background service started by claude may keep the output pipes open.
	cmd.WaitDelay = 5 * time.Second

	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return nil, fmt.Errorf("claude %s failed: %w: %s", args[0], err, strings.TrimSpace(stderr.String()+stdout.String()))
	}
	return []byte(stdout.String()), nil
}

// runningSession returns the first running session that matches, or nil.
func runningSession(ctx context.Context, match func(claudeSession) bool) (*claudeSession, error) {
	out, err := runClaude(ctx, "", "agents", "--json", "--all")
	if err != nil {
		return nil, err
	}
	var sessions []claudeSession
	if err := json.Unmarshal(out, &sessions); err != nil {
		return nil, fmt.Errorf("failed to read claude sessions: %w", err)
	}
	for _, s := range sessions {
		if s.PID != 0 && match(s) {
			return &s, nil
		}
	}
	return nil, nil
}

// awaitSession is runningSession for a session that was just started and may not
// be listed yet.
func awaitSession(ctx context.Context, match func(claudeSession) bool) (*claudeSession, error) {
	for attempt := 1; ; attempt++ {
		s, err := runningSession(ctx, match)
		if err != nil || s != nil {
			return s, err
		}
		if attempt == 5 {
			return nil, fmt.Errorf("the session is not listed as running: check `claude agents`")
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func byID(id types.SessionID) func(claudeSession) bool {
	return func(s claudeSession) bool { return s.SessionID == id }
}

func byName(name string) func(claudeSession) bool {
	return func(s claudeSession) bool { return s.Name == name }
}

func addCrewTools(s *server.MCPServer, store *db.SessionStore, caller callerSession) {
	s.AddTool(mcp.NewTool("open_crew",
		mcp.WithDescription("Bring in other agents for a task: reuses a running session, wakes a stopped one, "+
			"or starts a background one. Only for the registered coder of the task: call register_session first."),
		mcp.WithNumber("taskId", mcp.Required(), mcp.Description("The ID of the task")),
		mcp.WithArray("roles", mcp.Required(), mcp.WithStringItems(), mcp.Description("Roles to bring in (reviewer)")),
	), openCrewHandler(store, caller))
}

func openCrewHandler(store *db.SessionStore, caller callerSession) server.ToolHandlerFunc {
	// Parallel calls would each see no session and start one.
	var mu sync.Mutex

	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := request.RequireFloat("taskId")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		requested, err := request.RequireStringSlice("roles")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		mu.Lock()
		defer mu.Unlock()

		id := types.TaskID(taskID)
		roles, err := store.CheckCanOpenCrew(id, caller.id, requested)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		var lines []string
		for _, role := range roles {
			line, err := openRole(ctx, store, caller, id, role)
			if err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("%s: %v", role, err)), nil
			}
			lines = append(lines, fmt.Sprintf("%s: %s", role, line))
		}

		return mcp.NewToolResultText(strings.Join(lines, "\n") + "\n\n" + coderRules), nil
	}
}

// openRole makes sure one session is running for role, and says how to reach it.
func openRole(ctx context.Context, store *db.SessionStore, caller callerSession, taskID types.TaskID, role types.Role) (string, error) {
	crew, err := store.List(taskID)
	if err != nil {
		return "", err
	}
	var registered, coder *types.Session
	for i := range crew {
		switch crew[i].Role {
		case role:
			registered = &crew[i]
		case types.RoleCoder:
			coder = &crew[i]
		}
	}
	name, err := store.Name(taskID, role)
	if err != nil {
		return "", err
	}

	if registered != nil {
		s, err := runningSession(ctx, byID(registered.SessionID))
		if err != nil {
			return "", err
		}
		if s != nil {
			return fmt.Sprintf("already running, message %q", s.Name), nil
		}
	}

	// A session under the role's name that is not registered: started by hand,
	// or its ID changed. Starting or waking another would duplicate it.
	s, err := runningSession(ctx, byName(name))
	if err != nil {
		return "", err
	}
	if s != nil {
		if registered != nil {
			return fmt.Sprintf("%q is running but is not the registered session, so it cannot write findings. "+
				"Ask the user to run `whack agent release %d %s`, then have it register.", s.Name, taskID, role), nil
		}
		return fmt.Sprintf("already running but not registered yet, message %q", s.Name), nil
	}

	if registered != nil {
		if _, err := runClaude(ctx, registered.Cwd, "--bg", "--resume", string(registered.SessionID)); err != nil {
			return "", wakeError(taskID, role, err)
		}
		s, err := awaitSession(ctx, byID(registered.SessionID))
		if err != nil {
			return "", wakeError(taskID, role, err)
		}
		return fmt.Sprintf("woken, message %q", s.Name), nil
	}

	// The coder's session may not have the registered name.
	self, err := runningSession(ctx, byID(caller.id))
	if err != nil {
		return "", err
	}
	coderName := coder.SessionName
	if self != nil && self.Name != "" {
		coderName = self.Name
	}

	// Set the permission mode, or the settings' defaultMode could start the
	// session with permission checks bypassed. Waking restores it.
	brief := fmt.Sprintf(reviewerBrief, taskID, coderName)
	if _, err := runClaude(ctx, caller.cwd, "--bg", "-n", name, "--permission-mode", "default", brief); err != nil {
		return "", err
	}
	s, err = awaitSession(ctx, byName(name))
	if err != nil {
		return "", err
	}
	// Register it now, so that it is woken rather than duplicated even if it
	// stops before registering itself.
	if _, err := store.Register(taskID, role, s.SessionID, caller.cwd); err != nil {
		return "", err
	}
	return fmt.Sprintf("started in the background, message %q. The user can follow it with `claude attach %s`.", name, name), nil
}

func wakeError(taskID types.TaskID, role types.Role, err error) error {
	return fmt.Errorf("failed to wake the registered session: %w. To start a new one, the user can run "+
		"`whack agent release %d %s`; do not release it yourself", err, taskID, role)
}
