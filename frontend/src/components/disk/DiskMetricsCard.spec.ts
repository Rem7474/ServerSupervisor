import { describe, it, expect, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { setLocale } from '../../i18n'
import DiskMetricsCard from './DiskMetricsCard.vue'
import type { DiskMetric } from '../../composables/useDiskMetrics'

const sampleMetrics: DiskMetric[] = [
  {
    mount_point: '/var',
    filesystem: '/dev/sda2',
    size_gb: 100,
    used_gb: 80,
    used_percent: 80,
    inodes_total: 1000,
    inodes_used: 500,
    inodes_percent: 50,
  },
  {
    mount_point: '/',
    filesystem: '/dev/sda1',
    size_gb: 50,
    used_gb: 10,
    used_percent: 20,
    inodes_total: 1000,
    inodes_used: 100,
    inodes_percent: 10,
  },
]

describe('DiskMetricsCard', () => {
  beforeEach(() => setLocale('fr'))

  it('renders disk usage rows and sorts by mount point, usage, space, and inodes', async () => {
    const wrapper = mount(DiskMetricsCard, {
      props: { hostId: 'h1', initialMetrics: sampleMetrics },
    })
    expect(wrapper.findAll('tbody tr')[0].text()).toContain('/dev/sda1')

    const headers = wrapper.findAll('thead th button')
    expect(headers).toHaveLength(4)
    for (const btn of headers) {
      await btn.trigger('click')
    }
    // Sort by used_percent desc -> /var (80%) before / (20%)
    await headers[2].trigger('click')
    await headers[2].trigger('click')
    expect(wrapper.findAll('tbody tr')[0].text()).toContain('/var')
  })

  it('keeps inode usage off the phone card unless it is high', () => {
    const wrapper = mount(DiskMetricsCard, {
      props: {
        hostId: 'h1',
        initialMetrics: [sampleMetrics[1], { ...sampleMetrics[0], inodes_percent: 92 }],
      },
    })
    const inodes = wrapper.findAll('tbody tr').map(row => row.find('td[data-label="Inodes"]').classes())
    expect(inodes[0]).toContain('d-none')
    expect(inodes[1]).not.toContain('d-none')
  })
})
