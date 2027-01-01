import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { setLocale } from '../../i18n'
import AlertIncidentList from './AlertIncidentList.vue'
import type { NotificationItem } from '../../types/generated'

beforeEach(() => {
  setLocale('fr')
})

const mountOpts = { global: { stubs: { 'router-link': { props: ['to'], template: '<a :data-to="JSON.stringify(to)"><slot /></a>' } } } }

function incident(overrides: Partial<NotificationItem> = {}): NotificationItem {
  return {
    id: '1',
    type: 'alert',
    host_id: 'h1',
    host_name: 'web-01',
    rule_name: 'CPU high',
    metric: 'cpu',
    severity: 'crit',
    value: 95,
    triggered_at: '2026-01-01T00:00:00Z',
    browser_notify: false,
    ...overrides,
  }
}

describe('AlertIncidentList', () => {
  it('shows the empty state when there are no incidents at all', () => {
    const wrapper = mount(AlertIncidentList, { props: { incidents: [] }, ...mountOpts })
    expect(wrapper.text()).toContain('Aucune notification enregistrée')
  })

  it('shows the no-match empty state with a reset CTA when a filter excludes everything', async () => {
    const wrapper = mount(AlertIncidentList, { props: { incidents: [incident()] }, ...mountOpts })
    await wrapper.find('input[type="text"]').setValue('nonexistent-xyz')
    expect(wrapper.text()).toContain('Aucune notification ne correspond à cette recherche.')
    expect(wrapper.text()).toContain('Réinitialiser')
  })

  it('pluralizes the active-incidents header badge', () => {
    const wrapper = mount(AlertIncidentList, {
      props: { incidents: [incident()], activeIncidentCount: 3 },
      ...mountOpts,
    })
    expect(wrapper.text()).toContain('3 actifs')
  })

  it('renders translated type and status filter labels', () => {
    const wrapper = mount(AlertIncidentList, { props: { incidents: [incident()] }, ...mountOpts })
    expect(wrapper.text()).toContain('Critique')
    expect(wrapper.text()).toContain('Avertissement')
    expect(wrapper.text()).toContain('Tous états')
    expect(wrapper.text()).toContain('En cours')
  })

  it('groups by host and labels ungrouped incidents "Sans hôte"', async () => {
    const wrapper = mount(AlertIncidentList, {
      props: { incidents: [incident({ host_name: '' })] },
      ...mountOpts,
    })
    const groupButton = wrapper.findAll('button').find((b) => b.text().includes('Regrouper par hôte'))
    await groupButton!.trigger('click')
    expect(wrapper.text()).toContain('Sans hôte')
    expect(wrapper.text()).toContain('Vue chronologique')
  })

  it('shows the translated command-status remediation label', () => {
    const wrapper = mount(AlertIncidentList, {
      props: { incidents: [incident({ command_status: 'failed' })] },
      ...mountOpts,
    })
    expect(wrapper.text()).toContain('Remédiation :')
    expect(wrapper.text()).toContain('échouée')
  })

  it('shows the pagination label when there is more than one page', () => {
    const many = Array.from({ length: 55 }, (_, i) => incident({ id: String(i), rule_name: `rule-${i}` }))
    const wrapper = mount(AlertIncidentList, { props: { incidents: many }, ...mountOpts })
    expect(wrapper.text()).toContain('Page 1 / 2')
  })

  it('links a real host incident to its logs ±10 min and skips synthetic sources', () => {
    const real = mount(AlertIncidentList, { props: { incidents: [incident({ triggered_at: '2026-01-01T12:00:00Z' })] }, ...mountOpts })
    const link = real.find('[data-test="incident-logs-link"]')
    expect(JSON.parse(link.attributes('data-to') as string)).toEqual({
      path: '/logs',
      query: { host_id: 'h1', start: '2026-01-01T11:50:00.000Z', end: '2026-01-01T12:10:00.000Z' },
    })
    const synthetic = mount(AlertIncidentList, { props: { incidents: [incident({ host_id: 'proxmox:guest:101' })] }, ...mountOpts })
    expect(synthetic.find('[data-test="incident-logs-link"]').exists()).toBe(false)
  })

  it('shows the correlated-incident icon title', () => {
    const wrapper = mount(AlertIncidentList, {
      props: { incidents: [incident({ correlated_with: 42 })] },
      ...mountOpts,
    })
    // @tabler/icons-vue renders the `title` prop as an SVG <title> child
    // (native tooltip + accessible name), not as a title attribute.
    expect(wrapper.find('svg title').text()).toBe('Corrélé avec l\'incident « hôte hors ligne » — pas de notification séparée')
  })

  it('falls back to the translated unknown-source label when host_name is empty', () => {
    const wrapper = mount(AlertIncidentList, {
      props: { incidents: [incident({ host_name: '' })] },
      ...mountOpts,
    })
    expect(wrapper.text()).toContain('Source inconnue')
  })
})

describe('AlertIncidentList — phone', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('says the current value on a phone only when it moved', () => {
    const note = (o: Partial<NotificationItem>) => {
      const w = mount(AlertIncidentList, { props: { incidents: [incident(o)] }, ...mountOpts })
      const found = w.find('[data-test="value-note"]')
      return found.exists() ? found.text() : ''
    }
    expect(note({ current_value: 95 })).not.toContain('Actuel')
    expect(note({ current_value: 97 })).toContain('97')
    expect(note({ current_value: 97, resolved_at: '2026-01-01T01:00:00Z' })).toBe('')
  })

  it('keeps "acknowledge" on the row and names logs and closing in the menu', async () => {
    vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener: vi.fn(), removeEventListener: vi.fn() }))
    const wrapper = mount(AlertIncidentList, {
      props: { incidents: [incident()], isAdmin: true },
      attachTo: document.body,
      ...mountOpts,
    })
    await wrapper.findAll('tbody button').find((b) => b.text() === 'Acquitter')!.trigger('click')
    expect(wrapper.emitted('acknowledge')).toHaveLength(1)
    await wrapper.get('[data-test="row-actions"]').trigger('click')
    const entries = Array.from(document.body.querySelectorAll('[role="menuitem"]')).map((e) => e.textContent?.trim())
    expect(entries).toEqual(['Logs ±10 min', 'Clôturer manuellement'])
    wrapper.unmount()
  })
})
