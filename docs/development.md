# Development

Working on whackAmole itself. For the design, see [architecture](architecture.md); for the web UI, [frontend](frontend.md).

## Setup

You need Go (version in `go.mod`) and Node with npm.

```bash
make deps       # Go modules and frontend packages
make ui-build   # build the web UI; Go builds and tests need it
./whack-dev     # run the CLI from source, against ./whackamole.db
```

## Checks

| Command | Does |
| :--- | :--- |
| `make pre-commit-all` | Run before submitting: fixes, lints and tests Go and the frontend |
| `make fix` | Go formatting and licence headers only |
| `make check` | Go lint and test only |
| `make shellcheck` | Lint the shell scripts: run it after changing one, as no other target does; [CI runs it too](../.github/workflows/shellcheck.yml) |
| `make vulncheck` | Scan Go code for known vulnerabilities; [CI runs it too, and weekly](../.github/workflows/vuln.yml) |

## Layout

- `cmd/whack/`: entry point.
- `internal/types/`: shared model definitions (plain data).
- `internal/db/`: stores, validation and business rules.
    - `migrations/`: schema changes, applied on `db.Open`.
- `internal/cli/`: CLI commands (Cobra), the MCP server (`mcp*.go`) and the web UI server (`ui*.go`).
    - `prompts/`: text given to agents over MCP.
- `frontend/src/`: web UI.
    - `pages/`, `components/`: screens and their parts; reusable primitives in `components/ui/`.

## Testing

- Store tests use `testify/suite`: see [`projects_test.go`](../internal/db/projects_test.go).
- CLI tests capture output and use temporary databases: see [`project_test.go`](../internal/cli/project_test.go).
- Frontend tests use Vitest, sit beside the file they test (`*.test.tsx`) and run with `make ui-test`.

## Commits

Use [Conventional Commits](https://www.conventionalcommits.org/) (`feat:`, `fix:`, `!` for breaking): release-please builds versions and `CHANGELOG.md` from them.

## Docs and Comments

- Get to the point.
- Comments give what the code can't: why, constraints, traps. Don't restate the code.
- In tests, comments stating the intent of a step or assertion are wanted.
- Docs cover design and reasons, and link to code for details.
- One place per fact; link to it from elsewhere.
- No inventories of files, components or tools: they go stale. A high-level map of where things live is fine.
- [README.md](../README.md) describes the tool, its main features, and how to set it up and use it; it is not a changelog. Update it only when a change makes it wrong or adds a main feature, or when users need something the tool itself does not tell them. Leave out minor details, such as how the UI behaves.
