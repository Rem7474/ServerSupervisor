import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { setLocale } from '../../i18n'
import DomainDetailsModal from './DomainDetailsModal.vue'

const footer = { currentPage: 1, totalPages: 1, pageSize: 25, shown: 0, total: 0, hasMore: false, loading: false, manual: false }

function mountModal(overrides: Record<string, unknown> = {}) {
  return mount(DomainDetailsModal, {
    props: {
      show: true,
      domain: 'app.example.com',
      loading: false,
      details: {
        hits: 10, bytes: 2048, status_4xx: 1, status_5xx: 0,
        top_paths: [], top_clients: [], requests: [], total: 0,
      },
      period: '24h',
      filters: { status: '', method: '', path: '', ip: '' },
      sortKey: 'time',
      sortDir: 'desc',
      footer,
      hasActiveFilters: false,
      ...overrides,
    },
  })
}

beforeEach(() => {
  setLocale('fr')
})
afterEach(() => { vi.unstubAllGlobals() })

describe('DomainDetailsModal', () => {
  it('renders the translated title, close button and KPI tooltips', () => {
    const wrapper = mountModal()
    expect(wrapper.text()).toContain('Détails domaine:')
    expect(wrapper.text()).toContain('app.example.com')
    expect(wrapper.text()).toContain('Fenêtre de logs détaillée sur 24h')
    expect(wrapper.text()).toContain('Fermer')
    expect(wrapper.find('button[title="Filtrer sur les statuts 4xx"]').exists()).toBe(true)
    expect(wrapper.find('button[title="Filtrer sur les statuts 5xx"]').exists()).toBe(true)
  })

  it('shows the translated empty states for top paths/clients and the requests table', () => {
    const wrapper = mountModal()
    expect(wrapper.text()).toContain('Top chemins')
    expect(wrapper.text()).toContain('Aucun chemin')
    expect(wrapper.text()).toContain('Top IPs clientes')
    expect(wrapper.text()).toContain('Aucune IP')
    expect(wrapper.text()).toContain('Aucune requête disponible')
  })

  it('renders the translated table headers, toolbar options, and pagination label', () => {
    const wrapper = mountModal({ footer: { ...footer, totalPages: 3, shown: 25, total: 42, hasMore: true }, details: { hits: 10, bytes: 0, status_4xx: 0, status_5xx: 0, top_paths: [], top_clients: [], requests: [], total: 42 } })
    for (const label of ['Heure', 'IP', 'Méthode', 'Chemin']) {
      expect(wrapper.text()).toContain(label)
    }
    expect(wrapper.text()).toContain('Tous statuts')
    expect(wrapper.text()).toContain('Toutes méthodes')
    expect(wrapper.text()).toContain('1–25 sur 42')
  })

  it('asks for a page from 768 px, and for the next rows on a phone', async () => {
    const more = { ...footer, totalPages: 3, shown: 25, total: 60, hasMore: true }
    const wide = mountModal({ footer: more })
    await wide.findAll('.page-link').find((a) => a.text() === '2')!.trigger('click')
    expect(wide.emitted('update:page')).toEqual([[2]])

    vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener: vi.fn(), removeEventListener: vi.fn() }))
    const phone = mountModal({ footer: more })
    await phone.get('[data-test="list-more"]').trigger('click')
    expect(phone.emitted('load-more')).toHaveLength(1)
    wide.unmount()
    phone.unmount()
  })

  it('shows a translated "reset" button and active-filter chips with translated aria-labels when filters are active', () => {
    const wrapper = mountModal({ hasActiveFilters: true, filters: { status: '', method: '', path: '/health', ip: '1.2.3.4' } })
    expect(wrapper.text()).toContain('Réinitialiser')
    expect(wrapper.text()).toContain('Filtres actifs :')
    expect(wrapper.find('[aria-label="Retirer le filtre chemin"]').exists()).toBe(true)
    expect(wrapper.find('[aria-label="Retirer le filtre IP"]').exists()).toBe(true)
  })

  it('shows translated block/copy tooltips and B/K badge titles for a client row', () => {
    const wrapper = mountModal({
      details: {
        hits: 1, bytes: 0, status_4xx: 0, status_5xx: 0, top_paths: [], total: 0,
        top_clients: [{ ip: '5.6.7.8', hits: 3, blocked: false, host_id: '' }],
        requests: [{ timestamp: '2026-01-01T00:00:00Z', ip: '5.6.7.8', method: 'GET', path: '/', status: 200, bytes: 100, blocked: true, suspicious: true, host_id: '' }],
      },
    })
    expect(wrapper.find('[title="Copier l\'IP"]').exists()).toBe(true)
    expect(wrapper.find('[title="Hôte introuvable"]').exists()).toBe(true)
    expect(wrapper.find('[title="Bloquée"]').exists()).toBe(true)
    expect(wrapper.find('[title="Suspecte"]').exists()).toBe(true)
  })

  it.each([
    ['', {}, 'Hôte introuvable'],
    ['h1', { '5.6.7.8': 'error' }, 'Erreur — Réessayer'],
    ['h1', {}, 'Bloquer 5.6.7.8 (CrowdSec, 4h)'],
  ])('names the block button for host "%s" and state %o', (hostId, blockState, label) => {
    const wrapper = mountModal({
      blockState,
      details: {
        hits: 1, bytes: 0, status_4xx: 0, status_5xx: 0, top_paths: [], total: 0,
        top_clients: [{ ip: '5.6.7.8', hits: 3, blocked: false, host_id: hostId }],
        requests: [],
      },
    })
    const button = wrapper.find(`button[aria-label="${label}"]`)
    expect(button.exists()).toBe(true)
    expect(button.attributes('title')).toBe(label)
  })

  it('translates to English when the locale is switched', () => {
    setLocale('en')
    const wrapper = mountModal()
    expect(wrapper.text()).toContain('Domain details:')
    expect(wrapper.text()).toContain('Close')
  })

  it('only toggles the sort on a phone when another column or order is picked', async () => {
    vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener: vi.fn(), removeEventListener: vi.fn() }))
    const wrapper = mountModal()
    const choose = async (label: string) => {
      await wrapper.get('[data-test="sort-menu"]').trigger('click')
      Array.from(document.body.querySelectorAll<HTMLButtonElement>('.dropdown-item')).find((e) => e.textContent?.trim() === label)!.click()
      await nextTick()
    }
    await choose('Heure')
    await choose('Ordre décroissant')
    expect(wrapper.emitted('toggle-sort')).toBeUndefined()
    await choose('Ordre croissant')
    await choose('Octets')
    expect(wrapper.emitted('toggle-sort')).toEqual([['time'], ['bytes']])
    wrapper.unmount()
  })
})
