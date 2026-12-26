// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package db

import (
	"fmt"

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

// PatchByAgent is Patch for an agent, which cannot finish a task with it.
// Reopening one is allowed.
func (s *TaskStore) PatchByAgent(id types.TaskID, updates map[string]any) (*types.Task, error) {
	if v, ok := updates["status"]; ok {
		if finished, ok := finishedStatus(fmt.Sprint(v)); ok {
			return nil, fmt.Errorf("cannot set status %s: use close_task, and only when the user asks you to. "+
				"Nothing was changed", finished)
		}
	}
	return s.Patch(id, updates)
}

// CloseByAgent marks a task completed or closed.
func (s *TaskStore) CloseByAgent(id types.TaskID, status types.TaskStatus) (*types.Task, error) {
	parsed, err := types.ParseTaskStatus(string(status))
	if err != nil {
		return nil, err
	}
	if !isFinished(parsed) {
		return nil, fmt.Errorf("close_task sets only completed or closed, not %s: use update_task. Nothing was changed", parsed)
	}
	return s.Patch(id, map[string]any{"status": parsed})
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
