// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// repoRules returns the deny and ask rules of the repository's Claude Code
// settings, for a checker that does not load them: they only restrict it. cwd is
// the folder the checker starts in.
//
// Edit rules are left out, as they also stop sandboxed commands writing, builds
// included, and a sandboxed checker's edit tools are blocked anyway.
func repoRules(ctx context.Context, cwd string) (deny, ask []string, err error) {
	if resolved, err := filepath.EvalSymlinks(cwd); err == nil {
		cwd = resolved
	}
	// Claude Code takes the local settings from the root of the checkout, which
	// for a worktree is the main one.
	dirs := checkoutDirs(ctx, cwd)

	add := func(rules []string, found []any) []string {
		for _, entry := range found {
			rule, ok := entry.(string)
			if !ok || editingRule(rule) {
				continue
			}
			if rule = anchorRule(rule, cwd); !slices.Contains(rules, rule) {
				rules = append(rules, rule)
			}
		}
		return rules
	}
	for _, dir := range dirs {
		for _, name := range []string{"settings.json", "settings.local.json"} {
			path := filepath.Join(dir, ".claude", name)
			raw, err := readSettings(path)
			// An empty file holds no rules.
			if errors.Is(err, fs.ErrNotExist) || (err == nil && len(bytes.TrimSpace(raw)) == 0) {
				continue
			}
			var settings struct {
				Permissions struct {
					Deny []any `json:"deny"`
					Ask  []any `json:"ask"`
				} `json:"permissions"`
			}
			if err == nil {
				err = json.Unmarshal(raw, &settings)
			}
			if err != nil {
				// Going on would drop its rules without a word.
				return nil, nil, fmt.Errorf("cannot read the deny rules of %q: %w. The user can fix the file", path, err)
			}
			deny = add(deny, settings.Permissions.Deny)
			ask = add(ask, settings.Permissions.Ask)
		}
	}
	return deny, ask, nil
}

// checkoutDirs returns instructionDirs and, for a linked worktree, the main
// checkout.
func checkoutDirs(ctx context.Context, cwd string) []string {
	if resolved, err := filepath.EvalSymlinks(cwd); err == nil {
		cwd = resolved
	}
	dirs := instructionDirs(ctx, cwd)
	if out, err := runGit(ctx, cwd, "worktree", "list", "--porcelain"); err == nil {
		first, _, _ := strings.Cut(out, "\n")
		if main, found := strings.CutPrefix(strings.TrimRight(first, "\r"), "worktree "); found {
			if main = filepath.Clean(main); !slices.Contains(dirs, main) {
				dirs = append(dirs, main)
			}
		}
	}
	return dirs
}

// maxSettingsSize is far above what a settings file holds.
const maxSettingsSize = 1 << 20

// readSettings reads a settings file of a repository, which may be anything: a
// link to a device would be read until memory ran out, and a pipe would block.
func readSettings(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxSettingsSize {
		return nil, errors.New("not a regular file of a plausible size")
	}
	return os.ReadFile(path)
}

// editingRule reports whether rule is about changing files.
func editingRule(rule string) bool {
	tool, _, _ := strings.Cut(rule, "(")
	return slices.Contains([]string{"Edit", "Write", "MultiEdit", "NotebookEdit"}, strings.TrimSpace(tool))
}

// anchorRule makes a Read rule's /path absolute. In the repository's settings it
// is under the folder claude starts in, which is lost once passed in --settings.
// Other forms mean the same there.
func anchorRule(rule, cwd string) string {
	path, found := strings.CutPrefix(rule, "Read(/")
	if !found || strings.HasPrefix(path, "/") {
		return rule
	}
	return "Read(/" + patternPath(cwd, runtime.GOOS == "windows") + "/" + path
}
