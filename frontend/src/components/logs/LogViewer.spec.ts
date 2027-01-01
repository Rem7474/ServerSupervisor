import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import fr from '../../locales/fr/logs.json'

const api = vi.hoisted(() => ({
  getHostLogs: vi.fn(),
  searchLogs: vi.fn(),
  getLogHits: vi.fn(),
  getHosts: vi.fn(),
}))
vi.mock('../../api', () => ({ default: api }))

const address = vi.hoisted(() => ({ query: {} as Record<string, string>, replace: vi.fn() }))
vi.mock('vue-router', () => {
  const router = { replace: address.replace }
  return { useRoute: () => ({ path: '/logs', query: address.query }), useRouter: () => router }
})

import LogViewer from './LogViewer.vue'

const i18n = createI18n({ legacy: false, locale: 'fr', messages: { fr: { logs: fr } } })
const lines = [
  { time: '2026-12-14T12:00:01Z', message: 'Failed password for root', fields: { host_id: 'h1', hostname: 'srv1', unit: 'ssh.service', priority: '4' } },
  { time: '2026-12-14T12:00:00Z', message: 'started', fields: { host_id: 'h1', hostname: 'srv1', unit: 'cron.service', priority: '6' } },
]

function mountViewer(props: Record<string, unknown> = {}) {
  return mount(LogViewer, { props, global: { plugins: [i18n], stubs: { EmptyState: { props: ['title', 'description', 'ctaLabel'], emits: ['cta'], template: '<div :data-title="title">{{ title }}<button v-if="ctaLabel" @click="$emit(\'cta\')">{{ ctaLabel }}</button></div>' } } } })
}

beforeEach(() => {
  setActivePinia(createPinia())
  vi.clearAllMocks()
  address.query = {}
  api.getHosts.mockResolvedValue({ data: [] })
  api.getHostLogs.mockResolvedValue({ data: lines })
  api.searchLogs.mockResolvedValue({ data: lines })
  api.getLogHits.mockResolvedValue({ data: [{ time: lines[0].time, count: 2 }, { time: lines[1].time, count: 1 }] })
})

describe('LogViewer', () => {
  it('renders lines with a level badge and hides the host column on a host page', async () => {
    const w = mountViewer({ hostId: 'h1' })
    await flushPromises()
    const rows = w.findAll('[data-test="log-row"]')
    expect(rows).toHaveLength(2)
    expect(rows[0].text()).toContain('Failed password for root')
    expect(rows[0].find('.badge').classes().join(' ')).toContain('warning')
    expect(w.find('[data-test="host-filter"]').exists()).toBe(false)
    expect(w.text()).not.toContain('srv1')
    expect(api.getHostLogs).toHaveBeenCalledWith('h1', expect.objectContaining({ limit: 500 }))
  })

  it('shows the host column and filter on the cross-host page and reloads on a level change', async () => {
    const w = mountViewer()
    await flushPromises()
    expect(w.text()).toContain('srv1')
    await w.get('[data-test="priority-filter"]').setValue('3')
    await flushPromises()
    expect(api.searchLogs).toHaveBeenLastCalledWith(expect.objectContaining({ priority: 3 }))
  })

  it('searches again what the address says, and writes a new search there', async () => {
    address.query = { q: 'root', level: '3', unit: 'ssh.service' }
    const w = mountViewer()
    await flushPromises()
    expect(api.searchLogs).toHaveBeenLastCalledWith(expect.objectContaining({ q: 'root', priority: 3, unit: 'ssh.service' }))

    await w.get('[data-test="q-filter"]').setValue('sudo')
    await w.get('form').trigger('submit')
    expect(address.replace).toHaveBeenLastCalledWith(expect.objectContaining({ query: expect.objectContaining({ q: 'sudo' }) }))
  })

  it('unfolds a cut message on tap, with its full date', async () => {
    const long = `${'a'.repeat(200)} end`
    api.getHostLogs.mockResolvedValue({ data: [lines[0], { ...lines[1], message: long }] })
    const w = mountViewer({ hostId: 'h1' })
    await flushPromises()
    const time = () => w.findAll('[data-test="log-time-short"]')[1].text()
    const message = w.findAll('[data-test="log-message"]')[1]
    expect(time()).not.toContain('/')
    expect(message.text()).toBe(`${'a'.repeat(160)}…`)
    await message.trigger('click')
    expect(message.attributes('aria-expanded')).toBe('true')
    expect(message.text()).toBe(long)
    expect(time()).toContain('/')
    await message.trigger('click')
    expect(message.text()).not.toBe(long)
  })

  it('draws one bar per histogram bucket', async () => {
    const w = mountViewer({ hostId: 'h1' })
    await flushPromises()
    expect(w.get('[data-test="hits"]').findAll('div')).toHaveLength(2)
  })

  it('writes the total under the bars, which a finger cannot hover', async () => {
    const w = mountViewer({ hostId: 'h1' })
    await flushPromises()
    const total = w.get('[data-test="hits"]').findAll('div').length
    expect(total).toBeGreaterThan(0)
    expect(w.get('[data-test="hits-scale"]').findAll('span')).toHaveLength(3)
  })

  it('explains how to enable logs when the server answers 404', async () => {
    api.searchLogs.mockRejectedValue({ response: { status: 404 } })
    const w = mountViewer()
    await flushPromises()
    expect(w.find('[data-test="logs-disabled"]').exists()).toBe(true)
    expect(w.find('[data-test="log-row"]').exists()).toBe(false)
  })

  it('shows an empty state when nothing matches', async () => {
    api.searchLogs.mockResolvedValue({ data: [] })
    api.getLogHits.mockResolvedValue({ data: [] })
    const w = mountViewer()
    await flushPromises()
    expect(w.find('[data-test="no-logs"]').exists()).toBe(true)
  })
})

describe('LogViewer — timeline shortcut', () => {
  const shortcut = (w: ReturnType<typeof mountViewer>) => w.findAll('button').find((b) => b.text() === 'Voir la chronologie')

  it('offers the timeline on a host page with no line, and not beside lines', async () => {
    const full = mountViewer({ hostId: 'h1' })
    await flushPromises()
    expect(shortcut(full)).toBeUndefined()

    api.getHostLogs.mockResolvedValue({ data: [] })
    const empty = mountViewer({ hostId: 'h1' })
    await flushPromises()
    await shortcut(empty)!.trigger('click')
    expect(empty.emitted('open-timeline')).toHaveLength(1)
  })

  it('offers the timeline when centralized logs are off', async () => {
    api.getHostLogs.mockRejectedValue({ response: { status: 404, headers: { 'x-logs-disabled': '1' } } })
    const w = mountViewer({ hostId: 'h1' })
    await flushPromises()
    expect(w.find('[data-title]').attributes('data-title')).toBe('Les logs centralisés ne sont pas activés')
    expect(shortcut(w)).toBeDefined()
  })

  it('offers no shortcut on the cross-host page', async () => {
    api.searchLogs.mockResolvedValue({ data: [] })
    const w = mountViewer()
    await flushPromises()
    expect(w.text()).toContain('Aucune ligne')
    expect(shortcut(w)).toBeUndefined()
  })

  it('says which lines are left out when the search is capped', async () => {
    api.getHostLogs.mockResolvedValue({ data: Array.from({ length: 500 }, () => lines[0]) })
    const w = mountViewer({ hostId: 'h1' })
    await flushPromises()
    expect(w.get('[data-test="list-note"]').text()).toContain('500 lignes les plus récentes')
  })
})
