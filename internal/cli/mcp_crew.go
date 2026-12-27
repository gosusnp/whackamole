// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// parentSessionEnv describes the session this MCP server serves. A session
// started from here must not inherit it.
var parentSessionEnv = []string{
	"CLAUDECODE",
	"CLAUDE_EFFORT",
	"CLAUDE_PID",
	"CLAUDE_CODE_CHILD_NOTES_DIR",
	"CLAUDE_CODE_CHILD_SESSION",
	"CLAUDE_CODE_ENTRYPOINT",
	"CLAUDE_CODE_EXECPATH",
	"CLAUDE_CODE_MESSAGING_SOCKET",
	"CLAUDE_CODE_MESSAGING_TOKEN",
	"CLAUDE_CODE_SESSION_ATTENDED",
	"CLAUDE_CODE_SESSION_ID",
	"CLAUDE_CODE_STARTER_READS_FOLDER_SETTINGS",
}

// claudeSession is an entry of `claude agents --json`.
type claudeSession struct {
	ID        string          `json:"id"` // names a background session to claude
	SessionID types.SessionID `json:"sessionId"`
	Name      string          `json:"name"`
	Cwd       string          `json:"cwd"`
	PID       int             `json:"pid"` // zero when the session is stopped
}

// checkerTools are the whack tools a checker runs without a prompt. Do not
// allow the whole server: it can change, close and remove tasks.
var checkerTools = []string{
	"mcp__whackamole__register_session",
	"mcp__whackamole__show_task",
	"mcp__whackamole__find_crew",
	"mcp__whackamole__list_findings",
	"mcp__whackamole__add_finding",
	"mcp__whackamole__report_done",
	"mcp__whackamole__update_finding",
}

// checkerDeniedGit are common git subcommands that change the files, the index,
// the history or the configuration, or publish them. Of branch, tag, remote,
// reflog and worktree only changing forms are named, as checkers list with them.
// config is denied whole, reads included. The list is not complete.
//
// A rule's * spans spaces, so a verb after options also matches a command that
// merely ends in or holds its word, such as git -C x diff -- config.
var checkerDeniedGit = []string{
	"add", "am", "apply", "checkout", "cherry-pick", "clean", "commit", "merge", "mv", "pull",
	"push", "rebase", "reset", "restore", "revert", "rm", "stash", "switch",
	"config", "filter-branch", "gc", "update-ref",
	"branch -c", "branch -C", "branch -d", "branch -D", "branch -f", "branch -m", "branch -M",
	"branch --delete", "branch --force", "branch --move",
	"branch --edit-description", "branch --unset-upstream",
	"reflog delete", "reflog drop", "reflog expire",
	"remote add", "remote remove", "remote rename", "remote rm",
	"remote set-branches", "remote set-head", "remote set-url",
	"tag -d", "tag -f", "tag --delete", "tag --force",
	"worktree add", "worktree move", "worktree prune", "worktree remove",
}

// checkerDeniedGitAttached are options whose value may be written against them,
// such as -uorigin/main.
var checkerDeniedGitAttached = []string{"branch -u", "branch --set-upstream-to"}

// attachedRules is gitRules for checkerDeniedGitAttached.
func attachedRules(prefix string) []string {
	return []string{"Bash(git " + prefix + "*)", "Bash(git -* " + prefix + "*)"}
}

// gitRules returns the permission rules matching the git subcommand verb, with
// or without options before it, such as -C. A guard against mistakes, not a
// boundary: an alias or another way of running git gets past them.
func gitRules(verb string) []string {
	// A single trailing * also matches the bare command. With two it does not,
	// hence the last two rules.
	return []string{
		"Bash(git " + verb + " *)",
		"Bash(git -* " + verb + ")",
		"Bash(git -* " + verb + " *)",
	}
}

// deniedWhack matches the whack CLI, with or without arguments. Agents use the
// whack tools: the CLI can change tasks, roles and the project commands, which
// run without a prompt. Checkers get the rule when started, and
// install-claude-code adds it to the user's settings for every session. Like
// gitRules, a guard against mistakes and not a boundary.
const deniedWhack = "Bash(whack *)"

// deniedGitOutput stops read commands such as git diff from writing files.
const deniedGitOutput = "Bash(git * --output*)"

// checkerSettings returns the --settings value of a checker of role working in
// cwd. It pre-approves checkerTools, commands, each exactly as written, and for
// security the web search. It denies changing the project's files or its tasks,
// the git subcommands of checkerDeniedGit, git's --output and the whack CLI. A
// deny beats any allow rule of the user or the project. Files outside the
// project, such as temporary ones, are left to the usual rules.
func checkerSettings(ctx context.Context, cwd string, role types.Role, commands []types.ProjectCommand) (string, error) {
	var deny []string
	for _, dir := range projectDirs(ctx, cwd) {
		deny = append(deny, editRule(dir, runtime.GOOS == "windows"))
	}
	deny = append(deny, "NotebookEdit", "mcp__whackamole__update_task",
		"mcp__whackamole__set_steps", "mcp__whackamole__update_step",
		"mcp__whackamole__close_task", "mcp__whackamole__remove_task", deniedWhack, deniedGitOutput)
	for _, verb := range checkerDeniedGit {
		deny = append(deny, gitRules(verb)...)
	}
	for _, prefix := range checkerDeniedGitAttached {
		deny = append(deny, attachedRules(prefix)...)
	}

	allow := slices.Clone(checkerTools)
	// Not WebFetch: a URL can carry data anywhere.
	if role == types.RoleSecurity {
		allow = append(allow, "WebSearch")
	}
	for _, c := range commands {
		allow = append(allow, "Bash("+string(c.Command)+")")
	}

	settings, err := json.Marshal(map[string]any{"permissions": map[string][]string{
		"allow": allow,
		"deny":  deny,
	}})
	if err != nil {
		return "", fmt.Errorf("failed to write the permission settings: %w", err)
	}
	return string(settings), nil
}

// projectDirs returns cwd, the root of the checkout that holds it, and every
// worktree of its repository. Only cwd if git cannot tell.
func projectDirs(ctx context.Context, cwd string) []string {
	if resolved, err := filepath.EvalSymlinks(cwd); err == nil {
		cwd = resolved
	}
	dirs := []string{cwd}
	add := func(dir string) {
		if dir = filepath.Clean(dir); !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	// In a submodule, or with --separate-git-dir, the list names the git
	// directory rather than the checkout.
	if out, err := runGit(ctx, cwd, "rev-parse", "--show-toplevel"); err == nil {
		add(strings.TrimRight(out, "\r\n"))
	}
	if out, err := runGit(ctx, cwd, "worktree", "list", "--porcelain"); err == nil {
		for line := range strings.Lines(out) {
			if dir, found := strings.CutPrefix(strings.TrimRight(line, "\r\n"), "worktree "); found {
				add(dir)
			}
		}
	}
	return dirs
}

// runGit runs git on the repository that holds dir and returns its standard
// output.
func runGit(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	// A hook's GIT_DIR and the like would point git at another repository.
	cmd.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool {
		return strings.HasPrefix(entry, "GIT_")
	})
	out, err := cmd.Output()
	return string(out), err
}

// editRule returns the permission rule matching every file under the absolute
// path dir.
func editRule(dir string, windows bool) string {
	if windows {
		// Claude Code matches C:\dir as /c/dir.
		dir = strings.ReplaceAll(dir, `\`, "/")
		if drive, rest, found := strings.Cut(dir, ":"); found {
			dir = "/" + strings.ToLower(drive) + rest
		}
	}
	// The path is a pattern, in which these would not match themselves.
	dir = strings.NewReplacer("[", "?", "]", "?", `\`, "?").Replace(dir)
	// The leading slash makes it "//", an absolute path.
	return "Edit(/" + dir + "/**)"
}

// uuidPattern matches the form of a Claude Code session ID.
var uuidPattern = regexp.MustCompile(`(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

// runClaude runs the claude CLI in dir and returns its standard output. Its
// errors reach agents, so UUIDs, the form of a session ID, are removed from what
// claude printed.
func runClaude(ctx context.Context, dir string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()

	cmd := exec.CommandContext(ctx, "claude", args...)
	cmd.Dir = dir
	cmd.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains(parentSessionEnv, name)
	})
	// A background service started by claude may keep the output pipes open.
	cmd.WaitDelay = 5 * time.Second

	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		output := uuidPattern.ReplaceAllString(stderr.String()+stdout.String(), "<id removed>")
		return nil, fmt.Errorf("claude %s failed: %w: %s", args[0], err, strings.TrimSpace(output))
	}
	return []byte(stdout.String()), nil
}

// sessionList is the listing of claude sessions, read when first needed. Use one
// per call, as sessions change between calls.
type sessionList struct {
	sessions []claudeSession
	read     bool
}

func (l *sessionList) refresh(ctx context.Context) error {
	out, err := runClaude(ctx, "", "agents", "--json", "--all")
	if err != nil {
		return err
	}
	var sessions []claudeSession
	if err := json.Unmarshal(out, &sessions); err != nil {
		return fmt.Errorf("failed to read claude sessions: %w", err)
	}
	l.sessions, l.read = sessions, true
	return nil
}

// running returns the first running session that matches, or nil.
func (l *sessionList) running(ctx context.Context, match func(claudeSession) bool) (*claudeSession, error) {
	return l.find(ctx, func(s claudeSession) bool { return s.PID != 0 && match(s) })
}

// find returns the first listed session, running or stopped, that matches, or
// nil.
func (l *sessionList) find(ctx context.Context, match func(claudeSession) bool) (*claudeSession, error) {
	if !l.read {
		if err := l.refresh(ctx); err != nil {
			return nil, err
		}
	}
	for _, s := range l.sessions {
		if match(s) {
			return &s, nil
		}
	}
	return nil, nil
}

// await is running for a session that was just started or woken and may not be
// listed yet. It reads the listing again.
func (l *sessionList) await(ctx context.Context, match func(claudeSession) bool) (*claudeSession, error) {
	for attempt := 1; ; attempt++ {
		if err := l.refresh(ctx); err != nil {
			return nil, err
		}
		s, err := l.running(ctx, match)
		if err != nil || s != nil {
			return s, err
		}
		if attempt == 5 {
			return nil, fmt.Errorf("the session is not listed as running: check `claude agents`")
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func byID(id types.SessionID) func(claudeSession) bool {
	return func(s claudeSession) bool { return s.SessionID == id }
}

func byName(name string) func(claudeSession) bool {
	return func(s claudeSession) bool { return s.Name == name }
}

// backgrounded matches what `claude --bg` prints: the start of the ID of the
// session it runs, which is not the resumed one if it made a copy.
var backgrounded = regexp.MustCompile(`backgrounded · ([0-9a-f]{8})\b`)

var ansiColour = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func addCrewTools(s *server.MCPServer, store *db.SessionStore, grantor grantor, plans *db.PlanStore, caller callerSession) {
	s.AddTool(mcp.NewTool("open_crew",
		mcp.WithDescription("Bring in other agents for a task: reuses a running session, wakes a stopped one, "+
			"or starts a background one if there is none or claude no longer lists it. "+
			"Only for the registered coder of the task: call register_session first."),
		mcp.WithNumber("taskId", mcp.Required(), mcp.Description("The ID of the task")),
		mcp.WithArray("roles", mcp.Required(), mcp.WithStringItems(), mcp.Description("Roles to bring in: any of "+types.JoinRoles(types.CheckerRoles))),
		mcp.WithString("purpose", mcp.Required(), mcp.Description("advice (on a plan) or review (of the work)")),
		mcp.WithString("topic", mcp.Description(fmt.Sprintf(
			"Required for advice: what you are consulting about, shown to the user, in one line of at most %d characters", db.MaxPlanLine))),
	), openCrewHandler(store, grantor, plans, caller))
}

func openCrewHandler(store *db.SessionStore, grantor grantor, plans *db.PlanStore, caller callerSession) server.ToolHandlerFunc {
	// Parallel calls would each see no session and start one.
	var mu sync.Mutex

	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := request.RequireFloat("taskId")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		requested, err := request.RequireStringSlice("roles")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		purpose, topic, err := db.CheckConsultation(request.GetString("purpose", ""), request.GetString("topic", ""))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		mu.Lock()
		defer mu.Unlock()

		id := types.TaskID(taskID)
		roles, err := store.CheckCanOpenCrew(id, caller.id, requested)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		var lines []string
		var sessions sessionList
		// Notes on directories that are not allowed, each said once.
		var withheld []string
		for i, role := range roles {
			line, reached, err := openRole(ctx, store, grantor, &sessions, caller, id, role, &withheld)
			if err != nil {
				// Keep the lines of the roles already handled: they are running.
				lines = append(lines, fmt.Sprintf("%s: %v", role, err))
				if rest := roles[i+1:]; len(rest) > 0 {
					lines = append(lines, "not tried: "+types.JoinRoles(rest))
				}
				return mcp.NewToolResultError(strings.Join(append(lines, withheld...), "\n")), nil
			}
			if reached {
				// The role is running: failing to record it must not say otherwise.
				if err := plans.RecordOpened(id, caller.id, role, purpose, topic); err != nil {
					line += fmt.Sprintf(" (not shown in the task's plan: %v)", err)
				}
			}
			lines = append(lines, fmt.Sprintf("%s: %s", role, line))
		}

		return mcp.NewToolResultText(strings.Join(append(lines, withheld...), "\n")), nil
	}
}

// openRole makes sure one session is running for role, and says how to reach it.
// reached is false if that session cannot act under the role.
func openRole(ctx context.Context, store *db.SessionStore, grantor grantor, sessions *sessionList, caller callerSession, taskID types.TaskID, role types.Role, withheld *[]string) (line string, reached bool, err error) {
	crew, err := store.List(taskID)
	if err != nil {
		return "", false, err
	}
	var registered, coder *types.Session
	for i := range crew {
		switch crew[i].Role {
		case role:
			registered = &crew[i]
		case types.RoleCoder:
			coder = &crew[i]
		}
	}
	name, err := store.Name(taskID, role)
	if err != nil {
		return "", false, err
	}

	if registered != nil {
		s, err := sessions.running(ctx, byID(registered.SessionID))
		if err != nil {
			return "", false, err
		}
		if s != nil {
			return fmt.Sprintf("already running, message %q", s.Name), true, nil
		}
	}

	// A session under the role's name that is not registered: started by hand,
	// or its ID changed. Starting or waking another would duplicate it.
	s, err := sessions.running(ctx, byName(name))
	if err != nil {
		return "", false, err
	}
	if s != nil {
		if registered != nil {
			return fmt.Sprintf("%q is running but is not the registered session, so it cannot write findings. "+
				"Ask the user to run `whack agent release %d %s`, then have it register.", s.Name, taskID, role), false, nil
		}
		return fmt.Sprintf("already running but not registered yet, message %q", s.Name), true, nil
	}

	var gone *types.Session
	if registered != nil {
		old, err := sessions.find(ctx, byID(registered.SessionID))
		if err != nil {
			return "", false, err
		}
		if old != nil {
			woken, err := wakeRole(ctx, store, grantor, sessions, *registered, *old, withheld)
			return woken, err == nil, err
		}
		gone = registered
	}

	// The coder's session may not have the registered name.
	self, err := sessions.running(ctx, byID(caller.id))
	if err != nil {
		return "", false, err
	}
	coderName := coder.SessionName
	if self != nil && self.Name != "" {
		coderName = self.Name
	}

	brief, err := briefPrompt(briefData{Role: role, TaskID: taskID, CoderName: coderName})
	if err != nil {
		return "", false, err
	}
	flags, note, err := roleFlags(ctx, grantor, taskID, role, caller.cwd, withheld)
	if err != nil {
		return "", false, err
	}
	// Freed before the start, as the new session registers itself at once.
	var replaced, freed string
	if gone != nil {
		if err := store.ReleaseHolder(taskID, role, gone.SessionID); err != nil {
			return "", false, err
		}
		replaced = " It replaces a session claude no longer lists: it has none of that conversation, and now owns the role's findings."
		freed = " (the role is now free: claude no longer lists the session that held it)"
	}
	args := append([]string{"--bg", "-n", name}, flags...)
	if _, err := runClaude(ctx, caller.cwd, append(args, brief)...); err != nil {
		return "", false, fmt.Errorf("%w%s", err, freed)
	}
	s, err = sessions.await(ctx, byName(name))
	if err != nil {
		return "", false, fmt.Errorf("%w%s", err, freed)
	}
	// Register it now, so that it is woken rather than duplicated even if it
	// stops before registering itself.
	if _, err := store.Register(taskID, role, s.SessionID, caller.cwd); err != nil {
		return "", false, err
	}
	return fmt.Sprintf("started in the background, message %q. The user can follow it with `claude attach %s`.", name, name) + replaced + note, true, nil
}

// wakeRole continues the stopped session old, which holds registered. Given
// flags, claude does that in a copy under a new ID: the role moves to the copy,
// and old is removed from claude's list. Its conversation stays on disk.
func wakeRole(ctx context.Context, store *db.SessionStore, grantor grantor, sessions *sessionList, registered types.Session, old claudeSession, withheld *[]string) (string, error) {
	taskID, role := registered.TaskID, registered.Role
	flags, note, err := roleFlags(ctx, grantor, taskID, role, registered.Cwd, withheld)
	if err != nil {
		return "", err
	}
	// A copy does not keep the permission mode.
	args := append([]string{"--bg", "--resume", string(registered.SessionID)}, flags...)
	out, err := runClaude(ctx, registered.Cwd, args...)
	if err != nil {
		return "", wakeError(taskID, role, err)
	}
	// From here a copy may be running under the role's name.
	failed := func(err error) error {
		return wakeError(taskID, role, fmt.Errorf("%w. A copy of the session may be running: see `claude agents`", err))
	}
	// claude may colour its output, if told to by the environment.
	started := backgrounded.FindSubmatch(ansiColour.ReplaceAll(out, nil))
	if started == nil {
		return "", failed(errors.New("claude did not say which session it started"))
	}
	// Never by name alone: anyone can start a session under the role's name.
	s, err := sessions.await(ctx, func(s claudeSession) bool {
		return strings.HasPrefix(string(s.SessionID), string(started[1])) && s.Name == old.Name
	})
	if err != nil {
		return "", failed(err)
	}
	if s.SessionID != registered.SessionID {
		if err := store.Replace(taskID, role, registered.SessionID, s.SessionID); err != nil {
			return "", failed(err)
		}
		if old.ID != "" {
			if _, err := runClaude(ctx, "", "rm", old.ID); err != nil {
				note += " The earlier session could not be removed and is still listed."
			}
		}
	}
	woken := fmt.Sprintf("woken, message %q", s.Name)
	if note != "" {
		woken += "."
	}
	return woken + note, nil
}

// roleFlags returns the permission flags to start or wake a checker with, and
// what to add to the answer about them.
func roleFlags(ctx context.Context, grantor grantor, taskID types.TaskID, role types.Role, cwd string, withheld *[]string) (flags []string, note string, err error) {
	given, err := grantor.forTask(taskID, role, cwd)
	if err != nil {
		return nil, "", err
	}
	if given.withheld != "" && !slices.Contains(*withheld, given.withheld) {
		*withheld = append(*withheld, given.withheld)
	}
	if given.note != "" {
		note = " " + given.note
	}
	settings, err := checkerSettings(ctx, cwd, role, given.commands)
	if err != nil {
		return nil, "", err
	}
	if given.auto {
		// Not "it runs in": claude falls back to asking where auto is unavailable.
		note = " It was asked to run in auto mode, as the project is set to." + note
	}
	// Always set the mode, or the settings' defaultMode could start the session
	// with permission checks bypassed.
	return []string{"--permission-mode", checkerMode(given.auto), "--settings", settings}, note, nil
}

func wakeError(taskID types.TaskID, role types.Role, err error) error {
	return fmt.Errorf("failed to wake the registered session: %w. To start a new one, the user can run "+
		"`whack agent release %d %s`; do not release it yourself", err, taskID, role)
}
