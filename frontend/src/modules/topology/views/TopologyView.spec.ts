import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter, RouterView } from 'vue-router'
import { setLocale } from '../../../i18n'
import { signIn } from '../../../shared/auth/testing'
import { useAuthStore } from '../../../stores/auth'
import { useConfirmDialog } from '../../../composables/useConfirmDialog'
import type { NetworkTopologyConfig, WSNetworkSnapshot } from '../../../types/generated'
import { defaultPortSetting } from '../lib/config'
import { bind, container, guest, host, onHost, proxyHost, storedConfig } from '../lib/fixtures'

const api = vi.hoisted(() => ({ getSnapshot: vi.fn(), getConfig: vi.fn(), saveConfig: vi.fn() }))
const network = vi.hoisted(() => ({ getIPInventory: vi.fn() }))
const socket = vi.hoisted(() => ({ push: (_: unknown) => {} }))
vi.mock('../api', () => ({ topologyApi: api }))
vi.mock('../../../api/network', () => ({ networkApi: network }))
vi.mock('../../../composables/useWebSocket', async () => {
  const { ref } = await import('vue')
  return { useWebSocket: (_path: string, onMessage: (p: unknown) => void) => {
    socket.push = onMessage
    return { wsStatus: ref('connected'), wsError: ref(''), retryCount: ref(0), dataStaleAlert: ref(false), reconnect: vi.fn() }
  } }
})
import TopologyView from './TopologyView.vue'

const hosts = [host('web'), host('db', { status: 'offline' })]
const containers = [container('web', 'shop', [bind(8080), bind(9000)]), container('db', 'pg', [bind(5432)])]
const push = (o: Partial<WSNetworkSnapshot>) => { socket.push({ type: 'network', hosts, containers, updated_at: '', ...o }) }

let wrapper: VueWrapper
async function open(url = '/network', role = 'admin') {
  setActivePinia(createPinia())
  signIn(role)
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/network', component: TopologyView }, { path: '/:rest(.*)', component: { template: '<div />' } }],
  })
  await router.push(url)
  wrapper = mount(RouterView, { global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  return { w: wrapper, router }
}
const drawing = (w: VueWrapper) => w.find('[data-test="canvas"]').html()

beforeEach(() => {
  wrapper?.unmount()
  setLocale('fr')
  vi.clearAllMocks()
  api.getSnapshot.mockResolvedValue({ data: { hosts, containers, updated_at: '' } })
  api.getConfig.mockResolvedValue({ data: storedConfig() })
  api.saveConfig.mockImplementation(async (c: NetworkTopologyConfig) => ({ data: { success: true, updated_at: `${c.updated_at}+1` } }))
  network.getIPInventory.mockResolvedValue({ data: {
    proxmox_guests: [guest('wiki')], npm_hosts: [proxyHost('shop.test', '10.0.0.3', 8080, onHost('web')), proxyHost('lost.test', '10.1.1.1', 80)],
  } })
})

describe('graph', () => {
  it('folds the legend behind its name on phones', async () => {
    const { w } = await open()
    const toggle = w.get('[data-test="legend-toggle"]')
    const legend = () => w.get('ul[aria-label="Légende"]')
    expect(legend().classes()).toContain('d-none')
    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(legend().classes()).not.toContain('d-none')
  })

  it('draws the machines the proxy leads to and lists the others below', async () => {
    const { w } = await open()
    expect(w.find('[data-test="node-web"]').text()).toContain('shop.test')
    expect(w.findAll('[data-route]')).toHaveLength(1)
    expect(w.find('[data-test="other-db"]').exists()).toBe(true)
    expect(w.find('[data-test="other-wiki"]').exists()).toBe(true)
    expect(w.text()).toContain('1 domaine mène à une machine inconnue')
  })
  it('does not move, nor lose the selection, when only the traffic changes', async () => {
    const { w, router } = await open('/network?node=host:web')
    const before = drawing(w)
    for (const [i, rx] of [100, 5000].entries()) {
      push({ hosts: hosts.map((h) => ({ ...h, network_rx_bytes: rx, network_measured_at: new Date(1e12 + i * 1e4).toISOString() })).reverse() })
      await flushPromises()
    }
    expect(drawing(w)).toBe(before)
    expect(router.currentRoute.value.query.node).toBe('host:web')
    expect(w.find('[data-test="drawer"]').text()).toContain('490 o/s')
  })
  it('shows the ports that have no route on demand', async () => {
    const { w } = await open()
    const node = w.find('[data-test="node-web"]')
    expect(node.text()).not.toContain(':9000')
    await node.find('.topology-footer').trigger('click')
    expect(node.text()).toContain(':9000')
  })
  it('opens the details of a machine and closes them with Escape, giving the focus back', async () => {
    const { w, router } = await open()
    const button = w.find<HTMLButtonElement>('[data-test="node-web"] .topology-node-header')
    button.element.focus()
    await button.trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.node).toBe('host:web')
    expect(w.find('[data-test="drawer"]').text()).toContain('shop:latest')
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await flushPromises()
    expect(w.find('[data-test="drawer"]').exists()).toBe(false)
    expect(document.activeElement).toBe(button.element)
  })
  it('says that the map is incomplete when the proxy could not be read', async () => {
    network.getIPInventory.mockRejectedValue(new Error('x'))
    const { w } = await open()
    expect(w.find('[role="alert"]').text()).toContain('la carte est incomplète')
    expect(w.find('[data-test="other-web"]').exists()).toBe(true)
    // Unread is neither zero nor "no route".
    expect(w.find('[data-test="stats"]').text()).toContain('Domaines publiés–')
    expect(w.text()).not.toContain('Aucun accès connu')
  })
  it('does not say there is no route while the proxy is still being read', async () => {
    network.getIPInventory.mockReturnValue(new Promise(() => {}))
    const { w } = await open()
    expect(w.text()).toContain('Lecture des domaines du proxy')
    expect(w.text()).not.toContain('Aucun accès connu')
  })
})

describe('other tabs', () => {
  it('keeps tab, search and filter in the address', async () => {
    const { w } = await open('/network?tab=cards&show=down')
    expect(w.findAll('article').map((a) => a.attributes('data-test'))).toEqual(['card-db'])
    await w.find('input[type="search"]').setValue('web')
    expect(w.findAll('article')).toHaveLength(0)
  })
  it('puts first the domains that lead nowhere known', async () => {
    const { w } = await open('/network?tab=domains')
    const rows = w.findAll('.list-group-item')
    expect(rows.map((r) => r.attributes('data-test'))).toEqual(['domain-lost.test', 'domain-shop.test'])
    expect(rows[0]!.text()).toContain('Machine inconnue')
  })
})

describe('configuration', () => {
  const label = () => wrapper.find<HTMLInputElement>('[data-test="proxy-label"]')
  const save = async () => { await wrapper.find('[data-test="save"]').trigger('click'); await flushPromises() }
  const conflict = { response: { status: 409, data: { error: 'x', i18nKey: 'TOPOLOGY_CHANGED' } } }

  it('writes nothing before "Save", then sends the version it read', async () => {
    const { w } = await open('/network?tab=config')
    push({ config: storedConfig() })
    await flushPromises()
    expect(w.find('[data-test="save-bar"]').exists()).toBe(false)
    await label().setValue('Traefik')
    expect(api.saveConfig).not.toHaveBeenCalled()
    await save()
    expect(api.saveConfig).toHaveBeenCalledExactlyOnceWith(storedConfig({ root_label: 'Traefik' }))
    expect(w.find('[data-test="save-bar"]').text()).toContain('Configuration enregistrée')
    // The next save starts from the version just written.
    await label().setValue('Caddy')
    await save()
    expect(api.saveConfig.mock.lastCall![0].updated_at).toBe(`${storedConfig().updated_at}+1`)
  })
  it('keeps the draft when somebody else saved, and offers their version', async () => {
    const { w } = await open('/network?tab=config')
    await label().setValue('Mine')
    const theirs = storedConfig({ root_label: 'Theirs', updated_at: 'later' })
    api.getConfig.mockResolvedValue({ data: theirs })
    push({ config: theirs })
    await flushPromises()
    expect(label().element.value).toBe('Mine')
    api.saveConfig.mockRejectedValue(conflict)
    await save()
    expect(api.saveConfig.mock.lastCall![0].updated_at).toBe(storedConfig().updated_at)
    expect(w.find('[data-test="save"]').exists()).toBe(false)
    await w.find('[data-test="save-bar"] button').trigger('click')
    await flushPromises()
    expect(label().element.value).toBe('Theirs')
    expect(w.find('[data-test="save-bar"]').exists()).toBe(false)
  })
  it('keeps the draft when the current version cannot be read', async () => {
    const { w } = await open('/network?tab=config')
    await label().setValue('Mine')
    api.saveConfig.mockRejectedValue(conflict)
    await save()
    api.getConfig.mockRejectedValue(new Error('x'))
    const take = () => w.findAll('button').find((b) => b.text() === 'Charger la version actuelle')!
    await take().trigger('click')
    await flushPromises()
    expect(label().element.value).toBe('Mine')
    expect(w.find('[data-test="save-bar"]').text()).toContain("La version actuelle n'a pas pu être lue")
    expect(w.text()).not.toContain('ni affichée ni modifiable')
    api.getConfig.mockResolvedValue({ data: storedConfig({ root_label: 'Theirs', updated_at: 'later' }) })
    await take().trigger('click')
    await flushPromises()
    expect(label().element.value).toBe('Theirs')
  })
  it('cannot be edited when it could not be read', async () => {
    api.getConfig.mockRejectedValue(new Error('x'))
    const { w } = await open('/network?tab=config')
    expect(w.find('[data-test="map-config"] fieldset').attributes('disabled')).toBeDefined()
    expect(w.text()).toContain("La configuration enregistrée n'a pas pu être lue")
    expect(w.find('[data-test="stats"]').text()).toContain('Accès Internet sans proxy–')
  })
  it('is read-only for an account that cannot change the map', async () => {
    const { w } = await open('/network?tab=config', 'viewer')
    expect(w.findAll('[data-test="map-config"] fieldset').every((f) => f.attributes('disabled') !== undefined)).toBe(true)
    expect(w.find('[aria-label^="Modifier"]').exists()).toBe(false)
    expect(w.text()).toContain('pas la modifier')
  })
  it('asks before leaving unsaved changes', async () => {
    const { router } = await open('/network?tab=config')
    await label().setValue('x')
    const dialog = useConfirmDialog()
    const leaving = router.push('/docker')
    await flushPromises()
    expect(dialog.isOpen.value).toBe(true)
    dialog.onCancel()
    await leaving
    expect(router.currentRoute.value.path).toBe('/network')
  })
  it('warns before the tab closes on unsaved changes, and only then', async () => {
    await open('/network?tab=config')
    const closing = () => !window.dispatchEvent(new Event('beforeunload', { cancelable: true }))
    expect(closing()).toBe(false)
    await label().setValue('x')
    expect(closing()).toBe(true)
    // Signing out drops the draft: nothing can be saved any more.
    useAuthStore().$patch({ access: null })
    expect(closing()).toBe(false)
    signIn('admin')
    expect(closing()).toBe(true)
    wrapper.unmount()
    expect(closing()).toBe(false)
  })
})

describe('editing from a machine', () => {
  const dialog = () => document.querySelector<HTMLElement>('[data-test="route-dialog"]')!
  const fill = async (index: number, value: string) => {
    const input = dialog().querySelectorAll<HTMLInputElement>('input[type="text"], input[type="number"]')[index]!
    input.value = value
    input.dispatchEvent(new Event('input'))
    await flushPromises()
  }
  const submit = async () => {
    dialog().querySelector('form')!.dispatchEvent(new Event('submit'))
    await flushPromises()
  }
  const saved = () => api.saveConfig.mock.lastCall![0] as NetworkTopologyConfig

  it('writes a port at once, from the details of its machine', async () => {
    const { w } = await open('/network?node=host:web')
    await w.find('[data-test="port-9000-tcp"] button').trigger('click')
    await fill(0, 'Console')
    await submit()
    expect(JSON.parse(saved().host_overrides)).toEqual([{ hostId: 'web', ports: { 9000: { ...defaultPortSetting(), name: 'Console' } } }])
    expect(dialog()).toBeNull()
    expect(w.find('[data-test="drawer"]').text()).toContain('Console')
  })
  it('adds a port to a machine without an agent, and keeps it under its Proxmox number', async () => {
    const { w } = await open('/network?node=guest:wiki')
    await w.find('[data-test="add-port"]').trigger('click')
    const remove = () => [...dialog().querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Supprimer')
    expect(remove()).toBeUndefined()
    await submit()
    expect(dialog().querySelectorAll('.is-invalid')).toHaveLength(2)
    expect(api.saveConfig).not.toHaveBeenCalled()
    await fill(0, 'Wiki')
    await fill(1, '3000')
    await submit()
    expect(JSON.parse(saved().manual_services)).toMatchObject([{ name: 'Wiki', internalPort: 3000, hostId: 'guest:c:100' }])
    expect(w.find('[data-test="drawer"]').text()).toContain('3000/tcp')
    // Once stored, it can be taken away.
    await w.find('[data-test="port-3000-tcp"] button').trigger('click')
    expect(remove()).toBeDefined()
  })
  it('keeps the dialog and says why when the save is refused', async () => {
    api.saveConfig.mockRejectedValue({ response: { status: 500, data: { error: 'boom' } } })
    const { w } = await open('/network?node=host:web')
    await w.find('[data-test="port-9000-tcp"] button').trigger('click')
    await fill(0, 'Console')
    await submit()
    expect(dialog().querySelector('[role="alert"]')!.textContent).toContain('boom')
  })
  it('closes the dialog with Escape, not the panel under it', async () => {
    const { w } = await open('/network?node=host:web')
    await w.find('[data-test="port-9000-tcp"] button').trigger('click')
    // Cancelable, like a real key press.
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
    await flushPromises()
    expect(dialog()).toBeNull()
    expect(w.find('[data-test="drawer"]').exists()).toBe(true)
  })
  it('keeps the unsaved entry points of the configuration tab', async () => {
    const { w, router } = await open('/network?tab=config')
    await w.find('[data-test="proxy-label"]').setValue('Draft')
    await router.replace('/network?node=host:web')
    await flushPromises()
    await w.find('[data-test="port-9000-tcp"] button').trigger('click')
    await fill(0, 'Console')
    await submit()
    expect(saved().root_label).toBe('NPM')
    await router.replace('/network?tab=config')
    await flushPromises()
    expect(w.find<HTMLInputElement>('[data-test="proxy-label"]').element.value).toBe('Draft')
    await w.find('[data-test="save"]').trigger('click')
    await flushPromises()
    expect(saved().root_label).toBe('Draft')
    expect(saved().updated_at).toBe(`${storedConfig().updated_at}+1`)
    expect(saved().host_overrides).toContain('Console')
  })
  describe('on a port the proxy leads to', () => {
    const tick = async (field: string) => {
      dialog().querySelector<HTMLInputElement>(`[data-test="field-${field}"]`)!.click()
      await flushPromises()
    }
    const stored = () => JSON.parse(saved().host_overrides)[0].ports[8080]
    // Two domains of one port, one of them behind the sign-in page.
    const twoDomains = () => {
      network.getIPInventory.mockResolvedValue({ data: { proxmox_guests: [], npm_hosts: [proxyHost('shop.test', '10.0.0.3', 8080, onHost('web')), proxyHost('Admin.test', '10.0.0.3', 8080, onHost('web'))] } })
      api.getConfig.mockResolvedValue({ data: storedConfig({ host_overrides: JSON.stringify([{ hostId: 'web', ports: { 8080: { ...defaultPortSetting(), domain: 'admin.test', linkToAuthelia: true } } }]) }) })
    }

    it('keeps only what differs from what is detected, and drops it when set back', async () => {
      const { w } = await open('/network?node=host:web')
      await w.find('[data-test="port-8080-tcp"] button').trigger('click')
      await tick('internet')
      await submit()
      expect(stored().access).toEqual({ 'shop.test': { internet: false } })
      await w.find('[data-test="port-8080-tcp"] button').trigger('click')
      await tick('internet')
      await submit()
      expect(JSON.parse(saved().host_overrides)).toEqual([])
    })
    const origin = () => dialog().querySelector('[data-test="origin-internet"]')!.textContent
    it('says whether the box follows the proxy or was set by hand', async () => {
      const { w } = await open('/network?node=host:web')
      await w.find('[data-test="port-8080-tcp"] button').trigger('click')
      expect(origin()).toBe("Automatique, d'après le proxy")
      await tick('internet')
      expect(origin()).toBe('Réglé à la main')
      await submit()
      await w.find('[data-test="port-8080-tcp"] button').trigger('click')
      expect(origin()).toBe('Réglé à la main')
    })
    it('does not call a port set by hand because one of its domains is kept local', async () => {
      network.getIPInventory.mockResolvedValue({ data: { proxmox_guests: [], npm_hosts: [
        proxyHost('shop.test', '10.0.0.3', 8080, onHost('web')), proxyHost('lan.test', '10.0.0.3', 8080, { ...onHost('web'), local_only: true }),
      ] } })
      const { w } = await open('/network?node=host:web')
      await w.find('[data-test="port-8080-tcp"] button').trigger('click')
      expect(origin()).toBe("Automatique, d'après le proxy")
    })
    it('leaves the access of each domain alone when only the name changes', async () => {
      twoDomains()
      const { w } = await open('/network?node=host:web')
      await w.find('[data-test="port-8080-tcp"] button').trigger('click')
      await fill(0, 'Boutique')
      await submit()
      expect(stored()).toMatchObject({ name: 'Boutique', linkToAuthelia: true, domain: 'admin.test' })
      expect(stored().access).toBeUndefined()
    })
    it('applies a change made from the port to each of its domains, against what each had', async () => {
      twoDomains()
      const { w } = await open('/network?node=host:web')
      await w.find('[data-test="port-8080-tcp"] button').trigger('click')
      // The box shows the first route, the protected one: unticking it opens both.
      expect(dialog().querySelector<HTMLInputElement>('[data-test="field-auth"]')!.checked).toBe(true)
      await tick('auth')
      await submit()
      // shop.test never asked for it: only the other needs to be told.
      expect(stored().access).toEqual({ 'admin.test': { auth: false } })
    })
  })
  it('offers nothing to edit to an account that cannot change the map', async () => {
    const { w } = await open('/network?node=host:web', 'viewer')
    expect(w.find('[data-test="drawer"] [aria-label^="Modifier"]').exists()).toBe(false)
    expect(w.find('[data-test="add-port"]').exists()).toBe(false)
  })
})
