// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/gosusnp/whackamole/internal/types"
)

// checkSandbox says why Claude Code cannot sandbox commands here. A variable, as
// tests run where it cannot.
var checkSandbox = func() error {
	switch runtime.GOOS {
	case "darwin":
		return nil
	case "linux":
		var missing []string
		for _, name := range []string{"bwrap", "socat"} {
			if _, err := exec.LookPath(name); err != nil {
				missing = append(missing, name)
			}
		}
		if len(missing) > 0 {
			return fmt.Errorf("%s not installed (bubblewrap provides bwrap)", strings.Join(missing, " and "))
		}
		return nil
	default:
		return fmt.Errorf("no sandbox of Claude Code on %s", runtime.GOOS)
	}
}

// editHook blocks a sandboxed checker's edit tools, on any file. A permission
// rule would not do: Claude Code also applies Edit rules to the sandbox, which
// would stop builds writing in the checkout. Only 2 blocks the tool call.
const editHook = "echo 'Checkers do not change files with their edit tools.' >&2; exit 2"

// restrictInSandbox adds to settings what confines a checker working in cwd.
func restrictInSandbox(settings map[string]any, sandbox types.Sandbox) {
	// Another settings file must not turn the hook off.
	settings["disableAllHooks"] = false
	settings["hooks"] = map[string]any{"PreToolUse": []any{map[string]any{
		"matcher": "Edit|Write|NotebookEdit",
		"hooks":   []any{map[string]string{"type": "command", "command": editHook}},
	}}}

	network := map[string]any{
		// Tests often listen on loopback. It also lets sandboxed code reach the
		// web UI, which has no authentication: an accepted risk.
		"allowLocalBinding":   true,
		"allowAllUnixSockets": false,
		"strictAllowlist":     true,
		"allowedDomains":      append([]string{}, sandbox.Hosts...),
	}
	// Set even where it is the default: other settings files are merged in.
	settings["sandbox"] = map[string]any{
		"enabled":                  true,
		"failIfUnavailable":        true,
		"allowUnsandboxedCommands": false,
		"autoAllowBashIfSandboxed": false,
		"network":                  network,
		"filesystem":               map[string]any{"allowWrite": append([]types.DirectoryPath{}, sandbox.WriteDirs...)},
	}

	env := map[string]string{}
	for _, v := range sandbox.Env {
		env[v.Name] = v.Value
	}
	if !sandbox.RepoSettings {
		// Leaving out the project's settings leaves out its CLAUDE.md too.
		env["CLAUDE_CODE_ADDITIONAL_DIRECTORIES_CLAUDE_MD"] = "1"
	}
	if len(env) > 0 {
		settings["env"] = env
	}
}

// checkSandboxDirs refuses dirs, which the sandbox lets commands write, if one
// holds the home directory.
func checkSandboxDirs(dirs []string) error {
	home := homeDir()
	for _, dir := range dirs {
		info, err := os.Stat(dir)
		if err == nil && home != "" && holds(info, home) {
			return fmt.Errorf("%q holds your home directory, which the sandbox would let commands write", dir)
		}
	}
	return nil
}

// holds reports whether path is dir or under it, compared as files, as a path
// can be written in more than one way.
func holds(dir os.FileInfo, path string) bool {
	for {
		if info, err := os.Stat(path); err == nil && os.SameFile(info, dir) {
			return true
		}
		parent := filepath.Dir(path)
		if parent == path {
			return false
		}
		path = parent
	}
}
