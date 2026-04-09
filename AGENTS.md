# Repository Guidelines

## Project Structure & Module Organization
`main.go` boots the Go service and embeds the built admin UI from `frontend/dist`. Backend packages are split by responsibility: `admin/`, `api/`, `auth/`, `proxy/`, `database/`, `cache/`, and `security/`. Frontend source lives in `frontend/src` with `pages/`, `components/`, `hooks/`, `utils/`, and `locales/`. Long-form docs belong in `docs/`; deployment variants live in top-level `docker-compose*.yml` files.

## Build, Test, and Development Commands
Use `go test ./...` to run the backend test suite; this is the main CI gate. Use `go run .` to start the backend locally after building the frontend once. In `frontend/`, run `npm ci`, `npm run dev` for the Vite admin UI at `http://localhost:5173/admin/`, `npm run build` for `frontend/dist`, and `npm run typecheck` for TypeScript checks. For full-stack container validation, use `docker compose -f docker-compose.local.yml up -d --build` or `docker-compose.sqlite.local.yml`.

## Coding Style & Naming Conventions
Format Go code with `gofmt -w` and keep package names lowercase. Exported Go symbols use `CamelCase`; tests stay in `*_test.go` beside the code they cover. The frontend uses TypeScript with 2-space indentation, semicolon-free style, PascalCase component files such as `Dashboard.tsx`, and camelCase hooks or utilities such as `useDataLoader.ts`. Keep changes scoped to the package or page you are modifying.

## Testing Guidelines
Add Go tests next to the affected package and prefer table-driven cases for scheduler, proxy, and config logic. Run `go test ./...` before opening a PR; if frontend behavior changes, also run `npm run build` and `npm run typecheck` in `frontend/`. There is no separate frontend test runner configured, so build and type checks are the safety net.

## Commit & Pull Request Guidelines
Follow Conventional Commits, matching recent history such as `fix(test): ...`, `feat(ui): ...`, and `fix: ...`. Preferred format is `type(scope): summary`, with concise imperative summaries. PRs should explain the problem, the approach, any config or migration impact, and include screenshots for admin UI changes. Update docs when behavior, APIs, or deployment steps change.

## Configuration & Security Tips
Copy `.env.example` or `.env.sqlite.example` to `.env` depending on the backend mode you are testing. Do not commit real tokens, admin secrets, or production database settings. When working on auth, proxy, or admin endpoints, verify that `X-Admin-Key` and environment-driven settings still behave correctly in both standard and SQLite modes.

## Journey memory

Use `journey/` as the shared project memory across agent sessions.

- Read `journey/design.md` first at the start of each session. It is the canonical snapshot of the project: current strategy, key design decisions, trade-offs, constraints, and scope.
- Use `journey/logs/` for chronological process notes, progress, experiments, and failed paths.
- Use `journey/research/` for research notes and background findings.
- Update `journey/design.md` whenever the effective understanding of the project changes. Do not leave important decisions or trade-offs only in logs.

For any new project, planning-focused request, or sufficiently complex task, start with a fresh plan and write it to `journey/plans/YYYY-MM-DD-{title}.md` before implementing. Treat files in `journey/plans/` as the canonical plans. As work progresses, record concise updates in `journey/logs/YYYY-MM-DD-{title}.md` using the same date and title convention. In chat, provide only a brief summary and the relevant file path(s).
