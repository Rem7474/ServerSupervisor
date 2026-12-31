import { ref, type Ref } from 'vue'
import type { TerminalKey } from '../types/terminalKey'

/** Sends one key to the VM; without `down`, a press and its release. */
export type SendVncKey = (keysym: number, code: string | null, down?: boolean) => void

// X11 keysyms. noVNC exports its RFB class only, not its own tables.
const CONTROL = { keysym: 0xffe3, code: 'ControlLeft' }
const special = {
  Backspace: 0xff08,
  Tab: 0xff09,
  Enter: 0xff0d,
  Escape: 0xff1b,
  ArrowLeft: 0xff51,
  ArrowUp: 0xff52,
  ArrowRight: 0xff53,
  ArrowDown: 0xff54,
  Delete: 0xffff,
} as const
export type SpecialKey = keyof typeof special

const barKeys: Record<Exclude<TerminalKey, 'ctrl' | 'interrupt'>, SpecialKey> = {
  escape: 'Escape',
  tab: 'Tab',
  left: 'ArrowLeft',
  up: 'ArrowUp',
  down: 'ArrowDown',
  right: 'ArrowRight',
}

// What the hidden field holds before anything is typed: an on-screen keyboard
// only reports a deletion when there is something left to delete.
const PADDING = '_'.repeat(40)

// Latin-1 characters are their own keysym, the others are offset Unicode.
function keysymOf(char: string): number {
  const point = char.codePointAt(0) ?? 0
  if (char === '\n') return special.Enter
  return point <= 0xff ? point : 0x01000000 + point
}

/**
 * Relays an on-screen keyboard to a VNC session through a hidden textarea, the
 * way noVNC's own application does: virtual keyboards (Android above all) name
 * few of their keys in `keydown`, so what was typed is read from how the field
 * changed, which also covers composition and autocorrection.
 */
export function useVncTouchKeyboard(input: Ref<HTMLTextAreaElement | null>, sendKey: SendVncKey) {
  const ctrlArmed = ref(false)
  let previous = PADDING

  function reset(): void {
    previous = PADDING
    const field = input.value
    if (!field) return
    field.value = PADDING
    field.setSelectionRange(PADDING.length, PADDING.length)
  }

  function send(keysym: number, code: string | null, withControl = ctrlArmed.value): void {
    ctrlArmed.value = false
    if (withControl) sendKey(CONTROL.keysym, CONTROL.code, true)
    sendKey(keysym, code)
    if (withControl) sendKey(CONTROL.keysym, CONTROL.code, false)
  }

  function pressSpecial(key: SpecialKey): void {
    send(special[key], key)
  }

  function pressKey(key: TerminalKey): void {
    if (key === 'ctrl') ctrlArmed.value = !ctrlArmed.value
    else if (key === 'interrupt') send(keysymOf('c'), null, true)
    else pressSpecial(barKeys[key])
  }

  function onKeydown(event: KeyboardEvent): void {
    if (event.isComposing) return
    if (event.key in special) {
      event.preventDefault()
      pressSpecial(event.key as SpecialKey)
      if (event.key === 'Enter') reset()
    } else if (event.ctrlKey && event.key.length === 1) {
      event.preventDefault()
      send(keysymOf(event.key.toLowerCase()), null, true)
    }
  }

  function onInput(event: Event): void {
    const field = input.value
    if (!field) return
    const before = Array.from(previous)
    const after = Array.from(field.value)
    let kept = 0
    while (kept < before.length && kept < after.length && before[kept] === after[kept]) kept++
    for (let i = kept; i < before.length; i++) send(special.Backspace, 'Backspace')
    for (const char of after.slice(kept)) send(keysymOf(ctrlArmed.value ? char.toLowerCase() : char), null)
    previous = field.value
    // Refilling the field would break a word still being composed.
    const composing = (event as InputEvent).isComposing
    if (!composing && (after.length < PADDING.length / 2 || after.length > PADDING.length * 2)) reset()
  }

  return { ctrlArmed, reset, pressKey, pressSpecial, onKeydown, onInput }
}
