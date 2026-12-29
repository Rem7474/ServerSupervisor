# CLAUDE.md — server/

Scoped guidance for the Go API server. Read the root [CLAUDE.md](../CLAUDE.md) first — this file only covers conventions for **changing code in this directory**, not the architecture inventory (that's in [docs/architecture/server.md](../docs/architecture/server.md); don't duplicate it here).

## Adding or changing an HTTP endpoint

1. Add the method to the relevant `internal/services/<domain>.Repository` interface — only what the service actually needs, not a blanket passthrough of `*database.DB`. `*database.DB` satisfies every port structurally (no `implements` keyword), so a new method on `*database.DB` in `internal/database/db_<domain>.go` is enough to make it available.
2. Put the business logic in the service (`internal/services/<domain>/service.go`). Return `apperr.*` typed errors at decision points (`apperr.NotFound`, `.Validation`, `.Conflict`, `.Forbidden`, `.Unauthorized`, `.TooManyRequests`, `.BadGateway`, `.Failed`, `.Internal`) — don't let a bare `errors.New(...)` reach the handler if you can name what actually went wrong.
3. Keep the handler thin: bind the request, call the service with `c.Request.Context()`, `respondError(c, err)` on failure. Role checks (`c.GetString("role") != models.RoleAdmin`) belong in the handler, not the service — the service has no `*gin.Context`. The only handler that still holds a `*database.DB` directly is `requireHostAccess` ([host_authz.go](internal/handlers/host_authz.go)), because that per-host authz guard needs the `*gin.Context`; don't add a second one.
4. Register the route in `internal/api/router.go` — routing/grouping only, no logic. Look at an existing `register<Domain>Routes` function for the authenticated-vs-admin group split pattern before adding a new one.
5. If the response shape is a new or changed `internal/models/<domain>.go` struct, regenerate `frontend/src/types/generated.ts` (`npm run gen:types` from `frontend/`) and commit it — `ci-server.yml` fails the build otherwise (see root CLAUDE.md).

For a brand-new domain (not just a new endpoint on an existing one), follow the same shape as an existing small service (e.g. `internal/services/ssl` or `internal/services/uptime`): a `Repository` port, a `Service` struct built with `NewService(db, ...)`, a thin `Handler`, wired into `SetupRouter` alongside the others.

## Errors

Everything that reaches `respondError` should already be an `apperr.*` type. Untyped errors are coerced by `apperr.From()` into a generic `Internal` (message hidden from the client) — that's a safety net, not a substitute for typing the error where you know what it means. `%w`-wrapping deeper in the call stack is nice-to-have, not required: the HTTP boundary is the one place that matters for the client-visible envelope.

A user-facing error also carries a catalog key: `apperr.Validation("...").I18n(apperr.CodeXxx, params)`. The literal message stays English (it is the dev-facing fallback and what shows up in logs); the user-visible text comes from `ErrorCatalog` in [catalog.go](internal/apperr/catalog.go), which `respondError` renders in the caller's `Accept-Language` and also ships as `i18nKey` so the SPA can translate it into whatever language its UI is set to. Adding a code means three things, all enforced by `internal/apperr/catalog_test.go`: the `CodeXxx` constant, an `ErrorCatalog` entry covering every code in `SupportedLanguages` (with matching `{placeholders}`), and the matching key in `frontend/src/locales/{fr,en}/errors.json`. Not every site is migrated yet — `internal/services/{proxmox,releasetracker,discovery,hostperm}` still return French literals, which reach an English user verbatim; migrate the ones you touch.

## Concurrency

Never start a bare `go func(){...}()`. Use `internal/safego` (`safego.Go`, `.Recover`, `.RecoverErr`) instead — Go has no way for one goroutine to recover another's panic, so an unprotected goroutine takes down the entire process, not just itself. Use `RecoverErr` specifically when the goroutine reports back over a channel another goroutine is blocked reading (e.g. a fan-out joined via `select` on N channels) — a bare `Recover` would just log and leave that reader blocked forever.

## Apt repository corrections

`apt_repository_health` holds what each agent last reported (no row = unknown, empty list = fine); what an agent sends is re-bounded by `models.AptRepositoryReport.Bounded`. `POST /hosts/:id/apt/repositories/fix` takes a problem identifier and a fix from a closed set, checks them against that row and dispatches `apt repair_repository` with those two values only. Never add a URL, a suite, a path or file content to that request, and keep the action out of scheduled tasks, runbooks and alert triggers.

## Request hardening

- The client IP is `c.ClientIP()`, never a header read by hand: `configureTrustedProxies` ([client_ip.go](internal/api/client_ip.go)) is the only place that decides when `X-Forwarded-For` counts.
- Every body is bounded by `BodyLimitMiddleware` (2 MiB). A route that needs more is listed in `bodyLimits`.
- `dispatch.ValidatePayload` accepts only `SS_*` names in a command payload's `env`; the agent enforces the same rule.

## Logging and authorization

- Any user-controlled value passed to `slog` (path, query, client IP, usernames, names…) goes through `logging.Sanitize` — CodeQL's `go/log-injection` gate is blocking.
- Per-host access checks go through `requireHostAccess` (handlers) / `HostPermissionMiddleware` (router). With no `host_permissions` row for the host, a mutation (`operator` level) still requires the global `operator` or `admin` role — never treat "unrestricted" as "anyone authenticated". Proxmox mutations and `PUT /network/config` write an `audit_logs` entry.
- A read never answers with the data of a host the account may not see. `handlers.HostScopeMiddleware` closes every `/hosts/:id…` route by itself. Elsewhere, `callerScope(c)` gives the `hostscope.Scope` of the caller: filter a list with it (`hostscope.Filter`, or `scope.IDs()` in the query when it is paged or aggregated) and answer an object of another host with `callerSees` (404). The WebSocket snapshots apply the same scope, read again at each push. `TestHostScopeReads` compares what an unlimited and a limited account receive on every read and channel; a new read fails it until it is seeded with host data or listed in `readsWithoutHostData`.
- A route that refuses a role or a host level is listed under one action of `internal/authz/actions.go`, which is what `GET /auth/profile` sends to the interface (`access`). It describes, it does not enforce. `TestAuthzMatchesRoutes` calls every route with four accounts and fails when the list and the real answers disagree.
- Configurable parameters live in `internal/config/registry.go` (single catalog behind `/settings` → Advanced configuration and `docs/admin-configuration.md`). Adding or removing one means updating that doc's table and `total_params`.

## Migrations

- `internal/database/migrations/*.sql`, embedded and applied in filename order at startup; applied ones are tracked in `schema_migrations`. **Forward-only** — there is no `Down()` and no rollback tooling.
- Name new migrations `NNN_description.sql` with the next free number (check the highest existing file first). `000_full_baseline_breaking.sql` is a squashed baseline of everything through migration 063 — it's not a template, don't imitate its shape.
- Never edit an already-applied migration file. Fix a mistake in a recent migration with a new follow-up migration instead (see `072_fix_network_topology_host_overrides_default.sql`, which corrects a wrong column default from an earlier migration).
- A migration that could destroy or reshape data should be tested against a real snapshot restore before it ships — see README's "Revenir en arrière après une mise à jour ratée" for the tested procedure.

## Tests

- Unit tests fake the `Repository` port — no database required.
- Integration tests use a real, ephemeral Postgres via `testcontainers-go` (`internal/testutil/postgres.go`); they skip cleanly with no Docker daemon and run for real in CI.
- `go test -v -race ./...` from `server/`. `golangci-lint run` (v2.12.2, config in `.golangci.yml`) is a second, separate, blocking CI gate — run it locally too, `go test` passing doesn't mean lint will.
- When adding a test to close a coverage gap rather than to cover new behavior you just wrote, every assertion still has to earn its place (see root CLAUDE.md's "a coverage percentage is a symptom, not a goal") — a test that only exercises a happy path with no real assertion on the returned error/value doesn't count.

## Don't

- Don't give a handler a `*database.DB` field for business logic — go through a service `Repository` port. `requireHostAccess` is the one sanctioned exception.
- Don't reintroduce the WebSocket `?token=` query-string auth fallback — removed deliberately (leaks into proxy/browser logs); cookie or the in-band `{"type":"auth"}` JSON message are the only supported paths.
- Don't hand-write a migration `Down()` or a rollback mechanism — the project's answer to a bad migration is a tested snapshot restore, not in-schema reversal.
