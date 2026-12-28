// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package db

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gosusnp/whackamole/internal/types"
	"github.com/stretchr/testify/suite"
)

type CommandStoreTestSuite struct {
	suite.Suite
	db       *sql.DB
	projects *ProjectStore
	store    *CommandStore
	project  *types.Project
	task     *types.Task
}

func TestCommandStoreTestSuite(t *testing.T) {
	suite.Run(t, new(CommandStoreTestSuite))
}

func (s *CommandStoreTestSuite) SetupTest() {
	database, err := Open(filepath.Join(s.T().TempDir(), "commands.db"))
	s.Require().NoError(err)
	s.db = database
	history := NewHistoryStore(database)
	s.projects = NewProjectStore(database, history)
	s.store = NewCommandStore(database)

	s.project, err = s.projects.Create("Test Project", "myapp")
	s.Require().NoError(err)
	s.task, err = NewTaskStore(database, history).Create(s.project.ID, "Task", "", "", "")
	s.Require().NoError(err)
}

func (s *CommandStoreTestSuite) TearDownTest() {
	s.NoError(s.db.Close())
}

func (s *CommandStoreTestSuite) command(line types.CommandLine, roles ...types.Role) types.ProjectCommand {
	return types.ProjectCommand{ProjectID: s.project.ID, Command: line, Description: "Tests", Roles: roles}
}

func (s *CommandStoreTestSuite) TestAddListRemove() {
	added, err := s.store.Add(s.command("  make ci  ", types.RoleUX, types.RoleReviewer, types.RoleUX))
	s.Require().NoError(err)
	s.Equal(types.CommandLine("make ci"), added.Command)
	s.Equal([]types.Role{types.RoleReviewer, types.RoleUX}, added.Roles)
	// No command is for a doctor, who runs none.
	_, err = s.store.Add(s.command("make doc", types.RoleDoctor))
	s.ErrorIs(err, ErrInvalid)
	_, err = s.store.Add(s.command("go test ./...", types.CrewRoles...))
	s.Require().NoError(err)

	commands, err := s.store.List(s.project.ID)
	s.Require().NoError(err)
	s.Require().Len(commands, 2)
	s.Equal(*added, commands[0])
	s.Empty(commands[1].Roles, "every role is stored as none named")

	_, err = s.store.Add(s.command("make ci"))
	s.ErrorIs(err, ErrConflict)
	s.ErrorContains(err, "already has")

	s.Require().NoError(s.store.Remove(s.project.ID, " make ci "))
	s.ErrorIs(s.store.Remove(s.project.ID, "make ci"), ErrNotFound)
}

func (s *CommandStoreTestSuite) TestUpdate() {
	_, err := s.store.Add(s.command("make ci"))
	s.Require().NoError(err)
	_, err = s.store.Add(s.command("make lint"))
	s.Require().NoError(err)

	updated, err := s.store.Update("make ci", s.command("make check", types.RoleUX))
	s.Require().NoError(err)
	commands, err := s.store.List(s.project.ID)
	s.Require().NoError(err)
	s.Equal(*updated, commands[0], "keeps its place")

	_, err = s.store.Update("make check", s.command("make lint"))
	s.ErrorIs(err, ErrConflict)
	s.ErrorContains(err, "already has")
	_, err = s.store.Update("make check", s.command("a && b"))
	s.ErrorIs(err, ErrInvalid)
	_, err = s.store.Update("make nope", s.command("make nope"))
	s.ErrorIs(err, ErrNotFound)
}

func (s *CommandStoreTestSuite) TestWhackCommands() {
	_, err := s.store.Add(s.command("whackier test"))
	s.Require().NoError(err)
	_, err = s.store.Update("whackier test", s.command("whack ui"))
	s.ErrorIs(err, ErrInvalid)

	_, err = s.db.Exec("INSERT INTO project_commands (project_id, command, description) VALUES (?, 'whack ui', 'x')", s.project.ID)
	s.Require().NoError(err)
	commands, invalid, err := s.store.ListForTask(s.task.ID, types.RoleCoder)
	s.Require().NoError(err)
	s.Require().Len(commands, 1)
	s.Equal(types.CommandLine("whackier test"), commands[0].Command)
	s.Require().Len(invalid, 1)
	s.ErrorContains(invalid[0], "runs whack")
	s.NoError(s.store.Remove(s.project.ID, "whack ui"))
}

func (s *CommandStoreTestSuite) TestAddRejects() {
	for _, line := range []types.CommandLine{
		"", "   ", "*", "make *", "make ci && rm x", "make ci; ls", "make ci | tail", "echo $HOME",
		"echo `id`", "echo $(id)", "ls > x", "ls < x", `echo "a"`, "echo 'a'", "a\nb", `a\b`, "f(x)", "a & b",
		types.CommandLine(strings.Repeat("a", maxCommandLength+1)),
		"whack", "  whack task list myapp ",
	} {
		_, err := s.store.Add(s.command(line))
		s.ErrorIs(err, ErrInvalid, "%q", line)
	}

	for _, description := range []string{"", " ", "two\nlines", "bell\a", strings.Repeat("a", maxDescriptionLength+1)} {
		c := s.command("make ci")
		c.Description = description
		_, err := s.store.Add(c)
		s.ErrorIs(err, ErrInvalid, "%q", description)
	}

	_, err := s.store.Add(s.command("make ci", "boss"))
	s.ErrorIs(err, ErrInvalid)
}

func (s *CommandStoreTestSuite) TestListForTask() {
	_, err := s.store.Add(s.command("make lint"))
	s.Require().NoError(err)
	_, err = s.store.Add(s.command("make test", types.RoleReviewer))
	s.Require().NoError(err)
	_, err = s.db.Exec("INSERT INTO project_commands (project_id, command, description) VALUES (?, '*', 'x')", s.project.ID)
	s.Require().NoError(err)

	for role, want := range map[types.Role]int{types.RoleReviewer: 2, types.RoleUX: 1, types.RoleCoder: 1} {
		commands, invalid, err := s.store.ListForTask(s.task.ID, role)
		s.Require().NoError(err)
		s.Len(commands, want, "%s", role)
		s.Len(invalid, 1)
	}
}

func (s *CommandStoreTestSuite) TestDeletedWithProject() {
	_, err := s.store.Add(s.command("make ci"))
	s.Require().NoError(err)
	s.Require().NoError(s.projects.Delete(s.project.ID))

	commands, err := s.store.List(s.project.ID)
	s.NoError(err)
	s.Empty(commands)
}
