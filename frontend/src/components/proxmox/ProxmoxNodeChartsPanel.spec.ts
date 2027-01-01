import { describe, it, expect, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { setLocale } from '../../i18n'
import ProxmoxNodeChartsPanel from './ProxmoxNodeChartsPanel.vue'

beforeEach(() => {
  setLocale('fr')
})

describe('ProxmoxNodeChartsPanel', () => {
  it('renders the translated section title and chart titles', () => {
    const wrapper = mount(ProxmoxNodeChartsPanel)
    expect(wrapper.text()).toContain('Historique RRD')
    expect(wrapper.text()).toContain('Réseau')
    expect(wrapper.text()).toContain('Température CPU')
    expect(wrapper.text()).toContain('RPM Ventilateurs')
  })

  it('renders translated timeframe buttons and emits the raw value on click', async () => {
    const wrapper = mount(ProxmoxNodeChartsPanel)
    const weekButton = wrapper.findAll('button').find((b) => b.text() === '7j')
    expect(weekButton).toBeTruthy()
    await weekButton!.trigger('click')
    expect(wrapper.emitted('timeframe-changed')?.[0]).toEqual(['week'])
  })

  it('gives one line per reason for the curves it cannot draw', () => {
    const wrapper = mount(ProxmoxNodeChartsPanel, {
      props: { error: 'Connexion refusée', tempEmptyText: 'Capteur absent', fanEmptyText: 'Capteur absent' },
    })
    const lines = wrapper.findAll('[data-test="missing-charts"]').map((line) => line.text())
    expect(lines).toHaveLength(2)
    expect(lines[0]).toContain('Connexion refusée')
    expect(lines[0]).toContain('Réseau')
    expect(lines[1]).toContain('Température CPU · RPM Ventilateurs')
  })

  it('uses the dedicated translated empty-text for temperature and fan charts', () => {
    const wrapper = mount(ProxmoxNodeChartsPanel)
    expect(wrapper.text()).toContain('Aucune donnée température disponible')
    expect(wrapper.text()).toContain('Aucune donnée ventilateur disponible')
  })

  it('honors an explicit tempEmptyText/fanEmptyText override instead of the translated default', () => {
    const wrapper = mount(ProxmoxNodeChartsPanel, {
      props: { tempEmptyText: 'Capteur absent', fanEmptyText: 'Pas de ventilateur' },
    })
    expect(wrapper.text()).toContain('Capteur absent')
    expect(wrapper.text()).toContain('Pas de ventilateur')
  })
})
