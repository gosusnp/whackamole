// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package db

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gosusnp/whackamole/internal/types"
)

const (
	MaxSteps    = 10  // per task, done ones included
	MaxPlanLine = 100 // runes in a step title or a topic
)

// PlanStore holds the plan of a task: its steps, and which roles were consulted
// or are to review. It gates nothing: it is for the user to follow the work.
type PlanStore struct {
	db      *sql.DB
	history *HistoryStore
}

func NewPlanStore(db *sql.DB, history *HistoryStore) *PlanStore {
	return &PlanStore{db: db, history: history}
}

// planLine checks text that is shown on one line, to agents too: a line break
// or a hidden character could make it pass for something else.
func planLine(what, text string) (string, error) {
	text = strings.TrimSpace(text)
	switch {
	case text == "":
		return "", fmt.Errorf("%s cannot be empty", what)
	case !utf8.ValidString(text) || strings.ContainsFunc(text, func(r rune) bool {
		return unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp)
	}):
		return "", fmt.Errorf("%s must be one line of plain text", what)
	case utf8.RuneCountInString(text) > MaxPlanLine:
		return "", fmt.Errorf("%s is longer than %d characters", what, MaxPlanLine)
	}
	return text, nil
}

// CheckConsultation checks why a role is brought in, before anything is started.
// It returns the topic to record, which only advice has.
func CheckConsultation(purpose, topic string) (types.Purpose, string, error) {
	p, err := types.ParsePurpose(purpose)
	if err != nil {
		return "", "", err
	}
	if p != types.PurposeAdvice {
		return p, "", nil
	}
	topic, err = planLine("topic", topic)
	if err != nil {
		return "", "", fmt.Errorf("advice needs a topic: %w", err)
	}
	return p, topic, nil
}

// SetSteps replaces the steps that are not done, and the reviews still expected.
// Only the task's coder may.
func (s *PlanStore) SetSteps(taskID types.TaskID, caller types.SessionID, titles, reviewers []string) ([]types.Step, error) {
	clean := make([]string, len(titles))
	for i, title := range titles {
		var err error
		if clean[i], err = planLine("step title", title); err != nil {
			return nil, err
		}
	}
	roles := make([]types.Role, len(reviewers))
	for i, r := range reviewers {
		role, err := types.ParseRole(r)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(types.CheckerRoles, role) {
			return nil, fmt.Errorf("the %s cannot be a reviewer", role)
		}
		roles[i] = role
	}

	err := s.write(taskID, func(tx *sql.Tx) error {
		if err := checkRegistered(tx, taskID, types.RoleCoder, caller); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM task_steps WHERE task_id = ? AND status != ?", taskID, types.StepStatusDone); err != nil {
			return fmt.Errorf("failed to replace steps: %w", err)
		}
		var done, last int
		if err := tx.QueryRow("SELECT COUNT(*), COALESCE(MAX(seq), 0) FROM task_steps WHERE task_id = ?", taskID).Scan(&done, &last); err != nil {
			return fmt.Errorf("failed to count steps: %w", err)
		}
		if done+len(clean) > MaxSteps {
			return fmt.Errorf("a task has at most %d steps, and %d are done: keep them high-level", MaxSteps, done)
		}
		for i, title := range clean {
			if _, err := tx.Exec("INSERT INTO task_steps (task_id, seq, title, status) VALUES (?, ?, ?, ?)",
				taskID, last+i+1, title, types.StepStatusTodo); err != nil {
				return fmt.Errorf("failed to add step: %w", err)
			}
		}

		if err := startNextStep(tx, taskID); err != nil {
			return err
		}

		if _, err := tx.Exec("UPDATE task_agents SET review = '' WHERE task_id = ? AND review = ?", taskID, types.ReviewExpected); err != nil {
			return fmt.Errorf("failed to replace reviewers: %w", err)
		}
		for _, role := range roles {
			// A review already asked or done stays as it is.
			if _, err := tx.Exec(`INSERT INTO task_agents (task_id, role, review) VALUES (?, ?, ?)
				ON CONFLICT (task_id, role) DO UPDATE SET review = excluded.review WHERE review = ''`,
				taskID, role, types.ReviewExpected); err != nil {
				return fmt.Errorf("failed to add reviewer: %w", err)
			}
		}
		if _, err := tx.Exec("DELETE FROM task_agents WHERE task_id = ? AND topic = '' AND review = ''", taskID); err != nil {
			return fmt.Errorf("failed to drop reviewers: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return listSteps(s.db, taskID)
}

// SetStepStatus changes one step. Finishing one starts the next. Only the task's coder may.
func (s *PlanStore) SetStepStatus(taskID types.TaskID, caller types.SessionID, number int, status string) ([]types.Step, error) {
	st, err := types.ParseStepStatus(status)
	if err != nil {
		return nil, err
	}

	err = s.write(taskID, func(tx *sql.Tx) error {
		if err := checkRegistered(tx, taskID, types.RoleCoder, caller); err != nil {
			return err
		}
		res, err := tx.Exec("UPDATE task_steps SET status = ? WHERE task_id = ? AND seq = ?", st, taskID, number)
		if err != nil {
			return fmt.Errorf("failed to update step: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil {
			return fmt.Errorf("failed to update step: %w", err)
		} else if n == 0 {
			return fmt.Errorf("task %d has no step %d", taskID, number)
		}
		if st != types.StepStatusDone {
			return nil
		}
		return startNextStep(tx, taskID)
	})
	if err != nil {
		return nil, err
	}
	return listSteps(s.db, taskID)
}

// RecordOpened notes why open_crew reached role. Only the task's coder may.
func (s *PlanStore) RecordOpened(taskID types.TaskID, caller types.SessionID, role types.Role, purpose types.Purpose, topic string) error {
	purpose, topic, err := CheckConsultation(string(purpose), topic)
	if err != nil {
		return err
	}
	if !slices.Contains(types.CheckerRoles, role) {
		return fmt.Errorf("the %s cannot be consulted or review", role)
	}
	column, value := "review", string(types.ReviewAsked)
	if purpose == types.PurposeAdvice {
		column, value = "topic", topic
	}
	return s.write(taskID, func(tx *sql.Tx) error {
		if err := checkRegistered(tx, taskID, types.RoleCoder, caller); err != nil {
			return err
		}
		if _, err := tx.Exec("INSERT INTO task_agents (task_id, role, "+column+") VALUES (?, ?, ?) "+
			"ON CONFLICT (task_id, role) DO UPDATE SET "+column+" = excluded."+column,
			taskID, role, value); err != nil {
			return fmt.Errorf("failed to record the %s: %w", role, err)
		}
		return nil
	})
}

// ReportDone records that the caller finished the review it was asked for. The
// role is the caller's own, so that no one can report for another. It returns
// false, and no error, if no review was waiting.
func (s *PlanStore) ReportDone(taskID types.TaskID, caller types.SessionID) (bool, error) {
	var changed bool
	err := s.write(taskID, func(tx *sql.Tx) error {
		var role types.Role
		err := tx.QueryRow("SELECT role FROM sessions WHERE task_id = ? AND session_id = ?", taskID, caller).Scan(&role)
		if err == sql.ErrNoRows {
			return fmt.Errorf("this session has no role on task %d: call register_session first", taskID)
		}
		if err != nil {
			return fmt.Errorf("failed to get session: %w", err)
		}
		if slices.Contains(types.LeadRoles, role) {
			return fmt.Errorf("only an advisor or reviewer reports a review: to mark your own progress, use update_step")
		}
		res, err := tx.Exec("UPDATE task_agents SET review = ? WHERE task_id = ? AND role = ? AND review = ?",
			types.ReviewDone, taskID, role, types.ReviewAsked)
		if err != nil {
			return fmt.Errorf("failed to record the review: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("failed to record the review: %w", err)
		}
		changed = n > 0
		return nil
	})
	return changed, err
}

// write runs change in a transaction and adds it to the change feed, under its
// own object type so that the UI does not report it as a task change.
func (s *PlanStore) write(taskID types.TaskID, change func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var projectID int64
	err = tx.QueryRow("SELECT project_id FROM tasks WHERE id = ?", taskID).Scan(&projectID)
	if err == sql.ErrNoRows {
		return notFoundf("task not found: %d", taskID)
	}
	if err != nil {
		return fmt.Errorf("failed to get project of task: %w", err)
	}
	if err := change(tx); err != nil {
		return err
	}
	if err := s.history.AddUpdateTx(tx, "plan", int64(taskID), projectID, "update"); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}
	return nil
}

// startNextStep starts the first step still to do, unless one is under way.
func startNextStep(tx *sql.Tx, taskID types.TaskID) error {
	if _, err := tx.Exec(`UPDATE task_steps SET status = ?1 WHERE task_id = ?2
		AND seq = (SELECT MIN(seq) FROM task_steps WHERE task_id = ?2 AND status = ?3)
		AND NOT EXISTS (SELECT 1 FROM task_steps WHERE task_id = ?2 AND status = ?1)`,
		types.StepStatusDoing, taskID, types.StepStatusTodo); err != nil {
		return fmt.Errorf("failed to start the next step: %w", err)
	}
	return nil
}

func listSteps(db *sql.DB, taskID types.TaskID) ([]types.Step, error) {
	tasks := []types.Task{{ID: taskID}}
	if err := loadPlans(db, tasks, "task_id = ?", taskID); err != nil {
		return nil, err
	}
	return tasks[0].Steps, nil
}

// loadPlans fills the steps and agents of tasks from the rows matching where.
// Rows of other tasks are skipped.
func loadPlans(db *sql.DB, tasks []types.Task, where string, arg any) error {
	byID := make(map[types.TaskID]*types.Task, len(tasks))
	for i := range tasks {
		byID[tasks[i].ID] = &tasks[i]
	}

	err := queryEach(db, "SELECT task_id, seq, title, status FROM task_steps WHERE "+where+" ORDER BY task_id, seq", arg,
		func(row rowScanner) error {
			var id types.TaskID
			var step types.Step
			if err := row.Scan(&id, &step.Number, &step.Title, &step.Status); err != nil {
				return err
			}
			if t := byID[id]; t != nil {
				t.Steps = append(t.Steps, step)
			}
			return nil
		})
	if err != nil {
		return fmt.Errorf("failed to list steps: %w", err)
	}

	err = queryEach(db, "SELECT task_id, role, topic, review FROM task_agents WHERE "+where, arg,
		func(row rowScanner) error {
			var id types.TaskID
			var agent types.TaskAgent
			if err := row.Scan(&id, &agent.Role, &agent.Topic, &agent.Review); err != nil {
				return err
			}
			if t := byID[id]; t != nil {
				t.Agents = append(t.Agents, agent)
			}
			return nil
		})
	if err != nil {
		return fmt.Errorf("failed to list agents: %w", err)
	}

	// The order of the roles, so that the list does not move as it changes.
	for i := range tasks {
		slices.SortFunc(tasks[i].Agents, func(a, b types.TaskAgent) int {
			return slices.Index(types.CheckerRoles, a.Role) - slices.Index(types.CheckerRoles, b.Role)
		})
	}
	return nil
}

func queryEach(db *sql.DB, query string, arg any, scan func(rowScanner) error) error {
	rows, err := db.Query(query, arg)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}
