import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { ref, computed, defineComponent, h, nextTick } from 'vue'
import { setLocale } from '../i18n'

const { addToast } = vi.hoisted(() => ({ addToast: vi.fn() }))
vi.mock('../composables/useGlobalToast', () => ({ addToast }))
vi.mock('../components/proxmox/ProxmoxVncConsole.vue', () => ({
  __esModule: true,
  default: defineComponent({
    name: 'ProxmoxVncConsoleStub',
    props: { guestId: { type: String, default: '' }, guestName: { type: String, default: '' }, show: Boolean },
    emits: ['close'],
    setup(props, { emit }) {
      return () => h('div', { class: 'vnc-stub', 'data-guest': props.guestId, 'data-show': String(props.show) }, [
        h('button', { class: 'vnc-stub-close', onClick: () => emit('close') }),
      ])
    },
  }),
}))
vi.mock('../components/proxmox/ProxmoxConsole.vue', () => ({
  __esModule: true,
  default: defineComponent({
    name: 'ProxmoxConsoleStub',
    props: { guestId: { type: String, default: '' }, guestName: { type: String, default: '' }, show: Boolean, terminal: { type: Boolean, default: true } },
    emits: ['close', 'open', 'clear'],
    setup(props, { emit }) {
      return () => h('div', { class: 'console-stub', 'data-guest': props.guestId, 'data-show': String(props.show), 'data-terminal': String(props.terminal) }, [
        h('button', { class: 'console-stub-reopen', onClick: () => emit('open') }),
        h('button', { class: 'console-stub-close', onClick: () => emit('close') }),
      ])
    },
  }),
}))

// Mirrors useHostDetail.ts's own local AnyRecord — the real composable
// keeps these fields untyped (WS-fed JSON), so the mock does too.
type AnyRecord = Record<string, unknown>

function baseUseHostDetail() {
  return {
    hostId: 'h1',
    canRunApt: ref(true),
    activeTab: ref('overview'),
    isEditing: ref(false),
    tasksCount: ref(0),
    customTasksCount: ref(0),
    aptCmdLoading: ref(null),
    agentUpdateLoading: ref(false),
    host: ref<AnyRecord | null>({ id: 'h1', name: 'web-01', hostname: 'web-01', os: 'Debian 12', ip_address: '10.0.0.5', status: 'online', agent_version: '1.2.3', last_seen: new Date().toISOString() }),
    containers: ref<AnyRecord[]>([]),
    metricsUpdatedAt: ref(0),
    versionComparisons: ref([]),
    aptStatus: ref({ pending_packages: 0, security_updates: 0 }),
    cmdHistory: ref<AnyRecord[]>([]),
    diskMetrics: ref(null),
    diskHealth: ref(null),
    networkFlows: ref(null),
    proxmoxLink: ref<AnyRecord | null>(null),
    linkSaving: ref(false),
    hostActiveIncidents: ref<AnyRecord[]>([]),
    incidentsLoading: ref(false),
    effectiveMetrics: ref(null),
    effectiveMetricsSource: ref('agent'),
    showLinkForm: ref(false),
    showLinkButton: ref(false),
    linkCandidates: ref<AnyRecord[]>([]),
    linkCandidatesLoading: ref(false),
    selectedCandidate: ref(''),
    liveCommand: ref(null),
    showConsole: ref(false),
    wsStatus: ref('connected'),
    wsError: ref(''),
    retryCount: ref(0),
    reconnect: vi.fn(),
    openCommand: vi.fn(),
    sendAptCmd: vi.fn(),
    sendAgentUpdate: vi.fn(),
    latestAgentVersion: ref('1.2.3'),
    isAgentUpToDate: vi.fn(() => true),
    canUpdateAgent: computed(() => true),
    deleteHost: vi.fn(),
    loadCmdHistoryRefresh: vi.fn(),
    confirmLink: vi.fn(),
    ignoreLink: vi.fn(),
    changeMetricsSource: vi.fn(),
    deleteLink: vi.fn(),
    openLinkForm: vi.fn(),
    createManualLink: vi.fn(),
    closeConsoleAndStream: vi.fn(),
    clearConsoleOutput: vi.fn(),
    formatBytesLink: vi.fn((b: number) => `${b} B`),
    hostPerms: ref<AnyRecord[]>([]),
    permLoading: ref(false),
    addPermModal: ref(false),
    newPermUsername: ref(''),
    newPermLevel: ref('viewer'),
    permSaving: ref(false),
    permError: ref(''),
    availableUsers: ref<AnyRecord[]>([]),
    openAddPermission: vi.fn(),
    savePermission: vi.fn(),
    revokePermission: vi.fn(),
    uuStatus: ref(null),
    uuRuns: ref([]),
    uuForm: ref({}),
    uuLoading: ref(false),
    handleUUInstall: vi.fn(),
    handleUUConfigure: vi.fn(),
    handleUURunNow: vi.fn(),
    openUULog: vi.fn(),
  }
}

const useHostDetailMock = vi.hoisted(() => vi.fn())
// The tabs of the modules are listed for a host that has something to show there.
const moduleContent = vi.hoisted(() => ({ ups: [{ id: 'u1' }] as unknown[], inventory: 'current' }))
vi.mock('../modules/ups/api', () => ({ upsApi: { listByHost: async () => ({ data: moduleContent.ups }) } }))
vi.mock('../modules/inventory/api', () => ({ inventoryApi: { getInventoryTarget: async () => ({ data: { status: moduleContent.inventory } }) } }))
const getTargets = vi.hoisted(() => vi.fn(async () => ({ data: [] as { id: string }[] })))
vi.mock('../modules/vulnwatch/api', () => ({ vulnwatchApi: { getTargets, getItems: async () => ({ data: [] }) } }))
vi.mock('../composables/useHostDetail', () => ({ useHostDetail: useHostDetailMock }))

import HostDetailView from './HostDetailView.vue'
import { signIn } from '../shared/auth/testing'
import { queryClient } from '../shared/data/queryClient'

beforeEach(() => { signIn('admin') })

// Every tab body pulls in its own data-fetching composable — stub them all so
// this spec exercises HostDetailView's own template logic (header, Proxmox
// link panel, overview KPIs, tab badges, permissions CRUD) without each leaf
// component making real API/WS calls.
const stubs = {
  RouterLink: { template: '<a><slot /></a>' },
  HostMetricsPanel: true,
  DiskMetricsCard: true,
  DiskHistoryChart: true,
  DiskHealthCard: true,
  ProxmoxHostDiskHealthCard: true,
  HostDockerTab: true,
  HostAptTab: true,
  HostBackupTab: true,
  NetworkFlowsTable: true,
  HostExposureTab: true,
  LogViewer: true,
  HostSystemTab: true,
  HostProcessesPanel: true,
  HostCustomTasksTab: true,
  HostTasksTab: true,
  HostTimelineTab: true,
  HostCapabilitiesTab: true,
  HostEditForm: true,
  CommandLogPanel: true,
}

beforeEach(() => {
  setLocale('fr')
  vi.clearAllMocks()
  useHostDetailMock.mockReturnValue(baseUseHostDetail())
})

describe('HostDetailView — header', () => {
  it('shows the host name, status and agent version badge', () => {
    const wrapper = mount(HostDetailView, { global: { stubs } })
    expect(wrapper.text()).toContain('web-01')
    expect(wrapper.text()).toContain('En ligne')
    expect(wrapper.text()).toContain('Agent v1.2.3')
  })

  it('falls back to hostname/loading/not-connected placeholders when data is missing', () => {
    const api = baseUseHostDetail()
    api.host = ref(null)
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })
    expect(wrapper.text()).toContain('Chargement...')
  })

  it('shows the outdated-agent title when the agent needs an update', () => {
    const api = baseUseHostDetail()
    api.isAgentUpToDate = vi.fn(() => false)
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })
    expect(wrapper.find('[title="Mise à jour de l\'agent disponible"]').exists()).toBe(true)
  })

  it('shows the update-agent button only when canUpdateAgent is true', () => {
    const api = baseUseHostDetail()
    api.canUpdateAgent = computed(() => false)
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })
    expect(wrapper.text()).not.toContain('Mettre à jour l\'agent')
  })

  it('shows the delete button only for admins', () => {
    signIn('viewer')
    const nonAdmin = mount(HostDetailView, { global: { stubs } })
    expect(nonAdmin.text()).not.toContain('Supprimer')
    expect(nonAdmin.text()).not.toContain('Modifier')
    signIn('admin')

    const api = baseUseHostDetail()
    useHostDetailMock.mockReturnValue(api)
    const admin = mount(HostDetailView, { global: { stubs } })
    expect(admin.text()).toContain('Supprimer')
  })

  it('sets isEditing to true when clicking Modifier', async () => {
    const api = baseUseHostDetail()
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })
    const editBtn = wrapper.findAll('button').find((b) => b.text().includes('Modifier'))
    await editBtn!.trigger('click')
    expect(api.isEditing.value).toBe(true)
  })
})

describe('HostDetailView — Proxmox link panel', () => {
  it('shows the suggested-link banner with confirm/ignore actions', async () => {
    const api = baseUseHostDetail()
    api.proxmoxLink = ref({ status: 'suggested', guest_name: 'vm-web', guest_id: 'g1', guest_type: 'lxc', node_name: 'pve1', vmid: 101 })
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })

    expect(wrapper.text()).toContain('Suggestion')
    const confirmBtn = wrapper.findAll('button').find((b) => b.text() === 'Confirmer')
    await confirmBtn!.trigger('click')
    expect(api.confirmLink).toHaveBeenCalled()

    const ignoreBtn = wrapper.findAll('button').find((b) => b.text() === 'Ignorer')
    await ignoreBtn!.trigger('click')
    expect(api.ignoreLink).toHaveBeenCalled()
  })

  it('shows the metrics source selector and live metrics for a confirmed link', () => {
    const api = baseUseHostDetail()
    api.proxmoxLink = ref({
      status: 'confirmed', guest_name: 'vm-web', guest_id: 'g1', guest_type: 'lxc', node_name: 'pve1', vmid: 101,
      metrics_source: 'proxmox', cpu_usage: 0.42, mem_usage: 512, mem_alloc: 1024, disk_usage: 100, disk_alloc: 200,
    })
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })

    expect(wrapper.text()).toContain('Lié')
    expect(wrapper.text()).toContain('Source métriques')
    expect(wrapper.text()).toContain('42.0%')
  })

  it('shows the "link to Proxmox" button when no link exists and showLinkButton is true', () => {
    const api = baseUseHostDetail()
    api.showLinkButton = ref(true)
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })
    expect(wrapper.text()).toContain('Lier à Proxmox')
  })

  it('opens the manual link form and shows candidates', async () => {
    const api = baseUseHostDetail()
    api.showLinkButton = ref(true)
    api.showLinkForm = ref(true)
    api.linkCandidates = ref([{ id: 'g2', name: 'vm-db', vmid: 102, guest_type: 'qemu', node_name: 'pve1' }])
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })

    expect(wrapper.text()).toContain('Lier cet hôte à un guest Proxmox')
    expect(wrapper.text()).toContain('vm-db')
  })

  it('shows the empty-candidates message and a loading state', () => {
    const api = baseUseHostDetail()
    api.showLinkForm = ref(true)
    api.linkCandidatesLoading = ref(true)
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })
    expect(wrapper.text()).toContain('Chargement...')
  })
})

describe('HostDetailView — overview KPIs and alerts', () => {
  it('shows APT/Docker/tasks/commands KPI counts and switches tabs via the "voir" links', async () => {
    const api = baseUseHostDetail()
    api.aptStatus = ref({ pending_packages: 3, security_updates: 1 })
    api.containers = ref([{ state: 'running' }, { state: 'exited' }] as never)
    api.cmdHistory = ref([{ id: 'c1' }] as never)
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })

    expect(wrapper.text()).toContain('3')
    expect(wrapper.text()).toContain('1 sécurité')

    const voirLinks = wrapper.findAll('a').filter((a) => a.text() === 'voir')
    await voirLinks[0].trigger('click')
    expect(api.activeTab.value).toBe('apt')
  })

  it('shows the vital-metrics strip (CPU, RAM, Disk, Uptime) when metrics are available', () => {
    const api = baseUseHostDetail()
    api.effectiveMetrics = ref({ cpu_usage_percent: 42.5, memory_percent: 78.2, uptime: 90000 } as never)
    api.diskMetrics = ref([{ mount_point: '/', used_percent: 91.3, used_gb: 91, size_gb: 100 }] as never)
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })

    expect(wrapper.text()).toContain('42.5%')
    expect(wrapper.text()).toContain('78.2%')
    expect(wrapper.text()).toContain('91.3%')
    expect(wrapper.text()).toContain('1j 1h')
  })

  it('shows the no-active-alerts empty state, then a real incident row', () => {
    const empty = mount(HostDetailView, { global: { stubs } })
    expect(empty.text()).toContain('Aucune alerte active sur cet hôte.')

    const api = baseUseHostDetail()
    api.hostActiveIncidents = ref([{ id: 'i1', severity: 'crit', rule_name: 'CPU high', triggered_at: new Date().toISOString() }] as never)
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })
    expect(wrapper.text()).toContain('CPU high')
  })

  it.each(['overview', 'apt', 'docker'])('says above the %s tab that an offline host shows its last known values', (tab) => {
    const api = baseUseHostDetail()
    api.host = ref({ id: 'h1', name: 'web-01', status: 'offline' } as never)
    api.activeTab = ref(tab)
    api.effectiveMetrics = ref({ cpu_usage_percent: 22, uptime: 90000 } as never)
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })

    expect(wrapper.find('[data-test="offline-banner"]').text()).toContain('dernières connues')
    // The uptime of a host that stopped answering is not running any more.
    expect(wrapper.text()).not.toContain('1j 1h')
  })

  it('shows no offline notice for a host that answers', () => {
    const wrapper = mount(HostDetailView, { global: { stubs } })
    expect(wrapper.find('[data-test="offline-banner"]').exists()).toBe(false)
  })
})

describe('HostDetailView — tabs', () => {
  it('renders 11 top-level tabs (incl. Logs, Chronologie and Capacités) and shows harmonized badges', async () => {
    const api = baseUseHostDetail()
    api.hostActiveIncidents = ref([{ id: 'i1' }] as never)
    api.containers = ref([{ state: 'running' }] as never)
    api.aptStatus = ref({ pending_packages: 2, security_updates: 5 })
    api.customTasksCount = ref(4)
    api.tasksCount = ref(7)
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })
    await vi.waitFor(() => expect(wrapper.findAll('.nav-tabs .nav-link')).toHaveLength(11))
    const navTabs = wrapper.findAll('.nav-tabs .nav-link')
    expect(navTabs.map((t) => t.text())).toContain('Logs')
    expect(navTabs.map((t) => t.text())).toContain('Capacités')
    const navText = wrapper.find('.nav-tabs').text()
    expect(navText).toContain('1')
    expect(navText).toContain('5')
    expect(navText).toContain('11')
  })

  it('hides tabs and sub-tabs whose agent collectors are disabled while keeping Capacités visible', () => {
    const api = baseUseHostDetail()
    api.host = ref({
      id: 'h1',
      name: 'web-01',
      hostname: 'web-01',
      os: 'Alpine',
      ip_address: '10.0.0.5',
      status: 'online',
      agent_version: '12.3.0',
      last_seen: new Date().toISOString(),
      collectors: {
        docker: false,
        apt: false,
        restic: false,
        network_flows: false,
        exposure: false,
        systemd: true,
        journal: true,
      },
    })
    api.canRunApt = ref(false)
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })
    const labels = wrapper.findAll('.nav-tabs .nav-link').map((t) => t.text().trim())
    expect(labels).not.toContain('Services & Conteneurs')
    expect(labels).not.toContain('Maintenance')
    expect(labels).not.toContain('Réseau & Exposition')
    expect(labels).toContain('Capacités')
  })

  it('leaves out the tabs of the modules the host does not use', async () => {
    moduleContent.ups = []
    moduleContent.inventory = 'never'
    const wrapper = mount(HostDetailView, { global: { stubs } })
    // Both checks have answered: the tabs are not just still unknown.
    await vi.waitFor(() => expect(queryClient.getQueryCache().findAll().map((q) => q.state.data)).toEqual([false, false, false]))
    await flushPromises()
    const labels = wrapper.findAll('.nav-tabs .nav-link').map((t) => t.text().trim())
    expect(labels).not.toContain('Onduleur')
    expect(labels).not.toContain('Inventaire')
    moduleContent.ups = [{ id: 'u1' }]
    moduleContent.inventory = 'current'
  })

  it('shows the Système/Processus sub-pills only when canRunApt is true', () => {
    const api = baseUseHostDetail()
    api.canRunApt = ref(false)
    api.activeTab = ref('services')
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })
    expect(wrapper.text()).not.toContain('Système')
    expect(wrapper.text()).not.toContain('Processus')
  })

  it('shows the Permissions sub-pill only for admins', () => {
    signIn('viewer')
    const apiNonAdmin = baseUseHostDetail()
    apiNonAdmin.activeTab = ref('automation')
    useHostDetailMock.mockReturnValue(apiNonAdmin)
    const nonAdmin = mount(HostDetailView, { global: { stubs } })
    expect(nonAdmin.text()).not.toContain('Permissions')
    signIn('admin')

    const api = baseUseHostDetail()
    api.activeTab = ref('automation')
    useHostDetailMock.mockReturnValue(api)
    const admin = mount(HostDetailView, { global: { stubs } })
    expect(admin.text()).toContain('Permissions')
  })

  it('maps legacy deep-link tab keys to the right grouped top-level tab and sub-pill', () => {
    const api = baseUseHostDetail()
    api.activeTab = ref('docker')
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })
    const activeTopTab = wrapper.find('.nav-tabs .nav-link.active')
    expect(activeTopTab.text()).toContain('Services & Conteneurs')
  })

  it('shows the Console header action button (not a tab) only for an admin on a confirmed-linked Proxmox guest', () => {
    const linked = { status: 'confirmed', guest_type: 'lxc', guest_id: 'g1', guest_name: 'ct-web', node_name: 'pve1', vmid: 101 }
    const headerTextFor = (isAdmin: boolean, link: AnyRecord | null) => {
      const api = baseUseHostDetail()
      signIn(isAdmin ? 'admin' : 'viewer')
      api.proxmoxLink = ref(link)
      useHostDetailMock.mockReturnValue(api)
      const wrapper = mount(HostDetailView, { global: { stubs } })
      expect(wrapper.find('.nav-tabs').text()).not.toContain('Console')
      return wrapper.find('.page-header').text()
    }
    expect(headerTextFor(true, linked)).toContain('Console')
    expect(headerTextFor(false, linked)).not.toContain('Console')
    expect(headerTextFor(true, { ...linked, status: 'suggested' })).not.toContain('Console')
    expect(headerTextFor(true, { ...linked, guest_type: 'vm' })).toContain('Console VNC')
    expect(headerTextFor(false, { ...linked, guest_type: 'vm' })).not.toContain('Console')
    expect(headerTextFor(true, null)).not.toContain('Console')
  })

  it('opens the linked LXC guest console from the header Console button, and reopens it after a close', async () => {
    const api = baseUseHostDetail()
    api.proxmoxLink = ref({ status: 'confirmed', guest_type: 'lxc', guest_id: 'g1', guest_name: 'ct-web', node_name: 'pve1', vmid: 101 })
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })
    expect(wrapper.find('.console-stub').exists()).toBe(false)

    const consoleButton = wrapper.findAll('.page-header button').find((b) => b.text().includes('Console'))!
    await consoleButton.trigger('click')
    await nextTick()
    await flushPromises()
    const panel = wrapper.find('.console-stub')
    expect(panel.attributes('data-guest')).toBe('g1')
    expect(panel.attributes('data-show')).toBe('true')
    expect(consoleButton.attributes('disabled')).toBeDefined()

    await wrapper.find('.console-stub-close').trigger('click')
    expect(wrapper.find('.console-stub').attributes('data-show')).toBe('false')
    expect(consoleButton.attributes('disabled')).toBeUndefined()

    await consoleButton.trigger('click')
    expect(wrapper.find('.console-stub').attributes('data-show')).toBe('true')
  })

  it('hosts the live log and the LXC terminal in one panel, and reopens whichever was used last', async () => {
    const api = baseUseHostDetail()
    api.proxmoxLink = ref({ status: 'confirmed', guest_type: 'lxc', guest_id: 'g1', guest_name: 'ct-web', node_name: 'pve1', vmid: 101 })
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })

    const consoleButton = wrapper.findAll('.page-header button').find((b) => b.text().includes('Console'))!
    await consoleButton.trigger('click')
    await nextTick()
    await flushPromises()
    expect(wrapper.findAll('.console-stub')).toHaveLength(1)
    expect(wrapper.find('.console-stub').attributes('data-terminal')).toBe('true')

    await wrapper.find('.console-stub-close').trigger('click')
    expect(wrapper.find('.console-stub').attributes('data-show')).toBe('false')
    await wrapper.find('.console-stub-reopen').trigger('click')
    expect(wrapper.find('.console-stub').attributes('data-show')).toBe('true')
    expect(wrapper.find('.console-stub').attributes('data-terminal')).toBe('true')

    await wrapper.find('.console-stub-close').trigger('click')
    api.showConsole.value = true
    await nextTick()
    expect(wrapper.findAll('.console-stub')).toHaveLength(1)
    expect(wrapper.find('.console-stub').attributes('data-terminal')).toBe('false')
    expect(wrapper.find('.console-stub').attributes('data-show')).toBe('true')

    api.showConsole.value = false
    await nextTick()
    await wrapper.find('.console-stub-reopen').trigger('click')
    expect(api.showConsole.value).toBe(true)
  })

  it('replaces an already-open live console when the LXC console opens, and vice versa', async () => {
    const api = baseUseHostDetail()
    api.proxmoxLink = ref({ status: 'confirmed', guest_type: 'lxc', guest_id: 'g1', guest_name: 'ct-web', node_name: 'pve1', vmid: 101 })
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })

    api.showConsole.value = true
    await nextTick()
    const consoleButton = wrapper.findAll('.page-header button').find((b) => b.text().includes('Console'))!
    await consoleButton.trigger('click')
    await nextTick()
    await flushPromises()
    expect(wrapper.find('.console-stub').attributes('data-terminal')).toBe('true')
    expect(api.showConsole.value).toBe(false)

    api.showConsole.value = true
    await nextTick()
    expect(wrapper.find('.console-stub').attributes('data-terminal')).toBe('false')
  })

  it('opens the VNC dialog from the header Console VNC button of a host linked to a QEMU VM, without the LXC terminal', async () => {
    const api = baseUseHostDetail()
    api.proxmoxLink = ref({ status: 'confirmed', guest_type: 'vm', guest_id: 'g9', guest_name: 'win11', node_name: 'pve1', vmid: 100 })
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })

    expect(wrapper.find('.vnc-stub').exists()).toBe(false)
    expect(wrapper.find('.console-stub').exists()).toBe(false)

    const openButton = wrapper.findAll('.page-header button').find((b) => b.text().includes('Console VNC'))!
    await openButton.trigger('click')
    await flushPromises()
    expect(wrapper.find('.vnc-stub').attributes('data-guest')).toBe('g9')
    expect(wrapper.find('.vnc-stub').attributes('data-show')).toBe('true')
    expect(openButton.attributes('disabled')).toBeDefined()

    await wrapper.find('.vnc-stub-close').trigger('click')
    expect(wrapper.find('.vnc-stub').attributes('data-show')).toBe('false')
    expect(wrapper.find('.console-stub').exists()).toBe(false)
  })

  it('does not mount a console for a non-admin even if the legacy console tab key is active', async () => {
    signIn('viewer')
    const api = baseUseHostDetail()
    api.proxmoxLink = ref({ status: 'confirmed', guest_type: 'lxc', guest_id: 'g1', node_name: 'pve1', vmid: 101 })
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })
    api.activeTab.value = 'console'
    await nextTick()
    await flushPromises()
    expect(wrapper.find('.console-stub').exists()).toBe(false)
  })
})

describe('HostDetailView — permissions tab', () => {
  it('shows the permissions table for an admin and revokes a permission', async () => {
    const api = baseUseHostDetail()
    api.activeTab = ref('securite')
    api.hostPerms = ref([{ username: 'bob', level: 'operator' }] as never)
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })

    expect(wrapper.text()).toContain('bob')
    await wrapper.find('[title="Révoquer"]').trigger('click')
    expect(api.revokePermission).toHaveBeenCalledWith('bob')
  })

  it('shows the no-restrictions empty state when there are no permissions', () => {
    const api = baseUseHostDetail()
    api.activeTab = ref('securite')
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })
    expect(wrapper.text()).toContain('Aucune restriction')
  })

  it('opens the add-permission modal and saves a new permission', async () => {
    const api = baseUseHostDetail()
    api.activeTab = ref('securite')
    api.addPermModal = ref(true)
    api.newPermUsername = ref('carol')
    api.availableUsers = ref([{ username: 'carol' }] as never)
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })

    expect(wrapper.text()).toContain('Ajouter une permission')
    await wrapper.find('.modal-footer .btn-primary').trigger('click')
    expect(api.savePermission).toHaveBeenCalled()
  })
})

describe('HostDetailView — logs tab', () => {
  it('activates the logs tab and mounts LogViewer when clicked', async () => {
    const api = baseUseHostDetail()
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })

    expect(wrapper.find('log-viewer-stub').exists()).toBe(false)

    const logsTab = wrapper.findAll('button[role="tab"]').find((b) => b.text().trim() === 'Logs')!
    await logsTab.trigger('click')
    await nextTick()

    expect(api.activeTab.value).toBe('logs')
    expect(logsTab.attributes('aria-selected')).toBe('true')
    const viewer = wrapper.find('log-viewer-stub')
    expect(viewer.exists()).toBe(true)
    expect(viewer.attributes('hostid')).toBe('h1')
  })
})

describe('HostDetailView — timeline tab', () => {
  const filterCommands = vi.fn()
  const timelineStubs = {
    ...stubs,
    HostTimelineTab: defineComponent({
      name: 'HostTimelineTab',
      setup(_, { expose }) {
        expose({ filterCommands })
        return () => h('div', { class: 'timeline-stub' })
      },
    }),
    LogViewer: defineComponent({
      name: 'LogViewer',
      emits: ['open-timeline'],
      setup: (_, { emit }) => () => h('button', { class: 'logs-stub', onClick: () => emit('open-timeline') }),
    }),
  }
  const activeTopTab = (wrapper: ReturnType<typeof mount>) => wrapper.find('.nav-tabs .nav-link.active').text()

  function view(tab = 'overview') {
    const api = baseUseHostDetail()
    api.activeTab = ref(tab)
    useHostDetailMock.mockReturnValue(api)
    return { api, wrapper: mount(HostDetailView, { global: { stubs: timelineStubs } }) }
  }

  it('sits right after Logs and is read only once opened', async () => {
    const { wrapper } = view()
    const labels = wrapper.findAll('.nav-tabs .nav-link').map((t) => t.text())
    expect(labels[labels.indexOf('Logs') + 1]).toBe('Chronologie')
    expect(wrapper.find('.timeline-stub').exists()).toBe(false)
  })

  it('opens from its address', () => {
    const { wrapper } = view('timeline')
    expect(activeTopTab(wrapper)).toBe('Chronologie')
    expect(wrapper.find('.timeline-stub').exists()).toBe(true)
  })

  it('stays available when the agent collects no logs', () => {
    const api = baseUseHostDetail()
    api.host = ref({ id: 'h1', name: 'web-01', status: 'online', collectors: { journal: false, docker: false } })
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs: timelineStubs } })
    const labels = wrapper.findAll('.nav-tabs .nav-link').map((t) => t.text())
    expect(labels).not.toContain('Logs')
    expect(labels).toContain('Chronologie')
  })

  it('opens filtered on commands from the recent commands card, before it was ever opened', async () => {
    const { api, wrapper } = view()
    wrapper.findComponent({ name: 'HostOverviewTab' }).vm.$emit('go-commands')
    await flushPromises()
    expect(api.activeTab.value).toBe('timeline')
    expect(filterCommands).toHaveBeenCalledOnce()
  })

  it('opens from the logs tab', async () => {
    const { api, wrapper } = view('logs')
    await wrapper.find('.logs-stub').trigger('click')
    expect(api.activeTab.value).toBe('timeline')
    expect(activeTopTab(wrapper)).toBe('Chronologie')
  })
})

describe('HostDetailView — vulnerabilities tab', () => {
  async function tabs(openTab = 'overview') {
    queryClient.clear()
    const api = baseUseHostDetail()
    api.activeTab = ref(openTab)
    useHostDetailMock.mockReturnValue(api)
    const wrapper = mount(HostDetailView, { global: { stubs } })
    await flushPromises()
    return wrapper.findAll('[role="tab"]').map((tab) => tab.text())
  }

  it('is listed only for a host with an active line', async () => {
    getTargets.mockResolvedValueOnce({ data: [{ id: 'another' }] })
    expect(await tabs()).not.toContain('Vulnérabilités')
    getTargets.mockResolvedValueOnce({ data: [{ id: 'h1' }] })
    expect(await tabs()).toContain('Vulnérabilités')
  })

  it('asks for nothing and stays out without the right, even asked by the address', async () => {
    signIn('viewer')
    expect(await tabs('vulnerabilities')).not.toContain('Vulnérabilités')
    expect(getTargets).not.toHaveBeenCalled()
  })
})
