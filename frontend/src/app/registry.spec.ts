import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { computed, defineComponent, h, ref } from 'vue'
import { beforeEach, expect, it, vi } from 'vitest'
import { defineModule } from '../shared/module'
import { signIn } from '../shared/auth/testing'

const hostHasContent = vi.hoisted(() => vi.fn<(hostId: string) => Promise<boolean>>(async () => false))

// A module nothing in the application knows about.
vi.mock('./manifests', () => {
  const icon = { render: () => null }
  const page = { template: '<p>trial page</p>' }
  return {
    manifests: [defineModule({
      id: 'trial',
      routes: [{ path: '/trial/:id', name: 'Trial', component: page, meta: { requiresAuth: true } }],
      nav: [
        { section: 'fleet', label: 'Trial entry', to: '/trial/1', icon, order: 15 },
        { section: 'fleet', label: 'Reserved entry', to: '/trial/2', icon, order: 16, action: 'users.manage' },
      ],
      hostTabs: [{
        key: 'trial', label: 'Trial tab', order: 25,
        component: async () => ({ default: defineComponent({ props: { hostId: { type: String, required: true } }, setup: (p) => () => h('p', `trial of ${p.hostId}`) }) }),
      }, {
        key: 'quiet', label: 'Quiet tab', order: 95,
        component: async () => ({ default: defineComponent({ render: () => h('p') }) }),
        hasContent: (hostId: string) => hostHasContent(hostId),
        capability: { descriptionKey: 'Quiet description', hintKey: 'Quiet hint' },
      }],
      settingsSections: [
        { tab: 'integrations', order: 15, component: async () => ({ default: defineComponent({ render: () => h('p', 'trial card') }) }) },
        { tab: 'integrations', order: 16, action: 'users.manage', component: async () => ({ default: defineComponent({ render: () => h('p', 'reserved card') }) }) },
      ],
      accountSections: [
        { tab: 'apiKeys', order: 20, component: async () => ({ default: defineComponent({ render: () => h('p', 'trial account card') }) }) },
      ],
      search: { label: 'Trial results', items: async () => [{ key: 'a', label: 'Alpha', sublabel: '', icon, to: '/trial/a', keywords: ['needle'] }] },
    })],
  }
})
vi.mock('../api', () => ({ default: new Proxy({}, {
  get: (_, name) => () => (name === 'getProfile' ? Promise.reject(new Error('offline')) : Promise.resolve({ data: [] })),
}) }))

import { visibleNavSections } from '../config/navigation'
import { useCommandPalette, paletteGroupLabel } from '../composables/useCommandPalette'
import { useHostTabs } from '../composables/useHostTabs'
import { useModuleCapabilities, useModuleHostTabs } from '../composables/useModuleHostTabs'
import router from '../router'
import AccountView from '../views/AccountView.vue'
import SettingsView from '../views/SettingsView.vue'
import { moduleHostTabs } from './registry'

beforeEach(() => {
  setActivePinia(createPinia())
  signIn('viewer')
})

it('opens the pages of a module, for signed-in accounts', async () => {
  await router.push('/trial/7')
  expect(router.currentRoute.value.name).toBe('Trial')
})

it('places its menu entries among the others and hides those not granted', () => {
  const fleet = visibleNavSections((action) => action !== 'users.manage', (key) => key).find((s) => s.key === 'fleet')
  const labels = fleet!.items.map((i) => i.label)
  expect(labels[1]).toBe('Trial entry')
  expect(labels).not.toContain('Reserved entry')
})

function hostTabs(hostId: string, openTab = ref('overview')) {
  let tabs!: ReturnType<typeof useHostTabs>
  mount({
    setup() {
      const none = ref([])
      const zero = ref(0)
      tabs = useHostTabs({ moduleTabs: useModuleHostTabs(hostId), openTab, aptStatus: ref(null), containers: none, hostActiveIncidents: none, exposureDomainCount: zero, customTasksCount: zero, tasksCount: zero })
      return () => null
    },
  })
  return computed(() => tabs.value.map((x) => x.key))
}

it('lists a tab of a module only for a host that has something to show there', async () => {
  hostHasContent.mockImplementation(async (hostId) => hostId === 'full')
  const full = hostTabs('full')
  const empty = hostTabs('empty')
  await flushPromises()
  expect(full.value).toContain('quiet')
  expect(empty.value).not.toContain('quiet')
})

it('lists an empty tab while the address asks for it', async () => {
  hostHasContent.mockResolvedValue(false)
  const openTab = ref('quiet')
  const keys = hostTabs('asked', openTab)
  await flushPromises()
  expect(keys.value).toContain('quiet')
  openTab.value = 'overview'
  expect(keys.value).not.toContain('quiet')
})

it('keeps a tab whose content could not be checked', async () => {
  hostHasContent.mockRejectedValue(new Error('offline'))
  const keys = hostTabs('unreachable')
  await flushPromises()
  expect(keys.value).toContain('quiet')
})

it('tells the Capabilities tab whether the host uses it', async () => {
  hostHasContent.mockImplementation(async (hostId) => hostId === 'used')
  const rows: Record<string, ReturnType<typeof useModuleCapabilities>> = {}
  mount({
    setup() {
      for (const id of ['used', 'unused']) rows[id] = useModuleCapabilities(useModuleHostTabs(id))
      return () => null
    },
  })
  expect(rows.used!.value).toEqual([])
  await flushPromises()
  expect(rows.used!.value).toEqual([expect.objectContaining({ key: 'quiet', status: 'enabled', tabTarget: 'quiet' })])
  expect(rows.unused!.value[0]).toMatchObject({ status: 'disabled', hintKey: 'Quiet hint' })
})

it('places its tab in the host page and gives it the host', async () => {
  const keys = hostTabs('h1')
  expect(keys.value.slice(0, 4)).toEqual(['overview', 'metrics', 'trial', 'services'])
  const w = mount({ render: () => h('div', h(moduleHostTabs[0]!.component, { hostId: 'h1' })) })
  await flushPromises()
  expect(w.text()).toBe('trial of h1')
})

it('places its card in the settings while its tab is open, for the accounts it is granted to', async () => {
  signIn('viewer')
  await router.push('/trial/7')
  const card = { template: '<p>own card</p>' }
  const empty = { template: '<i />' }
  const w = mount(SettingsView, { global: { plugins: [router], stubs: {
    SettingsProxmoxCard: card, SettingsNPMCard: card, SettingsRegistryCredentialsCard: card,
    SettingsSystemInfoCard: empty, SettingsDatabaseCard: empty, SettingsSmtpCard: empty, SettingsNotificationsCard: empty,
    SettingsChatWebhooksCard: empty, SettingsHostGroupsCard: empty, SettingsLogsCard: empty, SettingsRetentionCard: empty,
    SettingsThreatDetectionCard: empty, SettingsAdvancedConfigCard: empty, SettingsMaintenanceCard: empty,
  } } })
  expect(w.text()).not.toContain('trial card')
  await w.findAll('.list-group-item')[2]!.trigger('click')
  await flushPromises()
  expect(w.text()).toMatch(/own card\s*trial card\s*own card\s*own card/)
  expect(w.text()).not.toContain('reserved card')
})

it('places its card in the account page, after the API keys', async () => {
  await router.push('/trial/7')
  const w = mount(AccountView, { global: { plugins: [router], stubs: { AccountApiKeysPanel: { template: '<p>keys card</p>' }, AccountSecurityPanel: true } } })
  expect(w.text()).not.toContain('trial account card')
  await w.findAll('.nav-link').slice(-1)[0]!.trigger('click')
  await flushPromises()
  expect(w.text()).toMatch(/keys card\s*trial account card/)
})

it('finds its items under its own heading', async () => {
  let palette!: ReturnType<typeof useCommandPalette>
  mount({ setup: () => { palette = useCommandPalette(); return () => null } }, { global: { plugins: [router] } })
  palette.open()
  await flushPromises()
  palette.query.value = 'needle'
  const found = palette.results.value
  expect(found.map((r) => [r.label, r.to, paletteGroupLabel(r)])).toEqual([['Alpha', '/trial/a', 'Trial results']])
})
