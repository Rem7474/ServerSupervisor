import { describe, it, expect, vi } from 'vitest'
import { ref } from 'vue'
import { useVncTouchKeyboard } from './useVncTouchKeyboard'

function setup() {
  const field = document.createElement('textarea')
  const sendKey = vi.fn()
  const keyboard = useVncTouchKeyboard(ref(field), sendKey)
  keyboard.reset()
  const type = (value: string, isComposing = false) => {
    field.value = value
    keyboard.onInput(new InputEvent('input', { isComposing }))
  }
  const keysyms = () => sendKey.mock.calls.map((c) => c[0])
  return { field, sendKey, keyboard, type, keysyms, pad: field.value }
}

describe('useVncTouchKeyboard', () => {
  it('sends what was added to the field, accents and other scripts included', () => {
    const { type, keysyms, pad } = setup()
    type(pad + 'é€\n')
    expect(keysyms()).toEqual([0xe9, 0x010020ac, 0xff0d])
  })

  it('turns a word rewritten by autocorrection into backspaces and the new letters', () => {
    const { type, keysyms, pad } = setup()
    type(pad + 'teh', true)
    type(pad + 'the', true)
    expect(keysyms()).toEqual([0x74, 0x65, 0x68, 0xff08, 0xff08, 0x68, 0x65])
  })

  it('sends a deletion the keyboard reports only through the field', () => {
    const { type, keysyms, pad } = setup()
    type(pad.slice(1))
    expect(keysyms()).toEqual([0xff08])
  })

  it('sends a named key once, from keydown, and leaves the field alone', () => {
    const { keyboard, sendKey } = setup()
    const event = new KeyboardEvent('keydown', { key: 'Backspace', cancelable: true })
    keyboard.onKeydown(event)
    expect(event.defaultPrevented).toBe(true)
    expect(sendKey.mock.calls).toEqual([[0xff08, 'Backspace']])
  })

  it('ignores a keydown that names no key, as Android keyboards send', () => {
    const { keyboard, sendKey } = setup()
    keyboard.onKeydown(new KeyboardEvent('keydown', { key: 'Unidentified' }))
    expect(sendKey).not.toHaveBeenCalled()
  })

  it('holds Control around the single key that follows the Ctrl button', () => {
    const { keyboard, sendKey, type, pad } = setup()
    keyboard.pressKey('ctrl')
    type(pad + 'D')
    expect(sendKey.mock.calls).toEqual([
      [0xffe3, 'ControlLeft', true],
      [0x64, null],
      [0xffe3, 'ControlLeft', false],
    ])
    expect(keyboard.ctrlArmed.value).toBe(false)
  })

  it('sends Ctrl+C and the arrows from the key bar', () => {
    const { keyboard, keysyms } = setup()
    keyboard.pressKey('interrupt')
    keyboard.pressKey('up')
    expect(keysyms()).toEqual([0xffe3, 0x63, 0xffe3, 0xff52])
  })
})
