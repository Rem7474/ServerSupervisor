import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import SortableHeader from './SortableHeader.vue'

describe('SortableHeader', () => {
  it('renders inactive state with neutral indicator and aria-pressed="false"', () => {
    const wrapper = mount(SortableHeader, {
      props: { label: 'Nom', active: false, direction: 'asc' },
    })
    const btn = wrapper.find('button')
    expect(btn.attributes('aria-pressed')).toBe('false')
    expect(btn.attributes('aria-label')).toBe('Nom')
    expect(btn.classes()).not.toContain('is-active')
    const indicator = wrapper.find('.ui-sortable-indicator')
    expect(indicator.text()).toBe('↕')
    expect(indicator.attributes('aria-hidden')).toBe('true')
  })

  it('renders active asc/desc state with directional indicator and aria-label', async () => {
    const wrapper = mount(SortableHeader, {
      props: { label: 'Statut', active: true, direction: 'asc' },
    })
    const btn = wrapper.find('button')
    expect(btn.attributes('aria-pressed')).toBe('true')
    expect(btn.attributes('aria-label')).toBe('Statut (ASC)')
    expect(btn.classes()).toContain('is-active')
    expect(wrapper.find('.ui-sortable-indicator').text()).toBe('↑')

    await wrapper.setProps({ direction: 'desc' })
    expect(btn.attributes('aria-label')).toBe('Statut (DESC)')
    expect(wrapper.find('.ui-sortable-indicator').text()).toBe('↓')
  })

  it('emits toggle when clicked', async () => {
    const wrapper = mount(SortableHeader, {
      props: { label: 'Nom' },
    })
    await wrapper.find('button').trigger('click')
    expect(wrapper.emitted('toggle')).toHaveLength(1)
  })
})
