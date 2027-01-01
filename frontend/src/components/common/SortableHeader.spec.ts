import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import SortableHeader from './SortableHeader.vue'

describe('SortableHeader', () => {
  it('renders inactive state with neutral sort icon and aria-pressed="false"', () => {
    const wrapper = mount(SortableHeader, {
      props: { label: 'Nom', active: false, direction: 'asc' },
    })
    const btn = wrapper.find('button')
    expect(btn.attributes('aria-pressed')).toBe('false')
    expect(btn.attributes('aria-label')).toBe('Nom')
    expect(btn.classes()).toContain('table-sort')
    expect(btn.classes()).not.toContain('asc')
    expect(btn.classes()).not.toContain('desc')
  })

  it('renders active asc/desc state with directional sort icon and aria-label', async () => {
    const wrapper = mount(SortableHeader, {
      props: { label: 'Statut', active: true, direction: 'asc' },
    })
    const btn = wrapper.find('button')
    expect(btn.attributes('aria-pressed')).toBe('true')
    expect(btn.attributes('aria-label')).toBe('Statut (ASC)')
    expect(btn.classes()).toContain('asc')
    expect(btn.classes()).not.toContain('desc')

    await wrapper.setProps({ direction: 'desc' })
    expect(btn.attributes('aria-label')).toBe('Statut (DESC)')
    expect(btn.classes()).toContain('desc')
    expect(btn.classes()).not.toContain('asc')
  })

  it('emits toggle when clicked', async () => {
    const wrapper = mount(SortableHeader, {
      props: { label: 'Nom' },
    })
    await wrapper.find('button').trigger('click')
    expect(wrapper.emitted('toggle')).toHaveLength(1)
  })
})
