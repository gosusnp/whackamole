// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package db

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/gosusnp/whackamole/internal/types"
)

const findingColumns = "task_id, kind, seq, owner, assignee, from_user, location, what, state, resolution, " +
	"owner_note, assignee_note, user_question, user_answer, created_at, updated_at"

// needsUserSQL is Finding.NeedsUser. Only findings has these columns, so it
// also works in a join.
const needsUserSQL = "(user_question != '' AND user_answer = '')"

type FindingStore struct {
	db      *sql.DB
	history *HistoryStore
}

func NewFindingStore(db *sql.DB, history *HistoryStore) *FindingStore {
	return &FindingStore{db: db, history: history}
}

// NewFinding is the input to Add.
type NewFinding struct {
	Role     types.Role
	Kind     types.FindingKind
	Location string
	What     string
	FromUser bool

	SessionID types.SessionID // the caller's session, not its claim
}

// FindingUpdate is the input to Update. Empty fields are left unchanged.
type FindingUpdate struct {
	Role         types.Role
	State        types.FindingState
	Note         string
	UserQuestion string
	UserAnswer   string
	SessionID    types.SessionID // the caller's session, not its claim
}

// FindingFilter narrows List. Zero values match everything.
type FindingFilter struct {
	State     types.FindingState
	Role      types.Role // the owner
	NeedsUser *bool
}

// Add records an open finding owned by the checker adding it and assigned to the
// coder.
func (s *FindingStore) Add(taskID types.TaskID, in NewFinding) (*types.Finding, error) {
	role, err := types.ParseRole(string(in.Role))
	if err != nil {
		return nil, err
	}
	if !slices.Contains(types.CheckerRoles, role) {
		return nil, fmt.Errorf("the %s cannot add findings", role)
	}
	kind, err := types.ParseFindingKind(string(in.Kind))
	if err != nil {
		return nil, err
	}
	what := strings.TrimSpace(in.What)
	if what == "" {
		return nil, fmt.Errorf("finding what cannot be empty")
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := checkTaskExists(tx, taskID); err != nil {
		return nil, err
	}
	if err := checkRegistered(tx, taskID, role, in.SessionID); err != nil {
		return nil, err
	}

	// Findings are only removed with their task, so numbers are never reused.
	var seq int
	err = tx.QueryRow("SELECT COALESCE(MAX(seq), 0) + 1 FROM findings WHERE task_id = ? AND kind = ?", taskID, kind).Scan(&seq)
	if err != nil {
		return nil, fmt.Errorf("failed to number finding: %w", err)
	}

	_, err = tx.Exec("INSERT INTO findings (task_id, kind, seq, owner, assignee, from_user, location, what, state) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		taskID, kind, seq, role, types.RoleCoder, in.FromUser, storedLine(in.Location), storedText(what), types.FindingStateOpen)
	if err != nil {
		return nil, fmt.Errorf("failed to add finding: %w", err)
	}
	if err := s.recordChange(tx, taskID); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return s.Get(taskID, kind.ID(seq))
}

func (s *FindingStore) Get(taskID types.TaskID, id types.FindingID) (*types.Finding, error) {
	return getFinding(s.db, taskID, id)
}

// List returns the findings of a task in the order they were added.
func (s *FindingStore) List(taskID types.TaskID, filter FindingFilter) ([]types.Finding, error) {
	query := "SELECT " + findingColumns + " FROM findings WHERE task_id = ?"
	args := []any{taskID}

	if filter.State != "" {
		state, err := types.ParseFindingState(string(filter.State))
		if err != nil {
			return nil, err
		}
		query += " AND state = ?"
		args = append(args, state)
	}
	if filter.Role != "" {
		role, err := types.ParseRole(string(filter.Role))
		if err != nil {
			return nil, err
		}
		query += " AND owner = ?"
		args = append(args, role)
	}
	if filter.NeedsUser != nil {
		query += " AND " + needsUserSQL + " = ?"
		args = append(args, *filter.NeedsUser)
	}
	query += " ORDER BY rowid"

	if err := checkTaskExists(s.db, taskID); err != nil {
		return nil, err
	}

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list findings: %w", err)
	}
	defer rows.Close()

	var findings []types.Finding
	for rows.Next() {
		f, err := scanFinding(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan finding: %w", err)
		}
		findings = append(findings, *f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error during row iteration: %w", err)
	}

	return findings, nil
}

// Update applies every supplied field, or none of them if any is not allowed.
func (s *FindingStore) Update(taskID types.TaskID, id types.FindingID, in FindingUpdate) (*types.Finding, error) {
	role, err := types.ParseRole(string(in.Role))
	if err != nil {
		return nil, err
	}
	in.Role = role
	in.Note = storedText(strings.TrimSpace(in.Note))
	in.UserQuestion = storedText(strings.TrimSpace(in.UserQuestion))
	in.UserAnswer = storedText(strings.TrimSpace(in.UserAnswer))
	if in.State != "" {
		if in.State, err = types.ParseFindingState(string(in.State)); err != nil {
			return nil, err
		}
	}
	if in.State == "" && in.Note == "" && in.UserQuestion == "" && in.UserAnswer == "" {
		return nil, fmt.Errorf("nothing to update")
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	f, err := getFinding(tx, taskID, id)
	if err != nil {
		return nil, err
	}
	// Writing under a role takes the session registered for it.
	if err := checkRegistered(tx, taskID, role, in.SessionID); err != nil {
		return nil, fmt.Errorf("finding %s: %w", f.ID, err)
	}

	if err := applyFindingUpdate(f, in); err != nil {
		return nil, fmt.Errorf("finding %s: %w", f.ID, err)
	}

	kind, seq, err := f.ID.Parse()
	if err != nil {
		return nil, err
	}
	_, err = tx.Exec(`UPDATE findings SET state = ?, resolution = ?, owner_note = ?, assignee_note = ?,
		user_question = ?, user_answer = ? WHERE task_id = ? AND kind = ? AND seq = ?`,
		f.State, f.Resolution, f.OwnerNote, f.AssigneeNote, f.UserQuestion, f.UserAnswer, taskID, kind, seq)
	if err != nil {
		return nil, fmt.Errorf("failed to update finding: %w", err)
	}
	if err := s.recordChange(tx, taskID); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return s.Get(taskID, f.ID)
}

// recordChange adds the task to the change feed. It has its own object type, so
// that the UI does not report it as a task change.
func (s *FindingStore) recordChange(tx *sql.Tx, taskID types.TaskID) error {
	var projectID int64
	if err := tx.QueryRow("SELECT project_id FROM tasks WHERE id = ?", taskID).Scan(&projectID); err != nil {
		return fmt.Errorf("failed to get project of task: %w", err)
	}
	return s.history.AddUpdateTx(tx, "finding", int64(taskID), projectID, "update")
}

// Summaries counts the findings of each task of a project that has any.
func (s *FindingStore) Summaries(projectID types.ProjectID) ([]types.FindingSummary, error) {
	rows, err := s.db.Query("SELECT f.task_id, SUM(f.state != ?), SUM("+needsUserSQL+") "+
		"FROM findings f JOIN tasks t ON t.id = f.task_id WHERE t.project_id = ? GROUP BY f.task_id",
		types.FindingStateClosed, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to count findings: %w", err)
	}
	defer rows.Close()

	summaries := []types.FindingSummary{}
	for rows.Next() {
		var c types.FindingSummary
		if err := rows.Scan(&c.TaskID, &c.NotClosed, &c.NeedsUser); err != nil {
			return nil, fmt.Errorf("failed to scan finding counts: %w", err)
		}
		summaries = append(summaries, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error during row iteration: %w", err)
	}
	return summaries, nil
}

// applyFindingUpdate holds the rules on who may change what.
func applyFindingUpdate(f *types.Finding, in FindingUpdate) error {
	if in.UserQuestion != "" && in.UserAnswer != "" {
		return fmt.Errorf("cannot ask and answer in one update")
	}
	isOwner := in.Role == f.Owner
	isAssignee := in.Role == f.Assignee

	if in.UserAnswer != "" {
		if !isOwner {
			return fmt.Errorf("only the owner (%s) can record the user's answer, not %s: send them the user's words", f.Owner, in.Role)
		}
		if !f.NeedsUser() {
			return fmt.Errorf("no question is waiting for an answer")
		}
		f.UserAnswer = in.UserAnswer
	}

	if in.Note != "" {
		switch {
		case isAssignee:
			f.AssigneeNote = in.Note
		case isOwner:
			f.OwnerNote = in.Note
		default:
			return fmt.Errorf("only the owner (%s) or assignee (%s) can add a note, not %s", f.Owner, f.Assignee, in.Role)
		}
	}

	if in.State != "" {
		if err := applyFindingState(f, in); err != nil {
			return err
		}
	}

	if in.UserQuestion != "" {
		if !isOwner {
			return fmt.Errorf("only the owner (%s) can ask the user, not %s", f.Owner, in.Role)
		}
		if f.State == types.FindingStateClosed {
			return fmt.Errorf("cannot ask about a closed finding")
		}
		if f.UserAnswer != "" {
			return fmt.Errorf("already answered; add a new finding for another question")
		}
		f.UserQuestion = in.UserQuestion
	}

	if f.State == types.FindingStateClosed {
		if f.NeedsUser() {
			return fmt.Errorf("cannot close while a question is waiting for the user")
		}
		if f.FromUser && f.Resolution != types.FindingResolutionFixed && f.UserAnswer == "" {
			return fmt.Errorf("it came from the user: ask them before closing it as %s", f.Resolution)
		}
	}

	return nil
}

func applyFindingState(f *types.Finding, in FindingUpdate) error {
	isOwner := in.Role == f.Owner
	from, to := f.State, in.State
	invalid := fmt.Errorf("cannot change state from %s to %s", from, to)
	if from == to {
		return invalid
	}

	switch to {
	case types.FindingStateFixed, types.FindingStateDeclined:
		if from != types.FindingStateOpen {
			return invalid
		}
		if in.Role != f.Assignee {
			return fmt.Errorf("only the assignee (%s) can set %s, not %s", f.Assignee, to, in.Role)
		}
		if to == types.FindingStateDeclined && in.Note == "" {
			return fmt.Errorf("declining needs a note")
		}
	case types.FindingStateClosed:
		if !isOwner {
			return fmt.Errorf("only the owner (%s) can close it, not %s", f.Owner, in.Role)
		}
		switch from {
		case types.FindingStateFixed:
			f.Resolution = types.FindingResolutionFixed
		case types.FindingStateDeclined:
			f.Resolution = types.FindingResolutionDeclined
		default:
			if in.Note == "" {
				return fmt.Errorf("withdrawing an open finding needs a note")
			}
			f.Resolution = types.FindingResolutionWithdrawn
		}
	case types.FindingStateOpen:
		if !isOwner {
			return fmt.Errorf("only the owner (%s) can reopen it, not %s", f.Owner, in.Role)
		}
		if in.Note == "" {
			return fmt.Errorf("reopening needs a note")
		}
		f.Resolution = ""
	}

	f.State = to
	return nil
}

type rowQuerier interface {
	QueryRow(query string, args ...any) *sql.Row
}

type rowScanner interface {
	Scan(dest ...any) error
}

func checkTaskExists(q rowQuerier, taskID types.TaskID) error {
	var id int64
	err := q.QueryRow("SELECT id FROM tasks WHERE id = ?", taskID).Scan(&id)
	if err == sql.ErrNoRows {
		return notFoundf("task not found: %d", taskID)
	}
	if err != nil {
		return fmt.Errorf("failed to get task: %w", err)
	}
	return nil
}

func getFinding(q rowQuerier, taskID types.TaskID, id types.FindingID) (*types.Finding, error) {
	kind, seq, err := id.Parse()
	if err != nil {
		return nil, err
	}
	f, err := scanFinding(q.QueryRow("SELECT "+findingColumns+" FROM findings WHERE task_id = ? AND kind = ? AND seq = ?",
		taskID, kind, seq))
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("finding not found: %s on task %d", kind.ID(seq), taskID)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get finding: %w", err)
	}
	return f, nil
}

func scanFinding(row rowScanner) (*types.Finding, error) {
	var f types.Finding
	var seq int
	err := row.Scan(&f.TaskID, &f.Kind, &seq, &f.Owner, &f.Assignee, &f.FromUser, &f.Location, &f.What, &f.State, &f.Resolution,
		&f.OwnerNote, &f.AssigneeNote, &f.UserQuestion, &f.UserAnswer, &f.CreatedAt, &f.UpdatedAt)
	if err != nil {
		return nil, err
	}
	f.ID = f.Kind.ID(seq)
	return &f, nil
}
