import type { TopologyEntry } from './topology'

/**
 * Where everything goes in the graph. Same input, same drawing: only the width
 * of the page and the routes themselves move anything, never a live update.
 *
 * The entry points are on top; from each one a horizontal line runs above the
 * machines, comes down in the gutter left of each column, and turns into the
 * ports it leads to.
 */
export type Lane = TopologyEntry['key']

export interface LayoutCard {
  id: string
  /** Rows of the card, from the top; a row without a route has no lane. */
  rows: { routeId?: string; lane?: Lane; internet?: boolean }[]
  footer: boolean
}

export interface Box { x: number; y: number; width: number; height: number }
export interface GraphLayout {
  height: number
  entries: Partial<Record<Lane, Box>>
  cards: Record<string, Box>
  /** SVG path of each route, from its first entry point to its port. */
  routes: { id: string; machineId: string; lane: Lane; internet: boolean; path: string; end: { x: number; y: number } }[]
  /** The links between entry points. */
  links: { id: 'internet-proxy' | 'proxy-auth'; path: string }[]
}

export const SIZES = { entry: 68, header: 52, row: 46, footer: 36 }
const LANES: Lane[] = ['internet', 'proxy', 'auth']
const LANE_GAP = 9
const GUTTER = 40
const CARD_GAP = 20
const MIN_CARD = 260
const RADIUS = 6

/** Path through right angles, rounded where there is room. */
function polyline(points: [number, number][]): string {
  const [first, ...rest] = points
  let path = `M${first![0]} ${first![1]}`
  rest.forEach(([x, y], i) => {
    const next = rest[i + 1]
    if (!next) { path += ` L${x} ${y}`; return }
    const [px, py] = points[i]!
    const r = Math.min(RADIUS, Math.hypot(x - px, y - py) / 2, Math.hypot(next[0] - x, next[1] - y) / 2)
    const before = [x - Math.sign(x - px) * r, y - Math.sign(y - py) * r]
    const after = [x + Math.sign(next[0] - x) * r, y + Math.sign(next[1] - y) * r]
    path += ` L${before[0]} ${before[1]} Q${x} ${y} ${after[0]} ${after[1]}`
  })
  return path
}

export const cardHeight = (card: LayoutCard): number =>
  SIZES.header + card.rows.length * SIZES.row + (card.footer ? SIZES.footer : 0)

export function layoutGraph(width: number, present: Lane[], cards: LayoutCard[]): GraphLayout {
  const lanes = LANES.filter((l) => present.includes(l))
  const columns = Math.max(1, Math.min(cards.length, Math.floor(width / (MIN_CARD + GUTTER))))
  const cardWidth = Math.min(420, Math.floor(width / columns) - GUTTER)

  const entries: GraphLayout['entries'] = {}
  const entryGap = Math.min(56, width * 0.06)
  const entryWidth = Math.min(240, (width - entryGap * (lanes.length - 1)) / Math.max(1, lanes.length))
  lanes.forEach((lane, i) => { entries[lane] = { x: i * (entryWidth + entryGap), y: 0, width: entryWidth, height: SIZES.entry } })

  const laneY = (lane: Lane): number => SIZES.entry + 16 + lanes.indexOf(lane) * LANE_GAP
  const top = lanes.length ? SIZES.entry + 16 + lanes.length * LANE_GAP + 16 : 0

  // Each card goes to the shortest column: a long one does not leave a hole beside it.
  const bottoms = Array.from({ length: columns }, () => top)
  const boxes: Record<string, Box> = {}
  const routes: GraphLayout['routes'] = []
  for (const card of cards) {
    const column = bottoms.indexOf(Math.min(...bottoms))
    const box = { x: column * (cardWidth + GUTTER) + GUTTER, y: bottoms[column]!, width: cardWidth, height: cardHeight(card) }
    boxes[card.id] = box
    bottoms[column] = box.y + box.height + CARD_GAP
    card.rows.forEach((row, i) => {
      const from = row.lane && entries[row.lane]
      if (!row.routeId || !row.lane || !from) return
      const startX = from.x + Math.min(24, from.width / 2)
      const gutterX = box.x - GUTTER + 12 + lanes.indexOf(row.lane) * LANE_GAP
      const end = { x: box.x, y: box.y + SIZES.header + i * SIZES.row + SIZES.row / 2 }
      const start: [number, number][] = Math.abs(startX - gutterX) < 1
        ? [[startX, SIZES.entry]]
        : [[startX, SIZES.entry], [startX, laneY(row.lane)], [gutterX, laneY(row.lane)]]
      routes.push({
        id: row.routeId, machineId: card.id, lane: row.lane, internet: Boolean(row.internet),
        path: polyline([...start, [gutterX, end.y], [end.x, end.y]]), end,
      })
    })
  }

  const links: GraphLayout['links'] = []
  const link = (id: GraphLayout['links'][number]['id'], a?: Box, b?: Box) => {
    if (a && b) links.push({ id, path: `M${a.x + a.width} ${SIZES.entry / 2} L${b.x} ${SIZES.entry / 2}` })
  }
  if (routes.some((r) => r.internet && r.lane !== 'internet')) link('internet-proxy', entries.internet, entries.proxy)
  if (routes.some((r) => r.lane === 'auth')) link('proxy-auth', entries.proxy, entries.auth)

  return { height: cards.length ? Math.max(...bottoms) - CARD_GAP : top, entries, cards: boxes, routes, links }
}
