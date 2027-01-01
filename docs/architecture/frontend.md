# Frontend

- [modules/](../../frontend/src/modules/) — one folder per feature, described by its `manifest.ts` and found by the registry in [app/](../../frontend/src/app/); [shared/](../../frontend/src/shared/) holds what modules have in common, among which the query cache (`shared/data/queryClient.ts`, TanStack Query). `inventory`, `topology`, `ups` and `mcp` are in place, `monitoring` holds only its board (`/monitoring/board`); the other features live in the folders below and move one at a time ([roadmap](../../docs/audit/03-feuille-de-route.md)). Rules: [frontend/CLAUDE.md](../../frontend/CLAUDE.md).
- [api/client.ts](../../frontend/src/api/client.ts) — shared Axios instance (`baseURL: /api`, `withCredentials: true`) + interceptors (CSRF double-submit via X-CSRF-Token, 401 → hard redirect to login). Endpoints live in per-domain modules (`auth.ts`, `hosts.ts`, `docker.ts`, `proxmox.ts`, `npm.ts`, `uptime.ts`, `ssl.ts`, …); [api/index.ts](../../frontend/src/api/index.ts) is a thin barrel that spreads them into one default export. **Add new endpoints to the feature's `modules/<id>/api.ts`, or to the domain file while it is not a module, never to `index.ts`.**
- [router/index.ts](../../frontend/src/router/index.ts) — all routes use dynamic `import()` for lazy loading + chunk-retry logic on `ChunkLoadError`.
- **Overlays and the history** — every dialog or panel registers with [`useModalChrome`](../../frontend/src/composables/useModalChrome.ts). A browser or Android back then closes the topmost one instead of leaving the page ([router/scroll.ts](../../frontend/src/router/scroll.ts)); a persistent one, or one without `onClose`, holds the back without closing. A change of path answers "no" to a pending `useConfirmDialog` confirmation.
- [shared/auth](../../frontend/src/shared/auth/) — `can(action, { hostId })`, fed by the rights the server sends with the profile. A route's `meta.action` closes a page; no code tests a role.
- [stores/](../../frontend/src/stores/) — Pinia (`auth`, `hosts`, `alertRules`, `dashboard`).
- [views/](../../frontend/src/views/) — one per route.
- [components/](../../frontend/src/components/) — organised by domain (alerts/, apt/, common/, dashboard/, disk/, docker/, host/, monitoring/, network-flows/, proxmox/, security/, settings/, webhooks/) + a flat layer of generic components.
- [composables/](../../frontend/src/composables/) — `useWebSocket`, `useCommandStream`, `useDashboard`, `useHostDetail`, `useFormValidator`, `useToast`, `useConfirmDialog`, `usePagination`, …
- [utils/](../../frontend/src/utils/) — formatters, chart theme, dockerPorts, cron, dayjs, httpErrorBus, statusClasses, …

**TypeScript adoption**: all `.vue` files use `<script setup lang="ts">` (100% migrated). Composables, stores and `utils/` are `.ts`. WebSocket payloads and most API responses are typed against the generated models (see "Generated API types" in the root [CLAUDE.md](../../CLAUDE.md)), including the dashboard / notification / IP-timeline consumers; some `api.get(` calls in the domain modules (mostly `api/proxmox.ts`, `api/hosts.ts`, `api/auth.ts`) still return untyped data — give them the generated response type when touching them rather than casting at the call site. One intentional residual remains: `useHostDetail.ts` keeps its 12 host-detail display refs as a local `AnyRecord` behind safe `asRecord`/`asRecordArray` coercers — the WS boundary feeding them is already typed (`WSHostSnapshot`), so this is a deliberate display-layer abstraction, not an unchecked wire contract. Typing it would cascade through the large `HostDetailView` + its sub-tabs for no contract-robustness gain.

## New versions

- The build gives `service-worker.js` its own version (`stampServiceWorker` in `vite.config.js`), so each deployed build brings a new worker. [utils/newVersion.ts](../../frontend/src/utils/newVersion.ts) checks for it every hour and when the application comes back to the front.
- The new worker takes over at once, but the open page is never reloaded by itself, as a form may be half filled: `App.vue` offers a « Recharger » button instead.

## Shell on small screens

- The shell and the panels use native Tabler components and utilities, no custom CSS.
- Under 992 px [App.vue](../../frontend/src/App.vue) keeps the header `sticky-top`; the side menu is an `offcanvas-lg` drawer registered in `useModalChrome`. Under 768 px [AppBottomNav.vue](../../frontend/src/components/AppBottomNav.vue) is a `sticky-bottom` bar, last in `.page`, built from the visible menu entries; it hides while the on-screen keyboard is open.
- `<body>` is the scroll container, with a `scroll-padding-top` under 992 px so that an element brought into view stops under the header.
- Under 992 px a command output (`CommandLogPanel`) is a full-height `offcanvas`, closed by Escape or a browser back.
- Tables and dialogs on a phone use native Tabler components and utilities, no custom CSS: `table-mobile-md` for list tables, `modal-dialog-scrollable modal-fullscreen-sm-down` for form and detail dialogs (conventions in `frontend/CLAUDE.md`). A long form dialog closes through `composables/useUnsavedGuard`, which asks first when something was changed; its ESC, cross, Cancel and backdrop all go through it.
