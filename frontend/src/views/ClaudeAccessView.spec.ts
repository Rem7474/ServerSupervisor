import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises, RouterLinkStub } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { setLocale } from '../i18n'

const api = vi.hoisted(() => ({ getClaudeAccess: vi.fn(), revokeClaudeAccess: vi.fn() }))
const confirm = vi.hoisted(() => vi.fn())
vi.mock('../api', () => ({ default: api }))
vi.mock('../composables/useConfirmDialog', () => ({ useConfirmDialog: () => ({ confirm }) }))

import { useAuthStore } from '../stores/auth'
import ClaudeAccessView from './ClaudeAccessView.vue'

const inDays = (n: number) => new Date(Date.now() + n * 24 * 3600 * 1000).toISOString()
const grant = (over = {}) => ({
  id: 'g1', client_name: 'Claude', username: 'remy', redirect_host: 'claude.ai', last_used_at: null, last_used_ip: '',
  idle_expires_at: inDays(45), expires_at: inDays(300), ...over,
})
const access = { enabled: true, connector_url: 'https://ss.example.org/mcp', can_authorize: true, has_mfa: true, grants: [] }

async function render(over = {}, role = 'viewer') {
  useAuthStore().role = role
  api.getClaudeAccess.mockResolvedValue({ data: { ...access, ...over } })
  const w = mount(ClaudeAccessView, { global: { stubs: { RouterLink: RouterLinkStub } } })
  await flushPromises()
  return w
}

describe('ClaudeAccessView', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    setActivePinia(createPinia())
    setLocale('fr')
  })
  afterEach(() => vi.unstubAllGlobals())

  it('cuts the access of the row that was clicked', async () => {
    const w = await render({ grants: [grant(), grant({ id: 'g2', username: 'ana' })] })
    confirm.mockResolvedValue(true)
    api.getClaudeAccess.mockResolvedValue({ data: { ...access, grants: [grant()] } })
    await w.findAll('[data-test=grant]')[1].get('button').trigger('click')
    await flushPromises()
    expect(api.revokeClaudeAccess).toHaveBeenCalledExactlyOnceWith('g2')
    expect(w.findAll('[data-test=grant]')).toHaveLength(1)
    expect(w.get('[role=status]').text()).toBe("L'accès de Claude est coupé")
  })

  it('shows the client name as text and flags only an access that ends soon', async () => {
    const w = await render({ grants: [grant({ client_name: '<b>x</b>' }), grant({ id: 'g2', expires_at: inDays(10) })] })
    const rows = w.findAll('[data-test=grant]')
    expect(rows[0].text()).toContain('<b>x</b>')
    expect(rows[0].find('b').exists()).toBe(false)
    expect(rows[0].text()).toContain('Jamais')
    expect(rows[0].text()).not.toContain('Bientôt terminé')
    expect(rows[1].text()).toContain('Bientôt terminé')
  })

  it('says what is missing before Claude can be connected', async () => {
    expect((await render()).find('[data-test=access-missing]').exists()).toBe(false)

    const mfa = (await render({ has_mfa: false })).get('[data-test=access-missing]')
    expect(mfa.text()).toContain('double authentification')
    expect(mfa.getComponent(RouterLinkStub).props('to')).toBe('/account')

    const viewer = (await render({ can_authorize: false })).get('[data-test=access-missing]')
    expect(viewer.text()).toContain("n'a pas le droit")
    expect(viewer.findComponent(RouterLinkStub).exists()).toBe(false)

    const admin = (await render({ can_authorize: false }, 'admin')).get('[data-test=access-missing]')
    expect(admin.getComponent(RouterLinkStub).props('to')).toBe('/users')
  })

  it('gives no address while the access is turned off', async () => {
    const w = await render({ enabled: false })
    expect(w.text()).toContain("n'est pas activé")
    expect(w.find('[data-test=connector-url]').exists()).toBe(false)
  })

  it('says "copied" only when the address was copied', async () => {
    const writeText = vi.fn().mockRejectedValueOnce(new Error('denied')).mockResolvedValueOnce(undefined)
    vi.stubGlobal('navigator', { clipboard: { writeText } })
    const w = await render()
    const button = w.get('.connector-url button')
    await button.trigger('click')
    await flushPromises()
    expect(button.text()).toBe('Copier')
    await button.trigger('click')
    await flushPromises()
    expect(button.text()).toBe('Copié')
    expect(writeText).toHaveBeenLastCalledWith('https://ss.example.org/mcp')
  })

  it('shows the error when the list cannot be read', async () => {
    api.getClaudeAccess.mockRejectedValue(new Error('panne'))
    const w = mount(ClaudeAccessView, { global: { stubs: { RouterLink: RouterLinkStub } } })
    await flushPromises()
    expect(w.get('[role=alert]').text()).toBe('panne')
    expect(w.text()).not.toContain("Claude n'a accès à rien")
  })
})
