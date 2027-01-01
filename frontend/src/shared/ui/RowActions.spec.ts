import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { IconTrash, IconPencil, IconPlayerPlay } from '@tabler/icons-vue'
import { i18n, setLocale } from '../../i18n'
import RowActions, { type RowAction } from './RowActions.vue'

let wrapper: VueWrapper
const onRow = vi.fn()

function render(phone: boolean, actions: RowAction[], collapse = false) {
  vi.stubGlobal('matchMedia', () => ({ matches: phone, addEventListener: vi.fn(), removeEventListener: vi.fn() }))
  wrapper = mount({
    components: { RowActions },
    setup: () => ({ actions, onRow, collapse }),
    template: '<div @click="onRow"><RowActions :actions="actions" name="web" :collapse="collapse" /></div>',
  }, { attachTo: document.body, global: { plugins: [i18n] } })
}
const menu = () => document.body.querySelector('[role="menu"]')
const entries = () => Array.from(menu()?.querySelectorAll<HTMLButtonElement>('[role="menuitem"]') ?? [])

const remove = vi.fn()
const run = vi.fn()
const actions: RowAction[] = [
  { key: 'delete', label: 'Supprimer', icon: IconTrash, tone: 'danger', run: remove },
  { key: 'edit', label: 'Modifier', icon: IconPencil, disabled: true, hint: 'Lecture seule', run: vi.fn() },
  { key: 'run', label: 'Exécuter', icon: IconPlayerPlay, primary: true, run },
]

beforeEach(() => { setLocale('fr'); vi.clearAllMocks() })
afterEach(() => { wrapper.unmount(); vi.unstubAllGlobals() })

describe('RowActions', () => {
  it('is a row of named icon buttons on a wide screen', async () => {
    render(false, actions)
    expect(wrapper.findAll('button').map((b) => b.attributes('aria-label'))).toEqual(['Supprimer', 'Modifier', 'Exécuter'])
    expect(wrapper.findAll('button')[1]!.attributes('title')).toBe('Lecture seule')
    await wrapper.get('[aria-label="Supprimer"]').trigger('click')
    expect(remove).toHaveBeenCalledOnce()
    expect(onRow).not.toHaveBeenCalled()
  })

  it('is one visible action and a menu on a wide screen too with collapse', async () => {
    render(false, actions, true)
    expect(wrapper.findAll('button').map((b) => b.text())).toEqual(['Exécuter', ''])
    await wrapper.get('[aria-label="Actions : web"]').trigger('click')
    expect(entries()).toHaveLength(2)
  })

  it('keeps one action visible on a phone and names the others in a menu, the dangerous one last', async () => {
    render(true, actions)
    await wrapper.findAll('button')[0]!.trigger('click')
    expect(run).toHaveBeenCalledOnce()

    await wrapper.get('[aria-label="Actions : web"]').trigger('click')
    expect(entries().map((e) => e.textContent?.trim())).toEqual(['Modifier Lecture seule', 'Supprimer'])
    expect(entries()[0]!.disabled).toBe(true)
    entries()[1]!.click()
    await wrapper.vm.$nextTick()
    expect(remove).toHaveBeenCalledOnce()
    expect(menu()).toBeNull()
    expect(onRow).not.toHaveBeenCalled()
  })

  it('closes its menu on a click elsewhere, a scroll and Escape', async () => {
    render(true, actions)
    for (const close of [
      () => document.body.click(),
      () => window.dispatchEvent(new Event('scroll')),
      () => document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' })),
    ]) {
      await wrapper.get('[aria-haspopup="menu"]').trigger('click')
      await new Promise((resolve) => setTimeout(resolve))
      expect(menu()).not.toBeNull()
      close()
      await wrapper.vm.$nextTick()
      expect(menu()).toBeNull()
    }
  })

  it('moves through the menu with the arrows, past the disabled entry', async () => {
    const copy = { key: 'copy', label: 'Copier', icon: IconPencil, run: vi.fn() }
    render(true, [copy, ...actions])
    await wrapper.get('[aria-label="Actions : web"]').trigger('click')
    const press = (key: string) => menu()!.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true }))
    entries()[0]!.focus()
    press('ArrowDown')
    expect(document.activeElement?.textContent).toContain('Supprimer')
    press('ArrowDown')
    expect(document.activeElement?.textContent).toContain('Copier')
    press('ArrowUp')
    expect(document.activeElement?.textContent).toContain('Supprimer')
  })
})
