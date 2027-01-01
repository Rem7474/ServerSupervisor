import { ref, computed, onMounted, watch, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import {
  IconActivity,
  IconAlertTriangle,
  IconBell,
  IconBrandDocker,
  IconClock,
  IconDeviceDesktop,
  IconGitBranch,
  IconLock,
  IconPlayerPlay,
  IconServer,
  IconServer2,
  IconTag,
  IconWorld,
} from '@tabler/icons-vue'
import { useAuthStore } from '../stores/auth'
import { useHostsStore } from '../stores/hosts'
import { useAlertRulesStore } from '../stores/alertRules'
import apiClient from '../api'
import type { DockerContainer } from '../types/docker'
import type { NetworkNPMEntry, NetworkProxmoxGuestIP } from '../types/network'
import type { ScheduledTaskWithHost } from '../types/task'
import type {
  GitWebhook,
  NotificationItem,
  ProxmoxNode,
  ReleaseTracker,
  Runbook,
  SSLCertificate,
  UptimeProbe,
} from '../types/generated'
import { visibleNavSections } from '../config/navigation'
import { useFeatures } from '../shared/data/features'
import { moduleSearches } from '../app/registry'
import type { SearchItem } from '../shared/module'
import { can } from '../shared/auth'
import { getAlertMetricMeta } from '../utils/alertMetrics'
import { mergeMonitoringRows, monitoringRowLink } from '../utils/monitoringRows'
import { getEntityStateLabel } from '../utils/statusClasses'

export interface PaletteResult {
  key: string
  label: string
  sublabel: string
  icon: Component
  to: string
  /** A group of this file, or the id of a module, which then names its heading. */
  group: PaletteGroup | `module:${string}`
  groupLabel?: string
}

type PaletteGroup =
  | 'incidents'
  | 'navigation'
  | 'hosts'
  | 'nodes'
  | 'containers'
  | 'guests'
  | 'probes'
  | 'alerts'
  | 'tasks'
  | 'trackers'
  | 'domains'
  | 'tags'

const PALETTE_GROUP_LABEL_KEYS: Record<PaletteGroup, string> = {
  incidents: 'common.commandPaletteGroupIncidents',
  navigation: 'common.commandPaletteGroupNavigation',
  hosts: 'common.commandPaletteGroupHosts',
  nodes: 'common.commandPaletteGroupNodes',
  containers: 'common.commandPaletteGroupContainers',
  guests: 'common.commandPaletteGroupGuests',
  probes: 'common.commandPaletteGroupProbes',
  alerts: 'common.commandPaletteGroupAlerts',
  tasks: 'common.commandPaletteGroupTasks',
  trackers: 'common.commandPaletteGroupTrackers',
  domains: 'common.commandPaletteGroupDomains',
  tags: 'common.commandPaletteGroupTags',
}

/** Translation key of the heading above a result. */
export function paletteGroupLabel(result: PaletteResult): string {
  return result.groupLabel ?? PALETTE_GROUP_LABEL_KEYS[result.group as PaletteGroup]
}

const MAX_RESULTS_PER_GROUP = 6

// Module-level singleton: the Ctrl/Cmd+K listener must work app-wide
// regardless of which page is mounted, and CommandPalette.vue (mounted only
// while open, so it gets a clean focus/lifecycle each time — see its own
// comment) needs to read/close the same isOpen the App.vue navbar button
// toggles. All state lives here rather than inside useCommandPalette()'s
// function body for the same reason — App.vue and CommandPalette.vue each
// call useCommandPalette() independently, so any state declared per-call
// (e.g. containers) would silently fork into two disconnected copies: the
// one App.vue's open() populates, and the empty one CommandPalette.vue's
// results actually read from. Same "shared composable" pattern as
// useNotifications.ts.
const isOpen = ref(false)
const query = ref('')
const activeIndex = ref(0)
const containers = ref<DockerContainer[]>([])
const containersLoaded = ref(false)
const containersLoading = ref(false)
const npmEntries = ref<NetworkNPMEntry[]>([])
const proxmoxGuestIPs = ref<NetworkProxmoxGuestIP[]>([])
const ipInventoryLoaded = ref(false)
const ipInventoryLoading = ref(false)
const proxmoxNodes = ref<ProxmoxNode[]>([])
const proxmoxNodesLoaded = ref(false)
const proxmoxNodesLoading = ref(false)
const uptimeProbes = ref<UptimeProbe[]>([])
const sslCertificates = ref<SSLCertificate[]>([])
const monitoringLoaded = ref(false)
const monitoringLoading = ref(false)
const scheduledTasks = ref<ScheduledTaskWithHost[]>([])
const runbooks = ref<Runbook[]>([])
const automationLoaded = ref(false)
const automationLoading = ref(false)
const releaseTrackers = ref<ReleaseTracker[]>([])
const gitWebhooks = ref<GitWebhook[]>([])
const trackersLoaded = ref(false)
const trackersLoading = ref(false)
const activeIncidents = ref<NotificationItem[]>([])
const incidentsLoading = ref(false)
const moduleItems = ref<Record<string, SearchItem[]>>({})
let globalListenerReady = false

export function resetCommandPaletteCacheForTests(): void {
  containers.value = []
  containersLoaded.value = false
  npmEntries.value = []
  proxmoxGuestIPs.value = []
  ipInventoryLoaded.value = false
  proxmoxNodes.value = []
  proxmoxNodesLoaded.value = false
  uptimeProbes.value = []
  sslCertificates.value = []
  monitoringLoaded.value = false
  scheduledTasks.value = []
  runbooks.value = []
  automationLoaded.value = false
  releaseTrackers.value = []
  gitWebhooks.value = []
  trackersLoaded.value = false
  activeIncidents.value = []
  moduleItems.value = {}
}

export function useCommandPalette() {
  const router = useRouter()
  const { t } = useI18n()
  const auth = useAuthStore()
  const hostsStore = useHostsStore()
  const alertRulesStore = useAlertRulesStore()
  const { has: hasFeature } = useFeatures(() => isOpen.value)

  async function ensureContainersLoaded(): Promise<void> {
    if (containersLoaded.value || containersLoading.value) return
    containersLoading.value = true
    try {
      const res = await apiClient.getAllContainers()
      containers.value = res.data?.containers || []
      containersLoaded.value = true
    } catch {
      // Non-critical — container search is a bonus; nav/host results still work.
    } finally {
      containersLoading.value = false
    }
  }

  // The IP inventory correlates NPM proxy hosts to a Host or a Proxmox guest
  // by live IP match (server-side, internal/networkview.BuildIPInventory) —
  // it's the same data NetworkView.vue's cards mode already fetches, reused
  // here so "search a domain/IP" resolves the full domain → IP → VM/hôte
  // chain instead of just the nav/host/container matches above. Fire-and-forget,
  // same non-blocking pattern as ensureContainersLoaded: a slow/failed
  // Proxmox live fetch must not delay the rest of the palette.
  async function ensureIPInventoryLoaded(): Promise<void> {
    if (ipInventoryLoaded.value || ipInventoryLoading.value) return
    ipInventoryLoading.value = true
    try {
      const res = await apiClient.getIPInventory()
      npmEntries.value = res.data?.npm_hosts || []
      proxmoxGuestIPs.value = res.data?.proxmox_guests || []
      ipInventoryLoaded.value = true
    } catch {
      // Non-critical — domain search is a bonus; nav/host results still work.
    } finally {
      ipInventoryLoading.value = false
    }
  }

  async function ensureProxmoxNodesLoaded(): Promise<void> {
    if (proxmoxNodesLoaded.value || proxmoxNodesLoading.value || !apiClient.getProxmoxNodes) return
    proxmoxNodesLoading.value = true
    try {
      const res = await apiClient.getProxmoxNodes()
      proxmoxNodes.value = Array.isArray(res.data) ? res.data : []
      proxmoxNodesLoaded.value = true
    } catch {
      // Non-critical
    } finally {
      proxmoxNodesLoading.value = false
    }
  }

  async function ensureMonitoringLoaded(): Promise<void> {
    if (monitoringLoaded.value || monitoringLoading.value) return
    monitoringLoading.value = true
    try {
      const [probesRes, certsRes] = await Promise.allSettled([
        apiClient.getUptimeProbes ? apiClient.getUptimeProbes() : Promise.resolve({ data: { probes: [] } }),
        apiClient.getSSLCertificates ? apiClient.getSSLCertificates() : Promise.resolve({ data: { certificates: [] } }),
      ])
      if (probesRes.status === 'fulfilled') {
        uptimeProbes.value = probesRes.value.data?.probes || []
      }
      if (certsRes.status === 'fulfilled') {
        sslCertificates.value = certsRes.value.data?.certificates || []
      }
      monitoringLoaded.value = true
    } finally {
      monitoringLoading.value = false
    }
  }

  async function ensureAutomationLoaded(): Promise<void> {
    if (automationLoaded.value || automationLoading.value) return
    automationLoading.value = true
    try {
      const [tasksRes, runbooksRes] = await Promise.allSettled([
        apiClient.getAllScheduledTasks ? apiClient.getAllScheduledTasks() : Promise.resolve({ data: [] }),
        can('runbooks.manage') && apiClient.getRunbooks ? apiClient.getRunbooks() : Promise.resolve({ data: [] }),
      ])
      if (tasksRes.status === 'fulfilled') {
        scheduledTasks.value = Array.isArray(tasksRes.value.data) ? tasksRes.value.data : []
      }
      if (runbooksRes.status === 'fulfilled') {
        runbooks.value = Array.isArray(runbooksRes.value.data) ? runbooksRes.value.data : []
      }
      automationLoaded.value = true
    } finally {
      automationLoading.value = false
    }
  }

  async function ensureTrackersLoaded(): Promise<void> {
    if (!can('releases.manage') || trackersLoaded.value || trackersLoading.value) return
    trackersLoading.value = true
    try {
      const [trackersRes, webhooksRes] = await Promise.allSettled([
        apiClient.getReleaseTrackers ? apiClient.getReleaseTrackers() : Promise.resolve({ data: { trackers: [] } }),
        apiClient.getGitWebhooks ? apiClient.getGitWebhooks() : Promise.resolve({ data: { webhooks: [] } }),
      ])
      if (trackersRes.status === 'fulfilled') {
        releaseTrackers.value = trackersRes.value.data?.trackers || []
      }
      if (webhooksRes.status === 'fulfilled') {
        gitWebhooks.value = webhooksRes.value.data?.webhooks || []
      }
      trackersLoaded.value = true
    } finally {
      trackersLoading.value = false
    }
  }

  async function refreshActiveIncidents(): Promise<void> {
    if (incidentsLoading.value || !apiClient.getNotifications) return
    incidentsLoading.value = true
    try {
      const res = await apiClient.getNotifications({ limit: 30 })
      const list = Array.isArray(res.data)
        ? res.data
        : (res.data as { notifications?: NotificationItem[] } | undefined)?.notifications || []
      activeIncidents.value = list.filter((n) => n.type === 'alert_incident' && !n.resolved_at)
    } catch {
      // Non-critical
    } finally {
      incidentsLoading.value = false
    }
  }

  // The cache of each module decides whether its items are read again.
  async function loadModuleItems(): Promise<void> {
    await Promise.allSettled(moduleSearches.map(async ({ id, items }) => {
      const loaded = await items()
      // Spread after the wait: the modules load together and must not drop each other's.
      moduleItems.value = { ...moduleItems.value, [id]: loaded }
    }))
  }

  function open(): void {
    // The Ctrl/Cmd+K listener is global (attached once from App.vue, whose
    // script setup runs regardless of the login-vs-authenticated template
    // branch) — without this guard, pressing it on the login page would
    // still flip isOpen, and CommandPalette.vue (rendered inside the
    // authenticated-only branch) would pop up right after signing in.
    if (!auth.isAuthenticated) return
    isOpen.value = true
    query.value = ''
    activeIndex.value = 0
    hostsStore.fetchHosts()
    void alertRulesStore.fetchRules()
    void ensureContainersLoaded()
    void ensureIPInventoryLoaded()
    void ensureProxmoxNodesLoaded()
    void ensureMonitoringLoaded()
    void ensureAutomationLoaded()
    void ensureTrackersLoaded()
    void refreshActiveIncidents()
    void loadModuleItems()
  }

  function close(): void {
    isOpen.value = false
  }

  function toggle(): void {
    if (isOpen.value) close()
    else open()
  }

  const navResults = computed<PaletteResult[]>(() => {
    const q = query.value.trim().toLowerCase()
    const results: PaletteResult[] = []
    for (const section of visibleNavSections(can, t, hasFeature)) {
      for (const item of section.items) {
        if (!q || item.label.toLowerCase().includes(q) || section.label.toLowerCase().includes(q)) {
          results.push({
            key: `nav:${item.to}`,
            label: item.label,
            sublabel: section.label,
            icon: item.icon,
            to: item.to,
            group: 'navigation',
          })
        }
      }
    }
    return results.slice(0, MAX_RESULTS_PER_GROUP)
  })

  const hostResults = computed<PaletteResult[]>(() => {
    const q = query.value.trim().toLowerCase()
    if (!q) return []
    return hostsStore.hosts
      .filter((h) =>
        h.name?.toLowerCase().includes(q) ||
        h.hostname?.toLowerCase().includes(q) ||
        h.ip_address?.includes(q)
      )
      .slice(0, MAX_RESULTS_PER_GROUP)
      .map((h) => ({
        key: `host:${h.id}`,
        label: h.name || h.hostname || h.ip_address,
        sublabel: h.hostname && h.hostname !== h.name ? h.hostname : h.ip_address,
        icon: IconServer,
        to: `/hosts/${h.id}`,
        group: 'hosts' as const,
      }))
  })

  // Deep-links to the host detail page's Docker tab (?tab=docker, already
  // supported by useHostDetail.ts) rather than /docker — there's no
  // per-container URL, but landing on that host's own Docker tab (with its
  // per-row actions) is the closest useful destination.
  const containerResults = computed<PaletteResult[]>(() => {
    const q = query.value.trim().toLowerCase()
    if (!q) return []
    return containers.value
      .filter((c) => c.name?.toLowerCase().includes(q) || c.image?.toLowerCase().includes(q))
      .slice(0, MAX_RESULTS_PER_GROUP)
      .map((c) => ({
        key: `container:${c.id}`,
        label: c.name,
        sublabel: `${c.hostname} · ${c.image}`,
        icon: IconBrandDocker,
        to: `/hosts/${c.host_id}?tab=docker`,
        group: 'containers' as const,
      }))
  })

  // Searches the same live Proxmox guest inventory domainResults below reads
  // for its resolved chain (ensureIPInventoryLoaded, fired once from open())
  // — but as a first-class result group, not just an enrichment of a
  // matching NPM entry: a guest with no reverse-proxy domain pointing at it
  // was previously unreachable from the palette at all. Matches name, VMID,
  // any live IP, or a domain name of an NPM proxy host confirmed-resolved to
  // this guest (the same matched_type/matched_id correlation domainResults
  // itself relies on) — so "search a domain, land on the guest it points to"
  // works from this group too, not only from a "Domaines" hit.
  const guestResults = computed<PaletteResult[]>(() => {
    const q = query.value.trim().toLowerCase()
    if (!q) return []
    return proxmoxGuestIPs.value
      .map((g) => {
        const domains = npmEntries.value
          .filter((n) => n.matched_type === 'proxmox_guest' && n.matched_id === g.guest_id)
          .flatMap((n) => n.domain_names || [])
        return { guest: g, domains }
      })
      .filter(({ guest: g, domains }) =>
        g.name?.toLowerCase().includes(q) ||
        String(g.vmid).includes(q) ||
        (g.ip_addresses || []).some((ip) => ip.includes(q)) ||
        domains.some((d) => d.toLowerCase().includes(q))
      )
      .slice(0, MAX_RESULTS_PER_GROUP)
      .map(({ guest: g, domains }) => {
        let sublabel = `${g.node} · ${getEntityStateLabel(g.status)}`
        if (g.host_name) sublabel += ` → ${g.host_name}`
        if (domains.length) sublabel += ` · ${domains.join(', ')}`
        return {
          key: `guest:${g.guest_id}`,
          label: g.name || `#${g.vmid}`,
          sublabel,
          icon: IconDeviceDesktop,
          to: `/proxmox/guests/${g.guest_id}`,
          group: 'guests' as const,
        }
      })
  })

  // No per-rule route exists (editing happens via a modal on /alerts itself,
  // not a dedicated page) — every match deep-links to the Règles tab, where
  // the matched rule is still visible in the list to open from there.
  const alertResults = computed<PaletteResult[]>(() => {
    const q = query.value.trim().toLowerCase()
    if (!q) return []
    return alertRulesStore.rules
      .filter((r) =>
        r.name?.toLowerCase().includes(q) ||
        getAlertMetricMeta(r.metric).label.toLowerCase().includes(q)
      )
      .slice(0, MAX_RESULTS_PER_GROUP)
      .map((r) => ({
        key: `alert-rule:${r.id}`,
        label: r.name || getAlertMetricMeta(r.metric).label,
        sublabel: r.enabled ? getAlertMetricMeta(r.metric).label : t('common.commandPaletteDisabledLabel'),
        icon: IconBell,
        to: '/alerts?tab=rules',
        group: 'alerts' as const,
      }))
  })

  // Matches on either the domain name(s) or the forward IP — covers both
  // "search a domain, find what it points to" and "search an IP, find what
  // domain(s) route to it." The sublabel renders the full resolved chain
  // (IP → VM on its Proxmox node → linked hôte, or IP → hôte directly) so the
  // user doesn't need to open the Network page just to see what a domain
  // maps to; the link still deep-links to the most specific page available
  // (host detail or the Proxmox guest page) and falls back to /network for
  // an unresolved forward_host (no Host/guest currently matches that IP).
  const domainResults = computed<PaletteResult[]>(() => {
    const q = query.value.trim().toLowerCase()
    if (!q) return []
    return npmEntries.value
      .filter((n) =>
        (n.domain_names || []).some((d) => d.toLowerCase().includes(q)) ||
        n.forward_host?.toLowerCase().includes(q)
      )
      .slice(0, MAX_RESULTS_PER_GROUP)
      .map((n) => {
        const guest = n.matched_type === 'proxmox_guest'
          ? proxmoxGuestIPs.value.find((g) => g.guest_id === n.matched_id)
          : undefined
        let chain = `${n.forward_host}:${n.forward_port}`
        if (n.matched_type === 'host') {
          chain += ` → ${n.matched_name}`
        } else if (guest) {
          chain += ` → ${t('common.commandPaletteVmNodeLabel', { name: guest.name, node: guest.node })}`
          if (guest.host_name) chain += ` → ${guest.host_name}`
        } else if (n.matched_type === 'proxmox_guest') {
          chain += ` → ${n.matched_name}`
        } else {
          chain += ` → ${t('common.commandPaletteUnresolvedLabel')}`
        }
        const to = n.matched_type === 'host'
          ? `/hosts/${n.matched_id}`
          : n.matched_type === 'proxmox_guest'
            ? `/proxmox/guests/${n.matched_id}`
            : '/network?tab=domains'
        return {
          key: `domain:${n.proxy_host_id}`,
          label: (n.domain_names || []).join(', ') || n.forward_host,
          sublabel: chain,
          icon: IconWorld,
          to,
          group: 'domains' as const,
        }
      })
  })

  const incidentResults = computed<PaletteResult[]>(() => {
    const q = query.value.trim().toLowerCase()
    const matched = activeIncidents.value.filter((n) => {
      if (!q) return true
      return (
        n.rule_name?.toLowerCase().includes(q) ||
        n.host_name?.toLowerCase().includes(q) ||
        n.metric?.toLowerCase().includes(q) ||
        n.severity?.toLowerCase().includes(q)
      )
    })
    return matched
      .slice(0, q ? MAX_RESULTS_PER_GROUP : 3)
      .map((n) => ({
        key: `incident:${n.id}`,
        label: n.rule_name || n.metric || n.host_name || String(n.id),
        sublabel: [n.host_name, n.severity?.toUpperCase()].filter(Boolean).join(' · '),
        icon: IconAlertTriangle,
        to: '/alerts?tab=warroom',
        group: 'incidents' as const,
      }))
  })

  const proxmoxNodeResults = computed<PaletteResult[]>(() => {
    const q = query.value.trim().toLowerCase()
    if (!q) return []
    return proxmoxNodes.value
      .filter((n) =>
        n.node_name?.toLowerCase().includes(q) ||
        n.cluster_name?.toLowerCase().includes(q) ||
        n.ip_address?.includes(q) ||
        n.status?.toLowerCase().includes(q)
      )
      .slice(0, MAX_RESULTS_PER_GROUP)
      .map((n) => ({
        key: `node:${n.id}`,
        label: n.node_name,
        sublabel: [n.cluster_name, n.ip_address, getEntityStateLabel(n.status)].filter(Boolean).join(' · '),
        icon: IconServer2,
        to: `/proxmox/nodes/${n.id}`,
        group: 'nodes' as const,
      }))
  })

  // One result per monitored domain, its probe and certificate sharing a page.
  const probeAndSslResults = computed<PaletteResult[]>(() => {
    const q = query.value.trim().toLowerCase()
    if (!q) return []
    const items: PaletteResult[] = []
    for (const row of mergeMonitoringRows(uptimeProbes.value, sslCertificates.value)) {
      const { probe, cert } = row
      const status = probe?.enabled ? probe.last_status || '' : ''
      const days = cert?.days_remaining != null ? `${cert.days_remaining}d` : ''
      const certHost = cert?.server_name || cert?.host
      const texts = [
        row.name, ...row.domains, status, certHost,
        ...row.probes.flatMap((p) => [p.name, p.target]), ...row.certs.flatMap((c) => [c.name, c.host]),
      ]
      const matches = texts.some((text) => text?.toLowerCase().includes(q)) ||
        (cert && q === 'ssl') || (cert?.enabled && (q === 'expiring' || q === 'expired'))
      if (!matches) continue
      const address = probe?.target ?? certHost
      const certState = cert && ['SSL', cert.enabled ? days : t('monitoring.pausedLabel')].filter(Boolean).join(' ')
      items.push({
        key: probe ? `probe:${probe.id}` : `ssl:${cert!.id}`,
        // The domain searched for comes first: a phone cuts the end.
        label: [...row.domains].sort((a, b) => Number(b.toLowerCase().includes(q)) - Number(a.toLowerCase().includes(q))).join(', ')
          || row.name || probe?.target || certHost || '',
        sublabel: [
          // Not repeated when it is the name: on a phone it would push the state out of the row.
          address?.replace(/^https?:\/\//, '') === row.name ? '' : address,
          probe && (probe.enabled ? status.toUpperCase() : t('monitoring.pausedLabel')),
          certState,
        ].filter(Boolean).join(' · '),
        icon: probe ? IconActivity : IconLock,
        to: monitoringRowLink(row, row.domains.find((domain) => domain.toLowerCase().includes(q))),
        group: 'probes' as const,
      })
    }
    return items.slice(0, MAX_RESULTS_PER_GROUP)
  })

  const taskAndRunbookResults = computed<PaletteResult[]>(() => {
    const q = query.value.trim().toLowerCase()
    if (!q) return []
    const items: PaletteResult[] = []
    for (const rb of runbooks.value) {
      if (rb.name?.toLowerCase().includes(q) || rb.description?.toLowerCase().includes(q)) {
        items.push({
          key: `runbook:${rb.id}`,
          label: rb.name,
          sublabel: rb.description || 'Runbook',
          icon: IconPlayerPlay,
          to: '/runbooks',
          group: 'tasks' as const,
        })
      }
    }
    for (const task of scheduledTasks.value) {
      if (
        task.name?.toLowerCase().includes(q) ||
        task.host_name?.toLowerCase().includes(q) ||
        task.module?.toLowerCase().includes(q) ||
        task.action?.toLowerCase().includes(q)
      ) {
        items.push({
          key: `task:${task.id}`,
          label: task.name,
          sublabel: [task.host_name, task.module, task.action].filter(Boolean).join(' · '),
          icon: IconClock,
          to: '/scheduled-tasks',
          group: 'tasks' as const,
        })
      }
    }
    return items.slice(0, MAX_RESULTS_PER_GROUP)
  })

  const trackerAndWebhookResults = computed<PaletteResult[]>(() => {
    const q = query.value.trim().toLowerCase()
    if (!q || !can('runbooks.manage')) return []
    const items: PaletteResult[] = []
    for (const tr of releaseTrackers.value) {
      const target = tr.docker_image || [tr.repo_owner, tr.repo_name].filter(Boolean).join('/')
      if (tr.name?.toLowerCase().includes(q) || target.toLowerCase().includes(q)) {
        items.push({
          key: `tracker:${tr.id}`,
          label: tr.name,
          sublabel: [target, tr.last_release_tag].filter(Boolean).join(' · '),
          icon: IconGitBranch,
          to: `/release-trackers/${tr.id}`,
          group: 'trackers' as const,
        })
      }
    }
    for (const wh of gitWebhooks.value) {
      if (
        wh.name?.toLowerCase().includes(q) ||
        wh.repo_filter?.toLowerCase().includes(q) ||
        wh.host_name?.toLowerCase().includes(q)
      ) {
        items.push({
          key: `webhook:${wh.id}`,
          label: wh.name,
          sublabel: [wh.provider, wh.repo_filter || wh.host_name].filter(Boolean).join(' · '),
          icon: IconGitBranch,
          to: `/git-webhooks/${wh.id}`,
          group: 'trackers' as const,
        })
      }
    }
    return items.slice(0, MAX_RESULTS_PER_GROUP)
  })

  const tagResults = computed<PaletteResult[]>(() => {
    const q = query.value.trim().toLowerCase().replace(/^#/, '')
    if (!q) return []
    const counts = new Map<string, number>()
    for (const h of hostsStore.hosts) {
      for (const tag of h.tags || []) {
        counts.set(tag, (counts.get(tag) || 0) + 1)
      }
    }
    return Array.from(counts.entries())
      .filter(([tag]) => tag.toLowerCase().includes(q))
      .slice(0, MAX_RESULTS_PER_GROUP)
      .map(([tag, count]) => ({
        key: `tag:${tag}`,
        label: `#${tag}`,
        sublabel: t('common.commandPaletteTagHostsCount', { count }, count),
        icon: IconTag,
        to: `/?tag=${encodeURIComponent(tag)}`,
        group: 'tags' as const,
      }))
  })

  const moduleResults = computed<PaletteResult[]>(() => {
    const q = query.value.trim().toLowerCase()
    if (!q) return []
    return moduleSearches.flatMap(({ id, label }) =>
      (moduleItems.value[id] ?? [])
        .filter((x) => [x.label, x.sublabel, ...(x.keywords ?? [])].some((text) => text?.toLowerCase().includes(q)))
        .slice(0, MAX_RESULTS_PER_GROUP)
        .map((x) => ({
          key: `${id}:${x.key}`, label: x.label, sublabel: x.sublabel, icon: x.icon, to: x.to,
          group: `module:${id}` as const, groupLabel: label,
        })))
  })

  const results = computed<PaletteResult[]>(() => [
    ...incidentResults.value,
    ...navResults.value,
    ...hostResults.value,
    ...proxmoxNodeResults.value,
    ...containerResults.value,
    ...guestResults.value,
    ...probeAndSslResults.value,
    ...alertResults.value,
    ...taskAndRunbookResults.value,
    ...trackerAndWebhookResults.value,
    ...domainResults.value,
    ...moduleResults.value,
    ...tagResults.value,
  ])

  // Without this, typing a query that narrows the list below the current
  // activeIndex leaves it pointing past the end: the "active" row highlight
  // (CommandPalette.vue's :class="{ active: ... }") disappears entirely, and
  // Enter silently no-ops (selectResult guards on an undefined result) until
  // an arrow key happens to bring the index back in range.
  watch(query, () => {
    activeIndex.value = 0
  })

  // Separately clamps (rather than resets to 0) when the result set itself
  // shrinks without a query change — e.g. containers finish loading async
  // after open() and turn out to match fewer rows than the host/nav results
  // already on screen — so an in-range selection isn't yanked back to the
  // top for a change the user didn't make.
  watch(results, (list) => {
    if (activeIndex.value > list.length - 1) {
      activeIndex.value = Math.max(0, list.length - 1)
    }
  })

  function moveActive(delta: number): void {
    const len = results.value.length
    if (!len) return
    activeIndex.value = (activeIndex.value + delta + len) % len
  }

  function selectResult(result: PaletteResult | undefined): void {
    if (!result) return
    close()
    router.push(result.to)
  }

  function selectActive(): void {
    selectResult(results.value[activeIndex.value])
  }

  // Centralizes all palette keyboard handling in one place (attached once,
  // globally) rather than splitting Ctrl/Cmd+K here and arrow/enter/escape
  // in the search input's own handler — works regardless of DOM focus and
  // there's only ever one palette instance to coordinate with.
  function handleGlobalKeydown(e: KeyboardEvent): void {
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
      e.preventDefault()
      toggle()
      return
    }
    if (!isOpen.value) return
    if (e.key === 'Escape') {
      close()
    } else if (e.key === 'ArrowDown') {
      e.preventDefault()
      moveActive(1)
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      moveActive(-1)
    } else if (e.key === 'Enter') {
      e.preventDefault()
      selectActive()
    }
  }

  onMounted(() => {
    if (globalListenerReady) return
    globalListenerReady = true
    window.addEventListener('keydown', handleGlobalKeydown)
  })

  return {
    isOpen,
    query,
    activeIndex,
    results,
    open,
    close,
    toggle,
    moveActive,
    selectResult,
    selectActive,
  }
}
