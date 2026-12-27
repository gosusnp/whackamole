// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
)

// grantor decides what a task's project gives a session.
type grantor struct {
	projects    *db.ProjectStore
	commands    *db.CommandStore
	directories *db.DirectoryStore
}

type grants struct {
	commands []types.ProjectCommand
	// auto starts a checker in auto mode.
	auto bool
	// note says if some stored commands were left out.
	note string
	// withheld says that the directory is not allowed, and so what the project
	// would have given was kept back.
	withheld string
}

// forTask returns what a session of role working in dir gets from the task's
// project. It is the one source of both the rules an agent reads and the
// permissions it gets. Outside the project's directories that is nothing.
func (g grantor) forTask(taskID types.TaskID, role types.Role, dir string) (grants, error) {
	project, err := g.projects.GetForTask(taskID)
	if err != nil {
		return grants{}, err
	}
	commands, invalid, err := g.commands.ListForTask(taskID, role)
	if err != nil {
		return grants{}, err
	}
	allowed, err := g.directories.Allows(project.ID, dir)
	if err != nil {
		return grants{}, err
	}
	if !allowed {
		// The mode is the checkers': the coder's session is not started by whack.
		auto := project.CheckerAutoMode && role != types.RoleCoder
		if len(commands)+len(invalid) == 0 && !auto {
			return grants{}, nil
		}
		return grants{withheld: withheldNote(project.Key, dir)}, nil
	}

	given := grants{commands: commands, auto: project.CheckerAutoMode}
	if len(invalid) > 0 {
		given.note = fmt.Sprintf("%d stored project command(s) failed the checks and are not used. "+
			"Tell the user, who can see which with `whack project command list <key>`.", len(invalid))
	}
	return given, nil
}

// withheldNote tells an agent that dir is not allowed and how the user can
// allow it. It is the same for every role, so that it can be said once.
func withheldNote(key types.ProjectKey, dir string) string {
	note := fmt.Sprintf("Not applied: the project's commands and auto mode, as %q is not an allowed directory of project %s. "+
		"Tell the user (a checker tells the coder). ", dir, key)
	// Quoting for a shell keeps a newline, which would add lines to what agents
	// read. Such a directory cannot be allowed anyway.
	if strings.ContainsFunc(dir, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return note + "It cannot be allowed: its path has characters that cannot be printed."
	}
	return note + fmt.Sprintf("To allow it, they can run `whack project dir add %s %s` "+
		"or use Crew settings in the web UI. It also makes %s the default project there. Allowing it applies to checkers started or woken afterwards.",
		shellQuote(string(key)), shellQuote(dir), key)
}

// shellQuote returns s as one word of a POSIX shell. The user may paste it, and
// neither the path nor the key is safe as is.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
