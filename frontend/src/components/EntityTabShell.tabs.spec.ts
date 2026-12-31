import { describe, it, expect, afterEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import EntityTabShell from './EntityTabShell.vue'
import { i18n, setLocale } from '../i18n'

const tabs = [{ key: 'a', label: 'Métriques' }, { key: 'b', label: 'Capacités', badges: [{ value: 3 }] }]

function widths(scroll: number, client: number) {
  Object.defineProperty(HTMLUListElement.prototype, 'scrollWidth', { configurable: true, value: scroll })
  Object.defineProperty(HTMLUListElement.prototype, 'clientWidth', { configurable: true, value: client })
}

async function mountShell() {
  setLocale('fr')
  const wrapper = mount(EntityTabShell, { props: { modelValue: 'a', tabs }, global: { plugins: [i18n] } })
  await nextTick()
  return wrapper
}

describe('EntityTabShell — a strip wider than the screen', () => {
  afterEach(() => {
    delete (HTMLUListElement.prototype as { scrollWidth?: number }).scrollWidth
    delete (HTMLUListElement.prototype as { clientWidth?: number }).clientWidth
  })

  it('offers no list when every tab is in view', async () => {
    widths(300, 374)
    expect((await mountShell()).find('[aria-label="Tous les onglets"]').exists()).toBe(false)
  })

  it('fades the edge and opens the list of all tabs, which selects one', async () => {
    widths(900, 374)
    const wrapper = await mountShell()
    expect(wrapper.find('ul').classes()).toContain('has-more')

    await wrapper.find('[aria-label="Tous les onglets"]').trigger('click')
    const items = wrapper.findAll('[role="menuitem"]')
    expect(items.map((i) => i.text())).toEqual(['Métriques', 'Capacités3'])

    await items[1].trigger('click')
    expect(wrapper.emitted('update:modelValue')).toEqual([['b']])
    expect(wrapper.find('[role="menu"]').exists()).toBe(false)
  })
})
