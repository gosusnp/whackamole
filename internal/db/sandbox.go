// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package db

import (
	"database/sql"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/gosusnp/whackamole/internal/types"
)

const (
	sandboxReadPath = "read_path"
	sandboxWriteDir = "write_dir"
	sandboxHost     = "host"
	sandboxEnv      = "env"
)

var (
	// hostPattern is a host name, a *.domain or a lone *. No scheme, port or path.
	hostPattern = regexp.MustCompile(`^(\*|(\*\.)?[a-z0-9-]+(\.[a-z0-9-]+)*)$`)
	envPattern  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// SandboxStore holds what projects add to the sandbox of their checkers. Values
// that weaken it are stored: SandboxWarnings tells the user which. Only
// malformed ones are refused.
type SandboxStore struct {
	db *sql.DB
}

func NewSandboxStore(db *sql.DB) *SandboxStore {
	return &SandboxStore{db: db}
}

type sandboxRow struct{ kind, name, value string }

func invalidSandbox(format string, args ...any) error {
	return invalidf("invalid sandbox entry: "+format, args...)
}

func printable(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) })
}

// sandboxPath returns path as stored. Unlike an allowed directory it need not
// exist: a cache is often created by the first build.
func sandboxPath(path string) (string, error) {
	path, err := absDirectory(path)
	if err != nil {
		return "", err
	}
	path = ResolveExisting(path)
	if !printable(path) {
		return "", invalidSandbox("%q has characters that cannot be printed", path)
	}
	// The sandbox would read these as a pattern.
	if strings.ContainsAny(path, "*?[]") {
		return "", invalidSandbox("%q has pattern characters", path)
	}
	return path, nil
}

// sandboxRead is sandboxPath for a path that goes into a permission rule.
func sandboxRead(path string) (string, error) {
	path, err := sandboxPath(path)
	if err != nil {
		return "", err
	}
	// A rule would not take these as written. On Windows \ separates.
	unsafe := "{}()"
	if filepath.Separator != '\\' {
		unsafe += `\`
	}
	if strings.ContainsAny(path, unsafe) || strings.TrimRight(path, " ") != path {
		return "", invalidSandbox("%q cannot be a read path: it has { } ( ) or \\, or ends in a space", path)
	}
	return path, nil
}

// ResolveExisting resolves the symlinks of the part of path that exists.
func ResolveExisting(path string) string {
	rest := ""
	for dir := path; ; dir = filepath.Dir(dir) {
		if resolved, err := filepath.EvalSymlinks(dir); err == nil {
			return filepath.Join(resolved, rest)
		}
		if filepath.Dir(dir) == dir {
			return path
		}
		rest = filepath.Join(filepath.Base(dir), rest)
	}
}

// check returns the row as stored, or why it is malformed.
func (r sandboxRow) check() (sandboxRow, error) {
	switch r.kind {
	case sandboxReadPath:
		path, err := sandboxRead(r.name)
		if err != nil {
			return r, err
		}
		r.name = path
	case sandboxWriteDir:
		dir, err := sandboxPath(r.name)
		if err != nil {
			return r, err
		}
		r.name = dir
	case sandboxHost:
		r.name = strings.ToLower(strings.TrimSpace(r.name))
		if !hostPattern.MatchString(r.name) {
			return r, invalidSandbox("%q is not a host name, such as example.com or *.example.com", r.name)
		}
	case sandboxEnv:
		if !envPattern.MatchString(r.name) {
			return r, invalidSandbox("%q is not a variable name", r.name)
		}
		if !printable(r.value) {
			return r, invalidSandbox("the value of %s has characters that cannot be printed", r.name)
		}
	default:
		return r, invalidSandbox("unknown kind %q", r.kind)
	}
	return r, nil
}

func sandboxRows(e types.SandboxEntries) []sandboxRow {
	var rows []sandboxRow
	for _, p := range e.ReadPaths {
		rows = append(rows, sandboxRow{kind: sandboxReadPath, name: string(p)})
	}
	for _, d := range e.WriteDirs {
		rows = append(rows, sandboxRow{kind: sandboxWriteDir, name: string(d)})
	}
	for _, h := range e.Hosts {
		rows = append(rows, sandboxRow{kind: sandboxHost, name: h})
	}
	for _, v := range e.Env {
		rows = append(rows, sandboxRow{sandboxEnv, v.Name, v.Value})
	}
	return rows
}

func (e *sandboxRow) addTo(entries *types.SandboxEntries) {
	switch e.kind {
	case sandboxReadPath:
		entries.ReadPaths = append(entries.ReadPaths, types.ReadPath(e.name))
	case sandboxWriteDir:
		entries.WriteDirs = append(entries.WriteDirs, types.DirectoryPath(e.name))
	case sandboxHost:
		entries.Hosts = append(entries.Hosts, e.name)
	case sandboxEnv:
		entries.Env = append(entries.Env, types.EnvVar{Name: e.name, Value: e.value})
	}
}

func emptyEntries() types.SandboxEntries {
	return types.SandboxEntries{ReadPaths: []types.ReadPath{}, WriteDirs: []types.DirectoryPath{},
		Hosts: []string{}, Env: []types.EnvVar{}}
}

// Add stores all of the entries or none, and returns them as stored. A variable
// already set gets the new value.
func (s *SandboxStore) Add(projectID types.ProjectID, entries types.SandboxEntries) (types.SandboxEntries, error) {
	added := emptyEntries()
	rows := sandboxRows(entries)
	if len(rows) == 0 {
		return added, invalidSandbox("nothing to add: name a read path, write directory, host or variable (--read, --write, --host, --env)")
	}
	for i := range rows {
		row, err := rows[i].check()
		if err != nil {
			return added, err
		}
		rows[i] = row
	}

	tx, err := s.db.Begin()
	if err != nil {
		return added, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	for _, r := range rows {
		_, err := tx.Exec(`INSERT INTO project_sandbox_entries (project_id, kind, name, value) VALUES (?, ?, ?, ?)
			ON CONFLICT (project_id, kind, name) DO UPDATE SET value = excluded.value`,
			projectID, r.kind, r.name, r.value)
		if err != nil {
			return emptyEntries(), constraintError(fmt.Errorf("failed to add sandbox entry: %w", err))
		}
		r.addTo(&added)
	}
	if err := tx.Commit(); err != nil {
		return emptyEntries(), fmt.Errorf("failed to commit transaction: %w", err)
	}
	return added, nil
}

// Remove removes all of the entries or none. Variables are named, their values
// ignored.
func (s *SandboxStore) Remove(projectID types.ProjectID, entries types.SandboxEntries) error {
	rows := sandboxRows(entries)
	if len(rows) == 0 {
		return invalidSandbox("nothing to remove: name a read path, write directory, host or variable (--read, --write, --host, --env)")
	}

	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	for _, r := range rows {
		// The name as given comes first: a stored path may since have become a
		// symlink, or be malformed.
		candidates := []string{r.name}
		if checked, err := r.check(); err == nil && checked.name != r.name {
			candidates = append(candidates, checked.name)
		}
		var removed int64
		for _, name := range candidates {
			res, err := tx.Exec("DELETE FROM project_sandbox_entries WHERE project_id = ? AND kind = ? AND name = ?",
				projectID, r.kind, name)
			if err != nil {
				return fmt.Errorf("failed to remove sandbox entry: %w", err)
			}
			if removed, err = res.RowsAffected(); err != nil {
				return fmt.Errorf("failed to remove sandbox entry: %w", err)
			}
			if removed > 0 {
				break
			}
		}
		if removed == 0 {
			return notFoundf("sandbox entry not found: %q", r.name)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}
	return nil
}

// kindNames are the kinds as the CLI and web UI name them.
var kindNames = map[string]string{sandboxReadPath: "read", sandboxWriteDir: "write", sandboxHost: "host", sandboxEnv: "env"}

// List returns the entries of a project, and apart those left out: rows written
// by hand, and directories that lead elsewhere than when stored.
func (s *SandboxStore) List(projectID types.ProjectID) (entries types.SandboxEntries, invalid []types.InvalidEntry, err error) {
	entries, invalid = emptyEntries(), []types.InvalidEntry{}
	rows, err := s.db.Query(`SELECT kind, name, value FROM project_sandbox_entries
		WHERE project_id = ? ORDER BY rowid`, projectID)
	if err != nil {
		return entries, invalid, fmt.Errorf("failed to list sandbox entries: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var r sandboxRow
		if err := rows.Scan(&r.kind, &r.name, &r.value); err != nil {
			return entries, invalid, fmt.Errorf("failed to scan sandbox entry: %w", err)
		}
		checked, err := r.check()
		reason := ""
		switch {
		case err != nil:
			reason = err.Error()
		case checked.name != r.name:
			reason = fmt.Sprintf("it now leads to %q", checked.name)
		}
		if reason != "" {
			invalid = append(invalid, types.InvalidEntry{Kind: kindNames[r.kind], Name: r.name, Reason: reason})
			continue
		}
		r.addTo(&entries)
	}
	if err := rows.Err(); err != nil {
		return entries, invalid, fmt.Errorf("error during row iteration: %w", err)
	}
	return entries, invalid, nil
}

// riskyEnv are variables that change what runs, or where the session connects.
var (
	riskyEnv         = []string{"PATH", "HOME", "SHELL", "TMPDIR", "BASH_ENV", "NODE_OPTIONS", "GOFLAGS", "XDG_CONFIG_HOME"}
	riskyEnvPrefixes = []string{"CLAUDE_", "ANTHROPIC_", "LD_", "DYLD_", "GIT_", "WHACK_"}
	shellFiles       = []string{".zshrc", ".zshenv", ".zprofile", ".bashrc", ".bash_profile", ".profile"}
)

// SandboxWarnings says which of the entries weaken the sandbox. dbPath is the
// database in use.
func SandboxWarnings(e types.SandboxEntries, dbPath string) []string {
	var warnings []string
	warn := func(format string, args ...any) { warnings = append(warnings, fmt.Sprintf(format, args...)) }

	home, _ := os.UserHomeDir()
	for _, p := range e.ReadPaths {
		if reason := riskyRead(string(p), home, dbPath); reason != "" {
			warn("read path %q %s", p, reason)
		}
	}
	for _, d := range e.WriteDirs {
		if reason := riskyDir(string(d), home, dbPath); reason != "" {
			warn("write directory %q %s", d, reason)
		}
	}
	for _, h := range e.Hosts {
		labels := strings.Split(h, ".")
		switch {
		case h == "*" || (labels[0] == "*" && len(labels) < 3):
			warn("host %q lets sandboxed code send data almost anywhere", h)
		case h == "localhost" || labels[len(labels)-1] == "local" || net.ParseIP(h) != nil:
			warn("host %q reaches this machine or the local network", h)
		}
	}
	for _, v := range e.Env {
		name := strings.ToUpper(v.Name)
		if slices.Contains(riskyEnv, name) || strings.HasSuffix(name, "_PROXY") ||
			slices.ContainsFunc(riskyEnvPrefixes, func(p string) bool { return strings.HasPrefix(name, p) }) {
			warn("variable %s changes what checkers run or connect to", v.Name)
		}
	}
	return warnings
}

// within reports whether path is dir or inside it. What exists is also compared
// as files, as a filesystem may take more than one spelling of a path.
func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return true
	}
	target, err := os.Stat(dir)
	if err != nil {
		return false
	}
	for {
		if info, err := os.Stat(path); err == nil && os.SameFile(info, target) {
			return true
		}
		parent := filepath.Dir(path)
		if parent == path {
			return false
		}
		path = parent
	}
}

// riskyDir says why writing under dir weakens the sandbox, or returns "".
func riskyDir(dir, home, dbPath string) string {
	if home != "" && within(ResolveExisting(home), dir) {
		return "holds your home directory"
	}
	var protected []string
	if home != "" {
		for _, name := range append([]string{".claude", ".claude.json", ".ssh", ".whackamole.yaml", ".gitconfig", ".config",
			filepath.Join("Library", "LaunchAgents")}, shellFiles...) {
			protected = append(protected, filepath.Join(home, name))
		}
	}
	if abs, err := filepath.Abs(dbPath); err == nil && dbPath != "" {
		protected = append(protected, abs)
	}
	for _, p := range protected {
		p = ResolveExisting(p)
		if within(p, dir) || within(dir, p) {
			return fmt.Sprintf("gives write access to %q", p)
		}
	}
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(p) {
			continue
		}
		p = ResolveExisting(p)
		if within(p, dir) || within(dir, p) {
			return fmt.Sprintf("can change programs found on your PATH, in %q", p)
		}
	}
	return ""
}
