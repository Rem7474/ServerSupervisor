import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { ref, computed } from 'vue'

const cveSummary = ref<{ critical_count?: number; hosts_with_critical?: number } | null>(null)
const proxmoxSummary = ref<{
  nodes_down?: number; storage_near_full?: number; storage_offline?: number; recent_failed_tasks?: number
} | null>(null)
const attentionItems = ref<Array<{ key: string; label: string; to: string; severity: string; count?: number }>>([])
const statusFilter = ref('all')
const hostRows = ref<Record<string, unknown>[]>([])
const routeQuery = ref<Record<string, string>>({})
const replace = vi.fn()

vi.mock('../composables/useDashboard', () => ({
  useDashboard: () => ({
    hosts: hostRows,
    versionComparisons: ref([]),
    proxmoxSummary,
    hasProxmox: computed(() => false),
    cveSummary,
    proxmoxNodes: ref([]),
    proxmoxLinks: ref([]),
    hostMetrics: ref({}),
    aptPendingHosts: ref({ h1: 4 }),
    diskUsage: ref({}),
    loading: ref(false),
    searchQuery: ref(''),
    statusFilter,
    tagFilter: ref('all'),
    allTags: ref([]),
    sortKey: ref('name'),
    sortDir: ref('asc'),
    selectedHostIds: ref([]),
    aptLoading: ref(''),
    summaryHours: ref(24),
    summaryChartSeries: ref(null),
    summaryLoading: ref(false),
    chartSource: ref('agents'),
    chartSources: computed(() => [{ key: 'agents', label: 'Agents hôtes' }, { key: 'proxmox', label: 'Nœuds Proxmox' }]),
    selectedCount: computed(() => 0),
    canRunApt: computed(() => false),
    metricsReady: ref(true),
    wsStatus: ref('connected'),
    wsError: ref(''),
    retryCount: ref(0),
    dataStaleAlert: ref(false),
    reconnect: vi.fn(),
    effectiveMetricsByHost: computed(() => ({ h1: { cpu: 12.34, memPct: 50 } })),
    sortedHosts: hostRows,
    summaryChartOptions: computed(() => ({})),
    fetchSummary: vi.fn(),
    changeSummaryRange: vi.fn(),
    clearSelection: vi.fn(),
    sendBulkApt: vi.fn(),
    formatUptime: (s: number) => `${s}s`,
    cpuColor: () => '',
    memColor: () => '',
    diskColor: () => '',
  }),
}))

vi.mock('../composables/useAttentionCenter', () => ({
  useAttentionCenter: () => ({ items: attentionItems, refresh: vi.fn() }),
}))

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: vi.fn(), replace }),
  useRoute: () => ({ path: '/', get query() { return routeQuery.value } }),
}))

import DashboardView from './DashboardView.vue'
import { setLocale } from '../i18n'
import { onPhone } from '../shared/ui/testing'

function mountView() {
  return mount(DashboardView, {
    global: {
      stubs: {
        WsStatusBar: true,
        DashboardKPIs: true,
        ProxmoxClusterCard: true,
        DashboardDockerVersions: true,
        DashboardPosture: true,
        LoadingSkeleton: true,
        PaginationNav: true,
        BulkActionBar: true,
        RelativeTime: true,
        'router-link': { template: '<a><slot /></a>' },
      },
    },
  })
}

beforeEach(() => {
  setActivePinia(createPinia())
  setLocale('fr')
  cveSummary.value = null
  proxmoxSummary.value = null
  attentionItems.value = []
  statusFilter.value = 'all'
  routeQuery.value = {}
})

describe('DashboardView — banner items', () => {
  it('renders nothing when there is nothing to report', () => {
    const wrapper = mountView()
    expect(wrapper.text()).not.toContain('Points d\'attention')
  })

  it('shows a singular CVE banner for exactly one critical CVE with no host breakdown', () => {
    cveSummary.value = { critical_count: 1, hosts_with_critical: 0 }
    const wrapper = mountView()
    const banner = wrapper.find('.list-group')
    expect(banner.text()).toBe('11 CVE critique')
  })

  it('pluralizes both the CVE count and the host count, joined by "sur"', () => {
    cveSummary.value = { critical_count: 5, hosts_with_critical: 2 }
    const wrapper = mountView()
    expect(wrapper.text()).toContain('5 CVE critiques sur 2 hôtes')
  })

  it('translates the combined CVE/host banner in English', () => {
    setLocale('en')
    cveSummary.value = { critical_count: 5, hosts_with_critical: 2 }
    const wrapper = mountView()
    expect(wrapper.text()).toContain('5 critical CVEs across 2 hosts')
  })

  it('combines multiple Proxmox health parts, each independently pluralized', () => {
    proxmoxSummary.value = { nodes_down: 1, storage_near_full: 2, storage_offline: 0, recent_failed_tasks: 3 }
    const wrapper = mountView()
    expect(wrapper.text()).toContain('1 nœud hors ligne')
    expect(wrapper.text()).toContain('2 stockages presque pleins')
    expect(wrapper.text()).toContain('3 tâches échouées (24h)')
  })

  it('reports offline storage on its own, singular form', () => {
    proxmoxSummary.value = { nodes_down: 0, storage_near_full: 0, storage_offline: 1, recent_failed_tasks: 0 }
    const wrapper = mountView()
    expect(wrapper.text()).toContain('1 stockage hors ligne')
  })

  it('shows attention-center items passed through as-is', () => {
    attentionItems.value = [{ key: 'proxmox-links', label: 'Liaisons suggérées', to: '/proxmox', severity: 'info', count: 2 }]
    const wrapper = mountView()
    expect(wrapper.text()).toContain('Liaisons suggérées')
  })
})

describe('DashboardView — inline filters and route query sync', () => {
  it('renders search and status filters inside the Hosts table card-header', () => {
    const wrapper = mountView()
    const header = wrapper.find('.card-header #dashboard-search')
    expect(header.exists()).toBe(true)
    expect(wrapper.find('.card-header #dashboard-status-filter').exists()).toBe(true)
  })

  it('syncs route.query.status=offline into statusFilter on mount', () => {
    routeQuery.value = { status: 'offline' }
    mountView()
    expect(statusFilter.value).toBe('offline')
  })

  it('writes the chosen host filter to the address', async () => {
    routeQuery.value = { tag: 'web' }
    statusFilter.value = 'all'
    const wrapper = mountView()

    await wrapper.find('#dashboard-status-filter').setValue('offline')

    expect(replace).toHaveBeenLastCalledWith({ query: { tag: 'web', status: 'offline' } })
  })

  it('brings the hosts card into view on a narrow screen when the address filters them', async () => {
    const realMatchMedia = window.matchMedia
    window.matchMedia = ((query: string) => ({ matches: true, media: query, addEventListener: () => {}, removeEventListener: () => {} })) as unknown as typeof window.matchMedia
    const scrollIntoView = vi.fn()
    Element.prototype.scrollIntoView = scrollIntoView

    routeQuery.value = { status: 'offline' }
    mountView()
    await flushPromises()

    expect(scrollIntoView).toHaveBeenCalledWith({ block: 'start' })
    window.matchMedia = realMatchMedia
  })
})

describe('DashboardView — host rows', () => {
  afterEach(() => { hostRows.value = [] })

  it('sums up a host on its phone lines: last activity when offline, figures, pending updates', () => {
    hostRows.value = [
      { id: 'h1', name: 'web', hostname: 'srv-42.lan', status: 'offline', last_seen: '2026-01-01T00:00:00Z' },
      { id: 'h2', name: 'db', hostname: 'db', status: 'online', last_seen: '2026-01-01T00:00:00Z' },
    ]
    const [web, db] = mountView().findAll('tbody tr').map((r) => r.findAll('.d-md-none').map((e) => e.text()).join(' | '))
    expect(web).toContain('srv-42.lan')
    expect(web).toContain('Dernière activité')
    expect(web).toContain('CPU 12.3%')
    expect(web).toContain('APT 4')
    expect(db).not.toContain('Dernière activité')
    expect(db).toContain('CPU -')
    expect(db).not.toContain('APT')
  })
})

describe('DashboardView — long host list', () => {
  afterEach(() => {
    hostRows.value = []
    vi.unstubAllGlobals()
  })

  it('adds hosts on a phone from the button, and "select all" takes those on screen', async () => {
    onPhone()
    hostRows.value = Array.from({ length: 40 }, (_, i) => ({ id: `h${i}`, name: `srv-${i}`, status: 'online' }))
    const wrapper = mountView()
    const rows = () => wrapper.findAll('tbody tr')
    expect(rows()).toHaveLength(15)
    await wrapper.get('[data-test="list-more"]').trigger('click')
    expect(rows()).toHaveLength(30)

    await wrapper.get('thead input[type="checkbox"]').setValue(true)
    expect(wrapper.findAll('tbody tr.table-active')).toHaveLength(30)
  })
})
