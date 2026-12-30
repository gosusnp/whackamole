// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package db

import (
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/gosusnp/whackamole/internal/types"
)

type TaskStore struct {
	db *sql.DB
}

func NewTaskStore(db *sql.DB) *TaskStore {
	return &TaskStore{db: db}
}

func (s *TaskStore) Create(projectID types.ProjectID, name, description string, taskType types.TaskType, status types.TaskStatus) (*types.Task, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, invalidf("task name cannot be empty")
	}
	name, description = storedLine(name), storedText(description)

	if taskType == "" {
		taskType = types.TaskTypeFeat
	} else {
		t, err := types.ParseTaskType(string(taskType))
		if err != nil {
			return nil, invalid(err)
		}
		taskType = t
	}

	if status == "" {
		status = types.TaskStatusNotStarted
	} else {
		st, err := types.ParseTaskStatus(string(status))
		if err != nil {
			return nil, invalid(err)
		}
		status = st
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.Exec("INSERT INTO tasks (project_id, name, description, type, status) VALUES (?, ?, ?, ?, ?)",
		projectID, name, description, taskType, status)
	if err != nil {
		return nil, constraintError(fmt.Errorf("failed to create task: %w", err))
	}

	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("failed to get last insert id: %w", err)
	}

	if err := addHistoryTx(tx, "task", id, int64(projectID), "create"); err != nil {
		return nil, fmt.Errorf("failed to add history: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return s.Get(types.TaskID(id))
}

func (s *TaskStore) Get(id types.TaskID) (*types.Task, error) {
	var t types.Task
	err := s.db.QueryRow("SELECT id, project_id, name, description, type, status, created_at, updated_at FROM tasks WHERE id = ?", id).
		Scan(&t.ID, &t.ProjectID, &t.Name, &t.Description, &t.Type, &t.Status, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, notFoundf("task not found: %d", id)
		}
		return nil, fmt.Errorf("failed to get task: %w", err)
	}
	tasks := []types.Task{t}
	if err := loadPlans(s.db, tasks, "task_id = ?", id); err != nil {
		return nil, err
	}
	return &tasks[0], nil
}

func (s *TaskStore) ListByProject(projectID types.ProjectID, includeAll bool) ([]types.Task, error) {
	query := "SELECT id, project_id, name, description, type, status, created_at, updated_at FROM tasks WHERE project_id = ?"
	args := []interface{}{projectID}

	if !includeAll {
		query += " AND status NOT IN (?, ?)"
		args = append(args, types.TaskStatusCompleted, types.TaskStatusClosed)
	}

	query += " ORDER BY created_at DESC"

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list tasks: %w", err)
	}
	defer rows.Close()

	var tasks []types.Task
	for rows.Next() {
		var t types.Task
		if err := rows.Scan(&t.ID, &t.ProjectID, &t.Name, &t.Description, &t.Type, &t.Status, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan task: %w", err)
		}
		tasks = append(tasks, t)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error during row iteration: %w", err)
	}
	rows.Close() // the one connection is needed for the plans

	if err := loadPlans(s.db, tasks, "task_id IN (SELECT id FROM tasks WHERE project_id = ?)", projectID); err != nil {
		return nil, err
	}

	return tasks, nil
}

func (s *TaskStore) Update(id types.TaskID, name, description string, taskType types.TaskType, status types.TaskStatus) (*types.Task, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, invalidf("task name cannot be empty")
	}
	name, description = storedLine(name), storedText(description)

	var err error
	taskType, err = types.ParseTaskType(string(taskType))
	if err != nil {
		return nil, invalid(err)
	}

	status, err = types.ParseTaskStatus(string(status))
	if err != nil {
		return nil, invalid(err)
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var projectID int64
	err = tx.QueryRow("SELECT project_id FROM tasks WHERE id = ?", id).Scan(&projectID)
	if err == sql.ErrNoRows {
		return nil, notFoundf("task not found: %d", id)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get project id: %w", err)
	}

	_, err = tx.Exec("UPDATE tasks SET name = ?, description = ?, type = ?, status = ? WHERE id = ?",
		name, description, taskType, status, id)
	if err != nil {
		return nil, fmt.Errorf("failed to update task: %w", err)
	}

	if err := addHistoryTx(tx, "task", int64(id), projectID, "update"); err != nil {
		return nil, fmt.Errorf("failed to add history: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return s.Get(id)
}

func (s *TaskStore) Patch(id types.TaskID, updates map[string]interface{}) (*types.Task, error) {
	return s.patch(id, updates, nil)
}

// patch is Patch with an optional check, run in the write's transaction, that
// can refuse it.
func (s *TaskStore) patch(id types.TaskID, updates map[string]any, check func(*sql.Tx) error) (*types.Task, error) {
	if len(updates) == 0 {
		return s.Get(id)
	}

	var setClauses []string
	var args []interface{}

	// Sorted so that the error reported for several invalid fields is stable.
	for _, k := range slices.Sorted(maps.Keys(updates)) {
		v := updates[k]
		switch k {
		case "name":
			name, ok := v.(string)
			if !ok {
				return nil, invalidf("invalid name type")
			}
			name = strings.TrimSpace(name)
			if name == "" {
				return nil, invalidf("task name cannot be empty")
			}
			setClauses = append(setClauses, "name = ?")
			args = append(args, storedLine(name))
		case "description":
			description, ok := v.(string)
			if !ok {
				return nil, invalidf("invalid description type")
			}
			setClauses = append(setClauses, "description = ?")
			args = append(args, storedText(description))
		case "type":
			var taskType types.TaskType
			var err error
			// Support string for JSON unmarshaling
			if sVal, ok := v.(string); ok {
				taskType, err = types.ParseTaskType(sVal)
			} else if tVal, ok := v.(types.TaskType); ok {
				taskType, err = types.ParseTaskType(string(tVal))
			} else {
				return nil, invalidf("invalid type type")
			}
			if err != nil {
				return nil, invalid(err)
			}
			setClauses = append(setClauses, "type = ?")
			args = append(args, taskType)
		case "status":
			var status types.TaskStatus
			var err error
			// Support string for JSON unmarshaling
			if sVal, ok := v.(string); ok {
				status, err = types.ParseTaskStatus(sVal)
			} else if stVal, ok := v.(types.TaskStatus); ok {
				status, err = types.ParseTaskStatus(string(stVal))
			} else {
				return nil, invalidf("invalid status type")
			}
			if err != nil {
				return nil, invalid(err)
			}
			setClauses = append(setClauses, "status = ?")
			args = append(args, status)
		default:
			return nil, invalidf("unknown field: %s", k)
		}
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var projectID int64
	err = tx.QueryRow("SELECT project_id FROM tasks WHERE id = ?", id).Scan(&projectID)
	if err == sql.ErrNoRows {
		return nil, notFoundf("task not found: %d", id)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get project id: %w", err)
	}

	if check != nil {
		if err := check(tx); err != nil {
			return nil, err
		}
	}

	query := fmt.Sprintf("UPDATE tasks SET %s WHERE id = ?", strings.Join(setClauses, ", "))
	args = append(args, id)

	_, err = tx.Exec(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to patch task: %w", err)
	}

	if err := addHistoryTx(tx, "task", int64(id), projectID, "update"); err != nil {
		return nil, fmt.Errorf("failed to add history: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return s.Get(id)
}

func (s *TaskStore) Delete(id types.TaskID) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var projectID int64
	err = tx.QueryRow("SELECT project_id FROM tasks WHERE id = ?", id).Scan(&projectID)
	if err != nil {
		// Delete is idempotent: a missing task is not an error.
		if err == sql.ErrNoRows {
			return nil
		}
		return fmt.Errorf("failed to get project id: %w", err)
	}

	var unclosed int
	err = tx.QueryRow("SELECT COUNT(*) FROM findings WHERE task_id = ? AND state != ?",
		id, types.FindingStateClosed).Scan(&unclosed)
	if err != nil {
		return fmt.Errorf("failed to count findings: %w", err)
	}
	if unclosed > 0 {
		return conflictf("cannot delete task %d: %d finding(s) not closed", id, unclosed)
	}

	_, err = tx.Exec("DELETE FROM tasks WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("failed to delete task: %w", err)
	}

	if err := addHistoryTx(tx, "task", int64(id), projectID, "delete"); err != nil {
		return fmt.Errorf("failed to add history: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

func (s *TaskStore) DeleteCompleted(projectID types.ProjectID) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Find all completed or closed tasks, keeping those with unclosed findings
	rows, err := tx.Query(`SELECT id FROM tasks WHERE project_id = ? AND status IN (?, ?)
		AND NOT EXISTS (SELECT 1 FROM findings WHERE findings.task_id = tasks.id AND findings.state != ?)`,
		projectID, types.TaskStatusCompleted, types.TaskStatusClosed, types.FindingStateClosed)
	if err != nil {
		return fmt.Errorf("failed to find completed tasks: %w", err)
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return fmt.Errorf("failed to scan task id: %w", err)
		}
		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		return fmt.Errorf("failed to iterate task ids: %w", err)
	}

	rows.Close() // explicit close before DELETE exec

	if len(ids) == 0 {
		return nil
	}

	for _, id := range ids {
		if _, err := tx.Exec("DELETE FROM tasks WHERE id = ?", id); err != nil {
			return fmt.Errorf("failed to delete task %d: %w", id, err)
		}
		if err := addHistoryTx(tx, "task", id, int64(projectID), "delete"); err != nil {
			return fmt.Errorf("failed to add history for task %d: %w", id, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}
