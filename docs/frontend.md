# Frontend

Preact + TypeScript, built with Vite. Tailwind CSS v4, Radix UI (through `preact/compat`), preact-iso, Lucide icons.

## Rules

1. **No inline styling.** Define semantic classes in `src/index.css` (`@theme`, `@layer components`).
   - No: `className="flex p-4 bg-red-500"`
   - Yes: `className="card-base"`
   - `style` is only for a value computed while running.
   - A class that overrides another goes after it in `index.css`.
2. **Reusable primitives** live in `src/components/ui` and stay generic. Import Preact types with `import type`.
3. **Pages** (`src/pages/`) use only those primitives and the components in `src/components`, with no raw elements. A new layout pattern becomes a primitive first.

`/design-elements` demos the primitives, in the [dev server](#development) only.

### Adding a Primitive

1. Add its styles to `src/index.css` under `@layer components`.
2. Create the component in `src/components/ui/`.
3. Demo it in `src/pages/DesignElements.tsx`.

## Behaviour to Know

- **Live updates:** `useHistoryPolling` polls the [change feed](architecture.md#change-feed), so changes made by the CLI or agents show up.
- **Task deletion is deferred** so it can be undone. `DeletionContext` owns the timers, above the task cards, so that they run whatever is on screen. Leaving a project's task list or the page sends what is pending.

## Build

`vite build` writes to `internal/cli/static`, which `ui.go` embeds in the binary. **The folder is gitignored but embedded, so Go builds and tests fail while it is missing**, as on a fresh checkout ([setup](development.md#setup) builds it).

## Development

```bash
cd frontend
npm install
npm run dev
```

The dev server proxies `/api` to `http://127.0.0.1:8080`, so run `./whack-dev ui` alongside it. If 8080 is taken: `./whack-dev ui -P 9000` and `WHACK_UI_PORT=9000 npm run dev`.
