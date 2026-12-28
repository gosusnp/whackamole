// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"encoding/json"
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
			"Refused if another session holds the role: only the user can release it."),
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

		session, err := store.Register(types.TaskID(taskID), types.Role(role), caller.id, caller.cwd)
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

		return mcp.NewToolResultText(fmt.Sprintf(
			"Registered as %s of task %d. Others will message you as %q; if your session has another name, tell the user.\n\n%s",
			session.Role, session.TaskID, session.SessionName, rules)), nil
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

		out, err := json.MarshalIndent(crew, "", "  ")
		if err != nil {
			return nil, fmt.Errorf("failed to encode sessions: %w", err)
		}
		return mcp.NewToolResultText(string(out)), nil
	}
}
