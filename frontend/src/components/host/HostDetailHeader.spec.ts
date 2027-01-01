import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, RouterLinkStub } from '@vue/test-utils'
import { setLocale } from '../../i18n'
import HostDetailHeader from './HostDetailHeader.vue'
import { signIn } from '../../shared/auth/testing'

beforeEach(() => { signIn('admin') })

beforeEach(() => {
  setLocale('fr')
})

function mountHeader(host: Record<string, unknown>) {
  return mount(HostDetailHeader, {
    props: { host, canUpdateAgent: false, agentUpdateLoading: false, isAgentUpToDate: () => true },
    global: { stubs: { RouterLink: RouterLinkStub, RelativeTime: true } },
  })
}

describe('HostDetailHeader — tags', () => {
  it('lists the host tags', () => {
    const wrapper = mountHeader({ id: 'h1', name: 'web-1', status: 'online', tags: ['prod', 'web'] })
    const list = wrapper.find('ul[aria-label="Tags de l\'hôte"]')
    expect(list.findAll('li').map(li => li.text())).toEqual(['prod', 'web'])
  })

  it('renders no tag list for an untagged host', () => {
    const wrapper = mountHeader({ id: 'h1', name: 'web-1', status: 'online', tags: [] })
    expect(wrapper.find('ul').exists()).toBe(false)
  })

  it('shows the Console action button only when hasGuestConsole is true and emits open-console', async () => {
    const withoutConsole = mountHeader({ id: 'h1', name: 'web-1', status: 'online' })
    expect(withoutConsole.text()).not.toContain('Console')

    const withLxc = mount(HostDetailHeader, {
      props: {
        host: { id: 'h1', name: 'web-1', status: 'online' },
        canUpdateAgent: false,
        agentUpdateLoading: false,
        isAgentUpToDate: () => true,
        hasGuestConsole: true,
        hasVncConsole: false,
      },
      global: { stubs: { RouterLink: RouterLinkStub, RelativeTime: true } },
    })
    const consoleBtn = withLxc.findAll('button').find((b) => b.text().includes('Console'))!
    expect(consoleBtn.exists()).toBe(true)
    await consoleBtn.trigger('click')
    expect(withLxc.emitted('open-console')).toHaveLength(1)
  })
})

describe('HostDetailHeader — narrow screen', () => {
  const realMatchMedia = window.matchMedia
  beforeEach(() => {
    window.matchMedia = vi.fn((query: string) => ({ matches: query.includes('max-width'), media: query })) as never
  })
  afterEach(() => { window.matchMedia = realMatchMedia })

  it('keeps delete in a menu that has to be opened first', async () => {
    const wrapper = mountHeader({ id: 'h1', name: 'web-1', status: 'online' })
    expect(wrapper.text()).not.toContain('Supprimer')

    await wrapper.find('button[aria-label="Autres actions"]').trigger('click')
    const remove = wrapper.findAll('[role="menuitem"]').find((b) => b.text() === 'Supprimer')!
    await remove.trigger('click')

    expect(wrapper.emitted('delete')).toHaveLength(1)
    expect(wrapper.find('[role="menu"]').exists()).toBe(false)
  })
})
