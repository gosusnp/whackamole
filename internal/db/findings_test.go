// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package db

import (
	"database/sql"
	"path/filepath"
	"sync"
	"testing"

	"github.com/gosusnp/whackamole/internal/types"
	"github.com/stretchr/testify/suite"
)

type FindingStoreTestSuite struct {
	suite.Suite
	dbPath       string
	db           *sql.DB
	projectStore *ProjectStore
	taskStore    *TaskStore
	store        *FindingStore
	project      *types.Project
	task         *types.Task
}

func TestFindingStoreTestSuite(t *testing.T) {
	suite.Run(t, new(FindingStoreTestSuite))
}

func (s *FindingStoreTestSuite) SetupTest() {
	s.dbPath = filepath.Join(s.T().TempDir(), "findings.db")
	database, err := Open(s.dbPath)
	s.Require().NoError(err)
	s.db = database
	history := NewHistoryStore(database)
	s.projectStore = NewProjectStore(database, history)
	s.taskStore = NewTaskStore(database, history)
	s.store = NewFindingStore(database)

	s.project, err = s.projectStore.Create("Test Project", "tp1")
	s.Require().NoError(err)
	s.task = s.newTask()
}

func (s *FindingStoreTestSuite) TearDownTest() {
	s.NoError(s.db.Close())
}

func (s *FindingStoreTestSuite) newTask() *types.Task {
	t, err := s.taskStore.Create(s.project.ID, "Task", "", "", "")
	s.Require().NoError(err)
	return t
}

func (s *FindingStoreTestSuite) add(fromUser bool) *types.Finding {
	f, err := s.store.Add(s.task.ID, NewFinding{
		Role: types.RoleReviewer, Kind: types.FindingKindBlocker, Location: "a.go Foo", What: "broken", FromUser: fromUser,
	})
	s.Require().NoError(err)
	return f
}

func (s *FindingStoreTestSuite) update(id types.FindingID, in FindingUpdate) (*types.Finding, error) {
	return s.store.Update(s.task.ID, id, in)
}

func (s *FindingStoreTestSuite) mustUpdate(id types.FindingID, in FindingUpdate) *types.Finding {
	f, err := s.update(id, in)
	s.Require().NoError(err)
	return f
}

func (s *FindingStoreTestSuite) TestAddNumbersPerTaskAndKind() {
	s.Equal(types.FindingID("B1"), s.add(false).ID)
	s.Equal(types.FindingID("B2"), s.add(false).ID)

	nit, err := s.store.Add(s.task.ID, NewFinding{Role: types.RoleReviewer, Kind: types.FindingKindNit, What: "x"})
	s.NoError(err)
	s.Equal(types.FindingID("N1"), nit.ID)

	other := s.newTask()
	f, err := s.store.Add(other.ID, NewFinding{Role: types.RoleReviewer, Kind: types.FindingKindBlocker, What: "x"})
	s.NoError(err)
	s.Equal(types.FindingID("B1"), f.ID)
}

func (s *FindingStoreTestSuite) TestAddAssignsTheCoder() {
	id := s.add(false).ID

	f, err := s.store.Get(s.task.ID, id)
	s.NoError(err)
	s.Equal(types.RoleCoder, f.Assignee)
}

func (s *FindingStoreTestSuite) TestAddValidation() {
	valid := NewFinding{Role: types.RoleReviewer, Kind: types.FindingKindNit, What: "x"}

	coder, noWhat, badKind := valid, valid, valid
	coder.Role = types.RoleCoder
	noWhat.What = "  "
	badKind.Kind = "bogus"
	for _, in := range []NewFinding{coder, noWhat, badKind} {
		_, err := s.store.Add(s.task.ID, in)
		s.Error(err)
	}

	_, err := s.store.Add(999, valid)
	s.ErrorContains(err, "task not found")
}

func (s *FindingStoreTestSuite) TestFixAndClose() {
	id := s.add(false).ID

	_, err := s.update(id, FindingUpdate{Role: types.RoleReviewer, State: types.FindingStateFixed})
	s.ErrorContains(err, "only the assignee (coder)")

	s.mustUpdate(id, FindingUpdate{Role: types.RoleCoder, State: types.FindingStateFixed})

	_, err = s.update(id, FindingUpdate{Role: types.RoleCoder, State: types.FindingStateClosed})
	s.ErrorContains(err, "only the owner")

	f := s.mustUpdate(id, FindingUpdate{Role: types.RoleReviewer, State: types.FindingStateClosed})
	s.Equal(types.FindingResolutionFixed, f.Resolution)
}

func (s *FindingStoreTestSuite) TestDeclineReopenWithdraw() {
	id := s.add(false).ID

	_, err := s.update(id, FindingUpdate{Role: types.RoleCoder, State: types.FindingStateDeclined})
	s.ErrorContains(err, "needs a note")

	s.mustUpdate(id, FindingUpdate{Role: types.RoleCoder, State: types.FindingStateDeclined, Note: "intended"})
	f := s.mustUpdate(id, FindingUpdate{Role: types.RoleReviewer, State: types.FindingStateClosed})
	s.Equal(types.FindingResolutionDeclined, f.Resolution)

	_, err = s.update(id, FindingUpdate{Role: types.RoleReviewer, State: types.FindingStateOpen})
	s.ErrorContains(err, "needs a note")
	f = s.mustUpdate(id, FindingUpdate{Role: types.RoleReviewer, State: types.FindingStateOpen, Note: "still broken"})
	s.Empty(f.Resolution)
	s.Equal("intended", f.AssigneeNote)
	s.Equal("still broken", f.OwnerNote)

	_, err = s.update(id, FindingUpdate{Role: types.RoleReviewer, State: types.FindingStateClosed})
	s.ErrorContains(err, "needs a note")
	f = s.mustUpdate(id, FindingUpdate{Role: types.RoleReviewer, State: types.FindingStateClosed, Note: "my mistake"})
	s.Equal(types.FindingResolutionWithdrawn, f.Resolution)
}

func (s *FindingStoreTestSuite) TestUserQuestion() {
	id := s.add(false).ID

	_, err := s.update(id, FindingUpdate{Role: types.RoleCoder, UserQuestion: "why?"})
	s.ErrorContains(err, "only the owner")
	_, err = s.update(id, FindingUpdate{Role: types.RoleReviewer, UserAnswer: "yes"})
	s.ErrorContains(err, "no question")
	_, err = s.update(id, FindingUpdate{Role: types.RoleReviewer, UserQuestion: "why?", UserAnswer: "yes"})
	s.ErrorContains(err, "ask and answer")

	s.mustUpdate(id, FindingUpdate{Role: types.RoleReviewer, UserQuestion: "why?"})
	needs := true
	waiting, err := s.store.List(s.task.ID, FindingFilter{NeedsUser: &needs})
	s.NoError(err)
	s.Len(waiting, 1)

	s.mustUpdate(id, FindingUpdate{Role: types.RoleCoder, State: types.FindingStateFixed})
	_, err = s.update(id, FindingUpdate{Role: types.RoleReviewer, State: types.FindingStateClosed})
	s.ErrorContains(err, "waiting for the user")

	f := s.mustUpdate(id, FindingUpdate{Role: types.RoleCoder, UserAnswer: "because"})
	s.Equal(types.RoleCoder, f.AnsweredBy)
	waiting, err = s.store.List(s.task.ID, FindingFilter{NeedsUser: &needs})
	s.NoError(err)
	s.Empty(waiting)

	_, err = s.update(id, FindingUpdate{Role: types.RoleReviewer, UserQuestion: "and?"})
	s.ErrorContains(err, "already answered")
}

func (s *FindingStoreTestSuite) TestFromUserNeedsAnswerToDecline() {
	id := s.add(true).ID
	s.mustUpdate(id, FindingUpdate{Role: types.RoleCoder, State: types.FindingStateDeclined, Note: "no"})

	_, err := s.update(id, FindingUpdate{Role: types.RoleReviewer, State: types.FindingStateClosed})
	s.ErrorContains(err, "came from the user")

	s.mustUpdate(id, FindingUpdate{Role: types.RoleReviewer, UserQuestion: "drop it?"})
	s.mustUpdate(id, FindingUpdate{Role: types.RoleReviewer, State: types.FindingStateClosed, UserAnswer: "drop it"})
}

func (s *FindingStoreTestSuite) TestFromUserNeedsAnswerToWithdraw() {
	id := s.add(true).ID
	withdraw := FindingUpdate{Role: types.RoleReviewer, State: types.FindingStateClosed, Note: "moot"}

	_, err := s.update(id, withdraw)
	s.ErrorContains(err, "closing it as withdrawn")

	s.mustUpdate(id, FindingUpdate{Role: types.RoleReviewer, UserQuestion: "drop it?"})
	s.mustUpdate(id, FindingUpdate{Role: types.RoleCoder, UserAnswer: "drop it"})
	f := s.mustUpdate(id, withdraw)
	s.Equal(types.FindingResolutionWithdrawn, f.Resolution)
}

func (s *FindingStoreTestSuite) TestUpdateIsAllOrNothing() {
	id := s.add(false).ID

	_, err := s.update(id, FindingUpdate{Role: types.RoleCoder, State: types.FindingStateClosed, Note: "done"})
	s.Error(err)

	f, err := s.store.Get(s.task.ID, id)
	s.NoError(err)
	s.Empty(f.AssigneeNote)
	s.Equal(types.FindingStateOpen, f.State)
}

// Roles beyond coder and reviewer cannot be parsed yet, so this skips the store.
func (s *FindingStoreTestSuite) TestOtherRoleCannotWriteNotes() {
	f := s.add(false)
	err := applyFindingUpdate(f, FindingUpdate{Role: "security", Note: "mine"})
	s.ErrorContains(err, "not security")
	s.Empty(f.OwnerNote)
	s.Empty(f.AssigneeNote)
}

func (s *FindingStoreTestSuite) TestListFilters() {
	s.add(false)
	id := s.add(false).ID
	s.mustUpdate(id, FindingUpdate{Role: types.RoleCoder, State: types.FindingStateFixed})

	fixed, err := s.store.List(s.task.ID, FindingFilter{State: types.FindingStateFixed})
	s.NoError(err)
	s.Require().Len(fixed, 1)
	s.Equal(id, fixed[0].ID)

	owned, err := s.store.List(s.task.ID, FindingFilter{Role: types.RoleCoder})
	s.NoError(err)
	s.Empty(owned)
}

func (s *FindingStoreTestSuite) TestDeleteKeepsUnclosedFindings() {
	id := s.add(false).ID
	s.ErrorContains(s.taskStore.Delete(s.task.ID), "not closed")

	finished := s.newTask()
	for _, t := range []types.TaskID{s.task.ID, finished.ID} {
		_, err := s.taskStore.Patch(t, map[string]any{"status": "completed"})
		s.NoError(err)
	}
	s.NoError(s.taskStore.DeleteCompleted(s.project.ID))
	tasks, err := s.taskStore.ListByProject(s.project.ID, true)
	s.NoError(err)
	s.Require().Len(tasks, 1)
	s.Equal(s.task.ID, tasks[0].ID)

	s.mustUpdate(id, FindingUpdate{Role: types.RoleReviewer, State: types.FindingStateClosed, Note: "n/a"})
	s.NoError(s.taskStore.Delete(s.task.ID))
	s.Equal(0, s.countFindings())
}

func (s *FindingStoreTestSuite) TestProjectDeleteRemovesFindings() {
	s.add(false)
	s.NoError(s.projectStore.Delete(s.project.ID))
	s.Equal(0, s.countFindings())
}

func (s *FindingStoreTestSuite) countFindings() int {
	var n int
	s.Require().NoError(s.db.QueryRow("SELECT COUNT(*) FROM findings").Scan(&n))
	return n
}

// Separate connections stand in for separate MCP server processes.
func (s *FindingStoreTestSuite) TestParallelWriters() {
	const writers, each = 4, 25
	var wg sync.WaitGroup
	errs := make(chan error, writers*each)

	for range writers {
		database, err := Open(s.dbPath)
		s.Require().NoError(err)
		defer database.Close()

		wg.Add(1)
		go func(store *FindingStore) {
			defer wg.Done()
			for range each {
				_, err := store.Add(s.task.ID, NewFinding{Role: types.RoleReviewer, Kind: types.FindingKindNit, What: "x"})
				errs <- err
			}
		}(NewFindingStore(database))
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		s.NoError(err)
	}
	s.Equal(writers*each, s.countFindings())
}
