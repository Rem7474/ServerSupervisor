import { describe, it, expect, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import EntityTabShell from './EntityTabShell.vue'

const tabs = [
  { key: 'overview', label: 'Overview' },
  { key: 'logs', label: 'Logs', badges: [{ value: 3 }] },
  { key: 'settings', label: 'Settings', lazy: true },
]

describe('EntityTabShell', () => {
  it('renders WAI-ARIA tablist, tabs, and tabpanels with linked IDs and horizontal scroll classes', () => {
    const wrapper = mount(EntityTabShell, {
      props: { modelValue: 'overview', tabs },
      slots: {
        overview: '<div class="panel-overview">Overview body</div>',
        logs: '<div class="panel-logs">Logs body</div>',
        settings: '<div class="panel-settings">Settings body</div>',
      },
    })

    const tablist = wrapper.find('ul[role="tablist"]')
    expect(tablist.exists()).toBe(true)
    expect(tablist.classes()).toContain('flex-nowrap')
    expect(tablist.classes()).toContain('overflow-x-auto')

    const tabButtons = wrapper.findAll('button[role="tab"]')
    expect(tabButtons).toHaveLength(3)
    expect(tabButtons[0].attributes('aria-selected')).toBe('true')
    expect(tabButtons[0].attributes('tabindex')).toBe('0')
    expect(tabButtons[1].attributes('aria-selected')).toBe('false')
    expect(tabButtons[1].attributes('tabindex')).toBe('-1')

    const panels = wrapper.findAll('[role="tabpanel"]')
    expect(panels).toHaveLength(3)
    expect(tabButtons[0].attributes('aria-controls')).toBe(panels[0].attributes('id'))
    expect(panels[0].attributes('aria-labelledby')).toBe(tabButtons[0].attributes('id'))
    expect(wrapper.find('.panel-settings').exists()).toBe(false)
  })

  it('supports ArrowRight, ArrowLeft, Home, and End keyboard navigation', async () => {
    const wrapper = mount(EntityTabShell, {
      props: { modelValue: 'overview', tabs },
      attachTo: document.body,
    })

    const tabButtons = wrapper.findAll('button[role="tab"]')
    await tabButtons[0].trigger('keydown', { key: 'ArrowRight' })
    expect(wrapper.emitted('update:modelValue')?.[0]).toEqual(['logs'])

    await tabButtons[0].trigger('keydown', { key: 'ArrowLeft' })
    expect(wrapper.emitted('update:modelValue')?.[1]).toEqual(['settings'])

    await tabButtons[1].trigger('keydown', { key: 'End' })
    expect(wrapper.emitted('update:modelValue')?.[2]).toEqual(['settings'])

    await tabButtons[2].trigger('keydown', { key: 'Home' })
    expect(wrapper.emitted('update:modelValue')?.[3]).toEqual(['overview'])

    wrapper.unmount()
  })

  it('keeps the active tab in sight while the tabs load, until the reader moves the strip', async () => {
    let right = 80
    const rect = vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      return { right: this.tagName === 'UL' ? 300 : right } as DOMRect
    })
    const wrapper = mount(EntityTabShell, { props: { modelValue: 'settings', tabs } })
    const strip = wrapper.find('ul')
    expect(strip.element.scrollLeft).toBe(0)

    right = 500
    await wrapper.setProps({ tabs: [...tabs] })
    expect(strip.element.scrollLeft).toBe(200)

    await strip.trigger('touchmove')
    await wrapper.setProps({ tabs: [...tabs] })
    expect(strip.element.scrollLeft).toBe(200)
    rect.mockRestore()
  })
})
