# Architecture

Design principles, how the parts fit, and the traps that span files. Layout and workflow are in [development](development.md).

## Design Principles

- **Fat Store:** all validation, authorization and business logic lives in `internal/db`, not in the CLI. A rule enforced in one interface is a rule the others skip.
- **Store errors have a kind:** a refusal that the web UI can reach is `ErrInvalid`, `ErrNotFound` or `ErrConflict` ([`errors.go`](../internal/db/errors.go)). The UI answers 400, 404 or 409, and 500 for any other error, so tag a new check the UI can reach.
- **Hardened types:** domain types (`types.ProjectID`, not `int64`) for identifiers and other domain values, so they can't be mixed up.
- **camelCase JSON tags** (`json:"projectId"`): one convention across API boundaries.
- **Self-contained binary:** SQLite without CGO (`modernc.org/sqlite`), with migrations and the web UI embedded, so it is easy to distribute.
- **Testable:** CLI output goes through `cmd.OutOrStdout()`, and tests run against temporary databases.

## Shape

```
CLI (cobra)          ─┐
Web UI → HTTP /api   ─┼─► stores (internal/db) ─► SQLite
Agents → MCP server  ─┘
```

## Persistence

The CLI, the UI and one `whack mcp` per agent are separate processes sharing one SQLite file.

- **Concurrency:** WAL, immediate transactions and a busy timeout make parallel writers wait instead of failing.
- **One connection per process:** inside a transaction, query through `tx`. A query through `db` deadlocks.
- **Control characters** are escaped on save ([`text.go`](../internal/db/text.go)) and again on CLI output, as older rows and direct writes are not covered by the first.
- **Partial updates:** task edits use `Patch`, which writes only the fields given, so parallel writers don't undo each other.

## Change Feed

Task, project, finding, plan and session writes add a row to `whack_history` in the same transaction, and the UI polls `/api/history` to stay current. A new write of these must add one too. Other tables are not in the feed. Old rows are purged when the feed is read.

## Web UI

The UI has no authentication. What keeps others out ([`ui_server.go`](../internal/cli/ui_server.go)):

- it listens on loopback only
- unknown `Host` headers are refused (DNS rebinding)
- cross-origin writes are refused. `GET` routes are not checked, so they must not change state. The exception is `/api/history`, which [purges old rows](#change-feed): another origin can only trigger a purge that would happen anyway.

Agents write text the UI shows, so showing it must not send anything out: images are neither rendered nor allowed by the Content-Security-Policy, and DNS prefetching of links is off.

## Configuration

| Where | Holds |
| :--- | :--- |
| `~/.whackamole.yaml` | Client settings: default project, database path |
| `project_directories` table | Which project a directory is for, over that default |
| `global_config` table | Content for agents: `mcp_instructions` |

The database holds the agent content and project commands, so a cloned repo must not choose it, nor the project: a `./.whackamole.yaml` is refused without being read ([`root.go`](../internal/cli/root.go)).

## Agent Crews

A task's **coder** session can bring in checking sessions with the `open_crew` MCP tool, which reuses, wakes or starts a Claude Code session per role.

- **Doctor:** instead of a coder, a task can have a doctor, which has a checker run the project commands to find what the sandbox must allow. They stay apart so that the coder is never told how to widen it. A doctor's checkers are named apart, so that one left running is not taken for a checker of the work. With no commands listed, a doctor first drafts some from files in the checkout: they run unprompted once added, so the user's review of them is the safeguard.
- **Roles:** each session registers for one role on a task. A session holding a checker role cannot register on another task. The user can release a held role, and `open_crew` moves a checker's role to the session that continues or replaces it.
- **Takeover:** a conversation moved to the background continues under a new ID. So `register_session` moves a coder or doctor role to a caller in the same directory once `claude agents` lists the caller but not the holder. An exited session is not listed either, and can still be resumed to find its role taken. A kind of session that `claude agents` does not list could lose its role while running.
- **Waking:** `claude --resume` with flags continues a stopped session in a copy under a new ID. `open_crew` passes them anyway, as without them the checker keeps the permissions it started with.
- **Plan:** the coder's steps, and who was consulted or is to review, for the user to follow. `open_crew` and the reviewers record the agents' part. It gates nothing, and "done" is the agent's own claim.
- **Findings:** review results, stored per task. `FindingStore` decides who may change what. Unclosed findings block deleting or cleaning up their task, but deleting the project removes them. An agent cannot move the task to review or completed until each is closed or waiting on the user: a guard against a skipped step, not a [boundary](#trust-model).
- **Prompts:** the rules agents follow are in [`internal/cli/prompts/`](../internal/cli/prompts/), each rule in one file only.
- **Allowed directories:** a task can be filed under any project, by agents too, so a project's commands, `auto` mode, the Docker socket and sandbox settings (including turning it off) apply only in directories the user listed for it, which also make it the default project there ([`directories.go`](../internal/db/directories.go)). Tasks themselves are not restricted.
- **Project commands:** one lookup gives both the commands an agent is told about and what a checker may do unprompted ([`mcp_commands.go`](../internal/cli/mcp_commands.go)), so they cannot drift. A running session may learn of a new command before it is permitted to run it: permissions are set only when a session is started or woken.

### Trust Model

`whack` starts checkers in permission mode `default`, or `auto` if the user sets their project to it and the directory is allowed, whatever the user's `defaultMode`, with its own permission settings ([`mcp_crew.go`](../internal/cli/mcp_crew.go)): the review tools (including `report_done`), and web search for `security`, are pre-approved; editing any worktree that existed when the session was started or woken, changing, closing or removing tasks, setting steps, the `whack` CLI and common git subcommands that change files, history or configuration, or publish them, are denied. The coder's session is not started by `whack`, and gets only the `whack` deny rule, through `install-claude-code`.

Agents finish a task only with `close_task`, because clearing finished tasks deletes them for good. It and `remove_task` carry `anthropic/requiresUserInteraction`, so that Claude Code asks the user on every call, without a settings rule to install.

Checkers are denied reading a fixed list of credential paths ([`blocked.go`](../internal/db/blocked.go)), sandbox on or off, in any directory. A read path naming one lifts that, only with the sandbox on in an allowed directory. A read path never lifts a block on what it holds or what is inside it. A `sandbox.filesystem.allowRead` entry naming a blocked path exactly, in the user's settings or the repository's where loaded, re-opens it to sandboxed commands, though not to the Read tool. Only a path that holds the directory the checker starts in stays readable: what git says about the checkout can be forged. With the sandbox off it stops the Read tool and plain read commands only. Credentials moved by environment variables, or reached through a helper such as a keychain or the Docker socket, are not covered.

`.env`, `.env.*` and `.envrc` are denied the same way, by pattern, so that files created later are covered. A deny rule takes no exception, so `.env.example` is re-opened to sandboxed commands only. Folders so named are blocked too. Git objects stay readable, as is a file a `.env` links to, unless its own name matches. Patterns in the sandbox are not verified on Linux.

Checkers also run sandboxed unless the project turns that off ([`mcp_sandbox.go`](../internal/cli/mcp_sandbox.go)):

- Checkers' edit tools are blocked on any file by a hook, not a deny rule: Claude Code applies `Edit` rules to the sandbox too, which would stop builds writing in the checkout. Shell commands can therefore write there.
- The repository's settings are left out (`--setting-sources user`), as their hooks run outside the sandbox. `--add-dir` brings back its `CLAUDE.md`, and its deny and ask rules are copied ([`repo_rules.go`](../internal/cli/repo_rules.go)).
- The user's own settings are still merged in, and can widen the sandbox.
- **Read paths** are allow rules, given only with the sandbox on. Without it, an allowed parent let `grep -r` and `cat dir/.*` read the blocked files under it unprompted, as tested. Lifting a credential block means leaving out its deny rule; a `.env` rule is a pattern that takes no exception, so a listed file is re-opened to commands only.
- **Docker socket** is an opt-in, for tests that start containers, on macOS only. Whatever can use it can mount the user's files and reach the network, so for that code the sandbox is off: a project command tests an untrusted branch with that access, and a sandboxed coder reaches the host through a test a checker runs. The `docker` deny rule only stops the agent's own slips. With `auto` mode too, only the classifier stands between a misled checker and the user's account: both together were accepted.

**These are guards against mistakes, not a boundary.**

- Other MCP clients may not ask before `close_task` or `remove_task`.
- A full path, an alias or `bash -c` gets past the command rules.
- Commands allowed by the user's settings, or the project's where they are loaded, can still change files.
- Whoever can write `~/.whackamole.yaml` chooses the database, and with it the project commands and allowed directories.
- In `auto` mode a classifier judges what would have prompted, including commands that write files or reach the web UI. `auto` mode also approves edits in working directories without the classifier, so those you added outside this repository are likely editable unchecked.
- Session IDs are left out of MCP results, so an agent is not handed what it needs to act under another's role. A shell can still get them, and so can whoever reaches the web UI, which shows them with their folders. An ID lets one act under its role, the coder's included, and `claude --resume` its conversation.

Project commands run unprompted, and `auto` mode, the Docker socket and the sandbox settings, read paths that lift a credential block included, change what a checker may do. So these, and the allowed directories, are set only through the CLI and web UI, never MCP. Sandboxed code can reach the web UI on loopback; this was accepted, as tests need it. Whoever reaches the web UI can set them. A checker already running keeps its permissions when a command or directory is removed, or auto mode or the Docker socket turned off. Commands are also limited to characters that mean nothing to a shell or a permission rule.
