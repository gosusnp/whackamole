# Architecture

This document describes the architecture of `whackamole`.

## Overview

`whackamole` is a CLI-based task manager designed for agent-assisted coding. It uses a structured approach to separate concerns between the CLI interface, data models, and persistence layers.

## Project Structure

- `cmd/whack/`: Entry point of the application.
- `internal/cli/`: Cobra commands and CLI-specific logic.
- `internal/cli/static/`: Embedded static assets for the Web UI.
- `internal/db/`: Database persistence layer, including migrations and stores.
- `internal/types/`: Plain Old Data (POD) objects used across the application.
- `internal/db/migrations/`: Embedded SQL migration files.
- `internal/version.go`: Application version definition.

## Data Flow

1. **CLI Layer (`internal/cli`)**: Parses user input using Cobra, handles flags (like `--db`), and interacts with the Store layer. It is responsible for formatting output (e.g., using `tabwriter`).
2. **Web UI & API Layer (`internal/cli/ui.go`)**: When the `ui` command is run, `whackamole` starts an embedded web server.
    - **Static Assets**: Serves the Preact-based frontend from `internal/cli/static`.
    - **API Endpoints**: Provides a JSON API (`/api/...`) that the frontend uses to interact with the Store layer.
3. **Store Layer (`internal/db`)**: Manages all database interactions. Following the **Fat Store** approach, this layer is responsible for:
    - Executing SQL queries.
    - Mapping database rows to `internal/types`.
    - **Data Validation**: Ensuring business rules (e.g., "project name cannot be empty") are enforced before any database modification.
4. **Model Layer (`internal/types`)**: Defines the structure of entities (like `Project`) used throughout the system.

## Persistence

- **SQLite**: Used for local, file-based persistence.
- **Migrations**: Managed via `golang-migrate`. Migrations are embedded into the binary using Go's `embed` package, ensuring the database schema is automatically kept up to date on execution.
- **Triggers**: Database-level triggers are used for automatic field updates, such as the `updated_at` timestamp on the `projects` table.

## Design Principles

- **Fat Stores**: We centralize validation and logic within the store methods. This ensures that any interface (CLI, API, or Tests) using the store benefits from the same consistency checks.
- **Hardened Types**: We prefer using custom, domain-specific types (e.g., `ProjectID` instead of `int64`) for identifiers and other key domain values. This prevents accidental mixing of values (like using a user ID where a project ID is expected) and makes the codebase more robust and self-documenting.
- **JSON Casing**: We use `camelCase` for JSON tags (e.g., `json:"id"`, `json:"projectId"`) to maintain consistency across API boundaries and standard JSON practices.
- **Embedded Assets**: By embedding migrations, we ensure the binary is self-contained and easy to distribute.
- **Testability**:
    - Stores are tested using a dedicated test suite (`testify/suite`) with temporary database files.
    - CLI commands are tested by capturing `Stdout` and injecting temporary database paths.

## Review Findings

Agent review findings live in the `findings` table, attached to a task. `FindingStore` enforces who may change what; agents use the `add_finding`, `list_findings` and `update_finding` MCP tools, and users read them with `whack agent findings <taskId>`. Each agent records its session with `register_session` (`SessionStore`, `sessions` table), and every write to a finding takes the session registered for the role it is made under. A held role cannot be taken over; the user frees it with `whack agent release <taskId> <role>`. `find_crew`, `show_task` and `whack agent ls <taskId>` list the crew. Only `agent ls` shows session IDs: the MCP tools leave them out, so that an agent is not handed what it would need to act under another's role. This is hardening, not a boundary, as a shell can still get them. A task with unclosed findings cannot be deleted.

The task's coder can bring in a reviewer, a `ux` agent for changes to user interaction, a `security` agent for security-sensitive changes, an `architect` for structural ones and a `prompt` agent for text that agents read, with the `open_crew` MCP tool, which reuses a running Claude Code session, wakes a stopped one, or starts one in the background (`claude --bg`). `whack` writes the new session's brief and starts it with `--permission-mode default`, whatever the settings' `defaultMode` is. It registers that session immediately, so later calls find it. Sessions holding another role cannot call it. `whack` also passes permission settings, again when it wakes a session: the tools a checker uses to register, read the task and crew, and work with findings are pre-approved, and editing files in any worktree the repository has when the session is started or woken, `update_task` and `remove_task` are denied, as are the `whack` command and common git subcommands that change files or history or publish them, such as `commit`, `stash` and `push`, in any directory. A session that is already running gets changed settings only once it is stopped and woken. `whack mcp install-claude-code` adds the same `whack` rule to the user's settings (`claude_settings.go`), which covers the coder, whose session `whack` does not start. The `git` and `whack` rules guard against mistakes and are not a boundary: an alias, `bash -c` or the full path to the program gets past them. Nor does any of this make the session read-only: commands the user's or project's settings allow can still change files.

The crew prompts are Markdown files in `internal/cli/prompts/`, embedded in the binary. When a session connects, `whack mcp` tells it to register (`instructions.md`), followed by the configured `mcp_instructions`; a client without `CLAUDE_CODE_SESSION_ID` gets only the latter. `register_session` returns the shared rules followed by those of the caller's role, with the rules common to checking roles in between.

## Project Commands

A project may list commands for its agents (`CommandStore`, `project_commands` table), edited with `whack project command` or the web UI, not through MCP. One lookup, by task and role, gives both the section `register_session` appends to a role's rules (`prompts/commands.md`) and the `Bash(...)` allow rules `open_crew` passes to checkers, so both come from the same list. The coder is only told.

`CommandStore` limits a command to characters that are neither a wildcard in a permission rule nor shell syntax, refuses one that starts with `whack`, and checks again on reading.

A session's rules are read when it registers, its permissions are set when it is started or woken, so a running one may be told of a command it cannot yet run without a prompt.
