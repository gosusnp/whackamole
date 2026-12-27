// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/gosusnp/whackamole/internal/types"
)

// DirectoryStore holds the directories in which a project's commands and checker
// mode apply, and which make it the default project.
type DirectoryStore struct {
	db *sql.DB
}

func NewDirectoryStore(db *sql.DB) *DirectoryStore {
	return &DirectoryStore{db: db}
}

func invalidDirectory(format string, args ...any) error {
	return invalidf("invalid directory: "+format, args...)
}

// absDirectory returns path cleaned, with a leading ~ expanded. A relative path
// is refused, as it would be resolved against this process's own directory.
func absDirectory(path string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("failed to find the home directory: %w", err)
		}
		path = filepath.Join(home, strings.TrimPrefix(path, "~"))
	}
	if !filepath.IsAbs(path) {
		return "", invalidDirectory("enter an absolute path, such as ~/work/app")
	}
	return filepath.Clean(path), nil
}

// Add allows a directory for a project and returns it as stored.
func (s *DirectoryStore) Add(projectID types.ProjectID, path string) (types.DirectoryPath, error) {
	path, err := absDirectory(path)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		// Pasted text often ends in a space, but so may a name: the path as
		// given comes first.
		resolved, err = filepath.EvalSymlinks(filepath.Clean(strings.TrimRight(path, " \t\r\n")))
	}
	if err != nil {
		return "", invalidDirectory("no such directory: %q", path)
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return "", invalidDirectory("no such directory: %q", path)
	}
	// The path is shown to agents and in commands the user may copy.
	if strings.ContainsFunc(resolved, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return "", invalidDirectory("%q has characters that cannot be printed", resolved)
	}

	res, err := s.db.Exec(`INSERT INTO project_directories (project_id, path) VALUES (?, ?)
		ON CONFLICT (project_id, path) DO NOTHING`, projectID, resolved)
	if err != nil {
		return "", fmt.Errorf("failed to add directory: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return "", fmt.Errorf("failed to add directory: %w", err)
	}
	if n == 0 {
		return "", conflictf("the project already allows %q", resolved)
	}
	return types.DirectoryPath(resolved), nil
}

// Remove disallows a directory, which need not exist any more, and returns it as
// it was stored.
func (s *DirectoryStore) Remove(projectID types.ProjectID, path string) (types.DirectoryPath, error) {
	path, err := absDirectory(path)
	if err != nil {
		return "", err
	}
	// The path as given comes first: it may since have become a symlink.
	candidates := []string{path}
	if resolved, err := filepath.EvalSymlinks(path); err == nil && resolved != path {
		candidates = append(candidates, resolved)
	}
	for _, candidate := range candidates {
		res, err := s.db.Exec("DELETE FROM project_directories WHERE project_id = ? AND path = ?", projectID, candidate)
		if err != nil {
			return "", fmt.Errorf("failed to remove directory: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return "", fmt.Errorf("failed to remove directory: %w", err)
		}
		if n > 0 {
			return types.DirectoryPath(candidate), nil
		}
	}
	return "", notFoundf("directory not found: %q", path)
}

// List returns the directories of a project, in the order added.
func (s *DirectoryStore) List(projectID types.ProjectID) ([]types.DirectoryPath, error) {
	rows, err := s.db.Query("SELECT path FROM project_directories WHERE project_id = ? ORDER BY rowid", projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to list directories: %w", err)
	}
	defer rows.Close()

	paths := []types.DirectoryPath{}
	for rows.Next() {
		var path types.DirectoryPath
		if err := rows.Scan(&path); err != nil {
			return nil, fmt.Errorf("failed to scan directory: %w", err)
		}
		paths = append(paths, path)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error during row iteration: %w", err)
	}
	return paths, nil
}

// Allows reports whether dir is one of the project's directories or inside one.
// A directory that cannot be read is not allowed.
func (s *DirectoryStore) Allows(projectID types.ProjectID, dir string) (bool, error) {
	paths, err := s.List(projectID)
	if err != nil {
		return false, err
	}
	if !filepath.IsAbs(dir) {
		return false, nil
	}
	// Resolved first: a symlink inside an allowed directory may lead out of it.
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return false, nil
	}
	matches, _ := nearestListed(dir, paths)
	return len(matches) > 0, nil
}

// ProjectsFor returns the keys of the projects that list dir or, failing that,
// its nearest listed parent, and that directory. Several projects may list it.
// Unlike Allows, it fails on a dir it cannot read: a caller must not take that
// for a directory no project lists.
func (s *DirectoryStore) ProjectsFor(dir string) ([]types.ProjectKey, string, error) {
	if !filepath.IsAbs(dir) {
		return nil, "", invalidDirectory("%q is not an absolute path", dir)
	}
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, "", fmt.Errorf("failed to resolve the directory: %w", err)
	}

	rows, err := s.db.Query(`SELECT p.key, d.path FROM project_directories d
		JOIN projects p ON p.id = d.project_id ORDER BY p.key`)
	if err != nil {
		return nil, "", fmt.Errorf("failed to list directories: %w", err)
	}
	defer rows.Close()

	var keys []types.ProjectKey
	var paths []types.DirectoryPath
	for rows.Next() {
		var key types.ProjectKey
		var path types.DirectoryPath
		if err := rows.Scan(&key, &path); err != nil {
			return nil, "", fmt.Errorf("failed to scan directory: %w", err)
		}
		keys = append(keys, key)
		paths = append(paths, path)
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("error during row iteration: %w", err)
	}

	matches, level := nearestListed(dir, paths)
	var found []types.ProjectKey
	for _, i := range matches {
		// Old rows may hold a key that must not reach agents or messages. Its
		// directory is still listed, so this is not "no match".
		if keys[i].Validate() != nil {
			return nil, "", invalidDirectory("%q is listed by a project with an invalid key", level)
		}
		found = append(found, keys[i])
	}
	// One project may list a directory under two spellings.
	return slices.Compact(found), level, nil
}

// AlsoListedBy returns the other projects that list dir, a directory just added
// to the project of key.
func (s *DirectoryStore) AlsoListedBy(key types.ProjectKey, dir types.DirectoryPath) ([]types.ProjectKey, error) {
	keys, _, err := s.ProjectsFor(string(dir))
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(keys, func(k types.ProjectKey) bool { return k == key }), nil
}

// nearestListed walks up from dir, which has its symlinks resolved, to the first
// directory that paths lists. It returns the indexes of the paths naming it, and
// that directory.
func nearestListed(dir string, paths []types.DirectoryPath) ([]int, string) {
	listed := make([]os.FileInfo, len(paths))
	for i, path := range paths {
		// A stored path that has become a symlink, or was written by hand in
		// another form, must not match where it now leads.
		resolved, err := filepath.EvalSymlinks(string(path))
		if err != nil || resolved != string(path) || !filepath.IsAbs(resolved) {
			continue
		}
		if info, err := os.Stat(resolved); err == nil {
			listed[i] = info
		}
	}

	for {
		// Compared as files, as a path can be written in more than one way.
		if info, err := os.Stat(dir); err == nil {
			var matches []int
			for i, l := range listed {
				if l != nil && os.SameFile(info, l) {
					matches = append(matches, i)
				}
			}
			if len(matches) > 0 {
				return matches, dir
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, ""
		}
		dir = parent
	}
}
