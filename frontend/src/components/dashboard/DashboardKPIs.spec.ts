import { describe, it, expect, beforeEach } from 'vitest'
import { mount, RouterLinkStub } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { setLocale } from '../../i18n'
import { useHostsStore } from '../../stores/hosts'
import { useDashboardStore } from '../../stores/dashboard'
import DashboardKPIs from './DashboardKPIs.vue'

beforeEach(() => {
  setActivePinia(createPinia())
  setLocale('fr')
  useHostsStore().setHosts([
    { id: 'h1', status: 'online' } as never,
    { id: 'h2', status: 'online' } as never,
    { id: 'h3', status: 'offline' } as never,
  ])
})

describe('DashboardKPIs — hosts card', () => {
  it('shows the online/offline counts in French', () => {
    const wrapper = mount(DashboardKPIs)
    expect(wrapper.text()).toContain('Hôtes')
    expect(wrapper.text()).toContain('2 en ligne')
    expect(wrapper.text()).toContain('1 hors ligne')
  })

  it('translates the same counts in English', () => {
    setLocale('en')
    const wrapper = mount(DashboardKPIs)
    expect(wrapper.text()).toContain('Hosts')
    expect(wrapper.text()).toContain('2 online')
    expect(wrapper.text()).toContain('1 offline')
  })

  it('emits filter-status when clicking online/offline counts and toggles back to all', async () => {
    const wrapper = mount(DashboardKPIs, { props: { activeStatusFilter: 'all' } })
    const buttons = wrapper.findAll('button')
    const offlineBtn = buttons.find((b) => b.text().includes('1 hors ligne'))!
    await offlineBtn.trigger('click')
    expect(wrapper.emitted('filter-status')?.[0]).toEqual(['offline'])

    await wrapper.setProps({ activeStatusFilter: 'offline' })
    await offlineBtn.trigger('click')
    expect(wrapper.emitted('filter-status')?.[1]).toEqual(['all'])
  })
})

describe('DashboardKPIs — updates card', () => {
  it('pluralizes the pending APT/Docker counts correctly', () => {
    useDashboardStore().setAptPending(1)
    useDashboardStore().setVersionComparisons([
      { docker_image: 'a', status: 'update_available' },
      { docker_image: 'b', status: 'update_available' },
    ])
    const wrapper = mount(DashboardKPIs)
    expect(wrapper.text()).toContain('1 paquet APT')
    expect(wrapper.text()).toContain('2 images Docker')
  })

  it('shows "everything up to date" when there is nothing outdated', () => {
    const wrapper = mount(DashboardKPIs)
    expect(wrapper.text()).toContain('Tout est à jour')
  })

  it('shows the critical/high CVE badges and the pluralized affected-host count', () => {
    const wrapper = mount(DashboardKPIs, {
      props: { cveSummary: { critical_count: 3, hosts_with_critical: 2, high_count: 1, hosts_with_high: 1 } },
    })
    expect(wrapper.text()).toContain('CRIT 3')
    expect(wrapper.text()).toContain('2 hôtes')
    expect(wrapper.text()).toContain('HIGH 1')
  })

  it('shows a singular host count for exactly one affected host', () => {
    const wrapper = mount(DashboardKPIs, {
      props: { cveSummary: { critical_count: 1, hosts_with_critical: 1 } },
    })
    expect(wrapper.text()).toContain('1 hôte')
    expect(wrapper.text()).not.toContain('1 hôtes')
  })
})

describe('DashboardKPIs — Proxmox & availability/alerts cards', () => {
  it('shows Proxmox storage (using metricColor thresholds) and attention KPI once Proxmox is configured', async () => {
    useDashboardStore().setProxmoxSummary({
      connection_count: 1, node_count: 3, nodes_down: 1,
      storage_used: 80, storage_total: 100,
    })
    const wrapper = mount(DashboardKPIs, { props: { attentionCount: 2, hasCriticalAttention: true } })
    expect(wrapper.text()).toContain('Proxmox — Stockage')
    expect(wrapper.text()).toContain('80%')
    expect(wrapper.find('.text-warning').exists()).toBe(true)
    expect(wrapper.text()).toContain('Points d\'attention')
    expect(wrapper.text()).toContain('2 points actifs')
    expect(wrapper.text()).not.toContain('Proxmox — Nœuds')

    setLocale('en')
    await wrapper.vm.$nextTick()
    expect(wrapper.text()).toContain('Proxmox — Storage')
    expect(wrapper.text()).toContain('Attention')
    expect(wrapper.text()).toContain('2 active items')
  })

  it('shows Availability ratio and Attention KPI (without duplicating Online/Offline cards) when Proxmox is not configured', () => {
    const wrapper = mount(DashboardKPIs)
    expect(wrapper.text()).not.toContain('Proxmox')
    expect(wrapper.text()).toContain('Disponibilité')
    expect(wrapper.text()).toContain('67%')
    expect(wrapper.text()).toContain('2 / 3 en ligne')
    expect(wrapper.text()).toContain('Aucune alerte')
    expect(wrapper.findAll('.card')).toHaveLength(4)
  })
})

describe('DashboardKPIs — figures without a source', () => {
  it('shows a dash, not 0 %, when no storage size is known', () => {
    useDashboardStore().setProxmoxSummary({ connection_count: 1, node_count: 1, storage_used: 0, storage_total: 0 } as never)
    const wrapper = mount(DashboardKPIs, { global: { stubs: { RouterLink: RouterLinkStub } } })
    expect(wrapper.text()).toContain('—')
    expect(wrapper.text()).not.toContain('0%')
  })

  it('leads from the updates figure to the APT page', () => {
    const wrapper = mount(DashboardKPIs, { global: { stubs: { RouterLink: RouterLinkStub } } })
    expect(wrapper.findComponent(RouterLinkStub).props('to')).toBe('/apt')
  })
})
