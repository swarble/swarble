import type { Act, Carry, Place, Spot } from './strolls'

// The office is drawn in isometric projection: x runs down-right along the
// window wall, y down-left along the other wall, z up. All sizes are in
// scene units; the SVG scales them to the page, and the HTML laid over it
// (names, heads, buttons) uses --u, one scene unit in pixels.
export const T = 32 // half a floor tile's width; a tile is 2T wide and T tall
export const WALL = 132
const PAD = 28
export const SLAB = 12 // the floor's thickness at its front edges
export const DESK_X = 4.5 // tiles from one desk to the next along x
export const DESK_Y = 5.5 // tiles from one row of desks to the next along y
const LEFT = 2 // tiles between the left wall and the desks: the lane, and what stands against the wall
const BACK = 1.5 // tiles between the window wall and the first row
const FRONT_Y = 6.5 // tiles of the front row: the coffee corner and the lounge
const MIN_COLS = 3 // desks a row has room for at least, so a small office has room for its lounge
/** How far along y a desk reaches: someone walking further is in front of it. */
export const DESK_FRONT = 3.1

/** Heights of the furniture and the person sitting at it. */
export const SEAT = 14
export const DESK = 26
export const HEAD = 56 // the head's center
export const HEAD_R = 23 // half the head's box; the face itself is about half as wide

/** The lane along the left wall (its x), and the way along the window wall (its y). */
const LANE = 1.25
const WINDOW_WAY = 0.6

export type Pt = [number, number]
export type Iso = (x: number, y: number, z?: number) => Pt
/** A footprint on the floor, in tiles. */
export type Area = { x0: number; x1: number; y0: number; y1: number }

export const pts = (...ps: Pt[]) => ps.map((p) => `${p[0].toFixed(1)},${p[1].toFixed(1)}`).join(' ')

/**
 * The office for n desks: rows of desks (one for up to two desks, two up to
 * ten, more past that), a shorter last row in the middle. Against the left
 * wall stand a whiteboard, a water cooler, a printer and the control panel
 * that opens the settings and, at the front, the coffee corner. Right of the
 * desks is an aisle, with a bookshelf at its back end, against the window
 * wall; in front of the desks is the lounge: a rug, a sofa and its table,
 * and a plant.
 */
export function layoutFor(n: number) {
  const wanted = n <= 2 ? 1 : n <= 10 ? 2 : n <= 15 ? 3 : 4
  const perRow = Math.max(1, Math.ceil(n / wanted))
  const rows = Math.max(1, Math.ceil(n / perRow))
  const cols = Math.max(MIN_COLS, perRow)
  // Where the desks' places end, and the aisle right of them.
  const xs = LEFT + cols * DESK_X
  const aisle = xs + 0.6
  // Whole tiles, so the floor ends on a tile's edge.
  const W = Math.ceil(xs + 2.5)
  const D = Math.ceil(BACK + rows * DESK_Y + FRONT_Y)
  const ox = D * T + PAD
  const oy = WALL + PAD
  const vbw = (W + D) * T + 2 * PAD
  const vbh = oy + (W + D) * (T / 2) + SLAB + PAD
  const iso: Iso = (x, y, z = 0) => [ox + (x - y) * T, oy + (x + y) * (T / 2) - z]
  const desks = Array.from({ length: n }, (_, i) => {
    const row = Math.floor(i / perRow)
    const inRow = Math.min(perRow, n - row * perRow)
    return { x: LEFT + ((cols - inRow) * DESK_X) / 2 + (i % perRow) * DESK_X, y: BACK + row * DESK_Y }
  })
  // In front of the desks, in the middle: where the lounge is laid out from.
  const front = { x: LEFT + ((cols - 1) * DESK_X) / 2, y: BACK + rows * DESK_Y + 1.8 }
  const shelf: Area = { x0: W - 1.75, x1: W - 0.35, y0: 0.05, y1: 0.6 }

  // The windows, along the window wall up to the bookshelf.
  const span = shelf.x0 - 0.2
  const count = Math.max(2, Math.floor((span - 0.3) / 2.4))
  const step = (span - 0.3) / count
  const windows = Array.from({ length: count }, (_, k) => 0.3 + k * step + (step - 1.4) / 2)
  // Against the left wall: a whiteboard, a water cooler, a printer and the control panel, from the back; the coffee corner at the front.
  const board = { y0: BACK - 0.3, y1: BACK + 2.1 }
  const cooler = BACK + 3.2
  const printer = { y0: BACK + 4.3, y1: BACK + 5.4 }
  const panel = { y0: printer.y1 + 0.6, y1: printer.y1 + 2 }
  const counter = { y0: D - 3.4, y1: D - 1.6 }
  // The lounge, between the middle of the desks and the aisle: a sofa facing the room's front, its table, a plant beside it.
  const mid = (front.x + 4.2 + aisle - 0.4) / 2 - 0.25
  const sofa: Area = { x0: mid - 1.3, x1: mid + 1.3, y0: front.y + 0.6, y1: front.y + 1.6 }
  const lounge = {
    sofa,
    table: { x0: mid - 0.7, x1: mid + 0.7, y0: front.y + 2.2, y1: front.y + 2.9 },
    plant: [sofa.x1 + 0.45, front.y + 1.05] as Spot,
    rug: { x0: sofa.x0 - 0.4, x1: sofa.x1 + 0.3, y0: front.y + 1.1, y1: front.y + 3.55 },
    shelf,
  }

  // Where strolls go, and what they do there.
  const place = (name: string, act: Act, at: Spot, via: Place['via'], stay: number, path: Spot[] = [], carry?: Carry): Place => ({
    name,
    act,
    at,
    via,
    stay,
    path,
    carry,
  })
  const before = front.y + 1.9 // the way between the sofa and its table
  const places: Place[] = [
    place('coffee', 'coffee', [LANE, (counter.y0 + counter.y1) / 2 + 0.15], 'lane', 4500, [], 'cup'),
    place('water', 'water', [LANE, cooler + 0.3], 'lane', 4500),
    place('printer', 'print', [LANE, (printer.y0 + printer.y1) / 2 + 0.25], 'lane', 3500, [], 'papers'),
    place('board', 'draw', [LANE, board.y1 - 0.45], 'lane', 6500),
    ...windows.map((a, k) => place(`window-${k}`, 'look', [a + 0.7, WINDOW_WAY], 'windows', 5000)),
    ...[sofa.x0 + 0.8, sofa.x1 - 0.8].map((sx, k) =>
      place(`sofa-${k}`, 'sit', [sx, sofa.y0 + 0.6], 'aisle', 9000, [
        [aisle, before],
        [sx, before],
      ]),
    ),
    place('plant', 'water-plant', [lounge.plant[0], before], 'aisle', 4000, [[aisle, before]]),
    place('shelf', 'read', [(shelf.x0 + shelf.x1) / 2, shelf.y1 + 0.65], 'aisle', 7000, [[aisle, shelf.y1 + 0.65]]),
  ]

  return { W, D, vbw, vbh, iso, desks, front, windows, board, cooler, printer, panel, counter, lounge, places, lane: LANE, windowWay: WINDOW_WAY, aisle }
}

export type Room = ReturnType<typeof layoutFor>
