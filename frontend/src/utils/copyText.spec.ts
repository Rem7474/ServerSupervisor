import { describe, it, expect, vi, afterEach, beforeEach } from 'vitest'
import { copyText } from './copyText'
import { useGlobalToast } from '../composables/useGlobalToast'
import { setLocale } from '../i18n'

const { toasts } = useGlobalToast()

beforeEach(() => {
  setLocale('fr')
  toasts.splice(0)
  // A page served over plain http has no clipboard API.
  Object.defineProperty(navigator, 'clipboard', { configurable: true, value: undefined })
})
afterEach(() => { delete (document as { execCommand?: unknown }).execCommand })

describe('copyText without the clipboard API', () => {
  it('copies through a selection', async () => {
    let selected = ''
    document.execCommand = vi.fn(() => {
      selected = (document.body.lastElementChild as HTMLTextAreaElement).value
      return true
    })
    await expect(copyText('ssk_secret')).resolves.toBe(true)
    expect(selected).toBe('ssk_secret')
    expect(document.querySelector('textarea')).toBeNull()
  })

  it('says so when nothing could be copied, and stays quiet for a copy nobody asked for', async () => {
    document.execCommand = vi.fn(() => false)
    await expect(copyText('x', { silent: true })).resolves.toBe(false)
    expect(toasts).toHaveLength(0)

    await expect(copyText('x')).resolves.toBe(false)
    expect(toasts.map((t) => t.message)).toEqual(['Copie impossible : sélectionnez le texte à la main.'])
  })
})
