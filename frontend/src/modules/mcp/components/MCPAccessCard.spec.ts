import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises, RouterLinkStub } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { setLocale } from '../../../i18n'

const api = vi.hoisted(() => ({ access: vi.fn(), revoke: vi.fn() }))
const confirm = vi.hoisted(() => vi.fn())
vi.mock('../api', () => ({ mcpApi: api }))
vi.mock('../../../composables/useConfirmDialog', () => ({ useConfirmDialog: () => ({ confirm }) }))

import { signIn } from '../../../shared/auth/testing'
import { queryClient } from '../../../shared/data/queryClient'
import { useAuthStore } from '../../../stores/auth'
import MCPAccessCard from './MCPAccessCard.vue'
import MCPAccountCard from './MCPAccountCard.vue'

const inDays = (n: number) => new Date(Date.now() + n * 24 * 3600 * 1000).toISOString()
const grant = (over = {}) => ({
  id: 'g1', client_name: 'Claude', username: 'remy', redirect_host: 'claude.ai', scope: 'inventory:read alerts:read offline_access', last_used_at: null, last_used_ip: '',
  idle_expires_at: inDays(45), expires_at: inDays(300), choices: ['inventory:read', 'alerts:read'], ...over,
})
const access = { enabled: true, connector_url: 'https://ss.example.org/mcp', can_authorize: true, has_mfa: true, mfa: { totp: true, webauthn: false }, grants: [] }

async function render(over = {}, role = 'viewer', props = {}) {
  queryClient.clear()
  signIn(role)
  api.access.mockResolvedValue({ data: { ...access, ...over } })
  const w = mount(MCPAccessCard, { props, global: { stubs: { RouterLink: RouterLinkStub } } })
  await flushPromises()
  return w
}

describe('MCPAccessCard', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    setActivePinia(createPinia())
    setLocale('fr')
  })
  afterEach(() => vi.unstubAllGlobals())

  it('cuts the access of the row that was clicked', async () => {
    const w = await render({ grants: [grant(), grant({ id: 'g2', username: 'ana' })] })
    confirm.mockResolvedValue(true)
    api.access.mockResolvedValue({ data: { ...access, grants: [grant()] } })
    await w.findAll('[data-test=grant]')[1].get('.btn-outline-danger').trigger('click')
    await flushPromises()
    expect(api.revoke).toHaveBeenCalledExactlyOnceWith('g2')
    expect(w.findAll('[data-test=grant]')).toHaveLength(1)
    expect(w.get('[role=status]').text()).toBe("L'accès de Claude est coupé")
  })

  it('shows the client name as text and flags only an access that ends soon', async () => {
    const w = await render({ grants: [grant({ client_name: '<b>x</b>' }), grant({ id: 'g2', expires_at: inDays(10) })] })
    const rows = w.findAll('[data-test=grant]')
    expect(rows[0].text()).toContain('<b>x</b>')
    expect(rows[0].find('b').exists()).toBe(false)
    expect(rows[0].text()).toContain('Jamais')
    expect(rows[0].get('[data-test=grant-rights]').text()).toBe('Lit : Inventaire, Alertes')
    expect(rows[0].text()).not.toContain('Bientôt terminé')
    expect(rows[1].text()).toContain('Bientôt terminé')
  })

  it('says what is missing before an application can be connected', async () => {
    expect((await render()).find('[data-test=access-missing]').exists()).toBe(false)

    const mfa = (await render({ has_mfa: false })).get('[data-test=access-missing]')
    expect(mfa.text()).toContain('double authentification')
    expect(mfa.getComponent(RouterLinkStub).props('to')).toBe('/account?tab=logins')

    const viewer = (await render({ can_authorize: false })).get('[data-test=access-missing]')
    expect(viewer.text()).toContain("n'a pas le droit")
    expect(viewer.findComponent(RouterLinkStub).exists()).toBe(false)

    const admin = (await render({ can_authorize: false }, 'admin')).get('[data-test=access-missing]')
    expect(admin.getComponent(RouterLinkStub).props('to')).toBe('/users')
  })

  it('gives no address while the access is turned off', async () => {
    const w = await render({ enabled: false })
    expect(w.text()).toContain("n'est pas activé")
    expect(w.text()).not.toMatch(/[A-Z]+_[A-Z_]+/)
    expect(w.get('a').attributes('href')).toContain('/wiki/MCP')
    expect(w.find('[data-test=connector-url]').exists()).toBe(false)
  })

  it('copies the server address with an icon button that names itself', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('navigator', { clipboard: { writeText } })
    const w = await render()
    const button = w.get('[data-test=connector-url-group] button')
    expect(button.text()).toBe('')
    expect(button.attributes('aria-label')).toBeTruthy()
    await button.trigger('click')
    expect(writeText).toHaveBeenCalledExactlyOnceWith('https://ss.example.org/mcp')
  })

  it('shows the error when the list cannot be read', async () => {
    api.access.mockRejectedValue(new Error('panne'))
    const w = mount(MCPAccessCard, { global: { stubs: { RouterLink: RouterLinkStub } } })
    await flushPromises()
    expect(w.get('[role=alert]').text()).toBe('panne')
    expect(w.find('[data-test=no-grants]').exists()).toBe(false)
  })

  it('never says an access is cut when it was not', async () => {
    const w = await render({ grants: [grant()] })
    confirm.mockResolvedValueOnce(false)
    await w.get('[data-test=grant] .btn-outline-danger').trigger('click')
    await flushPromises()
    expect(api.revoke).not.toHaveBeenCalled()

    confirm.mockResolvedValue(true)
    api.revoke.mockRejectedValue(new Error('non'))
    await w.get('[data-test=grant] .btn-outline-danger').trigger('click')
    await flushPromises()
    expect(w.find('[role=status]').exists()).toBe(false)
    expect(w.get('[role=alert]').text()).toBe('non')
  })

  it('keeps to the accesses of the account on its own page', async () => {
    signIn('admin')
    const username = useAuthStore().username
    const w = await render({ grants: [grant({ username }), grant({ id: 'g2', username: 'someone-else' })] }, 'admin', { own: true })
    expect(w.findAll('[data-test=grant]')).toHaveLength(1)
  })

  it('shows on the account page only what the account can use', async () => {
    const shown = async (over: object) => {
      queryClient.clear()
      signIn('viewer')
      api.access.mockResolvedValue({ data: { ...access, ...over } })
      const w = mount(MCPAccountCard, { global: { stubs: { RouterLink: RouterLinkStub } } })
      await flushPromises()
      return w.find('.card').exists()
    }
    expect(await shown({})).toBe(true)
    expect(await shown({ can_authorize: false })).toBe(false)
    expect(await shown({ can_authorize: false, grants: [grant({ username: useAuthStore().username })] })).toBe(true)
    expect(await shown({ enabled: false })).toBe(false)
  })

  it('tells what an application reads from what it changes', async () => {
    const w = await render({ grants: [grant({ scope: 'inventory:read vulnerabilities:read vulnerabilities:write backups:read' }), grant({ id: 'g2' })] })
    const rows = w.findAll('[data-test=grant]')
    expect(rows[0]!.get('[data-test=grant-rights]').text()).toBe('Lit : Inventaire, Veille sécurité, backups:read')
    expect(rows[0]!.get('[data-test=grant-writes]').text()).toBe('Modifie : Veille sécurité')
    expect(rows[1]!.find('[data-test=grant-writes]').exists()).toBe(false)
  })
})
