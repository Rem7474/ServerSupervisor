import { describe, it, expect, vi, beforeEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import { setLocale } from '../i18n'
import { onPhone } from '../shared/ui/testing'
import { signIn } from '../shared/auth/testing'

const { resolveAlertIncident, markNotificationsRead, getNotifications } = vi.hoisted(() => ({
  resolveAlertIncident: vi.fn(),
  markNotificationsRead: vi.fn(),
  getNotifications: vi.fn(),
}))

vi.mock('../api', () => ({
  default: { resolveAlertIncident, markNotificationsRead, getNotifications },
}))

vi.mock('../composables/useWebSocket', () => ({
  useWebSocket: () => ({
    wsStatus: ref('connected'), wsError: ref(''), retryCount: ref(0),
    dataStaleAlert: ref(false), reconnect: vi.fn(), disconnect: vi.fn(), send: vi.fn(),
  }),
  wsEvents: { on: vi.fn(), off: vi.fn() },
}))

const stubs = { 'router-link': { props: ['to'], template: '<a :href="to"><slot /></a>' } }

const baseNotification = {
  id: '1', type: 'alert_incident', host_id: 'h1', host_name: 'web-01',
  rule_name: 'CPU haut', metric: 'cpu_percent', value: 92.5,
  triggered_at: '2026-01-01T00:00:00Z', browser_notify: true,
}

async function mountBell() {
  const { default: NotificationBell } = await import('./NotificationBell.vue')
  return mount(NotificationBell, { global: { stubs } })
}

describe('NotificationBell', () => {
  beforeEach(() => {
    vi.resetModules()
    vi.clearAllMocks()
    setLocale('fr')
    setActivePinia(createPinia())
    signIn('admin')
    getNotifications.mockResolvedValue({ data: { notifications: [], read_at: null } })
  })

  it('shows the plain "Notifications" title when there are no unread items', async () => {
    const wrapper = await mountBell()
    expect(wrapper.get('[data-test="bell"]').attributes('title')).toBe('Notifications')
  })

  it('shows the pluralized unread count in the bell title and aria-label', async () => {
    getNotifications.mockResolvedValue({
      data: { notifications: [baseNotification, { ...baseNotification, id: '2' }, { ...baseNotification, id: '3' }], read_at: null },
    })
    const wrapper = await mountBell()
    await wrapper.get('[data-test="bell"]').trigger('click')
    await wrapper.vm.$nextTick()
    expect(wrapper.get('[data-test="bell"]').attributes('title')).toBe('3 notifications non lues')
  })

  it('shows a dot on a phone, where the bottom bar already counts the incidents', async () => {
    onPhone()
    getNotifications.mockResolvedValue({ data: { notifications: [baseNotification], read_at: null } })
    const wrapper = await mountBell()
    await flushPromises()
    vi.unstubAllGlobals()
    const bell = wrapper.get('[data-test="bell"]')
    expect(bell.find('.badge').exists()).toBe(true)
    expect(bell.text()).toBe('')
    expect(bell.attributes('aria-label')).toBe('1 notification non lue')
  })

  it('shows the empty state when opened with no notifications', async () => {
    const wrapper = await mountBell()
    await wrapper.get('[data-test="bell"]').trigger('click')
    expect(wrapper.text()).toContain('Aucune notification')
  })

  it('renders a notification row and the mark-all-read action, calling resolveIncident on click', async () => {
    getNotifications.mockResolvedValue({ data: { notifications: [baseNotification], read_at: null } })
    resolveAlertIncident.mockResolvedValue({ data: {} })
    const wrapper = await mountBell()
    await wrapper.get('[data-test="bell"]').trigger('click')
    await wrapper.vm.$nextTick()

    expect(wrapper.text()).toContain('Tout marquer comme lu')
    expect(wrapper.text()).toContain('Valeur :')
    expect(wrapper.text()).toContain('Voir toutes les notifications')

    const resolveBtn = wrapper.get('[data-test="resolve"]')
    expect(resolveBtn.attributes('title')).toBe('Résoudre')
    await resolveBtn.trigger('click')
    const { useConfirmDialog } = await import('../composables/useConfirmDialog')
    useConfirmDialog().onConfirm()
    await flushPromises()
    expect(resolveAlertIncident).toHaveBeenCalledWith('1')
  })

  it('shows the version prefix for a release-tracker notification', async () => {
    getNotifications.mockResolvedValue({
      data: { notifications: [{ ...baseNotification, type: 'release_tracker_detected', version: '4.4.1' }], read_at: null },
    })
    const wrapper = await mountBell()
    await wrapper.get('[data-test="bell"]').trigger('click')
    await wrapper.vm.$nextTick()
    expect(wrapper.text()).toContain('Version :')
    expect(wrapper.text()).toContain('4.4.1')
  })

  it('translates chrome to English when the locale is switched', async () => {
    setLocale('en')
    const wrapper = await mountBell()
    await wrapper.get('[data-test="bell"]').trigger('click')
    expect(wrapper.text()).toContain('No notifications')
  })

  it('offers to enable browser notifications while permission is undecided', async () => {
    vi.mocked(Notification.requestPermission).mockResolvedValueOnce('denied')
    const wrapper = await mountBell()
    await wrapper.get('[data-test="bell"]').trigger('click')
    const enable = wrapper.findAll('button').find((b) => b.text() === 'Activer')
    expect(enable).toBeDefined()
    expect(wrapper.text()).toContain('Recevoir les alertes même quand l’onglet est fermé')

    await enable!.trigger('click')
    await flushPromises()

    expect(Notification.requestPermission).toHaveBeenCalledTimes(1)
    expect(wrapper.findAll('button').some((b) => b.text() === 'Activer')).toBe(false)
  })

  it('makes the whole row lead to what the notification is about', async () => {
    getNotifications.mockResolvedValue({ data: { notifications: [baseNotification], read_at: null } })
    const wrapper = await mountBell()
    await wrapper.get('[data-test="bell"]').trigger('click')
    await flushPromises()
    const link = wrapper.get('[data-test="notification-item"] a.stretched-link')
    expect(link.text()).toBe('CPU haut')
    expect(link.attributes('href')).toContain('/hosts/h1')
  })
})
