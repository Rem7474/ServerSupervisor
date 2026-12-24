import { describe, it, expect, beforeEach } from 'vitest'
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
