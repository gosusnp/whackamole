// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// callerSession is the agent session this MCP server serves. It comes from the
// environment, never from tool arguments, so an agent cannot name another's.
type callerSession struct {
	id  types.SessionID
	cwd string
}

func currentSession() callerSession {
	cwd, _ := os.Getwd()
	return callerSession{id: types.SessionID(os.Getenv("CLAUDE_CODE_SESSION_ID")), cwd: cwd}
}

func addSessionTools(s *server.MCPServer, store *db.SessionStore, grantor grantor, caller callerSession) {
	s.AddTool(mcp.NewTool("register_session",
		mcp.WithDescription("Record your own session as holding a role on a task. Returns the rules for your role. "+
			"Refused if another session holds the role, which only the user can release. "+
			"Exception: a coder or doctor role moves to you if claude no longer lists its session and it was registered in your directory."),
		mcp.WithNumber("taskId", mcp.Required(), mcp.Description("The ID of the task")),
		mcp.WithString("role", mcp.Required(), mcp.Description("Your role: one of "+types.JoinRoles(types.Roles))),
	), registerSessionHandler(store, grantor, caller))

	s.AddTool(mcp.NewTool("find_crew",
		mcp.WithDescription("List the sessions on a task. Message one by its sessionName."),
		mcp.WithNumber("taskId", mcp.Required(), mcp.Description("The ID of the task")),
	), findCrewHandler(store))
}

func registerSessionHandler(store *db.SessionStore, grantor grantor, caller callerSession) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := request.RequireFloat("taskId")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		role, err := request.RequireString("role")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if caller.id == "" {
			return mcp.NewToolResultError("cannot identify your session: CLAUDE_CODE_SESSION_ID is not set"), nil
		}

		session, takenOver, err := registerSession(ctx, store, types.TaskID(taskID), types.Role(role), caller)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		crew, err := store.List(session.TaskID)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		diagnosing := slices.ContainsFunc(crew, func(s types.Session) bool { return s.Role == types.RoleDoctor })
		rules, err := crewPrompt(session.Role, diagnosing)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		// A doctor is told what its checker gets.
		asRole := session.Role
		if asRole == types.RoleDoctor {
			asRole = types.RoleReviewer
		}
		given, err := grantor.forTask(session.TaskID, asRole, caller.cwd)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if session.Role == types.RoleDoctor {
			rules += "\n" + given.sandboxSummary()
			given.commands, err = grantor.doctorCommands(session.TaskID, caller.cwd)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
		}
		if len(given.commands) > 0 {
			// A diagnostic checker's rules say what a blocked command means.
			section, err := commandsPrompt(session.Role, given.commands, given.sandbox.Enabled && !diagnosing)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			rules += "\n" + section
		}
		if given.note != "" {
			rules += "\n" + given.note
		}
		if given.withheld != "" {
			rules += "\n" + given.withheld
		}

		registered := fmt.Sprintf("Registered as %s of task %d.", session.Role, session.TaskID)
		if takenOver {
			registered += " You took the role over from a session claude no longer lists: tell the user."
		}
		return mcp.NewToolResultText(fmt.Sprintf(
			"%s\n\n%s",
			registered, rules)), nil
	}
}

// registerSession registers the caller, taking over a lead role whose session is
// gone.
func registerSession(ctx context.Context, store *db.SessionStore, taskID types.TaskID, role types.Role, caller callerSession) (session *types.Session, takenOver bool, err error) {
	session, err = store.Register(taskID, role, caller.id, caller.cwd)
	var held *db.RoleHeldError
	if !errors.As(err, &held) || !slices.Contains(types.LeadRoles, held.Role) {
		return session, false, err
	}
	gone, listErr := isGone(ctx, held.Holder, caller.id)
	if listErr != nil {
		return nil, false, fmt.Errorf("%w (could not check whether that session is gone: %w)", err, listErr)
	}
	if !gone {
		return nil, false, err
	}
	session, err = store.TakeOver(taskID, held.Role, held.Holder, caller.id, caller.cwd)
	return session, err == nil, err
}

// isGone reports whether claude lists caller but not holder, running or stopped.
// A listing without the caller shows nothing about the holder, so then it does
// not count as gone.
func isGone(ctx context.Context, holder, caller types.SessionID) (bool, error) {
	var sessions sessionList
	self, err := sessions.find(ctx, byID(caller))
	if err != nil || self == nil {
		return false, err
	}
	old, err := sessions.find(ctx, byID(holder))
	return err == nil && old == nil, err
}

// useCurrentNames replaces each recorded name with the title its running session
// has, which is what reaches a session the user started. A title that may not
// mean that session alone, or holds a session ID, is not used.
func useCurrentNames(ctx context.Context, crew []types.Session) {
	var sessions sessionList
	recorded := make(map[string]bool, len(crew))
	for _, member := range crew {
		recorded[member.SessionName] = true
	}
	for i, member := range crew {
		self, err := sessions.running(ctx, byID(member.SessionID))
		// A failed listing still leaves the recorded names, so it is not an error.
		if err != nil {
			return
		}
		if self == nil {
			continue
		}
		title := self.Name
		if title == "" || uuidPattern.MatchString(title) || (recorded[title] && title != member.SessionName) {
			continue
		}
		shared := slices.ContainsFunc(sessions.sessions, func(s claudeSession) bool {
			return s.PID != 0 && s.Name == title && s.SessionID != member.SessionID
		})
		if !shared {
			crew[i].SessionName = title
		}
	}
}

func findCrewHandler(store *db.SessionStore) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := request.RequireFloat("taskId")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		crew, err := store.List(types.TaskID(taskID))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if len(crew) == 0 {
			return mcp.NewToolResultText("No sessions registered for this task."), nil
		}
		useCurrentNames(ctx, crew)

		out, err := json.MarshalIndent(crew, "", "  ")
		if err != nil {
			return nil, fmt.Errorf("failed to encode sessions: %w", err)
		}
		return mcp.NewToolResultText(string(out)), nil
	}
}
