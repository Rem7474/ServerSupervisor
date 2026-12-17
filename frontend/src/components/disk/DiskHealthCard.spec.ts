import { describe, it, expect, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { setLocale } from '../../i18n'
import DiskHealthCard from './DiskHealthCard.vue'
import type { DiskHealth } from '../../composables/useDiskHealth'

const sampleHealth: DiskHealth[] = [
  {
    device: '/dev/sdb',
    model: 'Samsung 980',
    serial_number: 'S2',
    smart_status: 'PASSED',
    temperature: 45,
    power_on_hours: 5000,
    realloc_sectors: 2,
    pending_sectors: 0,
    uncorrectable_sectors: 0,
    power_cycles: 50,
    percentage_used: 15,
  },
  {
    device: '/dev/sda',
    model: 'WD Red',
    serial_number: 'S1',
    smart_status: 'FAILED',
    temperature: 32,
    power_on_hours: 12000,
    realloc_sectors: 20,
    pending_sectors: 1,
    uncorrectable_sectors: 0,
    power_cycles: 10,
    percentage_used: 85,
  },
]

describe('DiskHealthCard', () => {
  beforeEach(() => setLocale('fr'))

  it('renders SMART health rows and sorts by every sortable column', async () => {
    const wrapper = mount(DiskHealthCard, {
      props: { hostId: 'h1', initialHealth: sampleHealth },
    })
    expect(wrapper.findAll('tbody tr')[0].text()).toContain('/dev/sda')

    const headers = wrapper.findAll('thead th button')
    expect(headers).toHaveLength(7)
    for (const btn of headers) {
      await btn.trigger('click')
    }
    // Click temperature (asc: 32 before 45) then toggle (desc: 45 before 32)
    await headers[2].trigger('click')
    expect(wrapper.findAll('tbody tr')[0].text()).toContain('/dev/sda')
    await headers[2].trigger('click')
    expect(wrapper.findAll('tbody tr')[0].text()).toContain('/dev/sdb')
  })
})
