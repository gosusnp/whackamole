// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"errors"
	"fmt"
	"slices"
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
	sandboxes   *db.SandboxStore
}

type grants struct {
	commands []types.ProjectCommand
	// auto starts a checker in auto mode.
	auto    bool
	project types.ProjectKey
	// sandbox is how a checker is confined.
	sandbox types.Sandbox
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
	entries, skipped, err := g.sandboxes.List(project.ID)
	if err != nil {
		return grants{}, err
	}
	allowed, err := g.directories.Allows(project.ID, dir)
	if err != nil {
		return grants{}, err
	}
	// The sandbox and mode are the checkers': the coder's session is not started
	// by whack.
	checker := role != types.RoleCoder
	if !allowed {
		// Outside them the project cannot loosen the sandbox, nor turn it off.
		given := grants{project: project.Key, sandbox: types.Sandbox{Enabled: true}}
		auto := project.CheckerAutoMode && checker
		loosened := checker && (!project.CheckerSandbox || project.CheckerRepoSettings || project.CheckerDockerSocket ||
			len(entries.WriteDirs)+len(entries.Hosts)+len(entries.Env) > 0)
		if len(commands)+len(invalid) > 0 || auto || loosened {
			given.withheld = withheldNote(project.Key, dir)
		}
		return given, nil
	}

	given := grants{project: project.Key, commands: commands, auto: project.CheckerAutoMode, sandbox: types.Sandbox{
		Enabled:        project.CheckerSandbox,
		RepoSettings:   project.CheckerRepoSettings,
		DockerSocket:   project.CheckerDockerSocket,
		SandboxEntries: entries,
	}}
	var notes []string
	if len(invalid) > 0 {
		notes = append(notes, fmt.Sprintf("%d stored project command(s) failed the checks and are not used. "+
			"Tell the user, who can see which with `whack project command list <key>`.", len(invalid)))
	}
	if len(skipped) > 0 && checker {
		notes = append(notes, fmt.Sprintf("%d stored sandbox entries failed the checks and are not used. "+
			"Tell the user, who can see which with `whack project sandbox show %s`.", len(skipped), project.Key))
	}
	given.note = strings.Join(notes, " ")
	return given, nil
}

// doctorCommands returns the commands any checker of the task's project gets in
// dir, which are those a doctor has diagnosed.
func (g grantor) doctorCommands(taskID types.TaskID, dir string) ([]types.ProjectCommand, error) {
	var all []types.ProjectCommand
	for _, role := range types.CrewRoles {
		if role == types.RoleCoder {
			continue
		}
		given, err := g.forTask(taskID, role, dir)
		if err != nil {
			return nil, err
		}
		for _, c := range given.commands {
			if !slices.ContainsFunc(all, func(o types.ProjectCommand) bool { return o.Command == c.Command }) {
				// The doctor opens the roles shown, and cannot open a coder.
				c.Roles = slices.DeleteFunc(slices.Clone(c.Roles), func(r types.Role) bool { return r == types.RoleCoder })
				all = append(all, c)
			}
		}
	}
	return all, nil
}

// sandboxSummary says how the checker a doctor brings in is confined.
func (g grants) sandboxSummary() string {
	switch {
	case g.withheld != "":
		return "Sandbox: the project's settings are not applied here."
	case !g.sandbox.Enabled:
		return fmt.Sprintf("Sandbox of project %[1]s: off. The user can turn it on with `whack project sandbox on %[1]s` or in Crew settings.", g.project)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Sandbox of project %s: on. Repository settings %s. Added:\n", g.project, loadedOrIgnored(g.sandbox.RepoSettings))
	printSandboxEntries(&b, g.sandbox.SandboxEntries)
	if len(g.sandbox.WriteDirs)+len(g.sandbox.Hosts)+len(g.sandbox.Env) == 0 {
		b.WriteString("  nothing\n")
	}
	b.WriteString(g.dockerSocketSummary())
	return b.String()
}

// dockerSocketSummary says whether the checker a doctor brings in gets Docker.
func (g grants) dockerSocketSummary() string {
	_, err := findDockerSocket()
	switch {
	case g.sandbox.DockerSocket && err != nil:
		return fmt.Sprintf("Docker socket: on, but checkers get no Docker access: %v.", err)
	case g.sandbox.DockerSocket:
		return "Docker socket: on. Checkers are given it if it is usable, and `docker` commands are denied."
	case errors.Is(err, errNotMacOS):
		return fmt.Sprintf("Docker socket: off, and not available here: %v.", err)
	}
	return fmt.Sprintf("Docker socket: off. If a command needs Docker, the user can turn it on with "+
		"`whack project docker-socket %s on`, which lets code run by checkers get full access to the "+
		"user's account and the network.", g.project)
}

// withheldNote tells an agent that dir is not allowed and how the user can
// allow it. It is the same for every role, so that it can be said once.
func withheldNote(key types.ProjectKey, dir string) string {
	note := fmt.Sprintf("Not applied: the project's commands, auto mode, Docker socket and sandbox settings, as %q is not an allowed directory of project %s. "+
		"Tell the user (a checker tells whoever brought it in). ", dir, key)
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
