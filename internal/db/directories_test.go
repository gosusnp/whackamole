// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/gosusnp/whackamole/internal/types"
	"github.com/stretchr/testify/suite"
)

type DirectoryStoreTestSuite struct {
	suite.Suite
	db       *sql.DB
	projects *ProjectStore
	store    *DirectoryStore
	project  *types.Project
	root     string
}

func TestDirectoryStoreTestSuite(t *testing.T) {
	suite.Run(t, new(DirectoryStoreTestSuite))
}

func (s *DirectoryStoreTestSuite) SetupTest() {
	database, err := Open(filepath.Join(s.T().TempDir(), "directories.db"))
	s.Require().NoError(err)
	s.db = database
	s.projects = NewProjectStore(database, NewHistoryStore(database))
	s.store = NewDirectoryStore(database)
	s.project, err = s.projects.Create("Test Project", "myapp")
	s.Require().NoError(err)
	s.root, err = filepath.EvalSymlinks(s.T().TempDir())
	s.Require().NoError(err)
}

func (s *DirectoryStoreTestSuite) TearDownTest() {
	s.NoError(s.db.Close())
}

func (s *DirectoryStoreTestSuite) mkdir(name string) string {
	dir := filepath.Join(s.root, name)
	s.Require().NoError(os.MkdirAll(dir, 0o755))
	return dir
}

func (s *DirectoryStoreTestSuite) allows(dir string) bool {
	allowed, err := s.store.Allows(s.project.ID, dir)
	s.Require().NoError(err)
	return allowed
}

func (s *DirectoryStoreTestSuite) TestAddListRemove() {
	repo := s.mkdir("repo")
	s.Require().NoError(os.Symlink(repo, filepath.Join(s.root, "link")))

	// A symlink is stored as where it leads, so one directory is listed once.
	added, err := s.store.Add(s.project.ID, filepath.Join(s.root, "link")+"/")
	s.Require().NoError(err)
	s.Equal(types.DirectoryPath(repo), added)
	_, err = s.store.Add(s.project.ID, repo)
	s.ErrorIs(err, ErrConflict)

	for _, bad := range []string{"", "repo", "~nobody/x", filepath.Join(s.root, "missing")} {
		_, err = s.store.Add(s.project.ID, bad)
		s.ErrorIs(err, ErrInvalid, bad)
	}

	// A directory that is gone can still be removed.
	s.Require().NoError(os.RemoveAll(repo))
	_, err = s.store.Remove(s.project.ID, repo)
	s.Require().NoError(err)
	_, err = s.store.Remove(s.project.ID, repo)
	s.ErrorIs(err, ErrNotFound)
	paths, err := s.store.List(s.project.ID)
	s.Require().NoError(err)
	s.Empty(paths)
}

// A name may end in a space, which must not turn it into its sibling.
func (s *DirectoryStoreTestSuite) TestTrailingSpace() {
	spaced := s.mkdir("repo ")
	s.mkdir("repo")

	// A space that is only a slip of the hand is dropped.
	pasted, err := s.store.Add(s.project.ID, s.mkdir("other")+" ")
	s.Require().NoError(err)
	s.Equal(types.DirectoryPath(filepath.Join(s.root, "other")), pasted)

	added, err := s.store.Add(s.project.ID, spaced)
	s.Require().NoError(err)
	s.Equal(types.DirectoryPath(spaced), added)
	_, err = s.store.Remove(s.project.ID, spaced)
	s.NoError(err)
}

func (s *DirectoryStoreTestSuite) TestHomeDirectory() {
	s.T().Setenv("HOME", s.root)
	repo := s.mkdir("repo")

	added, err := s.store.Add(s.project.ID, "~/repo")
	s.Require().NoError(err)
	s.Equal(types.DirectoryPath(repo), added)
}

func (s *DirectoryStoreTestSuite) TestAllows() {
	repo := s.mkdir("repo")
	sub := s.mkdir("repo/sub")
	other := s.mkdir("repo-other")
	s.False(s.allows(repo), "nothing is listed yet")

	_, err := s.store.Add(s.project.ID, repo)
	s.Require().NoError(err)
	s.True(s.allows(repo))
	s.True(s.allows(sub))
	s.False(s.allows(s.root), "the parent is not covered")
	s.False(s.allows(other), "a shared name prefix is not containment")
	s.False(s.allows(""))
	s.False(s.allows(filepath.Join(repo, "missing")))

	// A symlink inside an allowed directory does not allow where it leads.
	link := filepath.Join(repo, "out")
	s.Require().NoError(os.Symlink(other, link))
	s.False(s.allows(link))

	// Nor does a listed directory that is replaced by a symlink.
	s.Require().NoError(os.RemoveAll(repo))
	s.Require().NoError(os.Symlink(other, repo))
	s.False(s.allows(other))
	s.False(s.allows(repo))
}

func (s *DirectoryStoreTestSuite) TestRemovedWithProject() {
	repo := s.mkdir("repo")
	_, err := s.store.Add(s.project.ID, repo)
	s.Require().NoError(err)

	s.Require().NoError(s.projects.Delete(s.project.ID))
	paths, err := s.store.List(s.project.ID)
	s.Require().NoError(err)
	s.Empty(paths)
}

func (s *DirectoryStoreTestSuite) TestProjectsFor() {
	other, err := s.projects.Create("Other", "other")
	s.Require().NoError(err)
	repo, nested, sub := s.mkdir("repo"), s.mkdir("repo/nested"), s.mkdir("repo/nested/sub")
	outside := s.mkdir("outside")
	for _, add := range []struct {
		id   types.ProjectID
		path string
	}{{s.project.ID, repo}, {other.ID, repo}, {other.ID, nested}} {
		_, err = s.store.Add(add.id, add.path)
		s.Require().NoError(err)
	}
	projectsFor := func(dir string) []types.ProjectKey {
		keys, _, err := s.store.ProjectsFor(dir)
		s.Require().NoError(err)
		return keys
	}

	s.Equal([]types.ProjectKey{"myapp", "other"}, projectsFor(repo))
	s.Equal([]types.ProjectKey{"other"}, projectsFor(sub))
	s.Empty(projectsFor(outside))

	// A symlink leading out of a listed directory is not in it.
	s.Require().NoError(os.Symlink(outside, filepath.Join(repo, "out")))
	s.Empty(projectsFor(filepath.Join(repo, "out")))

	// Unreadable is not the same as unlisted.
	_, _, err = s.store.ProjectsFor(filepath.Join(repo, "missing"))
	s.Error(err)

	// A key that fails validation never reaches agents.
	_, err = s.db.Exec("UPDATE projects SET key = 'bad key' WHERE id = ?", other.ID)
	s.Require().NoError(err)
	// Nor does it leave the directory to a listed parent, or to the project tied
	// with it.
	for _, dir := range []string{sub, repo} {
		_, _, err = s.store.ProjectsFor(dir)
		s.ErrorIs(err, ErrInvalid, dir)
		s.NotContains(err.Error(), "bad key")
	}
}
