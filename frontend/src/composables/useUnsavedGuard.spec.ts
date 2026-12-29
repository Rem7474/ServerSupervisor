import { describe, it, expect, vi, beforeEach } from 'vitest'
import { defineComponent, h, ref, nextTick } from 'vue'
import { mount } from '@vue/test-utils'

const confirm = vi.hoisted(() => vi.fn())
vi.mock('./useConfirmDialog', () => ({ useConfirmDialog: () => ({ confirm }) }))

import { useUnsavedGuard } from './useUnsavedGuard'
import { i18n } from '../i18n'

const form = ref({ name: '' })
let guardedClose: (close: () => void) => Promise<void>

const Host = defineComponent({
  setup() {
    const modalRef = ref<HTMLElement | null>(null)
    guardedClose = useUnsavedGuard(modalRef, () => form.value).guardedClose
    return () => h('div', { ref: modalRef }, [h('input')])
  },
})

async function open() {
  const wrapper = mount(Host, { global: { plugins: [i18n] } })
  await nextTick()
  return wrapper
}

describe('useUnsavedGuard', () => {
  beforeEach(() => {
    form.value = { name: '' }
    confirm.mockReset()
  })

  it('closes at once when the person changed nothing, even if the data did', async () => {
    const wrapper = await open()
    form.value.name = 'filled by a late answer'
    await wrapper.find('input').trigger('pointerdown')
    const close = vi.fn()

    await guardedClose(close)

    expect(confirm).not.toHaveBeenCalled()
    expect(close).toHaveBeenCalled()
  })

  it('asks over a change, and stays open unless confirmed', async () => {
    const wrapper = await open()
    await wrapper.find('input').trigger('keydown')
    form.value.name = 'typed'
    const close = vi.fn()

    confirm.mockResolvedValueOnce(false)
    await guardedClose(close)
    expect(close).not.toHaveBeenCalled()

    confirm.mockResolvedValueOnce(true)
    await guardedClose(close)
    expect(close).toHaveBeenCalledTimes(1)
  })
})
