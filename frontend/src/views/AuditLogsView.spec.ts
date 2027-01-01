import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises, type VueWrapper } from '@vue/test-utils'
import { reactive } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import { setLocale } from '../i18n'

const { getCommandsHistory, getLoginEventsAdmin, getSecuritySummary, getAuditLogs, cancelCommand, getCommandStatus } = vi.hoisted(() => ({
  getCommandsHistory: vi.fn(),
  getLoginEventsAdmin: vi.fn(),
  getSecuritySummary: vi.fn(),
  getAuditLogs: vi.fn(),
  cancelCommand: vi.fn(),
  getCommandStatus: vi.fn(),
}))

vi.mock('../api', () => ({
  default: { getCommandsHistory, getLoginEventsAdmin, getSecuritySummary, getAuditLogs, cancelCommand, getCommandStatus },
  getApiErrorMessage: (e: unknown, fallback?: string) =>
    (e as { response?: { data?: { error?: string } } })?.response?.data?.error || fallback || String(e),
}))

const route = reactive({ query: {} as Record<string, string> })
const routerReplace = vi.fn((loc: { query?: Record<string, string> }) => {
  if (loc?.query) route.query = { ...loc.query }
})
vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => ({ replace: routerReplace }),
}))

import AuditLogsView from './AuditLogsView.vue'
import { signIn } from '../shared/auth/testing'
import { onPhone, openRowMenu } from '../shared/ui/testing'
import { useConfirmDialog } from '../composables/useConfirmDialog'

const mountOpts = {
  global: {
    stubs: { 'router-link': { props: ['to'], template: '<a :href="to"><slot /></a>' } },
  },
}

const wrappers: VueWrapper[] = []
function mountAuditView() {
  const wrapper = mount(AuditLogsView, mountOpts)
  wrappers.push(wrapper)
  return wrapper
}

describe('AuditLogsView', () => {
  afterEach(() => {
    while (wrappers.length) wrappers.pop()?.unmount()
  })

  beforeEach(() => {
    vi.clearAllMocks()
    setLocale('fr')
    route.query = {}
    setActivePinia(createPinia())
    signIn('admin')
    getCommandsHistory.mockResolvedValue({ data: { commands: [], total: 0 } })
    getLoginEventsAdmin.mockResolvedValue({ data: { events: [], total: 0 } })
    getSecuritySummary.mockResolvedValue({ data: { stats: null, blocked_ips: [], top_failed_ips: [] } })
    getAuditLogs.mockResolvedValue({ data: { logs: [] } })
  })

  it('renders the translated header, tabs and commands table', async () => {
    const wrapper = mountAuditView()
    await flushPromises()

    expect(wrapper.text()).toContain('Audit')
    expect(wrapper.text()).toContain('Dashboard')
    expect(wrapper.text()).toContain('Historique des actions, connexions et commandes')
    expect(wrapper.text()).toContain('Commandes')
    expect(wrapper.text()).toContain('Connexions')
    expect(wrapper.text()).toContain('Journal')
    expect(wrapper.text()).toContain('Date')
    expect(wrapper.text()).toContain('Hôte')
    expect(wrapper.text()).toContain('Aucune commande enregistrée')
    expect(wrapper.find('[data-test="list-footer"]').exists()).toBe(false)
  })

  it('numbers the pages of each paged tab from 768 px', async () => {
    getCommandsHistory.mockResolvedValue({ data: { commands: [], total: 120 } })
    getLoginEventsAdmin.mockResolvedValue({ data: { events: [], total: 60 } })
    const wrapper = mountAuditView()
    await flushPromises()
    expect(wrapper.text()).toContain('1–50 sur 120')

    await wrapper.findAll('button.nav-link')[1].trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('1–50 sur 60')
    await wrapper.findAll('[data-test="list-footer"]')[1].findAll('.page-link').find((a) => a.text() === '2')!.trigger('click')
    await flushPromises()
    expect(getLoginEventsAdmin).toHaveBeenLastCalledWith(2, 50)
  })

  it('shows the translated status/module filter options', async () => {
    const wrapper = mountAuditView()
    await flushPromises()

    expect(wrapper.text()).toContain('Tous les états')
    expect(wrapper.text()).toContain('En attente')
    expect(wrapper.text()).toContain('Terminé')
    expect(wrapper.text()).toContain('Tous les modules')
    expect(wrapper.text()).toContain('Docker')
  })

  it('renders the translated connexions tab', async () => {
    const wrapper = mountAuditView()
    await flushPromises()
    await wrapper.findAll('button.nav-link')[1].trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('Toutes les connexions')
  })

  it('renders the translated journal tab with category filter options', async () => {
    const wrapper = mountAuditView()
    await flushPromises()
    await wrapper.findAll('button.nav-link')[2].trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain("Journal d'audit")
    expect(wrapper.text()).toContain('Exporter CSV')
    expect(wrapper.text()).toContain('Catégorie')
    expect(wrapper.text()).toContain("Aucune entrée dans le journal d'audit")
    expect(wrapper.text()).toContain('Toutes catégories')
    expect(wrapper.text()).toContain('Alertes')
  })

  it('translates to English when the locale is switched', async () => {
    setLocale('en')
    const wrapper = mountAuditView()
    await flushPromises()

    expect(wrapper.text()).toContain('History of actions, connections and commands')
    expect(wrapper.text()).toContain('Commands')
    expect(wrapper.text()).toContain('No command recorded')
  })

  it('loads the journal tab immediately on mount when ?tab=audit-log', async () => {
    route.query = { tab: 'audit-log' }
    const wrapper = mountAuditView()
    await flushPromises()

    expect(getAuditLogs).toHaveBeenCalled()
    expect(getCommandsHistory).not.toHaveBeenCalled()
    expect(wrapper.find('button.nav-link.active').text()).toBe('Journal')
  })

  it('loads the logins tab immediately on mount when ?tab=logins', async () => {
    route.query = { tab: 'logins' }
    const wrapper = mountAuditView()
    await flushPromises()

    expect(getLoginEventsAdmin).toHaveBeenCalledTimes(1)
    expect(wrapper.find('button.nav-link.active').text()).toBe('Connexions')
  })

  it('switches tabs reactively when route.query.tab changes while already on /audit', async () => {
    route.query = { tab: 'commands' }
    const wrapper = mountAuditView()
    await flushPromises()
    expect(wrapper.find('button.nav-link.active').text()).toBe('Commandes')

    route.query.tab = 'audit-log'
    await flushPromises()
    expect(getAuditLogs).toHaveBeenCalledTimes(1)
    expect(wrapper.find('button.nav-link.active').text()).toBe('Journal')

    route.query.tab = 'logins'
    await flushPromises()
    expect(getLoginEventsAdmin).toHaveBeenCalledTimes(1)
    expect(wrapper.find('button.nav-link.active').text()).toBe('Connexions')

    route.query.tab = 'commands'
    await flushPromises()
    expect(wrapper.find('button.nav-link.active').text()).toBe('Commandes')
  })

  it('restricts operators to the commandes tab even if ?tab=audit-log is requested', async () => {
    signIn('operator')
    route.query = { tab: 'audit-log' }
    const wrapper = mountAuditView()
    await flushPromises()

    expect(wrapper.findAll('button.nav-link').map((a) => a.text())).toEqual(['Commandes'])
    expect(wrapper.find('button.nav-link.active').text()).toBe('Commandes')
    expect(getCommandsHistory).toHaveBeenCalledTimes(1)
    expect(getAuditLogs).not.toHaveBeenCalled()
  })

  it('opens a journal entry with its address and details, but not from its host link', async () => {
    getAuditLogs.mockResolvedValue({
      data: {
        logs: [{ id: 1, action: 'alert_fired', category: 'security', username: 'demo', host_id: 'h1', host_name: 'db-01', ip_address: '10.0.0.7', details: '{"rule_id":2}', status: 'success', created_at: '2026-01-01T00:00:00Z' }],
      },
    })
    const wrapper = mountAuditView()
    await flushPromises()
    await wrapper.findAll('button.nav-link')[2].trigger('click')
    await flushPromises()
    const row = wrapper.find('tr[role="button"]')
    expect(row.text()).toContain('Veille sécurité')

    await row.find('a').trigger('click')
    expect(wrapper.find('.modal').exists()).toBe(false)

    await row.trigger('click')
    const modal = wrapper.find('.modal')
    expect(modal.text()).toContain('10.0.0.7')
    expect(modal.find('pre').text()).toBe('{\n  "rule_id": 2\n}')
  })

  it('sorts the commands from the phone sort control', async () => {
    getCommandsHistory.mockResolvedValue({
      data: {
        commands: [
          { id: 'old', host_id: 'h1', module: 'apt', action: 'update', status: 'completed', created_at: '2026-01-01T00:00:00Z' },
          { id: 'new', host_id: 'h1', module: 'apt', action: 'upgrade', status: 'completed', created_at: '2026-01-02T00:00:00Z' },
        ],
        total: 2,
      },
    })
    const wrapper = mountAuditView()
    await flushPromises()
    const titles = () => wrapper.findAll('td[data-test="command-label"] code, td[data-test="log-action"] code').map((c) => c.text())
    expect(titles()).toEqual(['upgrade', 'update'])

    await wrapper.get('[data-test="sort-menu"]').trigger('click')
    Array.from(document.body.querySelectorAll<HTMLButtonElement>('.dropdown-item'))
      .find((e) => e.textContent?.trim() === 'Ordre croissant')!.click()
    await flushPromises()
    expect(titles()).toEqual(['update', 'upgrade'])
  })
})

describe('AuditLogsView — phone', () => {
  afterEach(() => { vi.unstubAllGlobals() })

  it('grows the journal instead of offering previous and next', async () => {
    vi.clearAllMocks()
    setLocale('fr')
    route.query = { tab: 'audit-log' }
    setActivePinia(createPinia())
    signIn('admin')
    onPhone()
    const logs = (from: number, count: number) => Array.from({ length: count }, (_, i) => (
      { id: from - i, action: 'login', category: 'auth', status: 'success', created_at: '2026-01-01T00:00:00Z' }
    ))
    getAuditLogs.mockResolvedValueOnce({ data: { logs: logs(100, 50) } }).mockResolvedValueOnce({ data: { logs: logs(50, 10) } })
    const wrapper = mountAuditView()
    await flushPromises()
    expect(wrapper.text()).not.toContain('Suivant')

    await wrapper.get('[data-test="list-more"]').trigger('click')
    await flushPromises()
    expect(wrapper.findAll('tr[role="button"]')).toHaveLength(60)
    expect(wrapper.text()).toContain('60 affichés')
    expect(wrapper.find('[data-test="list-more"]').exists()).toBe(false)
    wrappers.pop()?.unmount()
  })

  it('offers to cancel a running command only, and says when and by whom it was asked', async () => {
    vi.clearAllMocks()
    setLocale('fr')
    route.query = {}
    setActivePinia(createPinia())
    signIn('admin')
    onPhone()
    cancelCommand.mockResolvedValue({})
    getCommandStatus.mockResolvedValue({ data: { status: 'running' } })
    const command = { module: 'apt', action: 'update', host_id: 'h1', created_at: '2026-01-01T00:00:00Z', triggered_by: 'alice' }
    getCommandsHistory.mockResolvedValue({ data: { total: 2, commands: [
      { ...command, id: 'c1', host_name: 'web-01', status: 'running' },
      { ...command, id: 'c2', host_name: 'db-01', status: 'completed' },
    ] } })
    const wrapper = mountAuditView()
    await flushPromises()
    expect(wrapper.get('tbody tr').text()).toContain('alice')

    expect((await openRowMenu(wrapper, 'db-01')).size).toBe(1)
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await flushPromises()
    const menu = await openRowMenu(wrapper, 'web-01')
    ;[...menu.values()].pop()!.click()
    await flushPromises()
    useConfirmDialog().onConfirm()
    await flushPromises()
    expect(cancelCommand).toHaveBeenCalledWith('c1')
    wrappers.pop()?.unmount()
  })
})
