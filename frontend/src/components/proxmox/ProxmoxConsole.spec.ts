import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { setLocale } from '../../i18n'
import { stubTouchScreen } from '../../test/touchScreen'

const { openMock, closeMock, resizeMock, sendInputMock } = vi.hoisted(() => ({
  openMock: vi.fn(),
  closeMock: vi.fn(),
  resizeMock: vi.fn(),
  sendInputMock: vi.fn(),
}))

// status/errorMessage must be real Vue refs (not plain { value } objects)
// for `<script setup>`'s template auto-unwrap to see them as refs, matching
// how the real composable returns them. vi.importActual (rather than a
// top-level `import { ref } from 'vue'`) avoids referencing an outer binding
// from inside the factory, which vi.mock forbids (it's hoisted above
// this file's own imports). useProxmoxConsole always returns the same
// closed-over refs, so calling it once below yields a shared handle the
// tests can drive directly.
vi.mock('../../composables/useProxmoxConsole', async () => {
  const { ref } = await vi.importActual<typeof import('vue')>('vue')
  const status = ref('idle')
  const errorMessage = ref('')
  return {
    useProxmoxConsole: () => ({
      status,
      errorMessage,
      open: openMock,
      sendInput: sendInputMock,
      resize: resizeMock,
      close: closeMock,
    }),
  }
})

import { useProxmoxConsole } from '../../composables/useProxmoxConsole'

const { status: statusRef, errorMessage: errorRef } = useProxmoxConsole()

const { pasteMock, selectionMock, bufferLines } = vi.hoisted(() => ({
  pasteMock: vi.fn(),
  selectionMock: vi.fn(() => ''),
  bufferLines: [] as { text: string; isWrapped: boolean }[],
}))

const { termOpenMock, termDisposeMock, termFocusMock, fitMock, keyHandlerMock, hasSelectionMock } = vi.hoisted(() => ({
  keyHandlerMock: vi.fn(),
  hasSelectionMock: vi.fn(() => false),
  termOpenMock: vi.fn(),
  termDisposeMock: vi.fn(),
  termFocusMock: vi.fn(),
  fitMock: vi.fn(),
}))

vi.mock('@xterm/xterm', () => ({
  Terminal: vi.fn().mockImplementation(function TerminalMock() {
    return {
      open: termOpenMock,
      dispose: termDisposeMock,
      focus: termFocusMock,
      loadAddon: vi.fn(),
      attachCustomKeyEventHandler: keyHandlerMock,
      hasSelection: hasSelectionMock,
      getSelection: selectionMock,
      paste: pasteMock,
      buffer: {
        active: {
          viewportY: 1,
          getLine: (row: number) => {
            const line = bufferLines[row]
            return line && { isWrapped: line.isWrapped, translateToString: () => line.text }
          },
        },
      },
      cols: 80,
      rows: 24,
    }
  }),
}))

vi.mock('@xterm/addon-fit', () => ({
  FitAddon: vi.fn().mockImplementation(function FitAddonMock() {
    return { fit: fitMock }
  }),
}))

import ProxmoxConsole from './ProxmoxConsole.vue'
import { useGlobalToast } from '../../composables/useGlobalToast'

class FakeResizeObserver {
  observe(): void {}
  disconnect(): void {}
}

describe('ProxmoxConsole', () => {
  beforeEach(() => {
    stubTouchScreen()
    vi.clearAllMocks()
    setLocale('fr')
    statusRef.value = 'idle'
    errorRef.value = ''
    vi.stubGlobal('ResizeObserver', FakeResizeObserver)
    // fit() is deferred to requestAnimationFrame so a ResizeObserver
    // notification never does layout work synchronously inside its own
    // callback (the fix for the "ResizeObserver loop completed with
    // undelivered notifications" crash) — run it synchronously in tests.
    vi.stubGlobal('requestAnimationFrame', (cb: FrameRequestCallback): number => {
      cb(0)
      return 0
    })
    // happy-dom does no real layout (offsetWidth/offsetHeight are always 0),
    // but the component intentionally skips fit() on a zero-size container
    // (fitting a hidden panel produces meaningless cols/rows) — stub a
    // real-looking size so that guard doesn't mask fit() being called.
    Object.defineProperty(HTMLElement.prototype, 'offsetWidth', { configurable: true, value: 800 })
    Object.defineProperty(HTMLElement.prototype, 'offsetHeight', { configurable: true, value: 400 })
  })

  it('does not construct a Terminal while hidden', () => {
    mount(ProxmoxConsole, { props: { guestId: 'g1', guestName: 'web1', show: false } })
    expect(termOpenMock).not.toHaveBeenCalled()
    expect(openMock).not.toHaveBeenCalled()
  })

  it('mounts the terminal and opens the console session once shown', async () => {
    const wrapper = mount(ProxmoxConsole, { props: { guestId: 'g1', guestName: 'web1', show: true } })
    await flushPromises()

    expect(termOpenMock).toHaveBeenCalledTimes(1)
    expect(fitMock).toHaveBeenCalled()
    expect(openMock).toHaveBeenCalledTimes(1)
    expect(openMock.mock.calls[0][0]).toBe('g1')
    wrapper.unmount()
  })

  it('shows a command log without starting the terminal when terminal is false, and closing it leaves the PVE session alone', async () => {
    const wrapper = mount(ProxmoxConsole, {
      props: {
        guestId: 'g1',
        show: true,
        terminal: false,
        logTitle: 'Console Live',
        command: { host_name: 'web1', module: 'apt', action: 'update', status: 'completed', output: 'done' },
      },
    })
    await flushPromises()

    expect(openMock).not.toHaveBeenCalled()
    expect(termOpenMock).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('Console Live')
    expect(wrapper.text()).toContain('done')

    await wrapper.find('button[title="Fermer"]').trigger('click')
    expect(closeMock).not.toHaveBeenCalled()
    expect(wrapper.emitted('close')).toHaveLength(1)
    wrapper.unmount()
  })

  it('a plain show-prop toggle (not the close button) does not close the socket', async () => {
    statusRef.value = 'connected'
    const wrapper = mount(ProxmoxConsole, { props: { guestId: 'g1', guestName: 'web1', show: true } })
    await flushPromises()

    await wrapper.setProps({ show: false })

    expect(closeMock).not.toHaveBeenCalled()
    expect(termDisposeMock).not.toHaveBeenCalled()
  })

  it('re-fits without recreating or reconnecting the terminal when re-shown while still connected', async () => {
    statusRef.value = 'connected'
    const wrapper = mount(ProxmoxConsole, { props: { guestId: 'g1', guestName: 'web1', show: true } })
    await flushPromises()
    fitMock.mockClear()
    openMock.mockClear()

    await wrapper.setProps({ show: false })
    await wrapper.setProps({ show: true })
    await flushPromises()

    expect(termOpenMock).toHaveBeenCalledTimes(1) // still only constructed once
    expect(fitMock).toHaveBeenCalled()
    expect(openMock).not.toHaveBeenCalled() // already connected, no redundant reconnect
  })

  it('reconnects automatically when re-shown while idle/disconnected', async () => {
    const wrapper = mount(ProxmoxConsole, { props: { guestId: 'g1', guestName: 'web1', show: true } })
    await flushPromises()
    openMock.mockClear()

    await wrapper.setProps({ show: false })
    await wrapper.setProps({ show: true })
    await flushPromises()

    expect(openMock).toHaveBeenCalledTimes(1)
  })

  it('hands Ctrl+V and a selected Ctrl+C back to the browser, keeps the rest for the shell', async () => {
    mount(ProxmoxConsole, { props: { guestId: 'g1', guestName: 'web1', show: true } })
    await flushPromises()
    const handler = keyHandlerMock.mock.calls[0][0] as (e: KeyboardEvent) => boolean
    const key = (init: KeyboardEventInit) => new KeyboardEvent('keydown', init)

    expect(handler(key({ key: 'v', ctrlKey: true }))).toBe(false)
    expect(handler(key({ key: 'V', ctrlKey: true, shiftKey: true }))).toBe(false)

    hasSelectionMock.mockReturnValue(false)
    expect(handler(key({ key: 'c', ctrlKey: true }))).toBe(true) // ^C interrupts
    hasSelectionMock.mockReturnValue(true)
    expect(handler(key({ key: 'c', ctrlKey: true }))).toBe(false) // copies

    expect(handler(key({ key: 'a', ctrlKey: true }))).toBe(true)
    expect(handler(new KeyboardEvent('keyup', { key: 'v', ctrlKey: true }))).toBe(true)
    hasSelectionMock.mockReturnValue(false)
  })

  it('disposes the terminal and closes the socket on unmount', async () => {
    const wrapper = mount(ProxmoxConsole, { props: { guestId: 'g1', guestName: 'web1', show: true } })
    await flushPromises()

    wrapper.unmount()

    expect(closeMock).toHaveBeenCalled()
    expect(termDisposeMock).toHaveBeenCalledTimes(1)
  })

  it('closing (X) ends the remote shell, not just hides the panel', async () => {
    const wrapper = mount(ProxmoxConsole, { props: { guestId: 'g1', guestName: 'web1', show: true } })
    await flushPromises()

    await wrapper.find('button[title="Fermer"]').trigger('click')

    expect(wrapper.emitted('close')).toBeTruthy()
    expect(closeMock).toHaveBeenCalled()
  })

  it('shows a "Rouvrir" button and reconnects when the session is disconnected', async () => {
    statusRef.value = 'disconnected'
    const wrapper = mount(ProxmoxConsole, { props: { guestId: 'g1', guestName: 'web1', show: true } })
    await flushPromises()

    const reopen = wrapper.findAll('button').find((b) => b.text() === 'Rouvrir')
    expect(reopen).toBeTruthy()
    await reopen!.trigger('click')

    expect(openMock).toHaveBeenCalledTimes(2) // once on mount, once on reopen
  })

  // --- Mobile touch bar: a soft keyboard has no Ctrl/Esc/Tab/arrows ---

  it('sends the raw control byte for ^C without going through the terminal', async () => {
    statusRef.value = 'connected'
    const wrapper = mount(ProxmoxConsole, { props: { guestId: 'g1', guestName: 'web1', show: true } })
    await flushPromises()

    await wrapper.find('button[title="Interrompre (Ctrl+C)"]').trigger('click')

    expect(sendInputMock).toHaveBeenCalledWith('\u0003')
    // Refocused so the soft keyboard doesn't close after every tap.
    expect(termFocusMock).toHaveBeenCalled()
  })

  it('sends the escape sequences for Échap / Tab / arrows', async () => {
    statusRef.value = 'connected'
    const wrapper = mount(ProxmoxConsole, { props: { guestId: 'g1', guestName: 'web1', show: true } })
    await flushPromises()

    await wrapper.find('button[title="Échap"]').trigger('click')
    await wrapper.find('button[title="Tabulation (complétion)"]').trigger('click')
    await wrapper.find('button[title="Haut (historique)"]').trigger('click')
    await wrapper.find('button[title="Droite"]').trigger('click')

    expect(sendInputMock.mock.calls.map((c) => c[0])).toEqual(['\u001b', '\t', '\u001b[A', '\u001b[C'])
  })

  it('does not refocus the terminal on an arrow tap, unlike Ctrl/^C/Esc/Tab', async () => {
    // Regression test: an arrow is a complete, one-shot action with nothing
    // to follow it. Unlike Ctrl/^C/Esc/Tab (which need the soft keyboard to
    // stay open for the next keystroke), calling term.focus() here used to
    // pop the mobile keyboard up over the touch bar on a phone where it
    // wasn't already open (e.g. right after opening the console), burying
    // the very arrow buttons just tapped.
    statusRef.value = 'connected'
    const wrapper = mount(ProxmoxConsole, { props: { guestId: 'g1', guestName: 'web1', show: true } })
    await flushPromises()
    termFocusMock.mockClear()

    await wrapper.find('button[title="Haut (historique)"]').trigger('click')
    await wrapper.find('button[title="Bas (historique)"]').trigger('click')
    await wrapper.find('button[title="Gauche"]').trigger('click')
    await wrapper.find('button[title="Droite"]').trigger('click')

    expect(termFocusMock).not.toHaveBeenCalled()
  })

  it('the sticky Ctrl key rewrites the next typed character into its control code', async () => {
    statusRef.value = 'connected'
    const wrapper = mount(ProxmoxConsole, { props: { guestId: 'g1', guestName: 'web1', show: true } })
    await flushPromises()

    const transformInput = openMock.mock.calls[0][2].transformInput as (data: string) => string
    expect(transformInput('c')).toBe('c') // not armed yet

    await wrapper.find('button[title^="Touche Ctrl"]').trigger('click')

    expect(transformInput('c')).toBe('\u0003')
    expect(transformInput('c')).toBe('c') // sticky for exactly one keystroke
  })

  it('leaves input with no control form untouched while Ctrl is armed', async () => {
    statusRef.value = 'connected'
    const wrapper = mount(ProxmoxConsole, { props: { guestId: 'g1', guestName: 'web1', show: true } })
    await flushPromises()
    const transformInput = openMock.mock.calls[0][2].transformInput as (data: string) => string

    await wrapper.find('button[title^="Touche Ctrl"]').trigger('click')
    expect(transformInput('ls -la\n')).toBe('ls -la\n') // a paste, not a single key
  })

  it('disables the touch keys while the session is not connected', async () => {
    const wrapper = mount(ProxmoxConsole, { props: { guestId: 'g1', guestName: 'web1', show: true } })
    await flushPromises()

    expect(wrapper.find('button[title="Interrompre (Ctrl+C)"]').attributes('disabled')).toBeDefined()
  })

  it('surfaces the error message from the composable', async () => {
    statusRef.value = 'error'
    errorRef.value = 'console PVE non configurée pour cette connexion'
    const wrapper = mount(ProxmoxConsole, { props: { guestId: 'g1', guestName: 'web1', show: true } })
    await flushPromises()

    expect(wrapper.text()).toContain('console PVE non configurée pour cette connexion')
  })

  it('shows the translated "connecting" and falls back to the raw value for an unrecognized status', async () => {
    statusRef.value = 'connecting'
    const wrapper = mount(ProxmoxConsole, { props: { guestId: 'g1', guestName: 'web1', show: true } })
    await flushPromises()
    expect(wrapper.text()).toContain('Connexion…')

    statusRef.value = 'reconnecting' as never
    await flushPromises()
    expect(wrapper.text()).toContain('reconnecting')
  })

  describe('clipboard buttons', () => {
    const { toasts } = useGlobalToast()

    async function mountConnected() {
      statusRef.value = 'connected'
      const wrapper = mount(ProxmoxConsole, { props: { guestId: 'g1', guestName: 'web1', show: true } })
      await flushPromises()
      toasts.splice(0)
      return wrapper
    }

    async function press(wrapper: Awaited<ReturnType<typeof mountConnected>>, label: string): Promise<void> {
      await wrapper.find(`button[aria-label="${label}"]`).trigger('click')
      await flushPromises()
    }

    it('pastes the clipboard through the terminal', async () => {
      vi.stubGlobal('navigator', { clipboard: { readText: vi.fn().mockResolvedValue('uptime\n') } })
      await press(await mountConnected(), 'Coller')
      expect(pasteMock).toHaveBeenCalledWith('uptime\n')
      expect(toasts).toHaveLength(0)
    })

    it.each([
      ['refused', { readText: vi.fn().mockRejectedValue(new Error('NotAllowedError')) }, 'Collage refusé'],
      ['missing', undefined, 'Presse-papiers indisponible'],
    ])('says why nothing was pasted when the clipboard is %s', async (_label, clipboard, message) => {
      vi.stubGlobal('navigator', { clipboard })
      await press(await mountConnected(), 'Coller')
      expect(pasteMock).not.toHaveBeenCalled()
      expect(toasts.map((toast) => toast.message).join()).toContain(message)
    })

    it('copies the visible lines, a wrapped line kept whole', async () => {
      bufferLines.splice(0, Infinity,
        { text: 'scrolled away', isWrapped: false },
        { text: '$ journal', isWrapped: false },
        { text: 'ctl -u ssh', isWrapped: true },
        { text: 'ok', isWrapped: false },
      )
      const writeText = vi.fn().mockResolvedValue(undefined)
      vi.stubGlobal('navigator', { clipboard: { writeText } })
      await press(await mountConnected(), "Copier l'écran")
      expect(writeText).toHaveBeenCalledWith('$ journalctl -u ssh\nok')
      expect(toasts.map((toast) => toast.message)).toEqual(['Écran copié.'])
    })

    it('does not claim a copy the browser refused', async () => {
      vi.stubGlobal('navigator', { clipboard: { writeText: vi.fn().mockRejectedValue(new Error('no')) } })
      await press(await mountConnected(), "Copier l'écran")
      expect(toasts.map((toast) => toast.message)).toEqual(['Copie refusée par le navigateur.'])
    })
  })
})
