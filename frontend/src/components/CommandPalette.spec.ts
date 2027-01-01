import { describe, it, expect, beforeEach, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { setLocale } from '../i18n'
import { useAuthStore } from '../stores/auth'
import { useCommandPalette } from '../composables/useCommandPalette'
import CommandPalette from './CommandPalette.vue'

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: vi.fn() }),
}))

function mountPalette() {
  const auth = useAuthStore()
  auth.setAuth({ role: 'admin', username: 'u' } as never, 'admin')
  return mount(CommandPalette)
}

describe('CommandPalette', () => {
  beforeEach(() => {
    setLocale('fr')
    setActivePinia(createPinia())
    // `query` is a module-level singleton shared with useCommandPalette.spec.ts
    // and across mounts in this file — reset it so one test's typed value
    // can't leak into the next mount's initial render.
    let api!: ReturnType<typeof useCommandPalette>
    mount({ setup: () => { api = useCommandPalette(); return () => null } })
    api.query.value = ''
  })

  it('renders the translated search input and shortcut chrome', () => {
    const wrapper = mountPalette()
    expect(wrapper.get('[aria-label]').attributes('aria-label')).toBe('Palette de commande')
    expect(wrapper.get('[data-test="palette-input"]').attributes('placeholder')).toBe(
      'Rechercher une page, un hôte, un conteneur, une sonde, un runbook, un tag…'
    )
    expect(wrapper.get('[data-test="palette-esc"]').text()).toBe('Échap')
  })

  it('groups nav results under a translated group label for an empty query', () => {
    const wrapper = mountPalette()
    expect(wrapper.text()).toContain('Navigation')
  })

  it('shows the no-results hint for a query matching nothing', async () => {
    const wrapper = mountPalette()
    await wrapper.get('[data-test="palette-input"]').setValue('zzz-no-match-zzz')
    expect(wrapper.text()).toContain('Aucun résultat.')
  })

  it('translates chrome to English when the locale is switched', () => {
    setLocale('en')
    const wrapper = mountPalette()
    expect(wrapper.get('[data-test="palette-input"]').attributes('placeholder')).toBe(
      'Search a page, host, container, probe, runbook, tag…'
    )
    expect(wrapper.get('[data-test="palette-esc"]').text()).toBe('Esc')
    expect(wrapper.text()).toContain('Navigation')
  })

  it('exposes ARIA listbox/option semantics, keyboard hints footer, and clears the query via the clear button', async () => {
    const wrapper = mountPalette()
    const input = wrapper.get('[data-test="palette-input"]')
    const listbox = wrapper.get('[role="listbox"]')
    expect(input.attributes('role')).toBe('combobox')
    expect(input.attributes('aria-controls')).toBe(listbox.attributes('id'))
    expect(wrapper.find('[data-test="palette-clear"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="palette-footer"]').text()).toContain('naviguer')

    const options = wrapper.findAll('[role="option"]')
    expect(options.length).toBeGreaterThan(1)
    expect(options[0].attributes('aria-selected')).toBe('true')
    await options[1].trigger('mouseenter')
    expect(options[1].attributes('aria-selected')).toBe('true')

    await input.setValue('docker')
    const clearBtn = wrapper.get('[data-test="palette-clear"]')
    await clearBtn.trigger('click')
    expect((input.element as HTMLInputElement).value).toBe('')
    expect(wrapper.find('[data-test="palette-clear"]').exists()).toBe(false)
  })
})
