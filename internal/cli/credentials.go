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

	"github.com/gosusnp/whackamole/internal/db"
)

// credentialPaths are the files and directories under the home directory that
// checkers may not read. Not the whole of .config, .claude or .docker: checkers
// need git's config and their own tool results, and the Docker socket can be
// under .docker. Not the Keychain, as TLS and signing may read it.
var credentialPaths = []string{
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

// credentialRules returns the deny rules that keep a checker working in cwd from
// reading credentialPaths, and the paths left readable because the checkout is
// inside them. Claude Code also applies the rules to sandboxed
// commands. No allow rule overrides them, but a sandbox allowRead entry naming a
// blocked path exactly, in settings the checker loads, re-opens it to those
// commands.
func credentialRules(ctx context.Context, cwd string) (rules, readable []string, err error) {
	home := homeDir()
	if home == "" {
		return nil, nil, errors.New("not started: the home directory is unknown, so credential files cannot be blocked. Tell the user")
	}
	// Only cwd: what git names as the checkout or its worktrees can be forged
	// under .git, such as with core.worktree, to lift any block.
	if resolved, err := filepath.EvalSymlinks(cwd); err == nil {
		cwd = resolved
	}
	for _, name := range credentialPaths {
		path := filepath.Join(home, filepath.FromSlash(name))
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
		// Both, as a command may name either.
		for _, p := range slices.Compact([]string{path, db.ResolveExisting(path)}) {
			rule := "Read(/" + patternPath(p, runtime.GOOS == "windows")
			rules = append(rules, rule+")", rule+"/**)")
		}
	}
	return rules, readable, nil
}

// envFiles are the names of files that often hold secrets, blocked wherever they
// are under the home directory or a checkout. envExample, which .env.* matches,
// is re-opened to sandboxed commands: a deny rule takes no exception, so the
// Read tool refuses it too.
var envFiles = []string{".env", ".env.*", ".envrc"}

const envExample = ".env.example"

// envRules returns the deny rules for envFiles for a checker working in cwd, and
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
		for _, name := range envFiles {
			deny = append(deny, "Read(/"+root+"/**/"+name+")")
		}
	}
	// Not every worktree: keeps what is re-opened narrow.
	for _, root := range roots(checkoutDirs(ctx, cwd)) {
		allowRead = append(allowRead, root+"/**/"+envExample)
	}
	return deny, allowRead
}
