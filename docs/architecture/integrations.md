# Integrations

## Integrations (external connections)

The product is a core plus optional integrations, each a connection to an external service (Proxmox, NPM, UPS, image registries, GitHub). A connection is added, edited and removed only in Settings > Integrations; the integration's screens show what was read and link to `/settings?tab=integrations` when nothing is connected. There is no on/off switch: what is not configured or reported does not appear in the menu.

Where each part goes, with UPS as the model:

- table and connection model (`internal/database`, `internal/models`): secrets are write-only, the API returns at most whether one is set (`has_password`)
- port and client package ([internal/nutclient](../../server/internal/nutclient/)), service ([internal/services/ups](../../server/internal/services/ups/))
- poller started from [cmd/server/main.go](../../server/cmd/server/main.go) through `poller.Every`, not started in demo mode
- `authz` action and routes; a sensitive route also goes in the personal API key exclusions (`api/apikey_auth.go`)
- a flag in `models.Features`, computed by `services/features`
- frontend module with a `settingsSections` card (`tab: 'integrations'`, `order`), a menu entry with `feature`, and `refreshFeatures` after a change
- demo data in `cmd/seed-demo`, a wiki page

A failed read keeps the previous data and shows the error and the date of the last read. Reading by Claude takes its own MCP scope ([internal/services/oauth/scopes.go](../../server/internal/services/oauth/scopes.go), [internal/mcpserver](../../server/internal/mcpserver/)).

The Proxmox, NPM and registry cards live in `frontend/src/components/settings`, outside a module; a new integration goes in a module.

## UPS (Network UPS Tools)

The server reads `upsd` itself ([internal/nutclient](../../server/internal/nutclient/), line-based TCP, port 3493); the agent is not involved. [internal/services/ups](../../server/internal/services/ups/) owns the connections (`ups_connections`, password never returned, logged or audited), the poller (one session per server, started from main through `poller.Every`), the state (`ups_devices`), the events and the curves (`ups_samples`, a hypertable). `status.go` turns `ups.status` into a state and events; an absent measure is `null`, never 0, and a UPS out of contact keeps its last values with their date. Topic `ups` is published at each poll, `ups-event` on a transition, which also makes the alert job evaluate at once.

`nutclient` never implements `LOGIN` (it would count the server among the machines `upsmon` waits for) nor `FSD`. What may be sent is decided in [policy.go](../../server/internal/services/ups/policy.go): commands are an **allowlist** (battery test and beeper), variables that switch an outlet, start a countdown or reconfigure the driver are blocked, and anything not known as harmless needs `acknowledge_risk`. `controls.go` reads again from `upsd` what it supports before each write, writes the audit row first (no row, no change) and never sends twice: no answer means `UPS_OUTCOME_UNKNOWN`. Never widen the allowlist to a command that touches the output. Tests use the fake server of [nutclient/nuttest](../../server/internal/nutclient/nuttest/), never a real UPS.

Alert rules of source `ups` (`alerts/metrics_ups.go`, `alert_rules.ups_scope`) read four conditions valued 0 or 1; `AlertRule.validateUPS` only accepts `>=` with a threshold of 1 (fires) or 2 (never), which is how the form encodes the severity. While a UPS is out of contact the power conditions are unknown, so an open incident stays open. A scope whose UPS is gone yields no target. UPS incidents have no host: they are hidden from restricted accounts and only a global maintenance window covers them. Frontend: `modules/ups`. Setup guide: [wiki/UPS.md](../../wiki/UPS.md).

## Pull requests

[internal/services/pullrequests](../../server/internal/services/pullrequests/) reads the open pull requests and Dependabot alerts of the GitHub repositories the owner follows (`git_accounts`, `git_repositories`, `git_pull_requests`, `git_pr_updates`, `git_alerts`), read-only: nothing is written to GitHub. A connection is a token or a private GitHub App created through the manifest flow: the browser posts the manifest to GitHub and comes back on `/settings/github`, a client route without a query string of its own (GitHub adds its parameters), which leads to the settings card; the card posts `code`/`state` or `installation_id` to the API (state: in memory, single use, 10 minutes, bound to the account; an installation id is confirmed with the App's JWT). Installation tokens are created per pass and never stored; secrets are never logged or audited. GitHub is reached through `gitprovider.PullRequestReader` (GraphQL with a token, REST without), which refuses to send a credential to another origin. A pull request is only closed once GitHub says so. `parse.go` extracts the packages of a Dependabot pull request; `updates_read = not_read` means the list may be incomplete. Poller every 15 minutes (anonymous repositories hourly); demo mode refuses every call to GitHub. Routes under `/api/v1/pull-requests` are admin-only (`pullrequests.read`/`manage`) and closed to personal API keys. `claude_visible` limits everything an MCP client sees: its reads and its one write go through [claude.go](../../server/internal/services/pullrequests/claude.go) (see [inventory-mcp.md](inventory-mcp.md)). The examination of a pull request (`git_pr_checks`, one row, valid for its `head_sha`) comes from that client; the server never judges security nor queries a vulnerability database. A pull request is *to examine* when `gitToExamine` (db_pullrequests.go, the only definition) holds, and the owner is warned once one has waited 48 h since its commit was first read (`head_seen_at`), provided some examination exists. Frontend: `modules/pullrequests`. Guide: [wiki/Pull-Requests.md](../../wiki/Pull-Requests.md).
