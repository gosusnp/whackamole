// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package db

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/gosusnp/whackamole/internal/types"
)

// Agents finish a task only through CloseByAgent, whose tool asks the user
// first: finished tasks are deleted for good by DeleteCompleted.

// CreateByAgent is Create for an agent, which cannot create a finished task.
func (s *TaskStore) CreateByAgent(projectID types.ProjectID, name, description string, taskType types.TaskType, status types.TaskStatus) (*types.Task, error) {
	if finished, ok := finishedStatus(string(status)); ok {
		return nil, fmt.Errorf("cannot create a %s task, so none was created. "+
			"Add it without that status; use close_task only if the user asks you to", finished)
	}
	return s.Create(projectID, name, description, taskType, status)
}

// PatchByAgent is Patch for an agent, which cannot finish a task with it, nor
// move one to review with unsettled findings. Reopening one is allowed.
func (s *TaskStore) PatchByAgent(id types.TaskID, updates map[string]any) (*types.Task, error) {
	if v, ok := updates["status"]; ok {
		if finished, ok := finishedStatus(fmt.Sprint(v)); ok {
			return nil, fmt.Errorf("cannot set status %s: use close_task, and only when the user asks you to. "+
				"Nothing was changed", finished)
		}
		if parsed, err := types.ParseTaskStatus(fmt.Sprint(v)); err == nil && parsed == types.TaskStatusReview {
			return s.patch(id, updates, checkSettled(id, parsed))
		}
	}
	return s.Patch(id, updates)
}

// CloseByAgent marks a task completed or closed. Only completed needs settled
// findings: closed abandons the work.
func (s *TaskStore) CloseByAgent(id types.TaskID, status types.TaskStatus) (*types.Task, error) {
	parsed, err := types.ParseTaskStatus(string(status))
	if err != nil {
		return nil, err
	}
	if !isFinished(parsed) {
		return nil, fmt.Errorf("close_task sets only completed or closed, not %s: use update_task. Nothing was changed", parsed)
	}
	var check func(*sql.Tx) error
	if parsed == types.TaskStatusCompleted {
		check = checkSettled(id, parsed)
	}
	return s.patch(id, map[string]any{"status": parsed}, check)
}

// checkSettled refuses status while a finding is neither closed nor waiting on
// the user.
func checkSettled(id types.TaskID, status types.TaskStatus) func(*sql.Tx) error {
	return func(tx *sql.Tx) error {
		rows, err := tx.Query("SELECT kind, seq FROM findings WHERE task_id = ? AND state != ? AND NOT "+
			needsUserSQL+" ORDER BY rowid", id, types.FindingStateClosed)
		if err != nil {
			return fmt.Errorf("failed to check findings: %w", err)
		}
		defer rows.Close()

		var unsettled []string
		for rows.Next() {
			var kind types.FindingKind
			var seq int
			if err := rows.Scan(&kind, &seq); err != nil {
				return fmt.Errorf("failed to scan finding: %w", err)
			}
			unsettled = append(unsettled, string(kind.ID(seq)))
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("failed to check findings: %w", err)
		}
		if len(unsettled) > 0 {
			return conflictf("cannot set status %s: finding(s) %s not closed. Each must be closed by its owner "+
				"or be waiting on the user. Do not set the task to closed to get past this. "+
				"If the user asked for this status, tell them they can set it in the web UI or CLI. Nothing was changed",
				status, strings.Join(unsettled, ", "))
		}
		return nil
	}
}

// finishedStatus reports whether status, in any spelling, finishes a task. An
// empty or invalid one is left for the write to handle.
func finishedStatus(status string) (types.TaskStatus, bool) {
	parsed, err := types.ParseTaskStatus(status)
	return parsed, err == nil && isFinished(parsed)
}

func isFinished(status types.TaskStatus) bool {
	return status == types.TaskStatusCompleted || status == types.TaskStatusClosed
}
