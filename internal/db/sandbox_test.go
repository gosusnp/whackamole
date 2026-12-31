// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package db

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gosusnp/whackamole/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

type SandboxStoreSuite struct {
	suite.Suite
	projects *ProjectStore
	store    *SandboxStore
	project  types.ProjectID
}

func (s *SandboxStoreSuite) SetupTest() {
	conn, err := Open(filepath.Join(s.T().TempDir(), "test.db"))
	s.Require().NoError(err)
	s.T().Cleanup(func() { _ = conn.Close() })
	s.projects = NewProjectStore(conn)
	s.store = NewSandboxStore(conn)
	p, err := s.projects.Create("App", "app")
	s.Require().NoError(err)
	s.project = p.ID
}

func (s *SandboxStoreSuite) TestDefaultsAndFlags() {
	// A new project is sandboxed and ignores repository settings.
	p, err := s.projects.Get(s.project)
	s.Require().NoError(err)
	s.True(p.CheckerSandbox)
	s.False(p.CheckerRepoSettings)

	p, err = s.projects.SetCheckerSandbox(s.project, false)
	s.Require().NoError(err)
	s.False(p.CheckerSandbox)
	p, err = s.projects.SetCheckerRepoSettings(s.project, true)
	s.Require().NoError(err)
	s.True(p.CheckerRepoSettings)
}

func (s *SandboxStoreSuite) TestAddAndRemove() {
	dir, err := filepath.EvalSymlinks(s.T().TempDir())
	s.Require().NoError(err)
	// A cache directory that does not exist yet is accepted.
	cache := filepath.Join(dir, "cache")
	entries := types.SandboxEntries{
		WriteDirs: []types.DirectoryPath{types.DirectoryPath(cache)},
		Hosts:     []string{"Example.com"},
		Env:       []types.EnvVar{{Name: "GOCACHE", Value: cache}},
	}
	added, err := s.store.Add(s.project, entries)
	s.Require().NoError(err)
	s.Equal([]string{"example.com"}, added.Hosts)

	// Adding again replaces a variable and duplicates nothing.
	_, err = s.store.Add(s.project, types.SandboxEntries{Env: []types.EnvVar{{Name: "GOCACHE", Value: "x"}}})
	s.Require().NoError(err)
	got, invalid, err := s.store.List(s.project)
	s.Require().NoError(err)
	s.Empty(invalid)
	s.Equal([]types.EnvVar{{Name: "GOCACHE", Value: "x"}}, got.Env)
	s.Len(got.WriteDirs, 1)

	// One missing entry removes nothing.
	err = s.store.Remove(s.project, types.SandboxEntries{Hosts: []string{"example.com", "other.com"}})
	s.ErrorIs(err, ErrNotFound)
	got, _, err = s.store.List(s.project)
	s.Require().NoError(err)
	s.Len(got.Hosts, 1)

	s.Require().NoError(s.store.Remove(s.project, entries))
	got, _, err = s.store.List(s.project)
	s.Require().NoError(err)
	s.Equal(emptyEntries(), got)
}

func (s *SandboxStoreSuite) TestMalformedIsRefused() {
	for _, entries := range []types.SandboxEntries{
		{},
		{WriteDirs: []types.DirectoryPath{"relative"}},
		{WriteDirs: []types.DirectoryPath{"/tmp/*"}},
		{Hosts: []string{"https://example.com"}},
		{Hosts: []string{"example.com:443"}},
		{Env: []types.EnvVar{{Name: "A B"}}},
		{Env: []types.EnvVar{{Name: "A", Value: "x\ny"}}},
		// One bad value stores none of the others.
		{Hosts: []string{"ok.com", "bad host"}},
	} {
		_, err := s.store.Add(s.project, entries)
		s.ErrorIs(err, ErrInvalid, "%+v", entries)
	}
	got, _, err := s.store.List(s.project)
	s.Require().NoError(err)
	s.Equal(emptyEntries(), got)
}

func (s *SandboxStoreSuite) TestWarnings() {
	home, err := filepath.EvalSymlinks(s.T().TempDir())
	s.Require().NoError(err)
	s.T().Setenv("HOME", home)
	bin := filepath.Join(home, "bin")
	s.T().Setenv("PATH", bin)
	dbPath := filepath.Join(home, "data", "whack.db")
	s.Require().NoError(os.MkdirAll(filepath.Dir(dbPath), 0o700))

	// Each of these weakens the sandbox.
	for _, dir := range []string{"/", home, filepath.Join(home, ".ssh"), bin, filepath.Dir(dbPath)} {
		e := types.SandboxEntries{WriteDirs: []types.DirectoryPath{types.DirectoryPath(dir)}}
		s.Len(SandboxWarnings(e, dbPath), 1, dir)
	}
	for _, host := range []string{"*", "*.com", "localhost", "10.0.0.1"} {
		s.Len(SandboxWarnings(types.SandboxEntries{Hosts: []string{host}}, dbPath), 1, host)
	}
	for _, name := range []string{"PATH", "https_proxy", "ANTHROPIC_BASE_URL"} {
		s.Len(SandboxWarnings(types.SandboxEntries{Env: []types.EnvVar{{Name: name}}}, dbPath), 1, name)
	}
	// Ordinary values do not.
	s.Empty(SandboxWarnings(types.SandboxEntries{
		WriteDirs: []types.DirectoryPath{types.DirectoryPath(filepath.Join(home, ".cache"))},
		Hosts:     []string{"proxy.golang.org", "*.example.com"},
		Env:       []types.EnvVar{{Name: "GOCACHE"}},
	}, dbPath))
}

func TestSandboxStoreSuite(t *testing.T) {
	suite.Run(t, new(SandboxStoreSuite))
}

func (s *SandboxStoreSuite) TestCoderAndDoctorStayApart() {
	tasks := NewTaskStore(s.projects.db)
	sessions := NewSessionStore(s.projects.db)
	for range 3 {
		_, err := tasks.Create(s.project, "Task", "", "", "")
		s.Require().NoError(err)
	}
	register := func(task types.TaskID, role types.Role, id types.SessionID) error {
		_, err := sessions.Register(task, role, id, "/tmp")
		return err
	}
	s.Require().NoError(register(1, types.RoleCoder, "coder"))
	s.Require().NoError(register(2, types.RoleDoctor, "doctor"))

	// Neither the task nor the session can hold both.
	s.Error(register(1, types.RoleDoctor, "other"))
	s.Error(register(2, types.RoleCoder, "other"))
	s.Error(register(3, types.RoleDoctor, "coder"))
	s.Error(register(3, types.RoleCoder, "doctor"))
	// A task with a checker was not set up for a doctor.
	s.Require().NoError(register(3, types.RoleReviewer, "reviewer"))
	s.Error(register(3, types.RoleDoctor, "other"))
	// A doctor may register again, and its checker may join.
	s.NoError(register(2, types.RoleDoctor, "doctor"))
	s.NoError(register(2, types.RoleReviewer, "diagnostic"))
	s.NoError(register(2, types.RoleDoctor, "doctor"))

	// The doctor starts checkers, and neither lead.
	roles, lead, err := sessions.CheckCanOpenCrew(2, "doctor", []string{"reviewer"})
	s.Require().NoError(err)
	s.Equal(types.RoleDoctor, lead)
	s.Equal([]types.Role{types.RoleReviewer}, roles)
	_, _, err = sessions.CheckCanOpenCrew(2, "doctor", []string{"coder"})
	s.Error(err)

	// Releasing the doctor releases its checkers, briefed to diagnose.
	s.Require().NoError(sessions.Release(2, types.RoleDoctor))
	crew, err := sessions.List(2)
	s.Require().NoError(err)
	s.Empty(crew)
}

func (s *SandboxStoreSuite) TestEntriesNotUsedAreNamed() {
	dir, err := filepath.EvalSymlinks(s.T().TempDir())
	s.Require().NoError(err)
	cache := filepath.Join(dir, "cache")
	_, err = s.store.Add(s.project, types.SandboxEntries{WriteDirs: []types.DirectoryPath{types.DirectoryPath(cache)}})
	s.Require().NoError(err)
	// It has since become a link, which must not be followed.
	s.Require().NoError(os.Symlink(s.T().TempDir(), cache))

	got, invalid, err := s.store.List(s.project)
	s.Require().NoError(err)
	s.Empty(got.WriteDirs)
	s.Require().Len(invalid, 1)
	s.Equal(cache, invalid[0].Name)
	// The name shown removes it.
	s.Require().NoError(s.store.Remove(s.project, types.SandboxEntries{WriteDirs: []types.DirectoryPath{types.DirectoryPath(invalid[0].Name)}}))
}

func TestSandboxWarningsIgnoreSpelling(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	require.NoError(t, os.Mkdir(filepath.Join(home, ".ssh"), 0o700))
	other := filepath.Join(home, ".SSH")
	if _, err := os.Stat(other); err != nil {
		t.Skip("this filesystem tells the two spellings apart")
	}

	// The same folder under another spelling is warned about too.
	warnings := SandboxWarnings(types.SandboxEntries{WriteDirs: []types.DirectoryPath{types.DirectoryPath(other)}}, "")
	assert.Len(t, warnings, 1)
}

func (s *SandboxStoreSuite) TestReadPaths() {
	dir, err := filepath.EvalSymlinks(s.T().TempDir())
	s.Require().NoError(err)
	file := filepath.Join(dir, "file")
	s.Require().NoError(os.WriteFile(file, nil, 0o600))
	entries := types.SandboxEntries{ReadPaths: []types.ReadPath{types.ReadPath(file)}}

	added, err := s.store.Add(s.project, entries)
	s.Require().NoError(err)
	s.Equal(entries.ReadPaths, added.ReadPaths)
	got, invalid, err := s.store.List(s.project)
	s.Require().NoError(err)
	s.Empty(invalid)
	s.Equal(entries.ReadPaths, got.ReadPaths)

	// A path that now leads elsewhere, such as into ~/.ssh, is not used.
	s.Require().NoError(os.Remove(file))
	s.Require().NoError(os.Symlink(s.T().TempDir(), file))
	got, invalid, err = s.store.List(s.project)
	s.Require().NoError(err)
	s.Empty(got.ReadPaths)
	s.Require().Len(invalid, 1)
	s.Equal("read", invalid[0].Kind)

	s.Require().NoError(s.store.Remove(s.project, entries))

	for _, path := range []string{"relative", dir + "/*", dir + "/a(b)", dir + "/{a}", dir + "/a "} {
		_, err := s.store.Add(s.project, types.SandboxEntries{ReadPaths: []types.ReadPath{types.ReadPath(path)}})
		s.ErrorIs(err, ErrInvalid, path)
	}
}

func TestLiftedBlocks(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	write := func(name string) string {
		path := filepath.Join(home, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		require.NoError(t, os.WriteFile(path, nil, 0o600))
		return path
	}
	npmrc := write("dotfiles/npmrc")
	require.NoError(t, os.Symlink(npmrc, filepath.Join(home, ".npmrc")))
	key := write(".ssh/id")
	env := write("work/app/.ENV.test")
	hidden := write(".ssh/.env")

	// The block is lifted on the path itself, by its name or its target.
	for _, path := range []string{npmrc, filepath.Join(home, ".npmrc")} {
		assert.Equal(t, Lift{Credentials: []string{".npmrc"}}, LiftedBlocks(path, home), path)
	}
	assert.Equal(t, Lift{Credentials: []string{".ssh"}}, LiftedBlocks(filepath.Join(home, ".ssh"), home))
	assert.Equal(t, Lift{EnvFile: true}, LiftedBlocks(env, home))

	require.NoError(t, os.Symlink(home, filepath.Join(home, ".kube")))

	// Never by what holds it, is inside it, or does not exist. The home
	// directory lifts nothing, though a credential path links to it.
	for _, path := range []string{
		home, filepath.Dir(home), filepath.Join(home, "dotfiles"), filepath.Dir(env),
		key, hidden, filepath.Join(home, ".aws"),
	} {
		assert.Equal(t, Lift{}, LiftedBlocks(path, home), path)
	}
}

func TestReadPathWarnings(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	t.Setenv("HOME", home)
	for _, name := range []string{".npmrc", ".ssh/id", ".config/app/x", "work/.env", "work/a"} {
		path := filepath.Join(home, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		require.NoError(t, os.WriteFile(path, nil, 0o600))
	}

	for path, want := range map[string]string{
		".npmrc":      "lifts the block on ~/.npmrc",
		"work/.env":   "the Read tool stays blocked",
		".ssh/id":     "stays blocked, as it is in ~/.ssh",
		"":            "holds your home directory",
		".netrc":      "will lift the block on ~/.netrc once it exists",
		"work/.envrc": "once it exists",
		".config/app": `is in "` + filepath.Join(home, ".config") + `"`,
		".config":     `.config" may hold private data`,
		"work/a":      "",
	} {
		got := SandboxWarnings(types.SandboxEntries{
			ReadPaths: []types.ReadPath{types.ReadPath(filepath.Join(home, path))},
		}, "")
		if want == "" {
			assert.Empty(t, got, path)
			continue
		}
		require.Len(t, got, 1, path)
		assert.Contains(t, got[0], want, path)
	}

	// A directory that holds something private.
	database := filepath.Join(home, "work", "a")
	got := SandboxWarnings(types.SandboxEntries{
		ReadPaths: []types.ReadPath{types.ReadPath(filepath.Dir(database))},
	}, database)
	require.Len(t, got, 1)
	assert.Contains(t, got[0], `holds "`+database+`"`)
}
