import { describe, it, expect, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { setLocale } from '../../i18n'
import TrafficWorldMap from './TrafficWorldMap.vue'

describe('TrafficWorldMap', () => {
  it('names a country in the reader’s language and drops its tooltip on scroll', async () => {
    setLocale('fr')
    const wrapper = mount(TrafficWorldMap, {
      props: { countryDistribution: [{ country: 'China', country_code: 'CN', hits: 7 }] },
      attachTo: document.body,
    })
    await vi.waitFor(() => expect(wrapper.find('path[aria-label^="Chine:"]').exists()).toBe(true))
    await wrapper.find('path[aria-label^="Chine:"]').trigger('mouseenter')
    expect(wrapper.find('[data-test="map-tooltip"]').text()).toContain('Chine')

    window.dispatchEvent(new Event('scroll'))
    await wrapper.vm.$nextTick()
    expect(wrapper.find('[data-test="map-tooltip"]').exists()).toBe(false)
    wrapper.unmount()
  })
})
