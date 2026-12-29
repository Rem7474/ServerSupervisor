<template>
  <CommandLogPanel
    :mode="terminal ? 'custom' : 'log'"
    :show="show"
    :command="command"
    :empty-text="emptyText"
    :clearable="clearable"
    :title="terminal ? t('proxmox.consoleTitle', { name: guestName || guestId }) : logTitle"
    wrapper-class="side-panel side-panel-terminal"
    @close="handleClose"
    @open="$emit('open')"
    @clear="$emit('clear')"
  >
    <template #title-suffix>
      <span
        v-if="terminal"
        :class="statusBadgeClass"
        class="ms-2"
      >{{ statusLabel }}</span>
    </template>
    <template #header-actions>
      <button
        v-if="terminal && status !== 'connecting' && status !== 'connected'"
        type="button"
        class="btn btn-sm btn-ghost-secondary"
        @click="connect"
      >
        {{ t('proxmox.reopenButton') }}
      </button>
    </template>

    <div class="d-flex flex-column flex-fill console-term-body">
      <div
        v-if="status === 'error' && errorMessage"
        class="alert alert-danger m-3 mb-0"
      >
        {{ errorMessage }}
      </div>
      <div
        ref="containerEl"
        class="flex-fill console-term-container"
      />

      <!-- mousedown.prevent on the bar (not click) keeps the focus — and so
           the soft keyboard — on xterm's hidden textarea: a button that
           takes focus dismisses the keyboard on every tap. -->
      <div
        class="console-touch-bar"
        @mousedown.prevent
      >
        <button
          type="button"
          :class="ctrlArmed ? 'btn btn-sm btn-primary' : 'btn btn-sm btn-ghost-secondary'"
          :disabled="!inputEnabled"
          :title="t('proxmox.ctrlKeyTooltip')"
          @click="toggleCtrl"
        >
          Ctrl
        </button>
        <button
          type="button"
          class="btn btn-sm btn-ghost-secondary"
          :disabled="!inputEnabled"
          :title="t('proxmox.interruptTooltip')"
          @click="sendKey('\u0003')"
        >
          ^C
        </button>
        <button
          type="button"
          class="btn btn-sm btn-ghost-secondary"
          :disabled="!inputEnabled"
          :title="t('proxmox.escapeLabel')"
          @click="sendKey('\u001b')"
        >
          {{ t('proxmox.escapeLabel') }}
        </button>
        <button
          type="button"
          class="btn btn-sm btn-ghost-secondary"
          :disabled="!inputEnabled"
          :title="t('proxmox.tabTooltip')"
          @click="sendKey('\t')"
        >
          Tab
        </button>
        <button
          type="button"
          class="btn btn-icon btn-sm btn-ghost-secondary"
          :disabled="!inputEnabled"
          :title="t('proxmox.upArrowTooltip')"
          :aria-label="t('proxmox.upArrowTooltip')"
          @click="sendArrow('\u001b[A')"
        >
          <IconArrowUp
            :size="14"
            class="icon"
          />
        </button>
        <button
          type="button"
          class="btn btn-icon btn-sm btn-ghost-secondary"
          :disabled="!inputEnabled"
          :title="t('proxmox.downArrowTooltip')"
          :aria-label="t('proxmox.downArrowTooltip')"
          @click="sendArrow('\u001b[B')"
        >
          <IconArrowDown
            :size="14"
            class="icon"
          />
        </button>
        <button
          type="button"
          class="btn btn-icon btn-sm btn-ghost-secondary"
          :disabled="!inputEnabled"
          :title="t('proxmox.leftArrowTooltip')"
          :aria-label="t('proxmox.leftArrowTooltip')"
          @click="sendArrow('\u001b[D')"
        >
          <IconArrowLeft
            :size="14"
            class="icon"
          />
        </button>
        <button
          type="button"
          class="btn btn-icon btn-sm btn-ghost-secondary"
          :disabled="!inputEnabled"
          :title="t('proxmox.rightArrowTooltip')"
          :aria-label="t('proxmox.rightArrowTooltip')"
          @click="sendArrow('\u001b[C')"
        >
          <IconArrowRight
            :size="14"
            class="icon"
          />
        </button>
        <button
          type="button"
          class="btn btn-icon btn-sm btn-ghost-secondary"
          :disabled="!inputEnabled"
          :title="t('proxmox.pasteTooltip')"
          :aria-label="t('proxmox.pasteTooltip')"
          @click="pasteClipboard"
        >
          <IconClipboard
            :size="14"
            class="icon"
          />
        </button>
        <button
          type="button"
          class="btn btn-icon btn-sm btn-ghost-secondary"
          :title="t('proxmox.copyScreenTooltip')"
          :aria-label="t('proxmox.copyScreenTooltip')"
          @click="copyScreen"
        >
          <IconCopy
            :size="14"
            class="icon"
          />
        </button>
      </div>
    </div>
  </CommandLogPanel>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconArrowDown, IconArrowLeft, IconArrowRight, IconArrowUp, IconClipboard, IconCopy } from '@tabler/icons-vue'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'
import CommandLogPanel from '../host/CommandLogPanel.vue'
import { useProxmoxConsole } from '../../composables/useProxmoxConsole'
import { useStatusBadge } from '../../composables/useStatusBadge'
import { useModalChrome } from '../../composables/useModalChrome'
import { addToast } from '../../composables/useGlobalToast'
import { attachTerminalTouchScroll } from '../../composables/useTerminalTouchScroll'

// One side panel hosts either this guest's terminal (`terminal`, the default)
// or a command-output log (`terminal` false, fed by `command`), so a page that
// offers both keeps a single panel and a single reopen button. `show` is the
// panel's visibility whichever content it holds.
const props = withDefaults(defineProps<{
  guestId: string
  guestName?: string
  show?: boolean
  terminal?: boolean
  command?: Record<string, unknown> | null
  logTitle?: string
  emptyText?: string
  clearable?: boolean
}>(), {
  guestName: '',
  show: false,
  terminal: true,
  command: null,
  logTitle: '',
  emptyText: '',
  clearable: false,
})

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'open'): void
  (e: 'clear'): void
}>()

const { t } = useI18n()

const containerEl = ref<HTMLElement | null>(null)
const { status, errorMessage, open, sendInput, resize, close: closeSocket } = useProxmoxConsole()

const { getStatusBadgeClass } = useStatusBadge({
  map: {
    idle: 'badge bg-secondary-lt text-secondary',
    connecting: 'badge bg-warning-lt text-warning',
    connected: 'badge bg-success-lt text-success',
    disconnected: 'badge bg-secondary-lt text-secondary',
    error: 'badge bg-danger-lt text-danger',
  },
})
const statusBadgeClass = computed(() => getStatusBadgeClass(status.value))

const statusLabel = computed(() => {
  switch (status.value) {
    case 'idle': return t('proxmox.consoleStatusIdle')
    case 'connecting': return t('proxmox.consoleStatusConnecting')
    case 'connected': return t('proxmox.consoleStatusConnected')
    case 'disconnected': return t('proxmox.consoleStatusDisconnected')
    case 'error': return t('common.error')
    default: return status.value
  }
})

// Below 991px (style.css's .side-panel-terminal breakpoint) the panel
// becomes a `position: fixed` full-viewport overlay instead of the desktop
// sticky sidebar — without a real body scroll lock, iOS Safari can still
// rubber-band/reveal the page behind it. Desktop's sidebar sits in the
// normal page flow, so it must NOT lock scroll. ESC/Tab are real terminal
// keys here (not modal-dismiss/focus-trap gestures), so only the lock is
// wired in — closeOnEsc/trapFocus stay off, and the DOM ref they'd need is
// therefore unused.
const mobileQuery = window.matchMedia('(max-width: 991px)')
const isMobileViewport = ref(mobileQuery.matches)
const onMobileQueryChange = (e: MediaQueryListEvent) => { isMobileViewport.value = e.matches }
mobileQuery.addEventListener('change', onMobileQueryChange)
onBeforeUnmount(() => mobileQuery.removeEventListener('change', onMobileQueryChange))
useModalChrome(ref(null), () => props.show && isMobileViewport.value, {
  onClose: handleClose,
  closeOnEsc: false,
  trapFocus: false,
  lockScroll: true,
})

// Feeds style.css's --console-vh, consumed by two separate rules there:
// - mobile (<991px, full-screen overlay): some mobile browsers report a
//   `100dvh` that doesn't track the actually-visible area as the address
//   bar shows/hides (dvh support/behavior is inconsistent, unlike
//   visualViewport which reflects the real visible viewport directly) — a
//   stale/too-tall dvh pushes the touch bar past the visible fold.
// - desktop (≥992px, sticky sidebar): the shared `.side-panel` convention's
//   hardcoded `calc(100vh - 160px)` sticky height has, on some setups, left
//   too little margin, which — once the panel is actually stuck — cannot be
//   recovered by scrolling (reported: touch bar unreachable "even scrolling").
// window.visualViewport is undefined only on very old browsers, where the
// CSS var stays unset and style.css's `var(--console-vh, 100dvh|100vh)`
// falls back to the previous vh/dvh-only behavior on each rule respectively.
function updateConsoleVh(): void {
  const h = window.visualViewport?.height ?? window.innerHeight
  document.documentElement.style.setProperty('--console-vh', `${h}px`)
}
updateConsoleVh()
window.visualViewport?.addEventListener('resize', updateConsoleVh)
window.addEventListener('resize', updateConsoleVh)
onBeforeUnmount(() => {
  window.visualViewport?.removeEventListener('resize', updateConsoleVh)
  window.removeEventListener('resize', updateConsoleVh)
})

let term: Terminal | null = null
let fitAddon: FitAddon | null = null
let resizeObserver: ResizeObserver | null = null
let detachTouchScroll: (() => void) | null = null

// A phone/tablet soft keyboard has no Ctrl, Esc, Tab or arrow keys, which
// makes a terminal close to useless there — no way to interrupt a running
// command, complete a path, or recall the previous one. The touch bar sends
// those bytes itself; "Ctrl" is a sticky modifier applied to the next
// character the user types (same interaction as Termux/PVE's own mobile
// console) rather than a chord nothing on the device can produce.
const ctrlArmed = ref(false)
const inputEnabled = computed(() => status.value === 'connected')

// Ctrl+<key> is just the ASCII control code: @ A-Z [ \ ] ^ _ (0x40-0x5F)
// map to 0x00-0x1F, and Ctrl+? is DEL. Anything else (a digit, an accented
// letter, a multi-char paste) has no control form — send it unchanged
// rather than mangling it.
function toControlChar(data: string): string {
  if (data.length !== 1) return data
  const code = data.toUpperCase().charCodeAt(0)
  if (code >= 0x40 && code <= 0x5f) return String.fromCharCode(code - 0x40)
  if (code === 0x3f) return '\u007f'
  return data
}

function transformInput(data: string): string {
  if (!ctrlArmed.value) return data
  ctrlArmed.value = false
  return toControlChar(data)
}

function toggleCtrl(): void {
  ctrlArmed.value = !ctrlArmed.value
  term?.focus()
}

// Refocus after every touch key so the soft keyboard stays up and the next
// keystroke still lands in the terminal. Only for keys the user is meant to
// keep typing after (Ctrl/^C/Esc/Tab) — an arrow tap is a complete, one-shot
// action with nothing to follow it, so it must NOT call this: on a phone
// with the keyboard not already open (e.g. browsing history via the arrows
// right after opening the console), term.focus() pops the soft keyboard up
// over the touch bar itself, burying the very buttons just tapped.
function sendKey(sequence: string): void {
  sendInput(sequence)
  ctrlArmed.value = false
  term?.focus()
}

function sendArrow(sequence: string): void {
  sendInput(sequence)
  ctrlArmed.value = false
}

async function pasteClipboard(): Promise<void> {
  ctrlArmed.value = false
  if (!navigator.clipboard?.readText) {
    addToast(t('proxmox.clipboardUnavailable'), 'error')
    return
  }
  let text: string
  try {
    text = await navigator.clipboard.readText()
  } catch {
    addToast(t('proxmox.clipboardPasteRefused'), 'error')
    return
  }
  if (!text) {
    addToast(t('proxmox.clipboardEmpty'), 'info')
    return
  }
  // paste() keeps the line endings and bracketed paste the shell expects.
  term?.paste(text)
}

// The visible lines, a line wrapped by the terminal kept as one.
function visibleText(source: Terminal): string {
  const buffer = source.buffer.active
  let text = ''
  for (let row = buffer.viewportY; row < buffer.viewportY + source.rows; row++) {
    const line = buffer.getLine(row)
    if (!line) continue
    if (row > buffer.viewportY && !line.isWrapped) text += '\n'
    text += line.translateToString(!buffer.getLine(row + 1)?.isWrapped)
  }
  return text.trimEnd()
}

async function copyScreen(): Promise<void> {
  if (!term) return
  if (!navigator.clipboard?.writeText) {
    addToast(t('proxmox.clipboardUnavailable'), 'error')
    return
  }
  const selected = term.hasSelection()
  try {
    await navigator.clipboard.writeText(selected ? term.getSelection() : visibleText(term))
  } catch {
    addToast(t('proxmox.clipboardCopyRefused'), 'error')
    return
  }
  addToast(t(selected ? 'proxmox.selectionCopied' : 'proxmox.screenCopied'), 'success', 3000)
}

// xterm.js turns Ctrl+V into a literal ^V for the shell and Ctrl+C into ^C,
// so neither pastes nor copies. Returning false hands the key back to the
// browser: Ctrl+V then fires a native paste event, and Ctrl+C with a
// selection copies it. Without a selection Ctrl+C stays the interrupt key.
function handleKeyEvent(e: KeyboardEvent): boolean {
  if (e.type !== 'keydown' || !e.ctrlKey || e.altKey || e.metaKey) return true
  const key = e.key.toLowerCase()
  if (key === 'v') return false
  if (key === 'c' && term?.hasSelection()) return false
  return true
}

function connect(): void {
  if (!term) return
  ctrlArmed.value = false
  open(props.guestId, term, { transformInput })
}

// The close (X) button ends the remote shell — a live PTY session left
// running server-side after the user thinks they've closed it would be
// surprising (unlike CommandLogPanel's other uses, where "close" only ever
// hides a static log). Reopening (the "Rouvrir" button, or the parent
// re-showing the panel) starts a fresh session via connect().
function handleClose(): void {
  if (props.terminal) closeSocket()
  emit('close')
}

// Deferred to the next frame instead of running straight inside the
// ResizeObserver callback: fitAddon.fit() itself changes the terminal's
// internal canvas layout, which can trigger another observation in the same
// synchronous pass — the classic cause of the (otherwise harmless, but this
// app's global window 'error' handler treats ANY uncaught error as fatal —
// see main.ts) "ResizeObserver loop completed with undelivered
// notifications" error. Also skips entirely while the container has no
// layout (panel hidden via CommandLogPanel's v-show — see below), since
// fitting a zero-size box produces meaningless cols/rows.
function scheduleFit(): void {
  window.requestAnimationFrame(() => {
    if (!fitAddon || !term || !containerEl.value) return
    if (containerEl.value.offsetWidth === 0 || containerEl.value.offsetHeight === 0) return
    fitAddon.fit()
    resize(term.cols, term.rows)
  })
}

// Mounting xterm.js into a hidden (display:none) container yields a
// zero-size canvas, so the Terminal is only ever constructed once `show`
// actually flips true the first time and the container has real layout.
// The xterm.js instance itself (scrollback, etc.) is kept alive across a
// close/reopen — CommandLogPanel hides with v-show, not v-if — but the PVE
// session is not (see handleClose): reopening shows the same screen buffer
// with a fresh shell connected underneath, same as PVE's own web console.
async function mountTerminal(): Promise<void> {
  await nextTick()
  if (!containerEl.value || term) return

  term = new Terminal({
    convertEol: true,
    fontFamily: "'Consolas', 'Monaco', 'Courier New', monospace",
    fontSize: 13,
    cursorBlink: true,
  })
  fitAddon = new FitAddon()
  term.loadAddon(fitAddon)
  term.open(containerEl.value)
  term.attachCustomKeyEventHandler(handleKeyEvent)
  detachTouchScroll = attachTerminalTouchScroll(term, containerEl.value)
  scheduleFit()

  connect()

  resizeObserver = new ResizeObserver(scheduleFit)
  resizeObserver.observe(containerEl.value)
}

function teardownTerminal(): void {
  closeSocket()
  resizeObserver?.disconnect()
  resizeObserver = null
  detachTouchScroll?.()
  detachTouchScroll = null
  term?.dispose()
  term = null
  fitAddon = null
}

const terminalVisible = computed(() => props.show && props.terminal)

watch(terminalVisible, (visible) => {
  if (!visible) return
  if (!term) {
    void mountTerminal()
    return
  }
  scheduleFit() // re-fit: the container may have been resized while hidden
  // Reopening (e.g. via the guest page's "Console" button) after an explicit
  // close reconnects automatically — one click, not "open panel" then
  // "Rouvrir" as two separate steps.
  if (status.value !== 'connecting' && status.value !== 'connected') connect()
}, { immediate: true })

onBeforeUnmount(() => {
  teardownTerminal()
})
</script>

<style scoped>
.console-term-body {
  min-height: 0;
  height: 100%;
}

.console-term-container {
  min-height: 0;
  padding: 0.5rem;
  background: var(--ss-panel-solid-darker);
  border-radius: 0 0 0.5rem 0.5rem;
  touch-action: none;
}

.console-term-container :deep(.xterm) {
  height: 100%;
}

.console-touch-bar {
  display: flex;
  flex-wrap: wrap;
  gap: 0.25rem;
  padding: 0.375rem 0.5rem;
  background: var(--ss-panel-solid);
  border-top: 1px solid var(--tblr-border-color);
}

/* Only worth the vertical space where the keys are actually missing: a
   desktop pointer means a physical keyboard with real Ctrl/Esc/Tab/arrows.
   Width alone isn't the test — a tablet in landscape is wide and still has
   no Ctrl key. */
@media (min-width: 992px) and (pointer: fine) {
  .console-touch-bar {
    display: none;
  }
}
</style>
