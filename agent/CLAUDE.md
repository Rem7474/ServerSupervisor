# CLAUDE.md — agent/

Scoped guidance for the Go collector/agent. Read the root [CLAUDE.md](../CLAUDE.md) first. This module is intentionally **not** structured like `server/` — it's a single-binary collector, not a services/repository-layered app; don't import that pattern here.

## Security model — read before touching `tasks.yaml` or the dispatcher

`tasks.yaml` is a local, per-host allowlist: id → argv + timeout, loaded from disk on the agent's own host. The server can trigger a task **by ID only** — it can never define what a task runs. This is deliberate, not a missing feature: it is the one guarantee that the server (shared, network-facing) cannot make an agent (with near-root access to a supervised host) execute arbitrary code. **Do not build a server→agent config-push endpoint for `tasks.yaml`** — that would hand the server exactly the power this mechanism exists to withhold from it. This was proposed and explicitly rejected in the last architecture audit (`AUDIT-2025.md`, roadmap item #10).

Custom task commands run as argv arrays via `exec.CommandContext`, never through a shell — don't change this to string-based shell execution.

The server may add variables to a task only under `SS_*` names (`validateTaskEnv`): `BASH_ENV`, `LD_PRELOAD` or `PATH` would change what the declared command runs. Compose working directories come from the host's own Docker labels (`composeWorkingDir`), never from the payload.

Captured output goes through `internal/boundedbuf` (beginning and end kept, 2 MiB) and live output through `boundedStream` (8 MiB): don't accumulate a command's output in a `strings.Builder`.

## Dispatcher & concurrency

- `internal/dispatcher/dispatcher.go`: one mutex (`aptMu`) serializes every `apt` command (dpkg doesn't support concurrent invocations); a 4-slot semaphore bounds everything else; every command has a 45-minute absolute timeout (`maxCmdDuration`), with one deliberate exception: `module=restic action=run_backup` gets a 24h safety ceiling instead (`resticBackupMaxDuration`, see `cmdTimeout`), because a large backup can legitimately run far longer than 45 minutes as long as it keeps progressing. The real cutoff for a stuck restic backup is an idle-timeout watchdog inside `collector.RunResticBackupWithProgress` (shared with apt's `runCommandWithStreaming`/`aptCommandIdleTimeout` pattern), not a fixed duration — don't copy the 24h exception to another module without the same idle-watchdog justification. The server fails a `running` command past its own limit (`FailOverdueCommands`, above these two): raise both together.
- **One apt reading** (`internal/apt`): pending packages (`apt-get --simulate upgrade`) and security updates (two `dist-upgrade` passes, the second on the `-security` suites alone and only when the machine has one) feed both the APT status and the inventory. Each simulation is bounded at 90 s (slow disks, fleet-wide restarts), in the C locale. A failed or unparsed simulation is an error: no status is sent, the server keeps the last known count, and a command's output ends with a line saying the count could not be read again. Never turn a failure into a count of 0.
- **One apt operation** (`dispatcher.runApt`): run the action, read the pending count (`CollectAPTFast`, one simulation, no per-package call, because it is synchronous), report, then `CollectAPT(ctx, true)` + `SendAptStatus`. A command from the server and the refresh at the start of the service both go through it; only the report differs (`ReportCommandResult` with `AptStatus`, or `SendAuditLog("apt", "update", …)` with the output bounded to 64 KiB). Both hold `aptMu`.
- The CVE enrichment runs in a detached goroutine, outside `aptMu`, with its own bounded context (`aptStatusRefreshTimeout`, 5 min): its per-package `apt-get changelog` and Ubuntu CVE API calls can take minutes and are read-only towards dpkg, so they must not hold up the next apt command. Don't move it under `aptMu` and don't drop the bound.
- **Refresh at start** (`StartAptRefresh`): once per service start, when `collect_apt` is on, not `inventory_only`, and `apt-get` exists: `apt-get update` after a random 0–5 min. It never blocks the report loop, and the one-shot modes (`--version`, `--internal-healthcheck`, …) don't reach it.
- **Repositories** (`internal/aptrepo`, only with `collect_apt` and outside `inventory_only`): `apt-get indextargets` says which repositories apt reads; the errors of the last `apt-get update` run by the agent are classified from its C-locale output (apt may exit 0 with a failed repository) and dropped once apt fetches that repository again. `Tracker.Report` never blocks: a reading runs in the background, at most hourly and after an apt operation. A nil report means "not read", an empty one "all fine". There is no list of known repositories.
- **Repository corrections** (`apt repair_repository`, under `aptMu`): the payload is a problem identifier and a fix from a closed set, decoded strictly. `Tracker.Fix` detects again and refuses a mismatch; everything written comes from its own detection. Keep these invariants: only regular files of `/etc/apt` that apt listed, atomic replace, backup first, restore if the check fails; release changes are accepted through a temporary source directory holding that repository alone, one `AllowReleaseInfoChange::<Field>` per field shown; no key import, no `trusted=yes`, no package operation; nothing with a credential in its address goes on a command line.
- `internal/dispatcher/registry.go`: module → handler map. Current modules: `docker`, `compose`, `apt`, `agent`, `systemd`, `processes`, `custom`, `crowdsec`, `journal`, `restic`, `discovery` — one `handler_<module>.go` per module. A new module needs both a registry entry and a `handler_<module>.go` (`handler_custom.go` is a reasonably minimal one to copy from).

## Network discovery (`internal/netdiscovery/`, module `discovery`)

Actions `arp` (passive `/proc/net/arp` read, always allowed), `port_scan` (TCP connect only, no raw sockets) and `snmp` (gosnmp GET of the system group + optional ifTable summary). The two active actions are refused unless the local config sets `allow_network_scan: true` (reported as capability `network_scan`) — the server can never turn active probing on by itself. `targets.go` re-checks every bound the server already enforces (RFC 1918 only, `/24`–`/32`, ≤ 4096 ports) and `portscan.go` clamps timeout, concurrency, rate and total duration whatever the payload says; keep those checks agent-side even if the server validates the same thing. The port scan reports progress through `sender.StreamProgress`; a `{"cancel":true}` answer cancels its ctx and the partial result is still reported as `completed` with `cancelled: true`. SNMP credentials arrive in the payload's `secrets` field, injected by the server at claim time: never log the payload, and never put a credential into an error message (tests assert this). `Dispatcher.Process` does not run `discovery` commands itself: it hands them to a dedicated worker (`enqueueDiscovery`, one job at a time, a small bounded queue, overflow failed) so a scan never holds back the sequential command loop. The scan result is capped (`MaxOpenPortsPerHost`, `MaxOpenPortsTotal`, `truncated: true` past them).

## Collection must stay bounded

Every external command in `internal/collector/` goes through `exec.CommandContext` with an explicit timeout — never a bare `exec.Command`. The report loop runs as a single goroutine on a ticker that **drops** missed ticks rather than queuing them, so one hung command (a dead NFS/CIFS mount, a stuck `smartctl`) can silently stop all reporting forever if it isn't bounded. `internal/reporter/reporter.go` additionally wraps the whole parallel-collection phase in a `select`/`time.After`; keep that outer bound even when every individual collector already has its own timeout — it's the backstop for the one that doesn't.

## Config self-diagnostics (`internal/collector/diagnostics.go`)

`CheckConfig(cfg)` re-validates every *enabled* collector's prerequisites against what's actually on disk/in PATH — e.g. `collect_restic: true` with a `restic_conf_path` that doesn't exist, or `collect_web_logs: true` with globs matching no file. Called unconditionally every report cycle (cheap: `os.Stat`/`exec.LookPath` only, no network) and sent as `Report.Diagnostics`, which the server caches on `hosts.diagnostics` and the frontend surfaces as a banner on the host detail page (`HostDiagnosticsBanner.vue`). Predates this: `collector.CheckSMARTAvailability()`, which did the same thing for SMART alone but only logged at agent startup (`cmd/agent/main.go`) — never sent anywhere, so a config regression after boot (e.g. an unplugged USB SMART controller) went unnoticed. `CheckConfig` folds that same idea in for every optional collector and re-runs it continuously instead of once.

Severities: `error` (no data), `warning` (partly degraded) and `info`, a prerequisite of the machine that nobody necessarily asked for (`nf_conntrack_acct` off, `/run/sshd` absent while the SSH service is stopped). `info` is shown in the Capabilities tab only and is counted nowhere (banner, tab badge, MCP `agent_issues`).

**Configuration mistakes** (`internal/config`): `Load` never refuses to start for an unknown or removed key, an out of range value, an unreadable variable or an example value; it keeps the default (or the file's value, for a variable) and appends to `Config.Warnings`, which `main` logs and `CheckConfig` reports under the collector `config`. A warning names the key, never a value. A new key needs a row in `wiki/Agent.md`, a line in the `--init` template, `agent.yaml.example` regenerated (`go run ./cmd/agent --init --config - > agent.yaml.example`) and its variable in `env.go`: the tests of the package check all four.

Two rules that keep this trustworthy signal instead of noise:
- **Only flag evidence of real misconfiguration, never "this optional field was left empty."** Most `restic_*`/`web_logs_*` keys are legitimate opt-outs; flagging every unset one would drown out the genuine problems. The one deliberate exception is `collect_restic: true` with `restic_conf_path` unset — that's exactly the "flag enabled, nothing else configured" case this was built for.
- **`Report.Diagnostics` has no `omitempty`, and `CheckConfig` always returns a non-nil slice (`[]DiagnosticIssue{}`, not `nil`, when clean).** Unlike `ResticProfiles` (only meaningfully present when configured), a fixed issue must actively clear server-side — an omitted/nil field on a "all clear" report would leave the stale warning in `hosts.diagnostics` forever. If you add a new field that mirrors "current problem state" rather than "optional discovered data," follow this pattern, not the Restic one.

Adding a new collector prerequisite (new `restic_*`/`collect_*` key, new required binary/path) should come with a matching `CheckConfig` branch — that's the whole point: catch it in the UI before the feature silently no-ops.

## Self-update (`cmd/agent/update.go`)

Flow: detached process via `systemd-run` → sha256 checksum verify → atomic `os.Rename` with the previous binary kept as `.bak` → `--internal-healthcheck` (a real collection-cycle self-test, not just `--version`) run against the **new** binary before touching the live service → `systemctl restart` → poll `systemctl is-active` → automatic rollback to `.bak` on failure at any step after the file swap. If you change what "the update succeeded" means, update the healthcheck, not just the smoke test — a binary that starts and parses flags but can't actually collect metrics must fail *here*, before it's live, not after.

The command ends with a result on every path. The helper reports its own failures and exits `updateExitReported`; the agent waits for the unit (`systemd-run --wait`, outside the command worker) and reports any other failing status, with the unit's journal. A signal status is ignored: it is the restart. The transient unit does not inherit the agent's working directory or environment, so the config path is passed absolute.

## Web logs cursor (`internal/collector/web_logs.go`)

Fail-open by design: rotation, truncation, a missing/corrupt cursor file all degrade to "reprocess and possibly double-count," never to "stop collecting." Cursor writes are temp-file + `fsync` + atomic rename, not a direct `os.WriteFile`; rotation detection combines size **and** file identity (`os.SameFile`). Preserve both properties if you touch this file — a partial write or a size-only rotation check reintroduces the exact failure mode this was hardened against.

## Smaller packages

Listed so they aren't rediscovered as undocumented: `internal/agentws` (the optional WebSocket client for `/api/agent/ws` — receives only `{"type":"poll_now"}`, never command content; toggle with `disable_ws_push`), `internal/security` (the single authoritative list of "this key name holds a secret" patterns, shared by env-var filtering and YAML redaction — and `MaskText`, the shapes of secrets inside a value, shared with log masking; add to those lists, don't grow a second one), `internal/logging` (slog setup, text-for-journald by default).

## Protocol contract with the server

The agent and server share no code — the wire format is guarded by a golden-fixture contract test, not by shared types. If you add or rename a field on `Report` (`internal/sender`) or anything it embeds from `internal/collector`, regenerate `protocol/agent_report.golden.json` (`go test ./internal/sender -run TestReportContractGolden -update`) and update the mirrored struct in the server's `models.AgentReport`. See [protocol/README.md](../protocol/README.md) and [docs/architecture/protocol.md](../docs/architecture/protocol.md).

## Build & release

- `build.sh` mirrors `.github/workflows/release.yml`'s 4-target matrix exactly (amd64, arm64, armv7 `GOARM=7`, armv6 `GOARM=6`). If you change one, change the other — they drifted before and it was a real source of confusion.
- Release binaries are sha256-checksummed and signed keylessly with cosign/Sigstore (GitHub OIDC, no key to manage) — verification commands are in each release's body.

## Inventory (`internal/inventory`)

Separate from the periodic report: own loop (every six hours; the first push follows the apt refresh at start, waited for 15 min at most, or else comes after a random 0–5 min), own token (`ssi_`, exchanged once for the agent key and kept in `inventory_token_file`), own route whose answer carries nothing to do. `inventory_only: true` runs that loop alone, without `api_key`.

- Commands are constants of the package, run without a shell, with a minimal environment, 20 s (90 s for the apt simulations of `internal/apt`) and 4 MiB at most. A truncated or unparsed output is an error, never a partial list.
- A reader returns an error when it cannot tell (section `unknown`), `notApplicable` when the section makes no sense on the machine. An empty result means "read, and there is none": only return it when that is what was observed (old or missing apt lists are an error, not zero updates).
- Never add a field that could carry an environment variable, a compose file, a label other than the OCI version, or command output quoted in a reason.
- A section that ran out of time (`errors.Is(err, apt.ErrTimeout)`) is read again after 5 then 15 minutes, then the normal cycle resumes; no other reason is retried early. Every `unknown` section is logged as a warning, except one the configuration leaves out (`excluded`, debug).
- Container probes (`docker exec`) stay behind `inventory_app_probes` and match on the image repository.

## Tests

`go test -v -race -coverprofile=coverage.out ./...` from `agent/`. `golangci-lint run` (same v2.12.2 pin as `server/`, see `.golangci.yml`) is a separate, blocking CI gate — passing tests doesn't mean lint will pass too.

## Don't

- Don't add a way for the server to write or push `tasks.yaml` — see Security model above.
- Don't call an external command without `exec.CommandContext` and a real timeout.
- Don't treat self-update as fire-and-forget — it has an explicit rollback contract (`.bak` + pre-cutover healthcheck); preserve both if you touch `update.go`.
