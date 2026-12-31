import { describe, it, expect, afterEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import ToastContainer from './ToastContainer.vue'
import { addToast, removeToast, useGlobalToast } from '../composables/useGlobalToast'

describe('ToastContainer', () => {
  afterEach(() => {
    // useGlobalToast holds module-level (singleton) state shared across the
    // whole app — clear it between tests so one test's toasts don't leak
    // into the next.
    const { toasts } = useGlobalToast()
    for (const t of [...toasts]) removeToast(t.id)
  })

  it('shows the tone with the icon, and dismisses the toast on close', async () => {
    const wrapper = mount(ToastContainer, { attachTo: document.body })
    addToast('Saved successfully', 'success', 0)
    await nextTick()

    const toastEl = document.querySelector('.toast')
    expect(toastEl?.classList.contains('show')).toBe(true)
    expect(toastEl?.getAttribute('aria-atomic')).toBe('true')
    expect(toastEl?.querySelector('svg')?.classList.contains('text-success')).toBe(true)
    expect(document.body.textContent).toContain('Saved successfully')

    ;(document.querySelector('.btn-close') as HTMLButtonElement).click()
    await nextTick()

    expect(document.querySelector('.toast')).toBeNull()
    wrapper.unmount()
  })

  it('colours the icon per toast type', async () => {
    const wrapper = mount(ToastContainer, { attachTo: document.body })
    addToast('warn message', 'warning', 0)
    addToast('err message', 'error', 0)
    addToast('info message', 'info', 0)
    await nextTick()

    const icons = [...document.querySelectorAll('.toast svg')]
    expect(icons.map((i) => [...i.classList].find((c) => c.startsWith('text-')))).toEqual(['text-warning', 'text-danger', 'text-info'])
    wrapper.unmount()
  })
})
