import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import { setLocale } from '../../i18n'
import CountryMapRow from './CountryMapRow.vue'

const stubs = { TrafficWorldMap: { template: '<div class="map-stub" />' } }
const dist = [
  { country: 'France', country_code: 'FR', hits: 12 },
  { country: '', country_code: '', hits: 3 },
  { country: 'Spain', country_code: 'ES', hits: 1 },
]

describe('CountryMapRow', () => {
  it('shows both titles, the count and one row per country with a fallback for unknown ones', () => {
    const w = mount(CountryMapRow, {
      props: { countryDistribution: dist, mapTitle: 'MAP-T', tableTitle: 'TABLE-T' },
      global: { stubs },
    })
    expect(w.text()).toContain('MAP-T')
    expect(w.text()).toContain('TABLE-T')
    expect(w.find('.map-stub').exists()).toBe(true)
    const rows = w.findAll('tbody tr')
    expect(rows).toHaveLength(3)
    expect(rows[0].text()).toContain('France')
    expect(rows[0].text()).toContain('FR')
    expect(rows[0].text()).toContain('12')
    expect(rows[1].text()).toContain('--')
  })

  it('leaves the map out when no request could be located, and names countries in French', () => {
    setLocale('fr')
    const blank = mount(CountryMapRow, {
      props: { countryDistribution: [{ country: '', country_code: '', hits: 3 }], mapTitle: 'MAP-T', tableTitle: 'b' },
      global: { stubs },
    })
    expect(blank.find('.map-stub').exists()).toBe(false)
    expect(blank.text()).not.toContain('MAP-T')

    const w = mount(CountryMapRow, {
      props: { countryDistribution: dist, mapTitle: 'a', tableTitle: 'b' },
      global: { stubs },
    })
    expect(w.findAll('tbody tr')[2].text()).toContain('Espagne')
  })

  it('truncates to the limit', () => {
    const w = mount(CountryMapRow, {
      props: { countryDistribution: dist, mapTitle: 'a', tableTitle: 'b', limit: 2 },
      global: { stubs },
    })
    expect(w.findAll('tbody tr')).toHaveLength(2)
  })

  it('renders an empty state without data', () => {
    const w = mount(CountryMapRow, {
      props: { countryDistribution: [], mapTitle: 'a', tableTitle: 'b' },
      global: { stubs },
    })
    expect(w.findAll('tbody tr')).toHaveLength(1)
    expect(w.find('tbody td').attributes('colspan')).toBe('3')
  })
})
