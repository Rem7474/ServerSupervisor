# CLAUDE.md — frontend/

Scoped guidance for the Vue 3 + TypeScript SPA. Read the root [CLAUDE.md](../CLAUDE.md) first.

## Modules

Target and reasons: [docs/audit/02-architecture-cible.md](../docs/audit/02-architecture-cible.md). `src/modules/inventory` is the model. These rules hold for new code and for the features already in `src/modules`; the rest of `src/` moves there one feature at a time, following [the roadmap](../docs/audit/03-feuille-de-route.md).

- A feature is a folder `src/modules/<id>/` with a `manifest.ts` (`defineModule`, `shared/module.ts`) that declares its routes, menu entries, host tabs, settings and account cards, and search. The registry (`src/app/`) finds it: do not edit the router, the menu, the host page, the settings page or the search to add one. An extension point no module needs yet is added with the first one that does.
- A module imports `shared/` and itself, and another module through its `public.ts` only; `shared/` imports neither `app/` nor a module (`local/module-boundaries` fails the lint). Generic code still in `components/`, `composables/` and `utils/` may be imported until it moves to `shared/`.
- A connection to an external service is managed by a settings card (`settingsSections`), never on the feature's page: see Integrations in the [root CLAUDE.md](../CLAUDE.md).
- A menu entry that shows what a connection or an agent brings declares `feature` (`shared/data/features.ts`): it stays out of the menu until that source is in use. A screen where one creates the objects themselves declares none. The address keeps working either way.
- Data from the server: `api.ts` holds the calls, `queries.ts` the reads and writes with their cache keys (TanStack Query, `shared/data/queryClient.ts`). Never copy it into a store, never call the API from a component. A write invalidates the keys it changes. Periodic refresh is `refetchInterval`, not a `setInterval`.
- The logic of a screen lives in a composable of the module (`lib/use<Screen>.ts`); the view keeps the layout.
- Ids, tabs and filters live in the address (`shared/lib/useQueryParam.ts`) and stay reactive.
- Never save from a `watch`.
- A page starts with `shared/ui/PageLayout.vue`, which also names the browser tab.
- Check every screen at 390 px: no sideways scroll, targets of 32 px at least.
- A risky action asks for a confirmation that names its target.
- Keep existing addresses: the server writes them in its notifications.

## Changing a view that is not in a module yet

Its data and logic sit in a dedicated `composables/use<Domain>.ts`; the view keeps template refs (DOM focus targets, child-component refs via `defineExpose`) and display formatting. A view covering several distinct sub-domains delegates its body to a shell + panels (`TrafficThreatsShell.vue` → `TrafficOverviewPanel.vue`/`ThreatsPanel.vue`), each with its own composable; when the sub-domains share an identity, one merged table is better (`MonitoringOverviewPanel.vue`).

A page that auto-refreshes behind `PageRefreshBar` gets its toggle, timer and `lastUpdatedAt` from `composables/useAutoRefresh.ts` rather than its own `setInterval`.

`vue-tsc` flags a template ref (`ref="x"`) returned by a composable as "never read," because the template's `ref` attribute isn't a JS read `vue-tsc` can see. Keep template refs declared in the view; have the composable expose a plain signal (e.g. a counter) if it needs to trigger something back in the view.

## API calls

`api/client.ts` holds the shared Axios instance + interceptors (CSRF double-submit, 401 → hard redirect). A module keeps its endpoints in its own `modules/<id>/api.ts`. The others live one file per domain (`api/auth.ts`, `api/hosts.ts`, ...), spread into one default export by `api/index.ts`: **add an endpoint to the domain file, never to `index.ts`.** A view goes through a composable, not through `api`.

Signing out loads `/login` afresh, so nothing read by an account stays in memory for the next one; the store also removes the service worker's copies of API answers.

## Rights

- The server decides what an account may do and sends it with the profile (`access`). Ask `can('<action>', { hostId })` from `shared/auth`; never test a role (`local/no-role-check` fails the lint). Pass `hostId` for an action carried out on one host: an account may be limited to some hosts.
- Hide a control, a link or a tab the account cannot use, and do not start a read it is refused: browsing as a viewer or an operator produces no 403 (`e2e/routes.e2e.ts`, `e2e/rights.e2e.ts`).
- A page reserved to some accounts carries `meta.action`; the router then shows "Accès refusé" at the same address.
- A new right is declared in `server/internal/authz/actions.go` and in `shared/auth/actions.ts` (a spec compares both).
- In a spec, `signIn('viewer')` from `shared/auth/testing` gives the rights the server gives that role.

## Stores (Pinia)

Four stores, each with a `stores/*.spec.ts` — update the matching spec when you change one. Do not add one: server data goes to the query cache, and `auth` is the only store meant to remain.
- `auth` — identity and the rights sent by the server (read them through `can()`).
- `hosts` — the host list (REST, TTL cache), consumed by several places (navbar, bot, scheduled tasks, traffic, alerts).
- `dashboard` — WS-driven live dashboard state. Its host up/down state is a `computed` sourced from `hosts`, **not** an independent copy — the two used to disagree on-screen (navbar badge vs. dashboard KPIs) because each tracked host status separately. Don't reintroduce a second copy of state `hosts` already owns.
- `alertRules` — TTL cache.

## Floating promises

Calling an async function without awaiting it (a `setInterval` tick, a watcher, an `onMounted` kick-off) is written `void load()` — Sonar rule `S9383` fails the quality gate otherwise. `await` it when the caller needs the result; `void` means the call is deliberately fire-and-forget (the function must handle its own errors).

## Generated types

`types/generated.ts` is generated by tygo from the Go models in `server/internal/models` — never hand-edit it. Regenerate with `npm run gen:types` after any Go model change; `ci-server.yml` fails the build if it's out of sync, so this isn't optional. Per-domain files in `types/` (e.g. `types/host.ts`) re-export the generated types and add what generation can't express (status unions, response envelopes, request-vs-response shapes) — extend those, don't work around `generated.ts` with local ad-hoc types.

## Tests

- `npm run test` (Vitest, happy-dom) — unit/component tests, `*.spec.ts` co-located, runs in CI, covers all 4 stores.
- `npm run test:browser` (Vitest + Playwright/Chromium, `*.browser.test.ts`) — for anything asserting on actual ApexCharts/D3 rendering (SVG), which happy-dom can't do. Runs in CI (`ci-frontend.yml`'s `browser-tests` job) and feeds SonarCloud coverage via a separate lcov report (`npm run test:browser:coverage` → `coverage-browser/lcov.info`, both produced by `sonar.yml`'s `frontend-coverage` job and declared in `sonar-project.properties`). Run it locally before merging a change that touches chart or map rendering: `npx playwright install --with-deps chromium && npm run test:browser`.
- `npm run test:e2e` (Vitest + Playwright/Chromium, `e2e/*.e2e.ts`) — whole-app behaviour against a running DEMO_MODE stack: every route in each role, moving between entities, no write on a plain visit. Needs `docker compose -f docker-compose.demo.yml up -d --build --wait` and `… exec server-demo /app/seed-demo`; `BASE_URL` selects another server. Add a route to `e2e/routes.e2e.ts` when you add one to the router or to a manifest (a test fails otherwise). Runs in CI (`ci-frontend.yml`'s `e2e` job).
- When adding a test to close a coverage gap rather than to cover new behavior you just wrote, every assertion still has to earn its place (see root CLAUDE.md's "a coverage percentage is a symptom, not a goal") — a `mount()` with no meaningful `expect` just to touch a line doesn't count as a test.

## Don't

- Don't add an Axios call inline in a view: see Modules and API calls.
- Don't hand-edit `types/generated.ts`.
- Don't open a second WebSocket connection to an endpoint another composable already subscribes to (e.g. `useNotifications` for `/api/v1/ws/notifications`) — share the existing connection instead of instantiating `useWebSocket` again.
- Don't hardcode a user-facing string. Every one goes through `vue-i18n` (`t('<namespace>.<key>')`) with the text in **both** languages — `npm run lint:i18n` fails the build on hardcoded French in any `.vue` or `.ts` file, and `src/locales/locales.spec.ts` fails on a key present in one language but not the other.

## Design system

Distilled from two cross-page UI/UX consistency audits (Jul/Aug 2026, both fully remediated — the point-in-time tracking docs were removed once closed out) and the decisions made while remediating them. Tabler is the underlying library (dark-only theme, `data-bs-theme="dark"` fixed in `index.html`) but several of its class names have converged on more than one spelling across this codebase over time — the rules below are the one spelling to use in new code.

The rule is native Tabler components and utilities, no custom CSS, no static `style="…"` attribute, and no local copy of a Tabler class. Check `node_modules/@tabler/core/dist/css/tabler.css` before concluding that something does not exist. Custom CSS remains only where Tabler has no equivalent, each rule with a comment saying why: the topology graph, the world map, the VM screen and terminal, the inline step log box, the console reopen button's page padding, and in `style.css` the gray scale, `.scroll-table`, `.text-pre-wrap` and the scroll padding under the sticky header. A `:style` binding carries only a computed value (progress width, position in a drawing). A chart container takes `chart-lg`.

Some of these rules are enforced mechanically, not just by review — `npm run lint` (the local `eslint-rules/design-system.js` plugin) blocks the specific class strings called out below (`btn-xs`, `btn-outline-light`/`btn-ghost-light`, `btn-outline-orange`/`btn-ghost-orange`, `btn-info`/`btn-outline-info`/`btn-ghost-info`), a native `window.confirm`/`window.alert` call and an icon-only button (`btn-icon`/`btn-close`) without an `aria-label`, and `npm run lint:css` (`stylelint`, config in `.stylelintrc.js`) blocks a hardcoded hex color, or an `rgb()`/`rgba()`/`hsl()` color with literal channels (`rgba(var(--tblr-primary-rgb), 0.1)` is fine), anywhere in a `<style>` block or inline `style` in favor of the `--tblr-*` variables — both run in CI (`ci-frontend.yml`) and fail the build. Everything else on this page (table/modal/form conventions, the semantic-vs-raw-palette *naming* distinction, icon sizing) is still review-only: a lint rule can catch `bg-red-lt` used as a literal string, but not "this raw hex/class choice happens to encode a state" vs. "...encodes a neutral category," which is a judgment call. New, well-justified exceptions are added to `.stylelintrc.js`'s `overrides` (e.g. `TrafficWorldMap.vue`'s map colors, which are dataviz, not app-chrome state) rather than disabling the rule inline.

### Buttons

| Role | Classes | Notes |
|---|---|---|
| Primary page action | `btn btn-primary` | One per screen |
| Secondary action | `btn` | Native Tabler default button (dark surface, `--tblr-border-color`, native dark-mode hover) — never `btn-outline-light`/`btn-ghost-light`/`btn-outline-secondary` |
| Tertiary / toolbar action | `btn btn-sm btn-ghost-secondary` | |
| Destructive, in a table row | `btn btn-icon btn-sm btn-ghost-danger` | + explicit `title` and `aria-label` |
| Destructive, in a modal footer | `btn btn-danger` | Solid red is reserved for this one case |
| **Lifecycle action (start/stop/restart/…), in a table row** | `btn btn-icon btn-sm btn-ghost-<success\|danger\|warning>` (`btn-ghost-secondary` for logs/status/reload) | Icon only + `title` + `aria-label`, French |
| **Lifecycle action, in a page header** | `btn btn-sm btn-outline-<success\|danger\|warning>` | Icon + French text |

`btn-xs` **does not exist in Tabler** (no definition ships in `@tabler/core`) — using it silently falls back to the browser default button size. Use `btn-sm`. Labels: French, sentence case, infinitive verb form (`Supprimer`, not `SUPPRIMER` or `Delete`).

In a list, those buttons are drawn by `shared/ui/RowActions.vue` from a list of actions. Each site keeps its own list, since Docker containers, PVE guests and systemd units have different vocabularies, rights and pending states. Where two sites share the actual domain identity (e.g. `ProxmoxNodeGuestsTab.vue` and `ProxmoxGuestView.vue`, both guest power actions), share the *logic* via a composable (see `composables/useProxmoxGuestActions.ts`).

A copy button is icon only (`btn-icon`, with `title` and `aria-label`).

### Cards

- No thin coloured border on the left of a card, a banner or a row. State goes in a badge, an icon or the text.
- Cards shown side by side on a screen share one layout. Restyle them together, not one alone.
- Give two cards of a row the same height only when both have a bounded content; otherwise `align-items-start`, with a scroll limit on the long list.

### Colors

Use the semantic names for anything that carries a state meaning — not the raw Tabler palette names, even where they currently resolve to the same hex:

| Intent | Token | Value |
|---|---|---|
| Error / destructive | `danger` | `#d63939` |
| Success / active | `success` | `#2fb344` |
| Warning | `warning` | `#f59f00` |
| Info / accent | `primary` | `#066fd1` |
| Neutral / secondary | `secondary` | `#6b7280` |

Don't use `red`/`green`/`yellow` for a state (they duplicate `danger`/`success`/`warning` in name only). Don't use `orange` for a warning — `text-orange`/`bg-orange-lt` is `#f76707`, a genuinely different hue from `warning`/`yellow` (`#f59f00`), so mixing them makes the same severity render in two colors. Don't use `azure` as the accent color — `bg-azure-lt` (`#4299e1`) is a near-duplicate of `primary`/`blue` (`#066fd1`); reserve `azure` (and other palette names like `purple`, `teal`, `cyan`) for neutral categorical tagging, not state. Discrete state → class mappings that more than one page shows live in `utils/statusClasses.ts` (entity state, execution state, HTTP status code, uptime probe, SSL days remaining); categorical tags shown on several pages (git provider, notification channel) live in `utils/categoryBadges.ts`. Add to those rather than writing a local map. Never hardcode a hex value in a component's `<style>` block — use a `--tblr-*` variable.

**CPU/RAM/disk usage percentages** are a distinct case from the discrete-state colors above — a continuous value crossing thresholds, not a fixed status. `utils/metricColor.ts`'s `getMetricColorClass(pct, variant)` is the single source of truth (green `< 75 %`, yellow `75-90 %`, red `> 90 %`, matching the dashboard's own legend) — pass `variant: 'text'` for a `<span>`/KPI value or `'bg'` for a progress-bar fill. Introduced when harmonizing the Proxmox views (`ProxmoxClusterCard.vue`, `ProxmoxView.vue`, `ProxmoxNodeView.vue`, `ProxmoxNodeGuestsTab.vue`, `ProxmoxGuestView.vue`, `HostDetailView.vue`'s linked-guest panel), which had each grown their own slightly different thresholds (70/90, 60/85, …) over time. Use it for any new CPU/RAM/disk percentage display instead of another one-off threshold function — don't use `getEntityStateClass`/`statusClasses.ts` for this (those are for discrete on/off/running-style states, not a swept metric). The same file holds the two continuous metrics whose scale differs: `getTemperatureColorClass` (CPU °C, 70/85) and `getWearoutColorClass` (Proxmox SSD *remaining* life, red < 20, yellow < 50).

### Icons

`@tabler/icons-vue` exclusively — no other icon set, no ad-hoc inline `<svg>` except genuine dataviz (network graphs, maps). Four size tiers via the `:size` prop: **14** (inside a `btn-sm`/badge), **16** (default inline/table icon), **24** (card-header icon), **48** (empty-state icon). Don't introduce 18/20/32/36/40 — they're unjustified intermediates. Default `stroke-width` (2) everywhere except large decorative empty-state icons (1.5). One action = one icon everywhere: `IconTrash` = delete, `IconPencil` = edit, `IconRefresh` = restart, `IconReload` = reload (a distinct action from restart — don't conflate the two icons), `IconCopy` = copy, `IconPlayerPlay`/`IconPlayerStop` = start/stop.

### Tables

- Base classes: `table table-vcenter card-table`. Add `table-sm` only for dense secondary tables (side panels); never add `mb-0` by hand (`card-table` already sets it).
- Sorting: `SortableHeader.vue` (Tabler's `table-sort` button) — don't hand-roll a `sortKey`/chevron toggle.
- Long list: `shared/ui/ListFooter.vue` under the table, fed by `usePagination` (`v-bind="footer"`). Never `PaginationNav.vue` directly. From 768 px it shows numbered pages; on a phone the next rows arrive while scrolling (25 at a time), with the number shown and the total.
  - `resetOn` lists the search, the filters and the sort: a change goes back to the start. `allFromTablet` keeps a list whole from 768 px and grows it on a phone.
  - `manual` shows a "show more" button instead of loading while scrolling: for a list with something else below it in the page.
  - `append` gives up page numbers at every width, for a list the server reads by cursor: a button from 768 px, loading on scroll on a phone.
  - `note` says where a list stops when the server caps it ("the last 200 alerts").
  - A list the server pages appends its pages on a phone, and the filters are the server's: `composables/useServerPages.ts` holds the rows, the refresh and the retry.
- Clickable row: `.cursor-pointer` on the row + `table-hover` on the table + `role="button"` + `tabindex="0"` + `@keydown.enter` + `@keydown.space.prevent`. Reference implementation: `ThreatsPanel.vue`. A clickable list row is a `list-group-item list-group-item-action`.
- A table that scrolls in its own box takes `table-responsive scroll-table` (height capped from 768 px up) and `sticky-md-top` on its `<thead>`.
- Empty state: `<EmptyState>` (wrapped in `<tr><td :colspan="N">` when inside a `<tbody>`), never an ad-hoc `<div class="text-center text-muted">`.
- Loading: `<LoadingSkeleton>` for a first-load of a zone whose shape is known (table, KPI strip, chart); `spinner-border` only for a punctual action (button in flight, per-row action) — never both in the same view for the same zone.
- Actions column: `text-end`, last column, `btn-icon btn-sm` buttons.
- Every page starts with `shared/ui/PageHeader.vue` (directly, or through `PageLayout.vue`): `crumbs` or `parent`, `title`, `subtitle`, then the `badges`, `actions` and `toolbar` slots. On a phone the path becomes one link to the parent page, the subtitle disappears, `actions` stay on the title line (the main button keeps its label, the others show their icon with an `aria-label`) and `toolbar` takes the line below. `PageRefreshBar` goes in `actions` with `compact`.
- Phone (< 768 px): native Tabler components and utilities, no custom CSS. A list table takes `table-mobile-md`, and `DockerContainerRow.vue` is the model of a row.
  - The row is `flex-row` with three cells at most: the selection box, one content cell (`flex-fill overflow-hidden`) and the actions. The content cell holds the name and its status badge on the first line, the secondary facts on a second line (`small text-secondary text-truncate`, separated by « · »), and badges or a figure on a third. What it repeats from other columns is `d-md-none`; those columns are `d-none d-md-table-cell`. Two cells never stack: Tabler's cell padding cannot be reduced by a utility and leaves holes.
  - Actions go through `shared/ui/RowActions.vue`: icon buttons from 768 px, and on a phone at most one visible button (`primary`, only when one action is the reason to open the list) with the others named in a menu, `tone: 'danger'` last.
  - The table header disappears: `shared/ui/PhoneListHeader.vue` says what the list holds, carries the sort (`shared/ui/SortSelect.vue`, on the same `useTableSort`) and shows the selection boxes on demand. When the page has a `DataToolbar`, the sort goes in its `#phone` slot (`icon-only`) and `:active-filters` folds the filters.
  - A card that opens (`AptHostCard.vue` is the model) keeps its chevron at the end of the name line, turned and with `aria-expanded` once open; the whole summary opens it too. Figures at zero and normal states are not shown, and the button follows the state of the host.
  - A page of several long sections folds them with `shared/ui/PhoneSection.vue` (always open from 768 px; `start-open` for the one that needs attention or matches a search). Filters outside a `DataToolbar` fold behind `shared/ui/FilterToggle.vue`. When a page has nothing to show, it says so once, not in every card.
  - The switches and selects a table shows in columns become entries of the row's "⋮" menu, and the row says their state in words or badges (`NPMView.vue`, `UsersView.vue`).
  - Keep `role="table"` / `rowgroup` / `row` / `cell`, since `display:block` drops table semantics.
- Compact card: `flex-row flex-wrap` on the `<tr>`, `flex-fill` on short cells, `col-8 col-md-auto` + `col-4 col-md-auto` for title and status (`order-first` when the title is not first), `col-12 col-md-auto` for a bar or the actions. None of these has an effect on a desktop table cell; never a bare `w-*`, which does. Keep plain stacking where wrapping scatters the values.
- A real grid (processes, flows, histories) keeps its columns and scrolls sideways in `table-responsive`. `.scroll-table` caps the height from 768 px up only.

### Clickable inline text

A cross-page audit found at least 6 different ad-hoc conventions for "this text is a link" (plain, `fw-semibold`, `fw-medium`, a badge styled as a link, `btn btn-link`, and — the one actual bug, not just a style choice — a bare `<a>` with no class at all, which keeps the browser's native underline-on-hover instead of the app's own hover treatment). Two rules going forward:

- Always `text-decoration-none` — never a bare `<a>`/clickable span with no class. This is the one part that's an actual bug (native underline) rather than a judgment call.
- Weight carries meaning: `fw-medium text-decoration-none` when the text *is* the row/card's primary entity (a host/guest/domain name that identifies what the row is about — table-cell identifier links and `btn-link`-styled identifier buttons alike, e.g. `ExposureDomainsPanel.vue`'s domain name). Plain `text-decoration-none` (no weight) for a secondary/contextual reference or action link that isn't the row's subject (e.g. a "voir" link inside a KPI card pointing at another tab).

### Modals

A form or detail dialog takes `modal-dialog-scrollable modal-fullscreen-sm-down`; a confirmation is `modal-sm modal-dialog-centered`. A `<form>` around body and footer is the `.modal-content` itself, or takes `d-flex flex-column overflow-hidden` inside it, so that header and footer stay put while the body scrolls.

There is no `AppModal.vue` and none is planned as a big-bang migration — see `composables/useModalChrome.ts` (ESC handling with a top-of-stack-only dispatch, scroll lock, focus trap) instead, wired into each modal's own existing markup with ~4 lines of script. It replaced `useModalFocusTrap.ts`, which had a latent bug: it bound its listener in `onMounted` while every consumer stays mounted and toggles an inner `v-if`, so the trap never actually engaged. If a *new* modal is being added and its markup would clearly benefit from a shared header/body/footer shell, that's the point to introduce `AppModal.vue` — additively, for new modals only, built on top of `useModalChrome`. `DomainDetailsModal.vue` and `IPTimelineModal.vue` are plain Tabler modals.

Destructive confirmation: `useConfirmDialog()` (a module-level singleton, `ConfirmDialog.vue` rendered once in `App.vue`) — never a native `window.confirm()`.

### Forms

`form-label` (+ `required` modifier) · `form-control` / `form-select` (+ `-sm` in a toolbar) · **`form-hint`** for helper text under a field (never `text-muted small` — that's prose, not a field hint) · `invalid-feedback` for validation errors.

### Copy

A screen says only what the person must know or do. No internals: no environment variable, table, endpoint or library name, and no pointer to the README. When a setting is missing, say what to do about it, not how the server reads it.

All user-facing copy lives in the `locales/{fr,en}/*.json` of its module, or of `src/` for code that is not in one, keyed `<file name>.<camelCaseKey>` — never inline in a template or a `.ts` toast/dialog. `errors.json` and `config.json` stay in `src/locales`: Go tests read them there. Each language is one chunk, assembled by `src/locales/{fr,en}.ts`; a file name is used once in the whole application. Both languages are required for every key.

French copy is accented, sentence case, `…` (real ellipsis character, not three dots); action labels are infinitive verbs (`Supprimer`, not `SUPPRIMER`). English copy is sentence case too, with an imperative verb (`Delete`).

Anything shown with a count uses a pluralized message (`'{count} hôte | {count} hôtes'`) and passes the count as the third `t()` argument, not string concatenation — French puts 0 in the singular, English does not, and `src/i18n.ts` carries the CLDR rule that makes that work. Dates, numbers and sort order go through `utils/formatters.ts`, never a hardcoded `'fr-FR'`.
