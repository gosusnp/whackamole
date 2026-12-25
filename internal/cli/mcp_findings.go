// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func addFindingTools(s *server.MCPServer, store *db.FindingStore, caller callerSession) {
	s.AddTool(mcp.NewTool("add_finding",
		mcp.WithDescription("Record a review finding on a task (checking roles only). Returns its ID. Record it before messaging anyone about it. "+
			"Needs your session registered for your role with register_session."),
		mcp.WithNumber("taskId", mcp.Required(), mcp.Description("The ID of the task")),
		mcp.WithString("role", mcp.Required(), mcp.Description("Your role (reviewer, ux, security, architect or prompt)")),
		mcp.WithString("kind", mcp.Required(), mcp.Description("blocker, suggestion, nit or question")),
		mcp.WithString("where", mcp.Description("File and symbol (not line numbers, which move). Leave out if the finding has none.")),
		mcp.WithString("what", mcp.Required(), mcp.Description("The problem, why it matters and a suggested fix")),
		mcp.WithBoolean("fromUser", mcp.Description("Set when the finding comes from the user's feedback")),
	), addFindingHandler(store, caller))

	s.AddTool(mcp.NewTool("list_findings",
		mcp.WithDescription("List the review findings of a task with every field"),
		mcp.WithNumber("taskId", mcp.Required(), mcp.Description("The ID of the task")),
		mcp.WithString("state", mcp.Description("Only this state: open, fixed, declined or closed")),
		mcp.WithString("role", mcp.Description("Only findings owned by this role")),
		mcp.WithBoolean("needsUser", mcp.Description("true: only findings with an unanswered question for the user")),
	), listFindingsHandler(store))

	s.AddTool(mcp.NewTool("update_finding",
		mcp.WithDescription("Change a finding's state, add a note, ask the user or record their answer. "+
			"Assignee (the coder): open to fixed, or to declined with a note. "+
			"Owner: close it, reopen it with a note, ask the user or record their answer; closing an open finding withdraws it and needs a note. "+
			"Every change needs your session registered for your role with register_session. "+
			"Applies completely or not at all."),
		mcp.WithNumber("taskId", mcp.Required(), mcp.Description("The ID of the task")),
		mcp.WithString("id", mcp.Required(), mcp.Description("The finding ID, such as B1")),
		mcp.WithString("role", mcp.Required(), mcp.Description("Your role (coder, reviewer, ux, security, architect or prompt)")),
		mcp.WithString("state", mcp.Description("open, fixed, declined or closed")),
		mcp.WithString("note", mcp.Description("Your reason or comment; replaces your previous note")),
		mcp.WithString("userQuestion", mcp.Description("A question for the user (owner only)")),
		mcp.WithString("userAnswer", mcp.Description("The user's answer, in their words (owner only). Never another agent's.")),
	), updateFindingHandler(store, caller))
}

func addFindingHandler(store *db.FindingStore, caller callerSession) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := request.RequireFloat("taskId")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		required := map[string]string{}
		for _, name := range []string{"role", "kind", "what"} {
			if required[name], err = request.RequireString(name); err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
		}

		f, err := store.Add(types.TaskID(taskID), db.NewFinding{
			SessionID: caller.id,
			Role:      types.Role(required["role"]),
			Kind:      types.FindingKind(required["kind"]),
			Location:  request.GetString("where", ""),
			What:      required["what"],
			FromUser:  request.GetBool("fromUser", false),
		})
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf("Finding %s added to task %d.", f.ID, f.TaskID)), nil
	}
}

func listFindingsHandler(store *db.FindingStore) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := request.RequireFloat("taskId")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		filter := db.FindingFilter{
			State: types.FindingState(request.GetString("state", "")),
			Role:  types.Role(request.GetString("role", "")),
		}
		if _, ok := request.GetArguments()["needsUser"]; ok {
			needsUser, err := request.RequireBool("needsUser")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			filter.NeedsUser = &needsUser
		}

		findings, err := store.List(types.TaskID(taskID), filter)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if len(findings) == 0 {
			return mcp.NewToolResultText("No matching findings."), nil
		}

		out, err := json.MarshalIndent(findings, "", "  ")
		if err != nil {
			return nil, fmt.Errorf("failed to encode findings: %w", err)
		}
		return mcp.NewToolResultText(string(out)), nil
	}
}

func updateFindingHandler(store *db.FindingStore, caller callerSession) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := request.RequireFloat("taskId")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		id, err := request.RequireString("id")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		role, err := request.RequireString("role")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		f, err := store.Update(types.TaskID(taskID), types.FindingID(id), db.FindingUpdate{
			Role:         types.Role(role),
			State:        types.FindingState(request.GetString("state", "")),
			Note:         request.GetString("note", ""),
			UserQuestion: request.GetString("userQuestion", ""),
			UserAnswer:   request.GetString("userAnswer", ""),
			SessionID:    caller.id,
		})
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf("Finding %s updated: %s.", f.ID, f.State)), nil
	}
}
