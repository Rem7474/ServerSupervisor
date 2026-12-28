import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import type { Component } from 'vue'
import { setLocale } from '../../../i18n'
import { useConfirmDialog } from '../../../composables/useConfirmDialog'
import { signIn } from '../../../shared/auth/testing'
import { queryClient } from '../../../shared/data/queryClient'
import type { UPS, UPSConnection, UPSControls, UPSDetail, UPSWritable, WSUPSSnapshot } from '../../../types/generated'

const api = vi.hoisted(() => ({
  list: vi.fn(), listByHost: vi.fn(), get: vi.fn(), events: vi.fn(), history: vi.fn(), setHosts: vi.fn(), remove: vi.fn(),
  connections: vi.fn(), createConnection: vi.fn(), updateConnection: vi.fn(), deleteConnection: vi.fn(),
  testNewConnection: vi.fn(), pollNow: vi.fn(), controls: vi.fn(), runCommand: vi.fn(), setVariable: vi.fn(),
}))
vi.mock('../api', () => ({ upsApi: api }))
const socket = vi.hoisted(() => ({ push: (_: unknown): void => undefined }))
vi.mock('../../../composables/useWebSocket', () => ({
  useWebSocket: (_: string, onMessage: (p: unknown) => void) => { socket.push = onMessage },
}))

import HostUPSTab from '../components/HostUPSTab.vue'
import UPSConnectionsPanel from '../components/UPSConnectionsPanel.vue'
import { searchItems } from '../search'
import UPSDetailView from './UPSDetailView.vue'
import UPSListView from './UPSListView.vue'

const ago = (minutes: number): string => new Date(Date.now() - minutes * 60_000).toISOString()
const ups = (o: Partial<UPS>): UPS => ({
  id: 'u1', connection_id: 'c1', connection_name: 'nas', name: 'rack', description: '', manufacturer: 'Eaton', model: '5P', state: 'online',
  comm_state: 'ok', flags: ['OL'], alarm: '', metrics: {}, hosts: [], ...o,
})
const detail = (o: Partial<UPSDetail>): UPSDetail => ({ ...ups({}), variables: [], ...o })
const connection = (o: Partial<UPSConnection>): UPSConnection => ({
  id: 'c1', name: 'nas', host: '192.0.2.5', port: 3493, username: '', has_password: false, enabled: true, poll_interval_sec: 10,
  last_error_reason: '', last_error: '', ups_count: 1, created_at: ago(9), updated_at: ago(9), last_success_at: ago(0), ...o,
})

async function mountAt(view: Component, url: string, role = 'admin', props = {}) {
  setActivePinia(createPinia())
  signIn(role)
  const stub = { template: '<div />' }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: ['/ups', '/ups/:id', '/hosts/:id', '/settings'].map((path) => ({ path, component: stub })),
  })
  await router.push(url)
  const w = mount(view, { props, global: { plugins: [router] } })
  await flushPromises()
  return { w, router }
}

beforeEach(() => {
  setLocale('fr')
  queryClient.clear()
  vi.resetAllMocks()
  api.list.mockResolvedValue({ data: [] })
  api.connections.mockResolvedValue({ data: [connection({})] })
  api.pollNow.mockResolvedValue({ data: connection({}) })
})

describe('overview', () => {
  it('puts the UPS in trouble first and leaves absent measures out', async () => {
    api.list.mockResolvedValue({ data: [
      ups({ id: '1', name: 'fine', metrics: { battery_charge: 100, load_percent: 20 } }),
      ups({ id: '2', name: 'mute' }),
      ups({ id: '3', name: 'dying', state: 'low_battery', on_battery_since: ago(5), metrics: { battery_charge: 8, runtime_sec: 90 } }),
    ] })
    const { w } = await mountAt(UPSListView, '/ups')
    expect(w.findAll('[data-test="ups-state"]').map((b) => b.text())).toEqual(['Batterie faible', 'Sur secteur', 'Sur secteur'])
    expect(w.find('[data-test="ups-dying"]').text()).toContain('Coupure de courant commencée il y a 5 minutes')
    expect(w.find('[data-test="ups-fine"] [data-test="runtime"]').text()).toBe('—')
    expect(w.find('[data-test="ups-mute"]').text()).toContain('ne donne ni charge')
    expect(w.find('[data-test="ups-mute"] .progress').exists()).toBe(false)
  })

  it('dates the values of an unreachable UPS and does not present the power cut as current', async () => {
    api.list.mockResolvedValue({ data: [ups({
      state: 'unreachable', comm_state: 'unreachable', last_ok_at: ago(3), on_battery_since: ago(4), metrics: { battery_charge: 70 },
    })] })
    const { w } = await mountAt(UPSListView, '/ups')
    expect(w.find('[data-test="ups-state"]').text()).toBe('Injoignable')
    expect(w.find('[data-test="notice-comm"]').text()).toBe('Le serveur NUT ne répond pas')
    expect(w.find('[data-test="notice-old"]').text()).toContain('il y a 3 minutes')
    expect(w.find('[data-test="notice-battery"]').text()).toContain('Était sur batterie au dernier contact')
  })

  it('follows the pushes of the server', async () => {
    api.list.mockResolvedValue({ data: [ups({})] })
    const { w } = await mountAt(UPSListView, '/ups')
    socket.push({ type: 'ups', ups: [ups({ state: 'on_battery' })] } satisfies WSUPSSnapshot)
    await flushPromises()
    expect(w.find('[data-test="ups-state"]').text()).toBe('Sur batterie')
  })

  it('tells an empty list from a failed load', async () => {
    const { w } = await mountAt(UPSListView, '/ups')
    expect(w.text()).toContain('Aucun onduleur')
    queryClient.clear()
    api.list.mockRejectedValue(Object.assign(new Error('x'), { isAxiosError: true }))
    const { w: failed } = await mountAt(UPSListView, '/ups')
    expect(failed.find('[role="alert"]').text()).toBe('Impossible de charger les onduleurs')
    expect(failed.text()).not.toContain('Aucun onduleur')
  })

  it('sends to the settings the accounts that may add a connection, and only them', async () => {
    const link = 'a[href="/settings?tab=integrations"]'
    expect((await mountAt(UPSListView, '/ups')).w.find(link).exists()).toBe(true)
    expect((await mountAt(UPSListView, '/ups', 'operator')).w.find(link).exists()).toBe(false)
  })

  it('is found by the search', async () => {
    api.list.mockResolvedValue({ data: [ups({ state: 'on_battery' })] })
    expect(await searchItems()).toMatchObject([{ label: 'rack', sublabel: 'Sur batterie · 5P', to: '/ups/u1' }])
  })
})

describe('connections', () => {
  it('adds one after a test that does not vouch for the credentials, and reads it at once', async () => {
    api.testNewConnection.mockResolvedValue({ data: { success: true, reason: '', error: '', ups: [{ name: 'rack', description: 'Baie' }] } })
    api.createConnection.mockResolvedValue({ data: connection({ id: 'new' }) })
    const { w } = await mountAt(UPSConnectionsPanel, '/settings?tab=integrations')
    await w.find('[data-test="add-connection"]').trigger('click')
    const [name, host] = w.findAll('.modal input[type="text"]')
    await name!.setValue('nas')
    await host!.setValue('192.0.2.5')
    await w.findAll('.modal input[type="text"]')[2]!.setValue('supervisor')
    await w.find('.modal input[type="password"]').setValue('pw')
    await w.find('[data-test="test-connection"]').trigger('click')
    await flushPromises()
    expect(w.find('[data-test="test-result"]').text()).toMatch(/1 onduleur trouvé.*rack.*ne sont pas vérifiés/s)
    await w.find('.modal form').trigger('submit')
    await flushPromises()
    expect(api.createConnection).toHaveBeenCalledWith({
      name: 'nas', host: '192.0.2.5', port: 3493, username: 'supervisor', password: 'pw', enabled: true, poll_interval_sec: 10,
    })
    expect(api.pollNow).toHaveBeenCalledWith('new')
    expect(w.find('.modal').exists()).toBe(false)
  })

  it('offers only the intervals the server accepts', async () => {
    const { w } = await mountAt(UPSConnectionsPanel, '/settings?tab=integrations')
    await w.find('[data-test="add-connection"]').trigger('click')
    const interval = w.findAll<HTMLInputElement>('.modal input[type="number"]').find((i) => i.element.value === '10')
    expect(interval?.attributes()).toMatchObject({ min: '5', max: '300' })
  })

  it('explains a failed reading in plain words', async () => {
    api.connections.mockResolvedValue({ data: [connection({ last_error_reason: 'refused', last_error: 'dial tcp: connectex' })] })
    const { w } = await mountAt(UPSConnectionsPanel, '/settings?tab=integrations')
    expect(w.find('[data-test="connection-nas"]').text()).toContain('upsd n\'écoute pas')
    expect(w.text()).not.toContain('connectex')
  })

  it('names what a deletion takes away, and does nothing when refused', async () => {
    const { w } = await mountAt(UPSConnectionsPanel, '/settings?tab=integrations')
    const dialog = useConfirmDialog()
    await w.find('[aria-label="Supprimer nas"]').trigger('click')
    expect(dialog.message.value).toContain('« nas » et 1 onduleur')
    dialog.onCancel()
    await flushPromises()
    expect(api.deleteConnection).not.toHaveBeenCalled()
  })
})

describe('one UPS', () => {
  it('shows what it gives and nothing more', async () => {
    api.get.mockResolvedValue({ data: detail({ metrics: { input_voltage: 231.4 }, variables: [{ name: 'ups.status', value: 'OL' }] }) })
    const { w } = await mountAt(UPSDetailView, '/ups/u1', 'viewer')
    expect(w.findAll('[data-test^="metric-"]').map((m) => m.text())).toEqual(["Tension d'entrée231,4 V"])
    expect(w.find('[data-test="edit-hosts"]').exists()).toBe(false)
  })

  it('links the hosts', async () => {
    api.get.mockResolvedValue({ data: detail({ hosts: [{ id: 'h1', name: 'web', status: 'online' }] }) })
    const { w } = await mountAt(UPSDetailView, '/ups/u1')
    const { useHostsStore } = await import('../../../stores/hosts')
    useHostsStore().setHosts([{ id: 'h1', name: 'web' }, { id: 'h2', name: 'db' }] as never)
    await w.find('[data-test="edit-hosts"]').trigger('click')
    const boxes = w.findAll<HTMLInputElement>('input[type="checkbox"]')
    expect(boxes.map((b) => b.element.checked)).toEqual([true, false])
    await boxes[1]!.setValue(true)
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(api.setHosts).toHaveBeenCalledWith('u1', ['h1', 'h2'])
  })

  it('lists the events and asks for older ones from the last seen', async () => {
    api.get.mockResolvedValue({ data: detail({}) })
    api.events.mockResolvedValueOnce({ data: Array.from({ length: 50 }, (_, i) => ({
      id: 100 - i, type: 'power_restored', occurred_at: ago(i), duration_sec: 240, battery_charge: 88, username: '', detail: '',
    })) }).mockResolvedValue({ data: [] })
    const { w } = await mountAt(UPSDetailView, '/ups/u1?tab=events')
    expect(w.find('[data-test="event"]').text()).toMatch(/Retour du courant.*durée 4min · batterie 88 %/s)
    await w.find('.card-footer button').trigger('click')
    await flushPromises()
    expect(api.events.mock.calls[1]![1]).toEqual({ before: 51, limit: 50 })
    expect(w.find('.card-footer').exists()).toBe(false)
  })

  it('can be forgotten once upsd no longer declares it', async () => {
    api.get.mockResolvedValue({ data: detail({ state: 'unreachable', comm_state: 'missing' }) })
    const { w, router } = await mountAt(UPSDetailView, '/ups/u1')
    await w.find('[data-test="forget"]').trigger('click')
    useConfirmDialog().onConfirm()
    await flushPromises()
    expect(api.remove).toHaveBeenCalledWith('u1')
    expect(router.currentRoute.value.path).toBe('/ups')
  })
})

describe('commands and settings', () => {
  const writable = (o: Partial<UPSWritable>): UPSWritable => ({
    name: 'ups.id', value: 'rack', description: '', risk: 'low', kind: 'text', options: [], ranges: [], max_length: 8, ...o,
  })
  const controls = (o: Partial<UPSControls>): UPSControls => ({ can_write: true, commands: [], variables: [], blocked: [], ...o })
  const dialog = useConfirmDialog()

  async function open(o: Partial<UPSControls>, u: Partial<UPSDetail> = {}) {
    api.get.mockResolvedValue({ data: detail({ hosts: [{ id: 'h1', name: 'web', status: 'online' }], ...u }) })
    api.controls.mockResolvedValue({ data: controls(o) })
    return (await mountAt(UPSDetailView, '/ups/u1?tab=controls')).w
  }

  it('stays out of reach of other accounts', async () => {
    api.get.mockResolvedValue({ data: detail({}) })
    const { w } = await mountAt(UPSDetailView, '/ups/u1?tab=controls', 'operator')
    expect(w.text()).not.toContain('Commandes')
    expect(api.controls).not.toHaveBeenCalled()
  })

  it('sends a deep test only once the name of the UPS is typed, saying what it feeds', async () => {
    const w = await open({ commands: [{ name: 'test.battery.start.deep', risk: 'high' }] })
    const send = w.find('[data-test="command-test.battery.start.deep"] button')
    await send.trigger('click')
    expect(dialog.requiredText.value).toBe('rack')
    expect(dialog.message.value).toContain('Machines alimentées : web.')
    dialog.onCancel()
    await flushPromises()
    expect(api.runCommand).not.toHaveBeenCalled()
    await send.trigger('click')
    dialog.onConfirm()
    await flushPromises()
    expect(api.runCommand).toHaveBeenCalledExactlyOnceWith('u1', { command: 'test.battery.start.deep', acknowledge_risk: true })
    expect(w.find('[data-test="controls-sent"]').text()).toContain("NUT ne confirme pas l'exécution")
  })

  it('confirms the beeper without the warning kept for real risks', async () => {
    const w = await open({ commands: [{ name: 'beeper.mute', risk: 'low' }] })
    await w.find('[data-test="command-beeper.mute"] button').trigger('click')
    expect(dialog.requiredText.value).toBe('')
    expect(dialog.message.value).not.toContain('Machines')
    dialog.onConfirm()
    await flushPromises()
    expect(api.runCommand).toHaveBeenCalledWith('u1', { command: 'beeper.mute', acknowledge_risk: false })
  })

  it('does not send again a command whose outcome is unknown', async () => {
    const w = await open({ commands: [{ name: 'beeper.mute', risk: 'low' }] })
    api.runCommand.mockRejectedValue({ response: { status: 502, data: { error: 'x', i18nKey: 'UPS_OUTCOME_UNKNOWN' } } })
    await w.find('[data-test="command-beeper.mute"] button').trigger('click')
    dialog.onConfirm()
    await flushPromises()
    expect(api.runCommand).toHaveBeenCalledTimes(1)
    expect(w.find('[data-test="controls-error"]').text()).toContain('a peut-être exécuté la demande')
    expect(w.find('[data-test="controls-sent"]').exists()).toBe(false)
  })

  it('changes a setting among what the UPS accepts', async () => {
    const w = await open({ variables: [
      writable({ name: 'battery.charge.low', value: '20', risk: 'high', kind: 'range', ranges: [{ min: '10', max: '50' }] }),
      writable({ name: 'input.sensitivity', value: 'high', kind: 'enum', options: ['low', 'high'] }),
    ] })
    const low = w.find('[data-test="setting-battery.charge.low"]')
    await low.find('button').trigger('click')
    expect(low.text()).toContain('Accepte : de 10 à 50')
    expect(low.find('button[type="submit"]').attributes('disabled')).toBeDefined()
    await low.find('input').setValue('30')
    await low.find('form').trigger('submit')
    expect(dialog.message.value).toContain('20 → 30')
    expect(dialog.requiredText.value).toBe('rack')
    dialog.onConfirm()
    await flushPromises()
    expect(api.setVariable).toHaveBeenCalledWith('u1', { name: 'battery.charge.low', value: '30', acknowledge_risk: true })
    const sensitivity = w.find('[data-test="setting-input.sensitivity"]')
    await sensitivity.find('button').trigger('click')
    expect(sensitivity.findAll('option').map((x) => x.text())).toEqual(['low', 'high'])
  })

  it('says why nothing can be sent, and what is blocked', async () => {
    const w = await open({ can_write: false, commands: [{ name: 'beeper.mute', risk: 'low' }], blocked: ['load.off', 'shutdown.return'] })
    expect(w.text()).toContain("n'a pas d'utilisateur NUT")
    expect(w.find('[data-test="command-beeper.mute"] button').attributes('disabled')).toBeDefined()
    expect(w.find('[data-test="blocked"]').text()).toMatch(/2 éléments bloqués.*load\.off, shutdown\.return/s)
    expect(w.text()).toContain("n'a aucun réglage modifiable")
  })
})

it('shows the UPS of a host, or how to link one', async () => {
  api.listByHost.mockResolvedValue({ data: [] })
  const { w } = await mountAt(HostUPSTab, '/hosts/h1', 'viewer', { hostId: 'h1' })
  expect(api.listByHost.mock.calls[0]![0]).toBe('h1')
  expect(w.text()).toContain('Aucun onduleur associé')
})
