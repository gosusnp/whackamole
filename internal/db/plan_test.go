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

type PlanStoreTestSuite struct {
	suite.Suite
	db      *sql.DB
	tasks   *TaskStore
	history *HistoryStore
	store   *PlanStore
	task    *types.Task
}

func TestPlanStoreTestSuite(t *testing.T) {
	suite.Run(t, new(PlanStoreTestSuite))
}

func (s *PlanStoreTestSuite) SetupTest() {
	database, err := Open(filepath.Join(s.T().TempDir(), "plan.db"))
	s.Require().NoError(err)
	s.db = database
	s.history = NewHistoryStore(database)
	s.tasks = NewTaskStore(database, s.history)
	s.store = NewPlanStore(database, s.history)

	project, err := NewProjectStore(database, s.history).Create("Test Project", "tp1")
	s.Require().NoError(err)
	s.task, err = s.tasks.Create(project.ID, "Task", "", "", "")
	s.Require().NoError(err)

	sessions := NewSessionStore(database, NewHistoryStore(database))
	_, err = sessions.Register(s.task.ID, types.RoleCoder, coderSession, "")
	s.Require().NoError(err)
	_, err = sessions.Register(s.task.ID, types.RoleReviewer, reviewerSession, "")
	s.Require().NoError(err)
}

func (s *PlanStoreTestSuite) TearDownTest() {
	s.NoError(s.db.Close())
}

func (s *PlanStoreTestSuite) set(titles, reviewers []string) []types.Step {
	steps, err := s.store.SetSteps(s.task.ID, coderSession, titles, reviewers)
	s.Require().NoError(err)
	return steps
}

func (s *PlanStoreTestSuite) mark(number int, status types.StepStatus) []types.Step {
	steps, err := s.store.SetStepStatus(s.task.ID, coderSession, number, string(status))
	s.Require().NoError(err)
	return steps
}

func (s *PlanStoreTestSuite) agents() []types.TaskAgent {
	task, err := s.tasks.Get(s.task.ID)
	s.Require().NoError(err)
	return task.Agents
}

func (s *PlanStoreTestSuite) TestDoneStartsTheNextStep() {
	// The first step is under way as soon as the plan is set.
	s.Equal(types.StepStatusDoing, s.set([]string{"a", "b", "c"}, nil)[0].Status)

	// The next step starts, unless one is under way.
	s.Equal([]types.Step{
		{Number: 1, Title: "a", Status: types.StepStatusDone},
		{Number: 2, Title: "b", Status: types.StepStatusDoing},
		{Number: 3, Title: "c", Status: types.StepStatusTodo},
	}, s.mark(1, types.StepStatusDone))
	s.Equal(types.StepStatusDoing, s.mark(3, types.StepStatusDoing)[2].Status)
	s.Equal(types.StepStatusDoing, s.mark(2, types.StepStatusDone)[2].Status)
}

func (s *PlanStoreTestSuite) TestSetStepsKeepsDoneSteps() {
	s.set([]string{"a", "b"}, nil)
	s.mark(1, types.StepStatusDone)

	s.Equal([]types.Step{
		{Number: 1, Title: "a", Status: types.StepStatusDone},
		{Number: 2, Title: "c", Status: types.StepStatusDoing},
	}, s.set([]string{"c"}, nil))
}

func (s *PlanStoreTestSuite) TestStepLimits() {
	for name, title := range map[string]string{
		"empty":     "  ",
		"newline":   "a\nCrew:",
		"escape":    "a\x1b[31m",
		"bidi":      "a\u202eb",
		"separator": "a\u2028b",
		"long":      strings.Repeat("a", MaxPlanLine+1),
	} {
		_, err := s.store.SetSteps(s.task.ID, coderSession, []string{title}, nil)
		s.Error(err, name)
	}

	// Done steps count towards the limit.
	s.set([]string{"a"}, nil)
	s.mark(1, types.StepStatusDone)
	_, err := s.store.SetSteps(s.task.ID, coderSession, make([]string, MaxSteps), nil)
	s.Error(err)
	titles := strings.Split(strings.Repeat("x,", MaxSteps-1)+"x", ",")
	_, err = s.store.SetSteps(s.task.ID, coderSession, titles, nil)
	s.ErrorContains(err, "at most")
	s.Len(s.set(titles[1:], nil), MaxSteps)
}

func (s *PlanStoreTestSuite) TestOnlyTheCoderWritesSteps() {
	s.set([]string{"a"}, nil)
	for _, caller := range []types.SessionID{reviewerSession, "stranger", ""} {
		_, err := s.store.SetSteps(s.task.ID, caller, []string{"b"}, nil)
		s.Error(err, caller)
		_, err = s.store.SetStepStatus(s.task.ID, caller, 1, "done")
		s.Error(err, caller)
	}
	_, err := s.store.SetStepStatus(s.task.ID, coderSession, 2, "done")
	s.ErrorContains(err, "no step 2")
}

func (s *PlanStoreTestSuite) TestReviewers() {
	s.set(nil, []string{"security", "reviewer", "reviewer"})
	s.Equal([]types.TaskAgent{
		{Role: types.RoleReviewer, Review: types.ReviewExpected},
		{Role: types.RoleSecurity, Review: types.ReviewExpected},
	}, s.agents())

	_, err := s.store.SetSteps(s.task.ID, coderSession, nil, []string{"coder"})
	s.Error(err)

	// Replacing the expected reviewers keeps consultations and reviews under way.
	s.Require().NoError(s.store.RecordOpened(s.task.ID, coderSession, types.RoleSecurity, types.PurposeAdvice, "who may write"))
	s.Require().NoError(s.store.RecordOpened(s.task.ID, coderSession, types.RoleReviewer, types.PurposeReview, ""))
	s.set(nil, nil)
	s.Equal([]types.TaskAgent{
		{Role: types.RoleReviewer, Review: types.ReviewAsked},
		{Role: types.RoleSecurity, Topic: "who may write"},
	}, s.agents())
}

func (s *PlanStoreTestSuite) TestRecordOpenedChecksItsInput() {
	record := func(caller types.SessionID, role types.Role, purpose types.Purpose, topic string) error {
		return s.store.RecordOpened(s.task.ID, caller, role, purpose, topic)
	}
	s.Error(record(reviewerSession, types.RoleReviewer, types.PurposeReview, ""))
	s.Error(record(coderSession, types.RoleCoder, types.PurposeReview, ""))
	s.Error(record(coderSession, types.RoleReviewer, types.PurposeAdvice, "a\nb"))
	s.Error(record(coderSession, types.RoleReviewer, "other", ""))
	s.Empty(s.agents())
}

func (s *PlanStoreTestSuite) TestReportDone() {
	report := func() bool {
		changed, err := s.store.ReportDone(s.task.ID, reviewerSession)
		s.Require().NoError(err)
		return changed
	}

	// A review nobody asked for is not recorded.
	s.set(nil, []string{"reviewer"})
	s.False(report())

	s.Require().NoError(s.store.RecordOpened(s.task.ID, coderSession, types.RoleReviewer, types.PurposeReview, ""))
	s.True(report())
	s.False(report())
	s.Equal(types.ReviewDone, s.agents()[0].Review)

	// Asking again reopens it.
	s.Require().NoError(s.store.RecordOpened(s.task.ID, coderSession, types.RoleReviewer, types.PurposeReview, ""))
	s.Equal(types.ReviewAsked, s.agents()[0].Review)

	for _, caller := range []types.SessionID{coderSession, "stranger"} {
		_, err := s.store.ReportDone(s.task.ID, caller)
		s.Error(err, caller)
	}
}

func (s *PlanStoreTestSuite) TestWritesJoinTheChangeFeedAndGoWithTheTask() {
	s.set([]string{"a"}, []string{"reviewer"})
	updates, err := s.history.GetUpdates(0)
	s.Require().NoError(err)
	s.Equal("plan", updates[len(updates)-1].ObjectType)

	tasks, err := s.tasks.ListByProject(s.task.ProjectID, true)
	s.Require().NoError(err)
	s.Len(tasks[0].Steps, 1)
	s.Len(tasks[0].Agents, 1)

	s.Require().NoError(s.tasks.Delete(s.task.ID))
	var rows int
	s.Require().NoError(s.db.QueryRow("SELECT (SELECT COUNT(*) FROM task_steps) + (SELECT COUNT(*) FROM task_agents)").Scan(&rows))
	s.Zero(rows)
}
