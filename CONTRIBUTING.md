# Contributing

Thanks for your interest in sub2api-guard-bridge. This is a small, standard-library
Go service with an embedded React admin UI.

## Prerequisites

- Go 1.22+
- Node.js 22+ (only if you touch the admin UI under `web/`)
- Docker (optional, for building the release image)

## Layout

- `cmd/`, `internal/` — the Go service (no CGO, standard library only)
- `web/` — the React + Vite admin SPA; `npm run build` emits into
  `internal/web/dist`, which the binary embeds via `go:embed`
- `deploy/` — Dockerfile (multi-stage), compose, `.env` example
- The committed `internal/web/dist/.gitkeep` keeps the embed target non-empty on
  a fresh checkout so `go build` works before the SPA is built. A real build
  overwrites the directory; the placeholder is restored by `web/scripts/keep-embed.mjs`.

## Backend

```bash
go vet ./...
go test -race ./...
go build ./...
```

- Keep it dependency-free (standard library). If you think you need a module,
  open an issue first.
- New behavior needs a test. The suite is fast and hermetic — no network, no
  real upstream. Table-driven tests are the norm (see `internal/profile`).
- Parsing changes are safety-critical: a parse failure must **fail closed**
  (unknown → unsafe on the enforced path). When in doubt, add a case to
  `internal/profile/parse_test.go`.

## Frontend

```bash
cd web
npm ci
npm run dev      # http://localhost:5173, proxies /admin/api to :8017
npm run build    # typecheck + production build into ../internal/web/dist
```

- Components follow the shadcn/ui conventions already in `src/components/ui`.
- API calls go through `src/lib/api.ts`; every response is validated with a Zod
  schema that mirrors the Go JSON shape. Update both sides together.
- **Chart colors are not hand-picked.** The verdict palette in `src/index.css`
  was produced by the dataviz validator (colorblind separation, contrast,
  lightness band) for both light and dark surfaces. If you change a chart color,
  re-run the validator and keep both modes passing.

## Before opening a PR

1. `go vet ./... && go test -race ./...` passes.
2. `cd web && npm run build` passes (this runs `tsc --noEmit`).
3. `npm audit --audit-level=high` is clean.
4. `git status` is clean — no stray build output committed (only the dist
   `.gitkeep` is tracked).

CI runs all of the above plus a Docker image build on every push and PR.

## Commit / PR style

- Small, focused commits with imperative subjects.
- Describe the user-visible effect and the reason, not just the diff.
- Security-relevant changes (auth, parsing, fail modes) should call that out
  explicitly in the PR description.
