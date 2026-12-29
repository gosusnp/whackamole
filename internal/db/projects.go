// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package db

import (
	"database/sql"
	"fmt"
	"regexp"
	"strings"

	"github.com/gosusnp/whackamole/internal/types"
)

// projectColumns reads each flag as its safer value unless it is exactly the
// other one: the sandbox is off only if 0, the rest on only if 1.
const projectColumns = "id, name, key, created_at, updated_at, checker_auto_mode IS 1, " +
	"checker_sandbox IS NOT 0, checker_repo_settings IS 1, checker_docker_socket IS 1"

type ProjectStore struct {
	db      *sql.DB
	history *HistoryStore
}

func NewProjectStore(db *sql.DB, history *HistoryStore) *ProjectStore {
	return &ProjectStore{db: db, history: history}
}

func (s *ProjectStore) Create(name string, key types.ProjectKey) (*types.Project, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, invalidf("project name cannot be empty")
	}

	key = types.ProjectKey(strings.TrimSpace(string(key)))
	if key == "" {
		key = types.ProjectKey(slugify(name))
	}

	if err := key.Validate(); err != nil {
		return nil, invalid(err)
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.Exec("INSERT INTO projects (name, key) VALUES (?, ?)", storedLine(name), key)
	if err != nil {
		return nil, constraintError(fmt.Errorf("failed to create project: %w", err))
	}

	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("failed to get last insert id: %w", err)
	}

	if err := s.history.AddUpdateTx(tx, "project", id, id, "create"); err != nil {
		return nil, fmt.Errorf("failed to add history: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return s.Get(types.ProjectID(id))
}

func (s *ProjectStore) Get(id types.ProjectID) (*types.Project, error) {
	var p types.Project
	err := s.db.QueryRow("SELECT "+projectColumns+" FROM projects WHERE id = ?", id).
		Scan(&p.ID, &p.Name, &p.Key, &p.CreatedAt, &p.UpdatedAt, &p.CheckerAutoMode, &p.CheckerSandbox, &p.CheckerRepoSettings, &p.CheckerDockerSocket)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, notFoundf("project not found with ID: %d", id)
		}
		return nil, fmt.Errorf("failed to get project: %w", err)
	}
	return &p, nil
}

func (s *ProjectStore) GetByKey(key types.ProjectKey) (*types.Project, error) {
	var p types.Project
	err := s.db.QueryRow("SELECT "+projectColumns+" FROM projects WHERE key = ?", key).
		Scan(&p.ID, &p.Name, &p.Key, &p.CreatedAt, &p.UpdatedAt, &p.CheckerAutoMode, &p.CheckerSandbox, &p.CheckerRepoSettings, &p.CheckerDockerSocket)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, notFoundf("project not found with key: %s", key)
		}
		return nil, fmt.Errorf("failed to get project by key: %w", err)
	}
	return &p, nil
}

func (s *ProjectStore) List() ([]types.Project, error) {
	rows, err := s.db.Query("SELECT " + projectColumns + " FROM projects ORDER BY created_at DESC")
	if err != nil {
		return nil, fmt.Errorf("failed to list projects: %w", err)
	}
	defer rows.Close()

	var projects []types.Project
	for rows.Next() {
		var p types.Project
		if err := rows.Scan(&p.ID, &p.Name, &p.Key, &p.CreatedAt, &p.UpdatedAt, &p.CheckerAutoMode, &p.CheckerSandbox, &p.CheckerRepoSettings, &p.CheckerDockerSocket); err != nil {
			return nil, fmt.Errorf("failed to scan project: %w", err)
		}
		projects = append(projects, p)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error during row iteration: %w", err)
	}

	return projects, nil
}

func (s *ProjectStore) Update(id types.ProjectID, name string, key types.ProjectKey) (*types.Project, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, invalidf("project name cannot be empty")
	}

	key = types.ProjectKey(strings.TrimSpace(string(key)))
	if err := key.Validate(); err != nil {
		return nil, invalid(err)
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.Exec("UPDATE projects SET name = ?, key = ? WHERE id = ?", storedLine(name), key, id)
	if err != nil {
		return nil, constraintError(fmt.Errorf("failed to update project: %w", err))
	}

	if err := s.history.AddUpdateTx(tx, "project", int64(id), int64(id), "update"); err != nil {
		return nil, fmt.Errorf("failed to add history: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return s.Get(id)
}

// SetCheckerAutoMode turns auto mode on or off for the project's checkers. It is
// apart from Update so that editing a project cannot turn it on.
func (s *ProjectStore) SetCheckerAutoMode(id types.ProjectID, on bool) (*types.Project, error) {
	return s.setFlag(id, "UPDATE projects SET checker_auto_mode = ? WHERE id = ?", "checker mode", on)
}

// SetCheckerSandbox turns the sandbox of the project's checkers on or off.
func (s *ProjectStore) SetCheckerSandbox(id types.ProjectID, on bool) (*types.Project, error) {
	return s.setFlag(id, "UPDATE projects SET checker_sandbox = ? WHERE id = ?", "checker sandbox", on)
}

// SetCheckerRepoSettings sets whether sandboxed checkers load the repository's
// Claude Code settings.
func (s *ProjectStore) SetCheckerRepoSettings(id types.ProjectID, on bool) (*types.Project, error) {
	return s.setFlag(id, "UPDATE projects SET checker_repo_settings = ? WHERE id = ?", "repository settings flag", on)
}

// SetCheckerDockerSocket sets whether sandboxed checkers get the Docker
// socket.
func (s *ProjectStore) SetCheckerDockerSocket(id types.ProjectID, on bool) (*types.Project, error) {
	return s.setFlag(id, "UPDATE projects SET checker_docker_socket = ? WHERE id = ?", "Docker socket flag", on)
}

func (s *ProjectStore) setFlag(id types.ProjectID, query, what string, on bool) (*types.Project, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.Exec(query, on, id)
	if err != nil {
		return nil, fmt.Errorf("failed to set the %s: %w", what, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("failed to set the %s: %w", what, err)
	}
	if n == 0 {
		return nil, notFoundf("project not found with ID: %d", id)
	}

	if err := s.history.AddUpdateTx(tx, "project", int64(id), int64(id), "update"); err != nil {
		return nil, fmt.Errorf("failed to add history: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return s.Get(id)
}

// GetForTask returns the project of a task.
func (s *ProjectStore) GetForTask(taskID types.TaskID) (*types.Project, error) {
	var id types.ProjectID
	err := s.db.QueryRow("SELECT project_id FROM tasks WHERE id = ?", taskID).Scan(&id)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, notFoundf("task not found with ID: %d", taskID)
		}
		return nil, fmt.Errorf("failed to get the project of the task: %w", err)
	}
	return s.Get(id)
}

var slugifyRegexp = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	s = strings.ToLower(s)
	s = slugifyRegexp.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

func (s *ProjectStore) Delete(id types.ProjectID) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.Exec("DELETE FROM projects WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("failed to delete project: %w", err)
	}

	if err := s.history.AddUpdateTx(tx, "project", int64(id), int64(id), "delete"); err != nil {
		return fmt.Errorf("failed to add history: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}
