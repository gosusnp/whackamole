# 🔨 whackAmole

**Squash bugs and hammer down tasks with a coordinated team of agents.**

[![Go Version](https://img.shields.io/github/go-mod/go-version/gosusnp/whackamole)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/whack-ui-dark.png">
    <source media="(prefers-color-scheme: light)" srcset="docs/whack-ui-light.png">
    <img alt="whackAmole UI" src="docs/whack-ui-light.png" width="800">
  </picture>
</p>

`whackAmole` is a local-first, agent-native task manager. It bridges the gap between AI-driven development and human oversight, providing a structured way for agents to propose work and for humans to refine it.

## 🔄 The AI-Human Loop

1.  **Agent Proposes**: An AI agent (via MCP) analyzes your codebase and breaks a feature down into actionable tasks.
2.  **Human Refines**: You use the **Web UI** to review and edit tasks before work starts.
3.  **Agent Executes**: The agent picks up the "Not Started" tasks one by one, moving them to "In Progress" and finally "Review" for your approval.

---

## ✨ Features

- **Web UI**: a polished interface with dark mode support, a rich Markdown editor and a view of the tasks of all projects.
- **Agent-Ready**: native **Model Context Protocol (MCP)** server for seamless integration with Claude, ChatGPT, and other MCP-compatible clients.
- **CLI-First**: a fast Go binary (`whack`) for terminal-native workflows and automation.
- **Agent Crews**: in Claude Code, the coding agent can bring in reviewing agents ([Agent Crews](#-agent-crews)).
- **Zero-Config Persistence**: uses SQLite (CGO-free) and embedded migrations. No external database required.

---

## 🚀 Installation

Quickly install the latest pre-built binary for your platform.

```bash
curl -sSL https://raw.githubusercontent.com/gosusnp/whackamole/main/install.sh | sh
```

---

## 🛠️ Quick Start

### 1. Initialize a Project
```bash
whack project add "My App" --key myapp
whack project dir add myapp            # makes it the project of the current directory
```

In a project's [allowed directories](#-agent-crews), agents and `whack` commands use that project, the nearest directory winning.

`~/.whackamole.yaml`, or the file passed with `--config`, can set:

| Key | Sets | Overridden by |
| :--- | :--- | :--- |
| `project` | The project of `whack` commands outside allowed directories | allowed directories, `-p <key>` |
| `database` | The database file, as an absolute or `~/` path. Default: `~/.local/share/whackamole/whackamole.db` | `--database <path>` |

`whack config show` says which apply.

**Upgrading:** `./.whackamole.yaml` is no longer read, and `whack`, the MCP server included, does not run in a directory that has one. If it sets `database`, move the line to `~/.whackamole.yaml` as an absolute path. Delete the file. If it set `project`, then run `whack project dir add <key>` in that directory, which also applies the project's [commands](#-project-commands) and `auto` mode there. If the MCP server fails to start in a folder, run `whack config show` there to see why.

### 2. Manage via CLI
```bash
whack task add "Fix login bug" --type bug --desc "Fails on empty password"
whack task list
```

### 3. Launch the UI
```bash
whack ui             # opens at http://localhost:8080
whack ui --port 9000 # use a different port
```

The UI has no authentication, so it is only reachable from this machine, at `localhost`, `127.0.0.1` or `[::1]`. To reach it by another name, such as an `/etc/hosts` alias or a reverse proxy, add `--allow-host <name>`, for example `whack ui --allow-host whack.test`. The UI still listens on this machine only, but anyone who can reach it through that name, such as through your proxy, has full access, including allowing directories, adding commands that agents run without a permission prompt and turning on [`auto` mode](#-agent-crews) for checkers. A proxy should pass the `Host` header through unchanged.

---

## 👥 Agent Crews

In Claude Code, the agent working on a task can start background sessions, called checkers, to check its work: a reviewer, and `ux`, `security`, `architect` or `prompt` specialists. They record **findings**, which the coding agent fixes or declines. You are asked about the bigger decisions. In the web UI, a task's **Plan** tab shows the coding agent's steps, who it consulted and who is to review. Its **Sessions** tab lists who holds each role, with their session IDs.

A project's [commands](#-project-commands), `auto` mode, [Docker socket](#docker-socket) and [sandbox settings](#-checker-sandbox) apply only in the directories you allow for it, and the directories inside them:

```bash
whack project dir add myapp             # the current directory
whack project dir list myapp
whack project dir rm myapp ~/work/myapp
```

The web UI does the same under **Crew settings**. Elsewhere, checkers start without commands or `auto` mode, sandboxed with nothing added, and the agent tells you how to allow the directory. A git worktree outside an allowed directory needs adding too.

Checkers ask you before doing anything not already allowed, and wait until you answer. To have them wait much less, set a project's checkers to Claude Code's `auto` mode, with this command or under **Crew settings** in the web UI:

```bash
whack project checker-mode myapp auto   # or default, to ask again
```

In `auto` mode, a classifier rather than you approves or blocks those actions. It can allow something you would have refused, such as a script that edits your files. Running checkers keep their mode until stopped and woken. Where `auto` mode is not available to you, checkers ask as before.

```bash
whack agent ls <taskId>               # who is on a task
whack agent findings <taskId>         # what they found, and what waits on you
whack agent release <taskId> <role>   # free a role held by a lost session
```

---

## 🧰 Project Commands

List the commands agents should use to test and lint a project:

```bash
whack project command add myapp 'make test' --desc "Run the tests"
whack project command add myapp 'make lint' --desc "Lint" --role coder --role reviewer
whack project command list myapp
whack project command rm myapp 'make lint'
```

The web UI does the same under **Crew settings**, where you can also edit a command and toggle its roles.

- **They apply only in the project's [allowed directories](#-agent-crews).**
- **Agents are told the commands** when they register on a task.
- **Checkers run them without a permission prompt**, with whatever code is in the checkout at the time, such as a stranger's pull request or a test an agent just edited. The [sandbox](#-checker-sandbox) limits what that code can do; without it, it can do anything you can. Add no command that changes files, such as a formatter.
- **The coder gets no new permission.**
- **A command cannot start with `whack`**: agents are not to run it (see [Agent Configuration](#-agent-configuration)). `whack project command list` reports one already stored as not used.
- **Commands run exactly as written**, so add each variant you need. Quotes, pipes, chaining and wildcards are not allowed: use a script or a make target.
- **Changes apply to checkers started or woken afterwards.** Stop a running one (`claude agents` lists them) to take a command away from it.

---

## 📦 Checker Sandbox

Checkers run shell commands in [Claude Code's sandbox](https://code.claude.com/docs/en/sandboxing), on by default. It limits where they write and which hosts they reach, but **it is not a security boundary**:

- Most files stay readable. Common credential files, such as SSH and cloud keys, tokens, shell history and browser profiles, are blocked (unless you [list one](#read-paths)), as are `.env`, `.env.*` and `.envrc` files under your home directory or the checkout (commands can still read `.env.example`; these patterns are not verified on Linux): `whack project sandbox show <key>` lists them. Secrets in environment variables or in other files of the checkout are not covered, nor is a committed `.env` in git's history.
- It lets commands listen on and connect to this machine, as tests often need. That includes `whack ui`, which has no authentication, so hostile code could change these settings while it runs.
- Code can still change files in the checkout, which you may later run outside the sandbox. With the sandbox on, checkers' edit tools are blocked.

**Sandbox settings** (read paths, write directories, hosts, variables, repository settings and the Docker socket) **have no effect while the sandbox is off.** They are kept for when it is on. With it off, in the allowed directories, project commands can also read credential and `.env` files, write files, reach any host and use Docker, and checkers load the repository's settings, hooks included. Their edit tools are then denied only in the worktrees that exist when they start, and with `auto` mode on only its classifier stands between a misled checker and your account.

It runs on macOS, and on Linux with `bubblewrap` and `socat` installed. Elsewhere, such as native Windows, checkers do not start until you turn it off.

Your checks may need more, such as a build cache or a download host:

```bash
whack project sandbox show myapp
whack project sandbox add myapp --write ~/.cache/checkers --env GOCACHE=$HOME/.cache/checkers --host proxy.golang.org
whack project sandbox add myapp --read ~/go/pkg/mod
whack project sandbox rm myapp --host proxy.golang.org
whack project sandbox off myapp                   # or on
whack project sandbox repo-settings myapp load    # or ignore
```

Values are taken as written: the example works because your shell expands `$HOME`, but the web UI does not. Your own Claude Code settings also apply to the sandbox, and can allow more.

If a check needs a blocked file, you can [list it as a read path](#read-paths), but better point the tool at one without secrets, such as with `--env NPM_CONFIG_USERCONFIG=<file>` or `--env DOCKER_CONFIG=<dir>`. For tests that take values from `.env`, set the non-secret ones with `--env NAME=value`; a loader that fails on a file it cannot read will still fail. Folders named `.env` are blocked too, so name a virtual environment `.venv`.

The web UI does the same under **Crew settings**. Sandboxed checkers ignore the repository's `.claude` settings but read its `CLAUDE.md`; loading the settings lets the repository get around the sandbox. Their `permissions.deny` and `ask` rules still apply, except `Edit` rules, which would stop builds writing. An `ask` rule does not stop sandboxed commands reading a file: use `deny` for that. The rest is dropped, hooks and `CLAUDE.local.md` included.

To find what your checks need, run `/whackamole:doctor` in a new Claude Code session, in one of the project's allowed directories. The doctor works on its own task, "Set up the checker sandbox", added if there is none. It has a checker run your commands, and proposes what to add. With none listed, it first suggests some from your repository: check them before adding them, as checkers run them without asking. You apply what it proposes. Keep that task for the sandbox, apart from the work.

**Upgrading:** checkers can no longer read credential files, so a build that reads one, such as `~/.npmrc`, or tests that load `.env` or `.env.test`, may now fail: see above.

**Upgrading:** the sandbox is on for existing projects too, so checks that passed may now fail, and checkers no longer start on native Windows, or on Linux without `bubblewrap` and `socat`. Run the doctor, or `whack project sandbox off <key>`. Checkers also stop getting the repository's hooks: see above. Older versions can't open the database once this one has, so back it up first if you may go back.

#### Read paths

Checkers ask before reading outside their working directories, such as in the Go module cache. `--read` (**Read without asking** in the web UI) takes files and directories they read without a prompt, in the allowed directories.

- It does not limit what else checkers can read.
- Their Read tool can then read a file there that your own sandbox `denyRead` protects.
- A blocked path is lifted only if you name it exactly, such as `~/.npmrc` or `~/.aws`: listing `~` lifts nothing, and a file inside a blocked directory cannot be lifted alone.
- A `.env` file named this way is readable by programs, such as tests. The Read tool, and a command naming the file such as `cat`, are still refused.

#### Docker socket

Sandboxed checkers cannot reach Docker, so tests that start containers, such as with testcontainers, fail. On macOS, you can give them the Docker socket (`/var/run/docker.sock`):

```bash
whack project docker-socket myapp on    # or off
```

**Code run by checkers can then get full access to your user account and the network**, so the sandbox no longer contains it. Checkers are denied the `docker` command, which does not limit that code. It is off by default, and also under **Crew settings**.

---

## ⚙️ Instructions for Agents

```bash
whack config set mcp_instructions "..."    # added to what agents are told when they connect
```

**Upgrading:** `config write-local-mds` and `local_md_template` are gone. The new version deletes the stored template the first time it opens the database, including when an agent starts `whack mcp`, and older versions can't open the database afterwards. To keep the template, copy it from `whack config list` before upgrading. Files already written are left as they are. To move off them:

1. Run `whack project dir add <key>` in each directory that had them, and in git worktrees outside those. This also applies the project's [commands](#-project-commands) and `auto` mode there.
2. Add any rules of your own to `mcp_instructions`, which every agent session gets. `config set` replaces the whole value, and `$PROJECT_KEY` is not replaced there.
3. If your client shows agents the MCP server's instructions, delete the `whackAmole-start` to `whackAmole-end` block from `CLAUDE.local.md` and `GEMINI.local.md`. If not, keep the block and edit it by hand.

---

## 🤖 Agent Configuration

`whackAmole` exposes a standard MCP server (`whack mcp`, also available as `whack mcp serve`). Any MCP-compatible client can connect using `command: whack` and `args: ["mcp"]`.

Claude Code asks you before an agent closes or removes a task, even in auto or bypass mode. Claude Code before 2.1.246 and other clients may not.

**Claude Code**: run `whack mcp install-claude-code` (requires the `claude` CLI on your `PATH`). It does two things:

- **Registers the server** for all your projects (`--scope user`). Pass `--database <path>` to pin it to a specific database; otherwise it uses the default one. A server already registered for all your projects is left unchanged: to change its database, first run `claude mcp remove whackamole -s user`. An earlier version registered one project only: running the command again adds the registration for all projects, and in that one project the old entry still takes precedence until you run `claude mcp remove whackamole -s local` there.
- **Denies agents the `whack` command**, by adding `Bash(whack *)` to `permissions.deny` in `~/.claude/settings.json` (or under `$CLAUDE_CONFIG_DIR`), so that they use the MCP tools. The file is rewritten with its keys sorted.

About the rule:

- It applies to **every Claude Code session of yours**, including ones unrelated to `whack`. Agents can no longer run things like `whack ui` for you: run them in your own terminal.
- It guards against mistakes and is not a boundary: a full path, `env` or `bash -c` gets past it.
- To undo it, remove that line from `permissions.deny`.
- An existing installation gets it by running the command again. A server you registered by hand does not: add the line yourself.

**Claude Desktop** (`claude_desktop_config.json`):

```json
{
  "mcpServers": {
    "whackamole": {
      "command": "whack",
      "args": ["mcp"]
    }
  }
}
```

Other clients (Cursor, Continue, etc.) follow the same `command`/`args` pattern — consult your client's MCP documentation for the exact config format.

---

## 📖 Documentation

- [Development](docs/development.md) - Setup, checks and layout for contributors.
- [Architecture Overview](docs/architecture.md) - How the parts fit and why.
- [Frontend Guide](docs/frontend.md) - Rules and setup for the web UI.

## 📄 License
MIT
