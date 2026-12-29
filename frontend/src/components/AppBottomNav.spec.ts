import { describe, it, expect, vi, afterEach } from 'vitest'
import { mount, RouterLinkStub } from '@vue/test-utils'
import { ref } from 'vue'

const notifications = vi.hoisted(() => ({ list: [] as unknown[] }))
vi.mock('../composables/useNotifications', () => ({
  useNotifications: () => ({ notifications: ref(notifications.list) }),
}))

import AppBottomNav from './AppBottomNav.vue'
import { setLocale } from '../i18n'

const items = (...paths: string[]) => paths.map((to) => ({ to, label: to, icon: { render: () => null } }))

function mountNav(paths: string[]) {
  setLocale('fr')
  return mount(AppBottomNav, {
    props: { items: items(...paths), menuOpen: false, isActive: (to: string) => to === '/alerts' },
    global: { stubs: { RouterLink: RouterLinkStub } },
  })
}

const hrefs = (wrapper: ReturnType<typeof mountNav>) => wrapper.findAllComponents(RouterLinkStub).map((l) => l.props('to'))

describe('AppBottomNav', () => {
  afterEach(() => {
    notifications.list = []
    vi.unstubAllGlobals()
  })

  it('shows the four main pages and marks the current one', () => {
    const wrapper = mountNav(['/', '/alerts', '/proxmox', '/docker', '/apt', '/monitoring'])
    expect(hrefs(wrapper)).toEqual(['/', '/alerts?tab=incidents', '/apt', '/monitoring'])
    expect(wrapper.findAll('[aria-current="page"]')).toHaveLength(1)
  })

  it('replaces an absent entry with Docker, then Proxmox', () => {
    expect(hrefs(mountNav(['/', '/alerts', '/monitoring', '/proxmox', '/docker'])))
      .toEqual(['/', '/alerts?tab=incidents', '/docker', '/monitoring'])
    expect(hrefs(mountNav(['/', '/alerts', '/monitoring', '/proxmox'])))
      .toEqual(['/', '/alerts?tab=incidents', '/proxmox', '/monitoring'])
  })

  it('counts the incidents that are still open', () => {
    notifications.list = [
      { type: 'alert_incident' },
      { type: 'alert_incident', resolved_at: '2026-01-01' },
      { type: 'release_tracker_detection' },
    ]
    expect(mountNav(['/', '/alerts']).find('.app-bottom-nav__badge').text()).toBe('1')
  })

  it('gets out of the way of the on-screen keyboard', () => {
    const viewport = Object.assign(new EventTarget(), { height: window.innerHeight - 300, scale: 1 })
    vi.stubGlobal('visualViewport', viewport)
    expect(mountNav(['/']).find('nav').exists()).toBe(false)
  })
})
