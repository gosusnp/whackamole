// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func addPlanTools(s *server.MCPServer, store *db.PlanStore, caller callerSession) {
	s.AddTool(mcp.NewTool("set_steps",
		mcp.WithDescription("Set the high-level steps of a task's plan and who is to review it, shown to the user. "+
			"Replaces every step that is not done and every reviewer not yet asked: done steps are kept, so do not list them again. "+
			"The first step not done is marked doing. "+
			"Returns the numbered steps. Only for the registered coder of the task."),
		mcp.WithNumber("taskId", mcp.Required(), mcp.Description("The ID of the task")),
		mcp.WithArray("steps", mcp.Required(), mcp.WithStringItems(), mcp.Description(fmt.Sprintf(
			"Short step titles, in order (at most %d characters each, %d per task)", db.MaxPlanLine, db.MaxSteps))),
		mcp.WithArray("reviewers", mcp.Required(), mcp.WithStringItems(),
			mcp.Description("Every role expected to review: any of "+types.JoinRoles(types.CheckerRoles))),
	), setStepsHandler(store, caller))

	s.AddTool(mcp.NewTool("update_step",
		mcp.WithDescription("Set the status of one step of a task's plan. Marking one done starts the next. "+
			"Returns the numbered steps. Only for the registered coder of the task."),
		mcp.WithNumber("taskId", mcp.Required(), mcp.Description("The ID of the task")),
		mcp.WithNumber("step", mcp.Required(), mcp.Description("The step's number, as listed")),
		mcp.WithString("status", mcp.Required(), mcp.Description("todo, doing or done")),
	), updateStepHandler(store, caller))

	s.AddTool(mcp.NewTool("report_done",
		mcp.WithDescription("Checkers only: record that your review of the work is finished (not for advice on a plan). "+
			"Sends no message and approves nothing."),
		mcp.WithNumber("taskId", mcp.Required(), mcp.Description("The ID of the task")),
	), reportDoneHandler(store, caller))
}

func setStepsHandler(store *db.PlanStore, caller callerSession) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := request.RequireFloat("taskId")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		titles, err := request.RequireStringSlice("steps")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		reviewers, err := request.RequireStringSlice("reviewers")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		steps, err := store.SetSteps(types.TaskID(taskID), caller.id, titles, reviewers)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(formatSteps(steps)), nil
	}
}

func updateStepHandler(store *db.PlanStore, caller callerSession) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := request.RequireFloat("taskId")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		number, err := request.RequireFloat("step")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if number != math.Trunc(number) {
			return mcp.NewToolResultError("step must be a whole number"), nil
		}
		status, err := request.RequireString("status")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		steps, err := store.SetStepStatus(types.TaskID(taskID), caller.id, int(number), status)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(formatSteps(steps)), nil
	}
}

func reportDoneHandler(store *db.PlanStore, caller callerSession) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := request.RequireFloat("taskId")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		changed, err := store.ReportDone(types.TaskID(taskID), caller.id)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if !changed {
			return mcp.NewToolResultText("No review was waiting to be recorded. Send the coder your result as usual."), nil
		}
		return mcp.NewToolResultText("Recorded your review as done. Send the coder your result, if you have not."), nil
	}
}

func formatSteps(steps []types.Step) string {
	if len(steps) == 0 {
		return "No steps."
	}
	var b strings.Builder
	for _, s := range steps {
		fmt.Fprintf(&b, "%d. [%s] %s\n", s.Number, s.Status, s.Title)
	}
	return b.String()
}

// formatPlan is the part of a task's details that shows its plan.
func formatPlan(t *types.Task) string {
	var b strings.Builder
	if len(t.Steps) > 0 {
		b.WriteString("Steps:\n" + formatSteps(t.Steps))
	}
	if len(t.Agents) > 0 {
		b.WriteString("Agents:\n")
		for _, a := range t.Agents {
			var parts []string
			if a.Topic != "" {
				parts = append(parts, "consulted: "+a.Topic)
			}
			if a.Review != "" {
				parts = append(parts, "review: "+string(a.Review))
			}
			fmt.Fprintf(&b, "  %s: %s\n", a.Role, strings.Join(parts, "; "))
		}
	}
	return b.String()
}

// openStepsWarning reminds the coder of the steps left when a task goes to
// review. Unlike a rule, it survives compaction.
func openStepsWarning(t *types.Task) string {
	var open []string
	for _, s := range t.Steps {
		if s.Status != types.StepStatusDone {
			open = append(open, fmt.Sprint(s.Number))
		}
	}
	if len(open) == 0 {
		return ""
	}
	return fmt.Sprintf(" Steps not done: %s. Mark done only what you finished (update_step); drop what is no longer "+
		"planned with set_steps, which takes the steps still to do (none: []). Pass the reviewers again to keep them.", strings.Join(open, ", "))
}

// openReviewsWarning reminds the coder of the reviews not reported done when a
// task goes to review. Calling report_done rests on the checker's rules alone.
func openReviewsWarning(t *types.Task) string {
	var open []types.Role
	for _, a := range t.Agents {
		if a.Review == types.ReviewAsked {
			open = append(open, a.Role)
		}
	}
	if len(open) == 0 {
		return ""
	}
	return fmt.Sprintf(" Reviews not reported done: %s. Ask a role that has sent you its result to call report_done. "+
		"For one that has not, set the task back to inProgress and wait, and tell the user if it does not reply.", types.JoinRoles(open))
}
