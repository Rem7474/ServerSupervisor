import { describe, it, expect, vi, beforeEach } from 'vitest'
import type { Terminal } from '@xterm/xterm'
import { attachTerminalTouchScroll } from './useTerminalTouchScroll'

// 10 rows of 20 px.
function setup(buffer: 'normal' | 'alternate' = 'normal', mouseTrackingMode = 'none') {
  const container = document.createElement('div')
  container.innerHTML = '<div class="xterm"><div class="xterm-screen"><span>row</span></div></div>'
  document.body.appendChild(container)
  const element = container.firstElementChild as HTMLElement
  const screen = element.querySelector('.xterm-screen') as HTMLElement
  screen.getBoundingClientRect = () => ({ height: 200 }) as DOMRect
  const scrollLines = vi.fn()
  const term = {
    element,
    rows: 10,
    scrollLines,
    buffer: { active: { type: buffer } },
    modes: { mouseTrackingMode },
  } as unknown as Terminal
  const wheels: number[] = []
  element.addEventListener('wheel', (e) => wheels.push((e as WheelEvent).deltaY))
  const detach = attachTerminalTouchScroll(term, container)
  return { row: screen.querySelector('span') as HTMLElement, scrollLines, wheels, detach }
}

function touch(node: HTMLElement, type: string, clientY: number): Event {
  const event = new Event(type, { bubbles: true, cancelable: true })
  Object.defineProperty(event, 'touches', { value: type === 'touchend' ? [] : [{ clientX: 5, clientY }] })
  node.dispatchEvent(event)
  return event
}

describe('attachTerminalTouchScroll', () => {
  beforeEach(() => { document.body.innerHTML = '' })

  it('scrolls the history by one line per row height of finger travel', () => {
    const { row, scrollLines, wheels } = setup()
    touch(row, 'touchstart', 100)
    const move = touch(row, 'touchmove', 150) // finger down: back in history
    touch(row, 'touchmove', 160) // the half line left over counts
    expect(scrollLines.mock.calls).toEqual([[-2], [-1]])
    expect(move.defaultPrevented).toBe(true)
    expect(wheels).toEqual([])
  })

  it('keeps following a finger whose row was re-rendered away', () => {
    const { row, scrollLines } = setup()
    touch(row, 'touchstart', 100)
    row.remove()
    touch(row, 'touchmove', 60)
    expect(scrollLines).toHaveBeenCalledWith(2)
  })

  it.each([
    ['a full-screen program', 'alternate', 'none'],
    ['a program reading the mouse', 'normal', 'vt200'],
  ] as const)('sends wheel steps to %s', (_label, buffer, mode) => {
    const { row, scrollLines, wheels } = setup(buffer, mode)
    touch(row, 'touchstart', 100)
    touch(row, 'touchmove', 40)
    expect(wheels).toEqual([1, 1, 1])
    expect(scrollLines).not.toHaveBeenCalled()
  })

  it('stops following once lifted, and once detached', () => {
    const { row, scrollLines, detach } = setup()
    touch(row, 'touchstart', 100)
    touch(row, 'touchend', 100)
    touch(row, 'touchmove', 40)
    detach()
    touch(row, 'touchstart', 100)
    touch(row, 'touchmove', 40)
    expect(scrollLines).not.toHaveBeenCalled()
  })
})
