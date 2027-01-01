import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { computed, defineComponent, nextTick, ref } from 'vue'
import { usePagination } from '../../composables/usePagination'
import { setLocale } from '../../i18n'
import ListFooter from './ListFooter.vue'
import { onPhone } from './testing'

let reachEnd: (() => void) | undefined

const List = defineComponent({
  components: { ListFooter },
  props: { size: { type: Number, default: 60 }, manual: Boolean, all: Boolean, note: { type: String, default: undefined } },
  setup(props) {
    const search = ref('')
    const items = computed(() => Array.from({ length: props.size }, (_, i) => i + 1))
    return { search, ...usePagination({ items, pageSize: 25, resetOn: [search], allFromTablet: props.all }) }
  },
  template: `<div><i v-for="n in pagedItems" :key="n">{{ n }}</i>
    <ListFooter v-bind="footer" :manual="manual" :note="note" @select="setPage" @more="nextPage" /></div>`,
})
const rows = (w: ReturnType<typeof mount>) => w.findAll('i').map((i) => Number(i.text()))

beforeEach(() => {
  setLocale('fr')
  reachEnd = undefined
  vi.stubGlobal('IntersectionObserver', class {
    constructor(private cb: (e: { isIntersecting: boolean }[]) => void) {}
    observe() { reachEnd = () => this.cb([{ isIntersecting: true }]) }
    disconnect() { reachEnd = undefined }
  })
})
afterEach(() => { vi.unstubAllGlobals() })

describe('ListFooter', () => {
  it('shows numbered pages from 768 px', async () => {
    const w = mount(List)
    expect(rows(w)).toHaveLength(25)
    expect(w.text()).toContain('1–25 sur 60')
    await w.findAll('.page-link').find((a) => a.text() === '3')!.trigger('click')
    expect(rows(w)).toEqual([51, 52, 53, 54, 55, 56, 57, 58, 59, 60])
    expect(w.text()).toContain('51–60 sur 60')
    expect(w.find('[data-test="list-more"]').exists()).toBe(false)
    expect(reachEnd).toBeUndefined()
  })

  it('adds the next rows on a phone as the end comes near, until the last one', async () => {
    onPhone()
    const w = mount(List)
    await nextTick()
    expect(w.find('.pagination').exists()).toBe(false)
    expect(w.text()).toContain('25 sur 60')
    reachEnd!()
    await nextTick()
    expect(rows(w)).toHaveLength(50)
    reachEnd!()
    await nextTick()
    expect(rows(w)).toHaveLength(60)
    expect(w.text()).toContain('60 sur 60')
    expect(reachEnd).toBeUndefined()
  })

  it('goes back to the start of the list when the search changes', async () => {
    onPhone()
    const w = mount(List)
    await w.get('[data-test="list-more"]').trigger('click')
    expect(rows(w)).toHaveLength(50)
    ;(w.vm as unknown as { search: string }).search = 'x'
    await nextTick()
    expect(rows(w)).toHaveLength(25)
  })

  it('waits for the button when something comes below the list', async () => {
    onPhone()
    const w = mount(List, { props: { manual: true } })
    await nextTick()
    expect(reachEnd).toBeUndefined()
    await w.get('[data-test="list-more"]').trigger('click')
    expect(rows(w)).toHaveLength(50)
  })

  it('keeps a list whole from 768 px on request, and grows it on a phone', () => {
    expect(rows(mount(List, { props: { all: true } }))).toHaveLength(60)
    onPhone()
    expect(rows(mount(List, { props: { all: true } }))).toHaveLength(25)
  })

  it('only grows when asked to, loading on scroll on a phone only', async () => {
    const props = { append: true, shown: 25, total: 60, hasMore: true }
    const wide = mount(ListFooter, { props })
    await nextTick()
    expect(wide.find('.pagination').exists()).toBe(false)
    expect(wide.text()).toContain('25 sur 60')
    expect(reachEnd).toBeUndefined()
    await wide.get('[data-test="list-more"]').trigger('click')
    expect(wide.emitted('more')).toHaveLength(1)

    onPhone()
    const phone = mount(ListFooter, { props })
    await nextTick()
    reachEnd!()
    expect(phone.emitted('more')).toHaveLength(1)
  })

  it('stays away from a short list, but says where a capped one stops', () => {
    expect(mount(List, { props: { size: 10 } }).find('[data-test="list-footer"]').exists()).toBe(false)
    expect(mount(List, { props: { size: 10, note: 'Les 10 dernières' } }).get('[data-test="list-note"]').text()).toBe('Les 10 dernières')
  })
})
