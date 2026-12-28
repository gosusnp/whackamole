// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package db

import (
	"cmp"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/gosusnp/whackamole/internal/types"
)

const sessionColumns = "task_id, role, session_id, session_name, cwd, created_at, updated_at"

type SessionStore struct {
	db      *sql.DB
	history *HistoryStore
}

func NewSessionStore(db *sql.DB, history *HistoryStore) *SessionStore {
	return &SessionStore{db: db, history: history}
}

// RoleHeldError refuses to register a role that another session holds. It
// carries the holder for TakeOver: its message must not name it.
type RoleHeldError struct {
	TaskID types.TaskID
	Role   types.Role
	Holder types.SessionID
}

func (e *RoleHeldError) Error() string {
	return fmt.Sprintf("another session is already the %s of task %d. Do not release it yourself: "+
		"ask the user, who can run `whack agent release %d %s`", e.Role, e.TaskID, e.TaskID, e.Role)
}

// Register records sessionID as holding role on a task. A role held by another
// session is refused until the user releases it, or it is moved with TakeOver,
// Replace or ReleaseHolder. A session holds at most one role per task, and one
// that holds a checker role cannot register on another task.
func (s *SessionStore) Register(taskID types.TaskID, role types.Role, sessionID types.SessionID, cwd string) (*types.Session, error) {
	return s.register(taskID, role, sessionID, cwd, "")
}

// TakeOver is Register for a lead role whose session claude no longer lists, as
// after a conversation is moved to the background under a new ID. It moves the
// role only while gone holds it and was registered in cwd. The caller must have
// checked the listing.
func (s *SessionStore) TakeOver(taskID types.TaskID, role types.Role, gone, sessionID types.SessionID, cwd string) (*types.Session, error) {
	if !slices.Contains(types.LeadRoles, role) {
		return nil, fmt.Errorf("only the coder or doctor role can be taken over, not %q", role)
	}
	return s.register(taskID, role, sessionID, cwd, gone)
}

// register replaces the holder of role only if it is gone and registered in cwd.
func (s *SessionStore) register(taskID types.TaskID, role types.Role, sessionID types.SessionID, cwd string, gone types.SessionID) (*types.Session, error) {
	role, err := types.ParseRole(string(role))
	if err != nil {
		return nil, err
	}
	sessionID = types.SessionID(strings.TrimSpace(string(sessionID)))
	if sessionID == "" {
		return nil, fmt.Errorf("session id cannot be empty")
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	name, err := sessionName(tx, taskID, role)
	if err != nil {
		return nil, err
	}

	if err := checkNoOtherRole(tx, taskID, role, sessionID); err != nil {
		return nil, err
	}
	if err := checkOneLead(tx, taskID, role, sessionID); err != nil {
		return nil, err
	}

	var holder types.SessionID
	var holderCwd string
	err = tx.QueryRow("SELECT session_id, cwd FROM sessions WHERE task_id = ? AND role = ?", taskID, role).Scan(&holder, &holderCwd)
	if err != nil && err != sql.ErrNoRows {
		return nil, fmt.Errorf("failed to check role: %w", err)
	}
	held := err == nil
	// Registering a held role again grants nothing. Checked before the holder
	// refusal, which would send a checker to ask the user to free a role on a
	// task it has no business with.
	if holder != sessionID {
		if err := checkNotCheckerElsewhere(tx, taskID, sessionID); err != nil {
			return nil, err
		}
	}
	if held && holder != sessionID && (holder != gone || holderCwd != cwd) {
		return nil, &RoleHeldError{TaskID: taskID, Role: role, Holder: holder}
	}

	_, err = tx.Exec(`INSERT INTO sessions (task_id, role, session_id, session_name, cwd) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (task_id, role) DO UPDATE SET session_id = excluded.session_id,
		session_name = excluded.session_name, cwd = excluded.cwd`,
		taskID, role, sessionID, name, cwd)
	if err != nil {
		return nil, fmt.Errorf("failed to register session: %w", err)
	}

	session, err := scanSession(tx.QueryRow("SELECT "+sessionColumns+" FROM sessions WHERE task_id = ? AND role = ?", taskID, role))
	if err != nil {
		return nil, fmt.Errorf("failed to get session: %w", err)
	}

	if err := s.addHistory(tx, taskID); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return session, nil
}

// Name returns the name under which the session holding role on a task is
// messaged.
func (s *SessionStore) Name(taskID types.TaskID, role types.Role) (string, error) {
	return sessionName(s.db, taskID, role)
}

func sessionName(q rowQuerier, taskID types.TaskID, role types.Role) (string, error) {
	var projectKey types.ProjectKey
	err := q.QueryRow("SELECT projects.key FROM tasks JOIN projects ON projects.id = tasks.project_id WHERE tasks.id = ?",
		taskID).Scan(&projectKey)
	if err == sql.ErrNoRows {
		return "", fmt.Errorf("task not found: %d", taskID)
	}
	if err != nil {
		return "", fmt.Errorf("failed to get project key: %w", err)
	}
	name := fmt.Sprintf("%s-%d-%s", projectKey, taskID, role)
	if slices.Contains(types.LeadRoles, role) {
		return name, nil
	}
	// A doctor's checkers are named apart: one still running once the doctor is
	// released must not be taken for a checker of the work.
	var diagnosing bool
	if err := q.QueryRow("SELECT COUNT(*) > 0 FROM sessions WHERE task_id = ? AND role = ?",
		taskID, types.RoleDoctor).Scan(&diagnosing); err != nil {
		return "", fmt.Errorf("failed to check for a doctor: %w", err)
	}
	if diagnosing {
		name += "-diagnostic"
	}
	return name, nil
}

// CheckCanOpenCrew returns the roles the caller may start for a task, without
// duplicates. Only the task's coder or doctor may start others, and never either of
// those. A session holding a checker role, on any task, cannot start agents.
func (s *SessionStore) CheckCanOpenCrew(taskID types.TaskID, caller types.SessionID, roles []string) (parsed []types.Role, lead types.Role, err error) {
	if len(roles) == 0 {
		return nil, "", fmt.Errorf("roles cannot be empty")
	}
	for _, r := range roles {
		role, err := types.ParseRole(r)
		if err != nil {
			return nil, "", err
		}
		if slices.Contains(types.LeadRoles, role) {
			return nil, "", fmt.Errorf("the %s cannot be started, woken or replaced by open_crew", role)
		}
		if !slices.Contains(parsed, role) {
			parsed = append(parsed, role)
		}
	}

	if err := checkTaskExists(s.db, taskID); err != nil {
		return nil, "", err
	}
	// A task with a doctor has no coder.
	lead = types.RoleCoder
	var diagnosing bool
	if err := s.db.QueryRow("SELECT COUNT(*) > 0 FROM sessions WHERE task_id = ? AND role = ?",
		taskID, types.RoleDoctor).Scan(&diagnosing); err != nil {
		return nil, "", fmt.Errorf("failed to check for a doctor: %w", err)
	}
	if diagnosing {
		lead = types.RoleDoctor
	}
	if err := checkRegistered(s.db, taskID, lead, caller); err != nil {
		return nil, "", err
	}

	var held types.Role
	var heldTask types.TaskID
	err = s.db.QueryRow("SELECT role, task_id FROM sessions WHERE session_id = ? AND role NOT IN (?, ?) ORDER BY task_id, role",
		caller, types.RoleCoder, types.RoleDoctor).Scan(&held, &heldTask)
	if err == nil {
		return nil, "", fmt.Errorf("crew sessions cannot start more agents, and this session is the %s of task %d. "+
			"Do not release it yourself: ask the user, who can run `whack agent release %d %s`", held, heldTask, heldTask, held)
	}
	if err != sql.ErrNoRows {
		return nil, "", fmt.Errorf("failed to check session: %w", err)
	}

	return parsed, lead, nil
}

// Replace moves a checker role from the session from to the session to. It is
// for open_crew, when claude continues a checker under a new ID. Agents get no
// tool for it.
func (s *SessionStore) Replace(taskID types.TaskID, role types.Role, from, to types.SessionID) error {
	if err := checkChecker(role); err != nil {
		return err
	}
	if strings.TrimSpace(string(to)) == "" {
		return fmt.Errorf("session id cannot be empty")
	}

	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := checkNoOtherRole(tx, taskID, role, to); err != nil {
		return err
	}
	res, err := tx.Exec("UPDATE sessions SET session_id = ? WHERE task_id = ? AND role = ? AND session_id = ?",
		to, taskID, role, from)
	if err != nil {
		return fmt.Errorf("failed to replace session: %w", err)
	}
	if err := checkHeld(res, taskID, role); err != nil {
		return err
	}
	if err := s.addHistory(tx, taskID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}
	return nil
}

// ReleaseHolder frees a checker role only while holder has it. It is for
// open_crew, when that session is gone. Agents get no tool for it.
func (s *SessionStore) ReleaseHolder(taskID types.TaskID, role types.Role, holder types.SessionID) error {
	if err := checkChecker(role); err != nil {
		return err
	}
	n, err := s.remove(taskID, "task_id = ? AND role = ? AND session_id = ?", taskID, role, holder)
	if err != nil {
		return err
	}
	if n == 0 {
		return changedMeanwhile(taskID, role)
	}
	return nil
}

// remove deletes the sessions of a task matching where, and returns how many
// there were.
func (s *SessionStore) remove(taskID types.TaskID, where string, args ...any) (int64, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.Exec("DELETE FROM sessions WHERE "+where, args...)
	if err != nil {
		return 0, fmt.Errorf("failed to release session: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("failed to release session: %w", err)
	}
	if n == 0 {
		return 0, nil
	}
	if err := s.addHistory(tx, taskID); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("failed to commit transaction: %w", err)
	}
	return n, nil
}

// addHistory adds a change of the task's sessions to the change feed.
func (s *SessionStore) addHistory(tx *sql.Tx, taskID types.TaskID) error {
	var projectID int64
	if err := tx.QueryRow("SELECT project_id FROM tasks WHERE id = ?", taskID).Scan(&projectID); err != nil {
		return fmt.Errorf("failed to get project of task: %w", err)
	}
	return s.history.AddUpdateTx(tx, "session", int64(taskID), projectID, "update")
}

func checkChecker(role types.Role) error {
	if !slices.Contains(types.CheckerRoles, role) {
		return fmt.Errorf("only a checker role can be moved, not %q", role)
	}
	return nil
}

func checkHeld(res sql.Result, taskID types.TaskID, role types.Role) error {
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check the role: %w", err)
	}
	if n == 0 {
		return changedMeanwhile(taskID, role)
	}
	return nil
}

func changedMeanwhile(taskID types.TaskID, role types.Role) error {
	return fmt.Errorf("the %s of task %d changed in the meantime: call open_crew again", role, taskID)
}

// checkNoOtherRole rejects a session that holds another role on the task.
func checkNoOtherRole(q rowQuerier, taskID types.TaskID, role types.Role, sessionID types.SessionID) error {
	var held types.Role
	err := q.QueryRow("SELECT role FROM sessions WHERE task_id = ? AND session_id = ? AND role != ?",
		taskID, sessionID, role).Scan(&held)
	if err == nil {
		return fmt.Errorf("this session is already the %s of task %d", held, taskID)
	}
	if err != sql.ErrNoRows {
		return fmt.Errorf("failed to check session: %w", err)
	}
	return nil
}

// checkOneLead keeps the coder and the doctor apart: the coder is not told how
// to loosen the sandbox, and the doctor does not change code. A doctor also
// takes no task with a crew, whose checkers were briefed to review.
func checkOneLead(q rowQuerier, taskID types.TaskID, role types.Role, sessionID types.SessionID) error {
	if !slices.Contains(types.LeadRoles, role) {
		return nil
	}
	other := types.RoleDoctor
	if role == types.RoleDoctor {
		other = types.RoleCoder
	}

	// This session is the other lead: only another session helps.
	var heldTask types.TaskID
	err := q.QueryRow("SELECT task_id FROM sessions WHERE session_id = ? AND role = ? ORDER BY task_id",
		sessionID, other).Scan(&heldTask)
	if err == nil {
		return fmt.Errorf("this session is the %s of task %d, and cannot also be a %s. Tell the user, who can use a new session",
			other, heldTask, role)
	}
	if err != sql.ErrNoRows {
		return fmt.Errorf("failed to check session: %w", err)
	}

	// The task is taken: only another task helps. A doctor's own checkers do
	// not count against it.
	var held types.Role
	query := "SELECT role FROM sessions WHERE task_id = ? AND role = ?"
	args := []any{taskID, other}
	if role == types.RoleDoctor {
		query = `SELECT role FROM sessions WHERE task_id = ? AND role != ? AND NOT EXISTS
			(SELECT 1 FROM sessions d WHERE d.task_id = ? AND d.role = ?) ORDER BY role`
		args = []any{taskID, types.RoleDoctor, taskID, types.RoleDoctor}
	}
	err = q.QueryRow(query, args...).Scan(&held)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to check session: %w", err)
	}
	return fmt.Errorf("task %d has a %s, and a %s needs a task apart. Tell the user, who can make a new one", taskID, held, role)
}

// checkNotCheckerElsewhere rejects a session that holds a checker role on
// another task, as checkers are pre-approved to register. A coder may work on
// several tasks.
func checkNotCheckerElsewhere(q rowQuerier, taskID types.TaskID, sessionID types.SessionID) error {
	var held types.Role
	var heldTask types.TaskID
	err := q.QueryRow("SELECT role, task_id FROM sessions WHERE session_id = ? AND role NOT IN (?, ?) AND task_id != ? ORDER BY task_id",
		sessionID, types.RoleCoder, types.RoleDoctor, taskID).Scan(&held, &heldTask)
	if err == nil {
		return fmt.Errorf("this session is the %s of task %d, and a checker cannot take a role on another task. "+
			"Do not release it yourself: tell the user, who can use a new session for task %d, "+
			"or free this one with `whack agent release %d %s`", held, heldTask, taskID, heldTask, held)
	}
	if err != sql.ErrNoRows {
		return fmt.Errorf("failed to check session: %w", err)
	}
	return nil
}

// Release frees a role so that another session can register for it. It is for
// the user: agents get no tool for it.
func (s *SessionStore) Release(taskID types.TaskID, role types.Role) error {
	role, err := types.ParseRole(string(role))
	if err != nil {
		return err
	}
	if err := checkTaskExists(s.db, taskID); err != nil {
		return err
	}

	where, args := "task_id = ? AND role = ?", []any{taskID, role}
	if role == types.RoleDoctor {
		// With its checkers: they were briefed to diagnose, not to review.
		var held bool
		if err := s.db.QueryRow("SELECT COUNT(*) > 0 FROM sessions WHERE task_id = ? AND role = ?", taskID, role).Scan(&held); err != nil {
			return fmt.Errorf("failed to check the role: %w", err)
		}
		if held {
			where, args = "task_id = ?", []any{taskID}
		}
	}
	n, err := s.remove(taskID, where, args...)
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("no session is registered as %s on task %d", role, taskID)
	}
	return nil
}

// List returns the crew of a task, ordered by role.
func (s *SessionStore) List(taskID types.TaskID) ([]types.Session, error) {
	if err := checkTaskExists(s.db, taskID); err != nil {
		return nil, err
	}

	rows, err := s.db.Query("SELECT "+sessionColumns+" FROM sessions WHERE task_id = ? ORDER BY role", taskID)
	if err != nil {
		return nil, fmt.Errorf("failed to list sessions: %w", err)
	}
	defer rows.Close()

	var sessions []types.Session
	for rows.Next() {
		session, err := scanSession(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan session: %w", err)
		}
		sessions = append(sessions, *session)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error during row iteration: %w", err)
	}

	return sessions, nil
}

// ListByProject returns the crews of a project's tasks, with their session IDs,
// by task and then in role order. It is for the web UI only.
func (s *SessionStore) ListByProject(projectID types.ProjectID) ([]types.UISession, error) {
	rows, err := s.db.Query("SELECT "+sessionColumns+" FROM sessions "+
		"WHERE task_id IN (SELECT id FROM tasks WHERE project_id = ?)", projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to list sessions: %w", err)
	}
	defer rows.Close()

	sessions := []types.UISession{}
	for rows.Next() {
		s, err := scanSession(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan session: %w", err)
		}
		sessions = append(sessions, types.UISession{
			TaskID: s.TaskID, Role: s.Role, SessionID: s.SessionID,
			SessionName: s.SessionName, Cwd: s.Cwd, CreatedAt: s.CreatedAt,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error during row iteration: %w", err)
	}

	slices.SortFunc(sessions, func(a, b types.UISession) int {
		return cmp.Or(cmp.Compare(a.TaskID, b.TaskID),
			slices.Index(types.Roles, a.Role)-slices.Index(types.Roles, b.Role))
	})
	return sessions, nil
}

func scanSession(row rowScanner) (*types.Session, error) {
	var s types.Session
	err := row.Scan(&s.TaskID, &s.Role, &s.SessionID, &s.SessionName, &s.Cwd, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// checkRegistered rejects a caller that is not the session registered for role.
func checkRegistered(q rowQuerier, taskID types.TaskID, role types.Role, caller types.SessionID) error {
	var registered types.SessionID
	err := q.QueryRow("SELECT session_id FROM sessions WHERE task_id = ? AND role = ?", taskID, role).Scan(&registered)
	if err == sql.ErrNoRows {
		return fmt.Errorf("no session is registered as %s on task %d: call register_session first", role, taskID)
	}
	if err != nil {
		return fmt.Errorf("failed to get session: %w", err)
	}
	if registered != caller {
		var hint string
		if slices.Contains(types.LeadRoles, role) {
			// It may be the same conversation under a new ID: see TakeOver.
			hint = ": call register_session"
		}
		return fmt.Errorf("this session is not the registered %s of task %d%s", role, taskID, hint)
	}
	return nil
}
