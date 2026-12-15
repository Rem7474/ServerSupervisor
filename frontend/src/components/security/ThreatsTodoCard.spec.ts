import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import ThreatsTodoCard from './ThreatsTodoCard.vue'

const ips = [
  { ip: '1.1.1.1', level: 'HIGH', hits: 50 },
  { ip: '2.2.2.2', level: 'CRITICAL', hits: 10 },
  { ip: '3.3.3.3', level: 'CRITICAL', hits: 99, blocked: true },
  { ip: '4.4.4.4', level: 'LOW', hits: 500 },
  { ip: '5.5.5.5', level: 'HIGH', hits: 70, blocked_type: 'ban' },
  { ip: '6.6.6.6', level: 'HIGH', hits: 70 },
]

describe('ThreatsTodoCard', () => {
  it('lists only unblocked high/critical IPs, worst level first then most active', () => {
    const w = mount(ThreatsTodoCard, { props: { ips } })
    const rows = w.findAll('li').map((li) => li.find('.font-monospace').text())
    expect(rows).toEqual(['2.2.2.2', '6.6.6.6', '1.1.1.1'])
    expect(w.find('.card-header .badge').text()).toBe('3')
  })

  it('caps the list at the limit while the badge keeps the full count', () => {
    const w = mount(ThreatsTodoCard, { props: { ips, limit: 1 } })
    expect(w.findAll('li')).toHaveLength(1)
    expect(w.find('.card-header .badge').text()).toBe('3')
  })

  it('emits the IP when the timeline button is clicked', async () => {
    const w = mount(ThreatsTodoCard, { props: { ips } })
    await w.find('li button').trigger('click')
    expect(w.emitted('open-timeline')).toEqual([['2.2.2.2']])
  })

  it('shows the all-clear message when everything risky is blocked', () => {
    const w = mount(ThreatsTodoCard, { props: { ips: [ips[2], ips[3]] } })
    expect(w.findAll('li')).toHaveLength(0)
    expect(w.find('.text-success').exists()).toBe(true)
  })
})
