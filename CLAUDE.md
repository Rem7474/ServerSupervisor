# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository. It is loaded in every session, so it holds only what every change needs. The detail of each domain is in [docs/architecture/](docs/architecture/): **read the file of a domain before changing its code**, and update it in the same PR when its behaviour changes.

## Commands

### Local dev stack
```bash
docker compose up postgres          # PostgreSQL only
cd server && go run ./cmd/server    # API server on :8080
cd frontend && npm run dev          # Vite dev server on :3000 (proxies /api → :8080)
```

### Build
```bash
cd server   && go build ./...
cd agent    && bash build.sh v1.0.0   # multi-arch: amd64/arm64/armv7/armv6
cd frontend && npm run build
```

### Test & lint
```bash
cd server   && go test -v -race ./... && golangci-lint run   # v2.12.2, blocking in CI (server/.golangci.yml)
cd agent    && go test -v -race -coverprofile=coverage.out ./... && golangci-lint run   # agent/.golangci.yml
cd frontend && npm run typecheck && npm run lint
```

CI also blocks on `go mod tidy` cleanliness (both Go modules) and on `frontend/src/types/generated.ts` staying in sync with the Go models (`ci-server.yml` regenerates and diffs it) — see the generated types rule below before changing a model.

## Project map

Three modules that share no code: **server** (Go API, PostgreSQL/TimescaleDB), **agent** (Go collector installed on each host), **frontend** (Vue 3 SPA). The agent sends its reports to the server and receives its commands in the response.

Conventions for changing the code of a module, loaded when working in its folder: [server/CLAUDE.md](server/CLAUDE.md), [agent/CLAUDE.md](agent/CLAUDE.md), [frontend/CLAUDE.md](frontend/CLAUDE.md).

| Read | Before touching |
|---|---|
| [server.md](docs/architecture/server.md) | A server package: role of each one, event bus, pollers, migrations, configuration, uptime and SSL probes, network discovery, public status page |
| [agent.md](docs/architecture/agent.md) | Agent collection, command runner, log shipping |
| [frontend.md](docs/architecture/frontend.md) | Frontend folders, API client, typing |
| [protocol.md](docs/architecture/protocol.md) | Anything exchanged between agent and server: reports, commands, `Report` fields |
| [alerts.md](docs/architecture/alerts.md) | Alert rules, incidents, escalation, correlation, rule templates, maintenance windows |
| [authentication.md](docs/architecture/authentication.md) | Login, MFA, passkeys, personal API keys, audit log |
| [integrations.md](docs/architecture/integrations.md) | Adding or changing a connection to an external service; UPS; pull requests |
| [proxmox.md](docs/architecture/proxmox.md) | Proxmox: polling, guests, actions, LXC console, node page |
| [release-trackers.md](docs/architecture/release-trackers.md) | Release tracking, Git webhooks |
| [runbooks.md](docs/architecture/runbooks.md) | Runbooks |
| [restic.md](docs/architecture/restic.md) | Restic backups |
| [network.md](docs/architecture/network.md) | Exposure findings, network topology, link between NPM domains and web logs |
| [inventory-mcp.md](docs/architecture/inventory-mcp.md) | Installed versions, security watch, MCP server and OAuth |
| [logs.md](docs/architecture/logs.md) | Centralized logs (VictoriaLogs) |
| [web-logs.md](docs/architecture/web-logs.md) | Traffic and Threats pages, their queries and performance |

## Rules that hold everywhere

- **Integrations are connected in Settings > Integrations, nowhere else.** The product is a core plus optional integrations (Proxmox, NPM, UPS, image registries, GitHub). A screen shows what was read and links to the settings when nothing is connected. There is no on/off switch: what is not configured or reported does not appear in the menu. Secrets are write-only: the API returns at most whether one is set.
- **One server instance.** The event bus, the WebSocket hubs and the rate limiter live in memory, on purpose. Don't move one of them alone to a shared backend.
- **Every detached goroutine goes through [safego](server/internal/safego/)**, never a raw `go func(){...}()`: an unrecovered panic takes down the whole server.
- **Database methods take `context.Context` first**: `c.Request.Context()` from a handler, `context.Background()` only in background work.
- **Remote commands come from fixed whitelists** (module and action), and a custom task is triggered by its ID only: the server never sends an agent a command line to run.
- **WebSocket tokens never go in the URL.** Authentication is the cookie, or an in-band message.

## Conventions & pitfalls

- **Generated API types are a source of truth, not a suggestion.** [frontend/src/types/generated.ts](frontend/src/types/generated.ts) is generated from the Go domain models (`server/internal/models`) by [tygo](https://github.com/gzuidhof/tygo) (config: [server/tygo.yaml](server/tygo.yaml)). Whenever a Go model changes, regenerate with `npm run gen:types` (or `cd server && go run github.com/gzuidhof/tygo@v0.2.21 generate`) and commit the result — `ci-server.yml` regenerates it and fails the build if your commit doesn't match, so this isn't optional. Per-domain files in `frontend/src/types/` re-export the generated types and add what generation can't express (status unions, response envelopes, request-vs-response shapes) — see [frontend/src/types/README.md](frontend/src/types/README.md).
- **Migrations are forward-only** — no `Down()`, no rollback tooling (`server/internal/database/migrations/*.sql`, baseline `000_full_baseline_breaking.sql`). Before a risky migration in production, snapshot first; a tested manual restore procedure (`pg_dump`/`pg_restore`) is in README's "Revenir en arrière après une mise à jour ratée" section.
- **Structured logging** (both modules) via `slog` — JSON in prod / text in dev on the server (`LOG_LEVEL`/`LOG_FORMAT`), text-for-journald by default on the agent. Use `slog.*Context(ctx, ...)` in new code, not the std `log` package or a bare `verbose bool` param.
- **A coverage percentage is a symptom, not a goal.** When closing a coverage gap (a SonarCloud new-code gate, a review request, anything numeric), every added test must assert a real branch, failure mode, or emitted side effect — never a "mount and hope" test written just to make a line execute. Landing under a coverage target with tests that are all worth keeping is preferable to hitting the target with filler. If a file's remaining uncovered lines are trivial wiring/glue with nothing meaningful to assert, leave them uncovered and say so rather than padding coverage artificially.
- **PR titles are enforced, not just a convention.** [pr-checks.yml](.github/workflows/pr-checks.yml) blocks any PR whose title doesn't match Conventional Commits — `<type>(<scope>): <description>` with `type` one of `feat|fix|docs|style|refactor|perf|test|chore|ci|revert|build`, `(scope)` optional. A free-text or auto-generated title (e.g. "Add X") fails this check on open/edit — set a matching title before merging. The same workflow also auto-labels by changed path and warns (non-blocking) past 1000 changed lines.
- **PR descriptions follow [.github/pull_request_template.md](.github/pull_request_template.md).** GitHub only pre-fills it in the web form: a PR opened with `gh` or the API must fill in its sections explicitly. Drop "À savoir" when there is nothing to say. The release PR keeps its own format: [docs/releasing.md](docs/releasing.md).
- **Documentation describes current state, not how it got there.** README/CLAUDE.md/docs/wiki content and architecture comments are factual and timeless — no "now"/"again"/"used to"/"restores"/"as of this change" and no citing a PR number as the reason something works a certain way. That framing belongs in the commit message or a changelog, not in a doc a future reader has no reason to know is "new."
- **Branching: regular work targets `dev`, never `main` directly.** `main` only moves via a long-lived **release PR** (`dev` → `main`) that stays open collecting individual `dev`-targeted PRs and gets merged when a maintainer decides to cut a release. There is no CI gate blocking a PR opened directly against `main` (unlike some other projects); the convention is enforced by habit, not tooling. After the release PR merges, a maintainer manually creates and pushes a `vX.Y.Z` tag on `main` — that tag push is what triggers [release.yml](.github/workflows/release.yml) (GHCR image + agent binaries + GitHub Release); there is no automated version-bump workflow.
- **This file stays short.** `pr-checks.yml` fails above 14 KB and on a broken link in any CLAUDE.md or `docs/architecture` file. A new domain gets its file in `docs/architecture/` and a line in the table above.

## Product documents

[ROADMAP.md](ROADMAP.md) is the phased execution plan: keep the status of an item current when working on it, and check it before treating anything in an audit as an open gap. [AUDIT-PRODUIT-2026.md](AUDIT-PRODUIT-2026.md) is the product audit it derives from; most of what it flagged has shipped. [AUDIT-2025.md](AUDIT-2025.md) is a historical architecture audit, not current status.
