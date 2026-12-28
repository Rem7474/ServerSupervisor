import { describe, expect, it } from 'vitest'
import { cardHeight, layoutGraph, type LayoutCard } from './layout'

const card = (id: string, lanes: ('proxy' | 'auth' | 'internet')[], o: Partial<LayoutCard> = {}): LayoutCard => ({
  id, rows: lanes.map((lane, i) => ({ routeId: `${id}-${i}`, lane })), footer: false, ...o,
})
const cards = [card('a', ['proxy', 'auth']), card('b', ['proxy'], { footer: true }), card('c', ['internet']), card('d', ['proxy', 'proxy', 'proxy'])]
const present = ['internet', 'proxy', 'auth'] as const

describe('layoutGraph', () => {
  it.each([340, 700, 1100, 1900])('keeps every card inside %i px, without overlap', (width) => {
    const { cards: boxes, entries, height } = layoutGraph(width, [...present], cards)
    const all = [...Object.values(boxes), ...Object.values(entries)]
    for (const box of all) {
      expect(box.x).toBeGreaterThanOrEqual(0)
      expect(box.x + box.width).toBeLessThanOrEqual(width)
      expect(box.y + box.height).toBeLessThanOrEqual(height)
    }
    for (const [i, a] of all.entries()) for (const b of all.slice(i + 1)) {
      expect(a.x + a.width <= b.x || b.x + b.width <= a.x || a.y + a.height <= b.y || b.y + b.height <= a.y).toBe(true)
    }
  })
  it('uses one column on a phone', () => {
    expect(new Set(Object.values(layoutGraph(340, [...present], cards).cards).map((b) => b.x)).size).toBe(1)
  })
  it('ends each route on the edge of its card', () => {
    const { routes, cards: boxes } = layoutGraph(1100, [...present], cards)
    expect(routes).toHaveLength(7)
    for (const route of routes) {
      const box = boxes[route.machineId]!
      expect(route.end.x).toBe(box.x)
      expect(route.end.y).toBeGreaterThan(box.y)
      expect(route.end.y).toBeLessThan(box.y + box.height)
      expect(route.path.endsWith(`L${route.end.x} ${route.end.y}`)).toBe(true)
    }
  })
  it('links the entry points only when a route goes through both', () => {
    expect(layoutGraph(1100, ['internet', 'proxy'], [card('a', ['proxy']), card('b', ['internet'])]).links).toEqual([])
    const through = { ...card('a', []), rows: [{ routeId: 'r', lane: 'auth' as const, internet: true }] }
    expect(layoutGraph(1100, [...present], [through]).links.map((l) => l.id)).toEqual(['internet-proxy', 'proxy-auth'])
  })
  it('makes room for the rows of an opened card', () => {
    expect(cardHeight(card('a', ['proxy'], { footer: true }))).toBeGreaterThan(cardHeight(card('a', ['proxy'])))
  })
  it('is empty without machines', () => {
    expect(layoutGraph(1100, [], [])).toMatchObject({ height: 0, routes: [], links: [] })
  })
})
