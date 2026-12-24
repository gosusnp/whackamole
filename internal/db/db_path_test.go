// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package db

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Characters that mean something in a DSN or URI must be taken as part of the path.
func TestOpenSpecialCharacterPaths(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("? is not allowed in windows file names")
	}

	for _, name := range []string{
		"q?mark.db",
		"?leading.db",
		"dir?name/test.db",
		"query?_txlock=deferred.db",
		"hash#mark.db",
		"percent%mark.db",
		"encoded%3F%23.db",
		"a b&c=d;e+f.db",
		"file:prefixed.db",
	} {
		t.Run(name, func(t *testing.T) {
			// A relative path, so that a leading "file:" reaches the driver as is.
			t.Chdir(t.TempDir())

			database, err := Open(name)
			require.NoError(t, err)
			defer database.Close()

			assert.FileExists(t, name)
			var files []string
			require.NoError(t, filepath.WalkDir(".", func(path string, d os.DirEntry, err error) error {
				if err == nil && !d.IsDir() {
					files = append(files, path)
				}
				return err
			}))
			for _, f := range files {
				assert.Contains(t, []string{name, name + "-wal", name + "-shm"}, filepath.ToSlash(f))
			}

			var foreignKeys, busyTimeout int
			require.NoError(t, database.QueryRow("PRAGMA foreign_keys").Scan(&foreignKeys))
			require.NoError(t, database.QueryRow("PRAGMA busy_timeout").Scan(&busyTimeout))
			assert.Equal(t, 1, foreignKeys)
			assert.Equal(t, 5000, busyTimeout)

			// With immediate transactions, a second one cannot even begin.
			other, err := Open(name)
			require.NoError(t, err)
			defer other.Close()
			_, err = other.Exec("PRAGMA busy_timeout = 0")
			require.NoError(t, err)

			tx, err := database.Begin()
			require.NoError(t, err)
			defer func() { _ = tx.Rollback() }()

			otherTx, err := other.Begin()
			if !assert.ErrorContains(t, err, "SQLITE_BUSY") {
				_ = otherTx.Rollback()
			}
		})
	}
}
