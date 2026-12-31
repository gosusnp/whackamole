// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// CredentialPaths are the files and directories under the home directory that
// checkers may not read. Not the whole of .config, .claude or .docker: checkers
// need git's config and their own tool results, and the Docker socket can be
// under .docker. Not the Keychain, as TLS and signing may read it.
var CredentialPaths = []string{
	// Keys and cloud accounts.
	".ssh", ".aws", ".gnupg", ".azure", ".kube", ".okta", ".oci", ".boto", ".vault-token",
	".terraformrc", ".terraform.d/credentials.tfrc.json", ".config/gcloud", ".config/doctl",
	".databrickscfg", ".fly", ".wrangler", ".config/.wrangler", "Library/Preferences/.wrangler",
	".netlify", ".config/netlify", "Library/Preferences/netlify", "Library/Application Support/doctl",
	".config/containers/auth.json", ".config/helm/registry/config.json",
	// Packages, git and databases.
	".netrc", ".npmrc", ".yarnrc.yml", ".pypirc", ".cargo/credentials", ".cargo/credentials.toml",
	".m2/settings.xml", ".gem/credentials", ".local/share/gem/credentials", ".composer/auth.json", ".config/composer/auth.json",
	".docker/config.json", ".git-credentials", ".config/git/credentials", ".config/gh", ".config/hub",
	".pgpass", ".my.cnf", ".config/rclone", ".config/op", ".config/sops",
	"Library/Application Support/sops", ".password-store",
	// Claude Code.
	".claude.json", ".claude/.credentials.json", ".claude/.credentials.json.sealed",
	".claude/.device-keys.json", ".claude/history.jsonl", ".claude/file-history", ".claude/backups",
	".claude/paste-cache",
	// Other developer tools.
	".codex/auth.json", ".cache/huggingface/token", ".cache/huggingface/stored_tokens",
	".config/pypoetry/auth.toml", "Library/Application Support/pypoetry/auth.toml",
	".local/share/com.vercel.cli", "Library/Application Support/com.vercel.cli",
	// Shell and REPL history.
	".bash_history", ".zsh_history", ".zsh_sessions", ".local/share/fish/fish_history",
	".python_history", ".node_repl_history", ".psql_history", ".mysql_history", ".sqlite_history",
	// Browser profiles and cookies.
	".mozilla", ".config/google-chrome", ".config/chromium", ".config/BraveSoftware", ".config/microsoft-edge",
	"Library/Application Support/Google/Chrome", "Library/Application Support/Chromium",
	"Library/Application Support/BraveSoftware", "Library/Application Support/Microsoft Edge",
	"Library/Application Support/Firefox", "Library/Application Support/Arc",
	"Library/Safari", "Library/Cookies", "Library/Containers/com.apple.Safari",
}

// EnvFiles are the names of files that often hold secrets, blocked wherever they
// are under the home directory or a checkout.
var EnvFiles = []string{".env", ".env.*", ".envrc"}

// Lift is the blocks that listing a path as read lifts: only those on the path
// itself, never on what it holds or what holds it.
type Lift struct {
	// Credentials are the CredentialPaths it is, by name or through a link.
	Credentials []string
	// EnvFile says it is a file matching EnvFiles, which commands may then read.
	EnvFile bool
}

// LiftedBlocks returns what listing path lifts for checkers of the user whose
// home directory is home. A path that does not exist lifts nothing.
func LiftedBlocks(path, home string) Lift {
	var lift Lift
	info, err := os.Stat(path)
	// Never for the home directory or above, though a credential path may link
	// there.
	if err != nil || home == "" || within(ResolveExisting(home), path) {
		return lift
	}
	for _, name := range CredentialPaths {
		// Compared as files, as a path can be written in more than one way.
		blocked, err := os.Stat(filepath.Join(home, filepath.FromSlash(name)))
		if err == nil && blocked.Mode()&os.ModeDevice == 0 && os.SameFile(info, blocked) {
			lift.Credentials = append(lift.Credentials, name)
		}
	}
	// Only a regular file, as a directory would re-open all it holds, and none
	// under a blocked directory, which only its own name lifts.
	lift.EnvFile = len(lift.Credentials) == 0 && info.Mode().IsRegular() && isEnvFile(path) &&
		blockedParent(path, home) == ""
	return lift
}

func isEnvFile(path string) bool {
	name := strings.ToLower(filepath.Base(path))
	return slices.ContainsFunc(EnvFiles, func(pattern string) bool {
		matched, _ := filepath.Match(pattern, name)
		return matched
	})
}

// blockedParent returns the credential path that holds path, or "".
func blockedParent(path, home string) string {
	for _, name := range CredentialPaths {
		blocked := ResolveExisting(filepath.Join(home, filepath.FromSlash(name)))
		if within(path, blocked) && !within(blocked, path) {
			return name
		}
	}
	return ""
}

// blockedOnceCreated warns of a path that does not exist, and so lifts nothing
// yet, but is named like a blocked one.
func blockedOnceCreated(path, home string) string {
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		return ""
	}
	for _, name := range CredentialPaths {
		if strings.EqualFold(path, ResolveExisting(filepath.Join(home, filepath.FromSlash(name)))) {
			return fmt.Sprintf("will lift the block on ~/%s once it exists", name)
		}
	}
	if isEnvFile(path) {
		return "will let programs that checkers run read it once it exists; the Read tool stays blocked"
	}
	return ""
}

// riskyRead says what reading path without asking gives away, or returns "".
func riskyRead(path, home, dbPath string) string {
	lift := LiftedBlocks(path, home)
	switch {
	case len(lift.Credentials) > 0:
		return fmt.Sprintf("lifts the block on ~/%s: checkers can read it", lift.Credentials[0])
	case lift.EnvFile:
		return "lets programs that checkers run, such as tests, read it; the Read tool stays blocked"
	}
	if home != "" {
		if parent := blockedParent(path, home); parent != "" {
			return fmt.Sprintf("stays blocked, as it is in ~/%[1]s: only listing ~/%[1]s itself lifts that", parent)
		}
		if within(ResolveExisting(home), path) {
			return "holds your home directory: checkers can read all but the blocked files without asking"
		}
		if reason := blockedOnceCreated(path, home); reason != "" {
			return reason
		}
	}
	var private []string
	if home != "" {
		names := append([]string{".claude", ".config", ".whackamole.yaml"}, CredentialPaths...)
		for _, name := range names {
			private = append(private, filepath.Join(home, filepath.FromSlash(name)))
		}
	}
	if abs, err := filepath.Abs(dbPath); err == nil && dbPath != "" {
		private = append(private, abs)
	}
	for _, p := range private {
		p = ResolveExisting(p)
		if _, err := os.Stat(p); err != nil {
			continue
		}
		var what string
		switch inside, holds := within(path, p), within(p, path); {
		case inside && holds:
			what = "may hold private data"
		case inside:
			what = fmt.Sprintf("is in %q, which may hold private data", p)
		case holds:
			what = fmt.Sprintf("holds %q, which may hold private data", p)
		default:
			continue
		}
		return what + "; blocked files stay blocked"
	}
	return ""
}
