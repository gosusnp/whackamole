// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
)

// credentialRules returns the deny rules that keep a checker working in cwd from
// reading db.CredentialPaths, but for those lifted, and the paths left readable
// because the checkout is inside them. Claude Code also applies the rules to
// sandboxed commands. No allow rule overrides them, but a sandbox allowRead entry naming a
// blocked path exactly, in settings the checker loads, re-opens it to those
// commands.
func credentialRules(ctx context.Context, cwd string, lifted []string) (rules, readable []string, err error) {
	home := homeDir()
	if home == "" {
		return nil, nil, errors.New("not started: the home directory is unknown, so credential files cannot be blocked. Tell the user")
	}
	// Only cwd: what git names as the checkout or its worktrees can be forged
	// under .git, such as with core.worktree, to lift any block.
	if resolved, err := filepath.EvalSymlinks(cwd); err == nil {
		cwd = resolved
	}
	for _, name := range db.CredentialPaths {
		if slices.Contains(lifted, name) {
			continue
		}
		spellings := credentialSpellings(home, name)
		path := spellings[0]
		if info, err := os.Stat(path); err == nil {
			// A link to a device, as used to turn history off, holds nothing,
			// and blocking /dev/null would break commands.
			if info.Mode()&os.ModeDevice != 0 {
				continue
			}
			if holds(info, cwd) {
				readable = append(readable, "~/"+name)
				continue
			}
		}
		for _, p := range spellings {
			rule := "Read(/" + patternPath(p, runtime.GOOS == "windows")
			rules = append(rules, rule+")", rule+"/**)")
		}
	}
	return rules, readable, nil
}

// credentialSpellings returns where name of db.CredentialPaths is under home:
// the link and its target, as a command may name either.
func credentialSpellings(home, name string) []string {
	path := filepath.Join(home, filepath.FromSlash(name))
	return slices.Compact([]string{path, db.ResolveExisting(path)})
}

// envExample, which .env.* matches, is re-opened to sandboxed commands: a deny
// rule takes no exception, so the Read tool refuses it too.
const envExample = ".env.example"

// envRules returns the deny rules for db.EnvFiles for a checker working in cwd, and
// the sandbox paths re-opened for envExample.
func envRules(ctx context.Context, cwd string) (deny, allowRead []string) {
	windows := runtime.GOOS == "windows"
	roots := func(dirs []string) []string {
		var all []string
		for _, dir := range append([]string{homeDir()}, dirs...) {
			for _, p := range []string{dir, db.ResolveExisting(dir)} {
				if p = patternPath(p, windows); !slices.Contains(all, p) {
					all = append(all, p)
				}
			}
		}
		return all
	}
	// Every worktree, as another only adds rules.
	for _, root := range roots(projectDirs(ctx, cwd)) {
		for _, name := range db.EnvFiles {
			deny = append(deny, "Read(/"+root+"/**/"+name+")")
		}
	}
	// Not every worktree: keeps what is re-opened narrow.
	for _, root := range roots(checkoutDirs(ctx, cwd)) {
		allowRead = append(allowRead, root+"/**/"+envExample)
	}
	return deny, allowRead
}

// readRules returns the allow rules for the project's read paths, and the
// sandbox paths and credential names whose block they lift.
func readRules(paths []types.ReadPath) (allow, allowRead, lifted []string) {
	home := homeDir()
	windows := runtime.GOOS == "windows"
	rule := func(path string) {
		p := strings.TrimSuffix(patternPath(path, windows), "/")
		for _, r := range []string{"Read(/" + p + ")", "Read(/" + p + "/**)"} {
			if !slices.Contains(allow, r) {
				allow = append(allow, r)
			}
		}
	}
	for _, path := range paths {
		rule(string(path))
		lift := db.LiftedBlocks(string(path), home)
		if lift.EnvFile {
			allowRead = append(allowRead, string(path))
		}
		for _, name := range lift.Credentials {
			lifted = append(lifted, name)
			for _, p := range credentialSpellings(home, name) {
				rule(p)
				// Claude Code may hide credentials from commands by itself.
				allowRead = append(allowRead, p)
			}
		}
	}
	return allow, allowRead, lifted
}
