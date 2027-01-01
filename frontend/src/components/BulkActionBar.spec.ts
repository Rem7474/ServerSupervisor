import { describe, it, expect, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { setLocale } from '../i18n'
import BulkActionBar from './BulkActionBar.vue'

describe('BulkActionBar', () => {
  beforeEach(() => {
    setLocale('fr')
  })

  it('renders nothing when count is 0', () => {
    const wrapper = mount(BulkActionBar, { props: { count: 0 }, attachTo: document.body })
    expect(document.querySelector('[role="toolbar"]')).toBeNull()
    wrapper.unmount()
  })

  it('renders the translated singular label and aria attributes for one selection', () => {
    const wrapper = mount(BulkActionBar, { props: { count: 1 }, attachTo: document.body })
    const bar = document.querySelector('[role="toolbar"]') as HTMLElement
    expect(bar.textContent).toContain('1 élément sélectionné')
    expect(bar.getAttribute('aria-label')).toBe('Actions groupées — 1 élément sélectionné')
    expect(bar.querySelector('.btn-close')?.getAttribute('aria-label')).toBe('Annuler la sélection')
    wrapper.unmount()
  })

  it('pluralizes the count label for 2+ selections', () => {
    const wrapper = mount(BulkActionBar, { props: { count: 3 }, attachTo: document.body })
    const bar = document.querySelector('[role="toolbar"]') as HTMLElement
    expect(bar.textContent).toContain('3 éléments sélectionnés')
    wrapper.unmount()
  })

  it('counts what the caller says is selected', () => {
    const wrapper = mount(BulkActionBar, { props: { count: 2, label: '2 conteneurs sélectionnés' }, attachTo: document.body })
    const bar = document.querySelector('[role="toolbar"]') as HTMLElement
    expect(bar.textContent).toContain('2 conteneurs sélectionnés')
    expect(bar.getAttribute('aria-label')).toBe('Actions groupées — 2 conteneurs sélectionnés')
    wrapper.unmount()
  })

  it('emits clear when the close button is clicked', async () => {
    const wrapper = mount(BulkActionBar, { props: { count: 1 }, attachTo: document.body })
    const closeBtn = document.querySelector('.btn-close') as HTMLButtonElement
    closeBtn.click()
    await wrapper.vm.$nextTick()
    expect(wrapper.emitted('clear')).toBeTruthy()
    wrapper.unmount()
  })

  it('translates to English when the locale is switched', () => {
    setLocale('en')
    const wrapper = mount(BulkActionBar, { props: { count: 2 }, attachTo: document.body })
    const bar = document.querySelector('[role="toolbar"]') as HTMLElement
    expect(bar.textContent).toContain('2 items selected')
    wrapper.unmount()
  })
})
