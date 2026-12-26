// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package db

import (
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gosusnp/whackamole/internal/types"
)

const (
	maxCommandLength     = 200
	maxDescriptionLength = 200
)

// commandPattern lists the characters a command may hold. A command becomes a
// permission rule and a line of an agent's rules, so it has nothing that acts as
// a wildcard in the former, or that chains, redirects or expands in a shell.
var commandPattern = regexp.MustCompile(`^[A-Za-z0-9 _./:=@,+-]+$`)

// ErrCommandNotFound marks a command the project does not have.
var ErrCommandNotFound = errors.New("command not found")

// ErrInvalidCommand marks an error caused by the caller's input.
var ErrInvalidCommand = errors.New("invalid command")

type CommandStore struct {
	db *sql.DB
}

func NewCommandStore(db *sql.DB) *CommandStore {
	return &CommandStore{db: db}
}

func invalidCommand(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidCommand, fmt.Sprintf(format, args...))
}

// cleanCommand returns c with its values trimmed and its roles in a fixed order,
// or why it cannot be used. Roles is empty if it names every role.
func cleanCommand(c types.ProjectCommand) (types.ProjectCommand, error) {
	c.Command = types.CommandLine(strings.TrimSpace(string(c.Command)))
	switch {
	case c.Command == "":
		return c, invalidCommand("the command cannot be empty")
	case len(c.Command) > maxCommandLength:
		return c, invalidCommand("the command is longer than %d characters", maxCommandLength)
	case !commandPattern.MatchString(string(c.Command)):
		return c, invalidCommand("%q may only hold letters, digits, spaces and _ . / : = @ , + -. "+
			"Add chained commands one by one, or put them in a script or make target", c.Command)
	case strings.Fields(string(c.Command))[0] == "whack":
		return c, invalidCommand("%q runs whack, which agents are not to run: they use the whack MCP tools", c.Command)
	}

	c.Description = strings.TrimSpace(c.Description)
	switch {
	case c.Description == "":
		return c, invalidCommand("the description cannot be empty: it tells agents when to use the command")
	case utf8.RuneCountInString(c.Description) > maxDescriptionLength:
		return c, invalidCommand("the description is longer than %d characters", maxDescriptionLength)
	case strings.ContainsFunc(c.Description, func(r rune) bool { return !unicode.IsPrint(r) }):
		return c, invalidCommand("the description must be one line of printable text")
	}

	var named []types.Role
	for _, r := range c.Roles {
		role, err := types.ParseRole(string(r))
		if err != nil {
			return c, invalidCommand("%s", err)
		}
		named = append(named, role)
	}
	c.Roles = []types.Role{}
	for _, role := range types.Roles {
		if slices.Contains(named, role) {
			c.Roles = append(c.Roles, role)
		}
	}
	if len(c.Roles) == len(types.Roles) {
		c.Roles = []types.Role{}
	}
	return c, nil
}

// CheckCommand returns why a stored command is not used, or nil.
func CheckCommand(c types.ProjectCommand) error {
	_, err := cleanCommand(c)
	return err
}

// Add records a command of a project and returns it as stored.
func (s *CommandStore) Add(c types.ProjectCommand) (*types.ProjectCommand, error) {
	c, err := cleanCommand(c)
	if err != nil {
		return nil, err
	}

	res, err := s.db.Exec(`INSERT INTO project_commands (project_id, command, description, roles) VALUES (?, ?, ?, ?)
		ON CONFLICT (project_id, command) DO NOTHING`, c.ProjectID, c.Command, c.Description, joinStoredRoles(c.Roles))
	if err != nil {
		return nil, fmt.Errorf("failed to add command: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("failed to add command: %w", err)
	}
	if n == 0 {
		return nil, invalidCommand("the project already has %q", c.Command)
	}
	return &c, nil
}

// Update replaces the command old of a project with c, keeping its place in the
// list, and returns it as stored. As with Add, naming no role means every role.
func (s *CommandStore) Update(old types.CommandLine, c types.ProjectCommand) (*types.ProjectCommand, error) {
	old = types.CommandLine(strings.TrimSpace(string(old)))
	c, err := cleanCommand(c)
	if err != nil {
		return nil, err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if c.Command != old {
		var taken int
		err := tx.QueryRow("SELECT COUNT(*) FROM project_commands WHERE project_id = ? AND command = ?",
			c.ProjectID, c.Command).Scan(&taken)
		if err != nil {
			return nil, fmt.Errorf("failed to check command: %w", err)
		}
		if taken > 0 {
			return nil, invalidCommand("the project already has %q", c.Command)
		}
	}
	res, err := tx.Exec("UPDATE project_commands SET command = ?, description = ?, roles = ? WHERE project_id = ? AND command = ?",
		c.Command, c.Description, joinStoredRoles(c.Roles), c.ProjectID, old)
	if err != nil {
		return nil, fmt.Errorf("failed to update command: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("failed to update command: %w", err)
	}
	if n == 0 {
		return nil, fmt.Errorf("%w: %q", ErrCommandNotFound, old)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}
	return &c, nil
}

// joinStoredRoles is the form of roles in the database.
func joinStoredRoles(roles []types.Role) string {
	names := make([]string, len(roles))
	for i, r := range roles {
		names[i] = string(r)
	}
	return strings.Join(names, ",")
}

// Remove deletes a command of a project.
func (s *CommandStore) Remove(projectID types.ProjectID, command types.CommandLine) error {
	command = types.CommandLine(strings.TrimSpace(string(command)))
	res, err := s.db.Exec("DELETE FROM project_commands WHERE project_id = ? AND command = ?", projectID, command)
	if err != nil {
		return fmt.Errorf("failed to remove command: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to remove command: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("%w: %q", ErrCommandNotFound, command)
	}
	return nil
}

// List returns the commands of a project as stored, in the order added.
func (s *CommandStore) List(projectID types.ProjectID) ([]types.ProjectCommand, error) {
	return s.query("SELECT project_id, command, description, roles FROM project_commands "+
		"WHERE project_id = ? ORDER BY rowid", projectID)
}

// ListForTask returns the commands of the task's project that apply to role. A
// stored command that no longer passes the checks, for example one written to
// the database by hand, is left out and reported in invalid.
func (s *CommandStore) ListForTask(taskID types.TaskID, role types.Role) (commands []types.ProjectCommand, invalid []error, err error) {
	stored, err := s.query("SELECT c.project_id, c.command, c.description, c.roles FROM project_commands c "+
		"JOIN tasks t ON t.project_id = c.project_id WHERE t.id = ? ORDER BY c.rowid", taskID)
	if err != nil {
		return nil, nil, err
	}
	for _, c := range stored {
		clean, err := cleanCommand(c)
		if err != nil {
			invalid = append(invalid, err)
			continue
		}
		if len(clean.Roles) == 0 || slices.Contains(clean.Roles, role) {
			commands = append(commands, clean)
		}
	}
	return commands, invalid, nil
}

func (s *CommandStore) query(query string, args ...any) ([]types.ProjectCommand, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list commands: %w", err)
	}
	defer rows.Close()

	commands := []types.ProjectCommand{}
	for rows.Next() {
		c := types.ProjectCommand{Roles: []types.Role{}}
		var roles string
		if err := rows.Scan(&c.ProjectID, &c.Command, &c.Description, &roles); err != nil {
			return nil, fmt.Errorf("failed to scan command: %w", err)
		}
		if roles != "" {
			for r := range strings.SplitSeq(roles, ",") {
				c.Roles = append(c.Roles, types.Role(r))
			}
		}
		commands = append(commands, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error during row iteration: %w", err)
	}
	return commands, nil
}
