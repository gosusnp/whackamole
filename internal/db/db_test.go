// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package db

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/sqlite"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenCreatesDirectory(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "whack_test_dir_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "subdir", "test.db")

	// Ensure subdir does not exist
	_, err = os.Stat(filepath.Dir(dbPath))
	assert.True(t, os.IsNotExist(err))

	db, err := Open(dbPath)
	assert.NoError(t, err)
	assert.NotNil(t, db)
	defer db.Close()

	// Check if directory was created
	info, err := os.Stat(filepath.Dir(dbPath))
	assert.NoError(t, err)
	assert.True(t, info.IsDir())

	// Check if file was created
	_, err = os.Stat(dbPath)
	assert.NoError(t, err)
}

func TestOpenCreatesPrivateDatabase(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no Unix file modes")
	}
	dir := filepath.Join(t.TempDir(), "data")
	path := filepath.Join(dir, "test.db")
	database, err := Open(path)
	require.NoError(t, err)
	defer database.Close()

	assertMode(t, 0o700, dir)
	for _, p := range []string{path, path + "-wal", path + "-shm"} {
		assertMode(t, 0o600, p)
	}
}

func TestRestrict(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no Unix file modes")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	require.NoError(t, os.Chmod(dir, 0o755))
	require.NoError(t, os.Chmod(path, 0o644))

	Restrict(path) // the WAL files are missing, which is no failure

	assertMode(t, 0o700, dir)
	assertMode(t, 0o600, path)
}

func assertMode(t *testing.T, want os.FileMode, path string) {
	t.Helper()
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, want, info.Mode().Perm(), path)
}

func TestOpenSetsWALMode(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "whack_wal_test_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "test.db")

	db, err := Open(dbPath)
	assert.NoError(t, err)
	defer db.Close()

	var journalMode string
	err = db.QueryRow("PRAGMA journal_mode;").Scan(&journalMode)
	assert.NoError(t, err)
	assert.Equal(t, "wal", journalMode)

	var synchronous int
	err = db.QueryRow("PRAGMA synchronous;").Scan(&synchronous)
	assert.NoError(t, err)
	assert.Equal(t, 1, synchronous) // 1 is NORMAL
}

func TestDropAnsweredByKeepsFindings(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	defer db.Close()

	// Not closed: that would close db.
	driver, err := sqlite.WithInstance(db, &sqlite.Config{})
	require.NoError(t, err)
	source, err := iofs.New(migrationsFS, "migrations")
	require.NoError(t, err)
	m, err := migrate.NewWithInstance("iofs", source, "sqlite", driver)
	require.NoError(t, err)
	require.NoError(t, m.Migrate(10))

	_, err = db.Exec(`INSERT INTO projects (id, name, key) VALUES (1, 'p', 'p1');
		INSERT INTO tasks (id, project_id, name, type, status) VALUES (1, 1, 't', 'feat', 'review');
		INSERT INTO findings (task_id, kind, seq, owner, assignee, what, state, user_answer, answered_by)
		VALUES (1, 'nit', 1, 'ux', 'coder', 'w', 'open', 'yes', 'ux'), (1, 'nit', 2, 'ux', 'coder', 'w', 'open', '', '')`)
	require.NoError(t, err)

	// The store reads the latest schema.
	require.NoError(t, m.Up())
	findings, err := NewFindingStore(db).List(1, FindingFilter{})
	require.NoError(t, err)
	require.Len(t, findings, 2)
	assert.Equal(t, "yes", findings[0].UserAnswer)

	require.NoError(t, m.Migrate(10))
	var answered, unanswered string
	require.NoError(t, db.QueryRow("SELECT answered_by FROM findings WHERE seq = 1").Scan(&answered))
	require.NoError(t, db.QueryRow("SELECT answered_by FROM findings WHERE seq = 2").Scan(&unanswered))
	assert.Equal(t, "ux", answered)
	assert.Empty(t, unanswered)
}

func TestReadPathMigrationKeepsSandboxEntries(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	defer db.Close()

	// Not closed: that would close db.
	driver, err := sqlite.WithInstance(db, &sqlite.Config{})
	require.NoError(t, err)
	source, err := iofs.New(migrationsFS, "migrations")
	require.NoError(t, err)
	m, err := migrate.NewWithInstance("iofs", source, "sqlite", driver)
	require.NoError(t, err)
	require.NoError(t, m.Migrate(18))

	_, err = db.Exec(`INSERT INTO projects (id, name, key) VALUES (1, 'p', 'p1');
		INSERT INTO project_sandbox_entries (project_id, kind, name, value)
		VALUES (1, 'host', 'b.com', ''), (1, 'env', 'A', 'x'), (1, 'write_dir', '/w', '')`)
	require.NoError(t, err)
	names := func() (all string) {
		require.NoError(t, db.QueryRow(`SELECT group_concat(name || '=' || value) FROM
			(SELECT name, value FROM project_sandbox_entries ORDER BY rowid)`).Scan(&all))
		return all
	}

	require.NoError(t, m.Migrate(19))
	assert.Equal(t, "b.com=,A=x,/w=", names())
	_, err = db.Exec(`INSERT INTO project_sandbox_entries (project_id, kind, name) VALUES (1, 'read_path', '/r')`)
	require.NoError(t, err)

	require.NoError(t, m.Migrate(18))
	assert.Equal(t, "b.com=,A=x,/w=", names())
}
