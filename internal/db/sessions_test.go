// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package db

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/gosusnp/whackamole/internal/types"
	"github.com/stretchr/testify/suite"
)

type SessionStoreTestSuite struct {
	suite.Suite
	db        *sql.DB
	taskStore *TaskStore
	store     *SessionStore
	task      *types.Task
}

func TestSessionStoreTestSuite(t *testing.T) {
	suite.Run(t, new(SessionStoreTestSuite))
}

func (s *SessionStoreTestSuite) SetupTest() {
	database, err := Open(filepath.Join(s.T().TempDir(), "sessions.db"))
	s.Require().NoError(err)
	s.db = database
	history := NewHistoryStore(database)
	s.taskStore = NewTaskStore(database, history)
	s.store = NewSessionStore(database, history)

	project, err := NewProjectStore(database, history).Create("Test Project", "myapp")
	s.Require().NoError(err)
	s.task, err = s.taskStore.Create(project.ID, "Task", "", "", "")
	s.Require().NoError(err)
}

func (s *SessionStoreTestSuite) TearDownTest() {
	s.NoError(s.db.Close())
}

func (s *SessionStoreTestSuite) TestRegisterAndList() {
	got, err := s.store.Register(s.task.ID, types.RoleReviewer, "r1", "/repo")
	s.Require().NoError(err)
	s.Equal("myapp-1-reviewer", got.SessionName)
	s.Equal("/repo", got.Cwd)
	_, err = s.store.Register(s.task.ID, types.RoleCoder, "c1", "/repo")
	s.Require().NoError(err)

	crew, err := s.store.List(s.task.ID)
	s.NoError(err)
	s.Require().Len(crew, 2)
	s.Equal(types.RoleCoder, crew[0].Role)
	s.Equal(types.RoleReviewer, crew[1].Role)
}

func (s *SessionStoreTestSuite) TestSameSessionRegistersAgain() {
	for _, cwd := range []string{"/repo", "/other"} {
		_, err := s.store.Register(s.task.ID, types.RoleReviewer, "r1", cwd)
		s.Require().NoError(err)
	}

	crew, err := s.store.List(s.task.ID)
	s.NoError(err)
	s.Require().Len(crew, 1)
	s.Equal("/other", crew[0].Cwd)
}

func (s *SessionStoreTestSuite) TestTakeoverIsRefused() {
	_, err := s.store.Register(s.task.ID, types.RoleReviewer, "r1", "")
	s.Require().NoError(err)
	findings := NewFindingStore(s.db, NewHistoryStore(s.db))
	f, err := findings.Add(s.task.ID, NewFinding{Role: types.RoleReviewer, Kind: types.FindingKindBlocker, What: "x", FromUser: true, SessionID: "r1"})
	s.Require().NoError(err)
	_, err = findings.Update(s.task.ID, f.ID, FindingUpdate{Role: types.RoleReviewer, UserQuestion: "drop it?", SessionID: "r1"})
	s.Require().NoError(err)

	_, err = s.store.Register(s.task.ID, types.RoleReviewer, "intruder", "")
	s.ErrorContains(err, "another session is already the reviewer")
	s.NotContains(err.Error(), "r1")
	s.ErrorContains(err, "whack agent release 1 reviewer")

	for _, in := range []FindingUpdate{
		{UserAnswer: "drop it"},
		{State: types.FindingStateClosed, Note: "moot"},
	} {
		in.Role, in.SessionID = types.RoleReviewer, "intruder"
		_, err = findings.Update(s.task.ID, f.ID, in)
		s.ErrorContains(err, "not the registered reviewer")
	}
}

func (s *SessionStoreTestSuite) TestTakeOver() {
	_, err := s.store.Register(s.task.ID, types.RoleCoder, "old", "/repo")
	s.Require().NoError(err)

	// The holder is named in the error's value, not its message.
	_, err = s.store.Register(s.task.ID, types.RoleCoder, "new", "/repo")
	var held *RoleHeldError
	s.Require().ErrorAs(err, &held)
	s.Equal(types.SessionID("old"), held.Holder)
	s.NotContains(err.Error(), "old")

	// Another directory, or a holder that has changed, is refused.
	_, err = s.store.TakeOver(s.task.ID, types.RoleCoder, "old", "new", "/elsewhere")
	s.ErrorContains(err, "another session is already the coder")
	_, err = s.store.TakeOver(s.task.ID, types.RoleCoder, "stale", "new", "/repo")
	s.ErrorContains(err, "another session is already the coder")

	session, err := s.store.TakeOver(s.task.ID, types.RoleCoder, "old", "new", "/repo")
	s.Require().NoError(err)
	s.Equal(types.SessionID("new"), session.SessionID)

	_, err = s.store.TakeOver(s.task.ID, types.RoleReviewer, "old", "new", "/repo")
	s.ErrorContains(err, "only the coder or doctor")
}

func (s *SessionStoreTestSuite) TestReleaseThenRegister() {
	_, err := s.store.Register(s.task.ID, types.RoleReviewer, "r1", "")
	s.Require().NoError(err)

	s.Require().NoError(s.store.Release(s.task.ID, types.RoleReviewer))
	s.ErrorContains(s.store.Release(s.task.ID, types.RoleReviewer), "no session is registered")
	s.ErrorContains(s.store.Release(s.task.ID, "bogus"), "invalid role")
	s.ErrorContains(s.store.Release(999, types.RoleReviewer), "task not found")

	got, err := s.store.Register(s.task.ID, types.RoleReviewer, "r2", "")
	s.Require().NoError(err)
	s.Equal(types.SessionID("r2"), got.SessionID)
}

func (s *SessionStoreTestSuite) TestReplaceAndReleaseHolder() {
	for role, id := range map[types.Role]types.SessionID{types.RoleCoder: "c1", types.RoleReviewer: "r1"} {
		_, err := s.store.Register(s.task.ID, role, id, "")
		s.Require().NoError(err)
	}

	s.ErrorContains(s.store.Replace(s.task.ID, types.RoleCoder, "c1", "c2"), "only a checker role")
	s.ErrorContains(s.store.ReleaseHolder(s.task.ID, types.RoleCoder, "c1"), "only a checker role")
	s.ErrorContains(s.store.Replace(s.task.ID, types.RoleReviewer, "r1", "c1"), "already the coder")
	s.ErrorContains(s.store.Replace(s.task.ID, types.RoleReviewer, "r1", " "), "session id")
	s.ErrorContains(s.store.Replace(s.task.ID, types.RoleReviewer, "stale", "r2"), "changed in the meantime")
	s.ErrorContains(s.store.ReleaseHolder(s.task.ID, types.RoleReviewer, "stale"), "changed in the meantime")

	s.Require().NoError(s.store.Replace(s.task.ID, types.RoleReviewer, "r1", "r2"))
	s.Require().NoError(s.store.ReleaseHolder(s.task.ID, types.RoleReviewer, "r2"))
	crew, err := s.store.List(s.task.ID)
	s.NoError(err)
	s.Require().Len(crew, 1)
	s.Equal(types.SessionID("c1"), crew[0].SessionID)
}

func (s *SessionStoreTestSuite) TestOneRolePerSession() {
	_, err := s.store.Register(s.task.ID, types.RoleCoder, "c1", "")
	s.Require().NoError(err)

	_, err = s.store.Register(s.task.ID, types.RoleReviewer, "c1", "")
	s.ErrorContains(err, "already the coder")
}

func (s *SessionStoreTestSuite) TestCheckerStaysOnItsTask() {
	other, err := s.taskStore.Create(s.task.ProjectID, "Other", "", "", "")
	s.Require().NoError(err)
	_, err = s.store.Register(s.task.ID, types.RoleReviewer, "r1", "")
	s.Require().NoError(err)
	// The role on the other task is taken: the refusal must not point at it.
	_, err = s.store.Register(other.ID, types.RoleCoder, "c2", "")
	s.Require().NoError(err)
	before := s.sessionEvents()

	for _, role := range []types.Role{types.RoleReviewer, types.RoleSecurity, types.RoleCoder} {
		_, err = s.store.Register(other.ID, role, "r1", "")
		s.ErrorContains(err, "this session is the reviewer of task 1", role)
		s.ErrorContains(err, "whack agent release 1 reviewer", role)
	}
	crew, err := s.store.List(other.ID)
	s.NoError(err)
	s.Len(crew, 1)
	s.Equal(before, s.sessionEvents())

	// It can still register again on its own task.
	_, err = s.store.Register(s.task.ID, types.RoleReviewer, "r1", "")
	s.NoError(err)
}

func (s *SessionStoreTestSuite) TestCoderCanWorkOnOtherTasks() {
	other, err := s.taskStore.Create(s.task.ProjectID, "Other", "", "", "")
	s.Require().NoError(err)
	third, err := s.taskStore.Create(s.task.ProjectID, "Third", "", "", "")
	s.Require().NoError(err)
	_, err = s.store.Register(s.task.ID, types.RoleCoder, "c1", "")
	s.Require().NoError(err)

	_, err = s.store.Register(other.ID, types.RoleCoder, "c1", "")
	s.NoError(err)
	_, err = s.store.Register(third.ID, types.RoleReviewer, "c1", "")
	s.NoError(err)

	// The instructions have it register again to get its rules back.
	_, err = s.store.Register(s.task.ID, types.RoleCoder, "c1", "")
	s.NoError(err)
}

func (s *SessionStoreTestSuite) TestRegisterValidation() {
	_, err := s.store.Register(s.task.ID, "bogus", "s1", "")
	s.ErrorContains(err, "invalid role")
	_, err = s.store.Register(s.task.ID, types.RoleCoder, " ", "")
	s.ErrorContains(err, "session id")
	_, err = s.store.Register(999, types.RoleCoder, "s1", "")
	s.ErrorContains(err, "task not found")
	_, err = s.store.List(999)
	s.ErrorContains(err, "task not found")
}

func (s *SessionStoreTestSuite) TestTaskDeleteRemovesSessions() {
	_, err := s.store.Register(s.task.ID, types.RoleCoder, "c1", "")
	s.Require().NoError(err)
	s.Require().NoError(s.taskStore.Delete(s.task.ID))

	var n int
	s.Require().NoError(s.db.QueryRow("SELECT COUNT(*) FROM sessions").Scan(&n))
	s.Zero(n)
}

func (s *SessionStoreTestSuite) TestCheckCanOpenCrew() {
	other, err := s.taskStore.Create(s.task.ProjectID, "Other", "", "", "")
	s.Require().NoError(err)

	_, _, err = s.store.CheckCanOpenCrew(s.task.ID, "c1", []string{"reviewer"})
	s.ErrorContains(err, "call register_session")

	_, err = s.store.Register(s.task.ID, types.RoleCoder, "c1", "")
	s.Require().NoError(err)
	roles, _, err := s.store.CheckCanOpenCrew(s.task.ID, "c1", []string{"reviewer", "Reviewer"})
	s.NoError(err)
	s.Equal([]types.Role{types.RoleReviewer}, roles)

	// A reviewer elsewhere cannot start agents by also being a coder.
	_, err = s.store.Register(other.ID, types.RoleReviewer, "c1", "")
	s.Require().NoError(err)
	_, _, err = s.store.CheckCanOpenCrew(s.task.ID, "c1", []string{"reviewer"})
	s.ErrorContains(err, "crew sessions cannot start more agents")
	s.ErrorContains(err, "the reviewer of task 2")
	s.ErrorContains(err, "whack agent release 2 reviewer")

	_, _, err = s.store.CheckCanOpenCrew(999, "c1", []string{"reviewer"})
	s.ErrorContains(err, "task not found")
}

func (s *SessionStoreTestSuite) TestListByProject() {
	for role, id := range map[types.Role]types.SessionID{types.RoleUX: "u1", types.RoleCoder: "c1"} {
		_, err := s.store.Register(s.task.ID, role, id, "/repo")
		s.Require().NoError(err)
	}

	got, err := s.store.ListByProject(s.task.ProjectID)
	s.Require().NoError(err)
	s.Require().Len(got, 2)
	s.Equal(types.SessionID("c1"), got[0].SessionID)
	s.Equal(types.SessionID("u1"), got[1].SessionID)

	other, err := s.store.ListByProject(s.task.ProjectID + 1)
	s.Require().NoError(err)
	s.Empty(other)
}

func (s *SessionStoreTestSuite) TestRefusedChangeStaysOutOfTheChangeFeed() {
	_, err := s.store.Register(s.task.ID, types.RoleReviewer, "r1", "")
	s.Require().NoError(err)
	before := s.sessionEvents()

	s.Error(s.store.Replace(s.task.ID, types.RoleReviewer, "other", "r2"))
	s.Error(s.store.ReleaseHolder(s.task.ID, types.RoleReviewer, "other"))
	s.Error(s.store.Release(s.task.ID, types.RoleUX))

	s.Equal(before, s.sessionEvents())
}

func (s *SessionStoreTestSuite) sessionEvents() int {
	var n int
	s.Require().NoError(s.db.QueryRow("SELECT COUNT(*) FROM whack_history WHERE object_type = 'session' AND object_id = ?",
		s.task.ID).Scan(&n))
	return n
}

func (s *SessionStoreTestSuite) TestSessionWritesReachTheChangeFeed() {
	_, err := s.store.Register(s.task.ID, types.RoleReviewer, "r1", "")
	s.Require().NoError(err)
	s.Require().NoError(s.store.Replace(s.task.ID, types.RoleReviewer, "r1", "r2"))
	s.Require().NoError(s.store.ReleaseHolder(s.task.ID, types.RoleReviewer, "r2"))
	_, err = s.store.Register(s.task.ID, types.RoleReviewer, "r3", "")
	s.Require().NoError(err)
	s.Require().NoError(s.store.Release(s.task.ID, types.RoleReviewer))

	s.Equal(5, s.sessionEvents())
}
