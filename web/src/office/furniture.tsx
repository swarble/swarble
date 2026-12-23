import { DESK, pts, T, type Iso, type Room } from './room'

// The office's furniture besides the desks: what stands against the walls,
// and the lounge. Each is drawn from its floor plan, back to front.

/** A box's three visible faces: top, the face toward +y (lower left) and the face toward +x (lower right). */
export function Box({ iso, x0, y0, x1, y1, z0, z1, kind }: { iso: Iso; x0: number; y0: number; x1: number; y1: number; z0: number; z1: number; kind: string }) {
  return (
    <g>
      <polygon className={`${kind}-l`} points={pts(iso(x0, y1, z0), iso(x1, y1, z0), iso(x1, y1, z1), iso(x0, y1, z1))} />
      <polygon className={`${kind}-r`} points={pts(iso(x1, y0, z0), iso(x1, y1, z0), iso(x1, y1, z1), iso(x1, y0, z1))} />
      <polygon className={`${kind}-t`} points={pts(iso(x0, y0, z1), iso(x1, y0, z1), iso(x1, y1, z1), iso(x0, y1, z1))} />
    </g>
  )
}

/** A shadow on the floor under a footprint. */
function Shadow({ iso, x0, y0, x1, y1 }: { iso: Iso; x0: number; y0: number; x1: number; y1: number }) {
  return <polygon className="iso-shadow" points={pts(iso(x0, y0), iso(x1, y0), iso(x1, y1), iso(x0, y1))} />
}

/** A mug, standing at (cx, cy) on the screen: where strolls go for a coffee, and what agents sip at their desks. */
export function Mug({ cx, cy, className }: { cx: number; cy: number; className?: string }) {
  return (
    <g className={`iso-mug ${className ?? ''}`}>
      <path className="iso-mug-handle" d={`M${cx + 2.6} ${cy - 5.2} q 3 0 3 2.2 t -3 2.2`} />
      <path className="iso-mug-body" d={`M${cx - 2.8} ${cy - 6.6} L${cx - 2.6} ${cy - 0.6} Q${cx} ${cy + 0.8} ${cx + 2.6} ${cy - 0.6} L${cx + 2.8} ${cy - 6.6} Z`} />
      <ellipse className="iso-mug-top" cx={cx} cy={cy - 6.6} rx={2.8} ry={1.2} />
    </g>
  )
}

/** The coffee corner's counter against the left wall, with a coffee machine and mugs on it. */
export function Counter({ iso, room }: { iso: Iso; room: Room }) {
  const { y0, y1 } = room.counter
  const top = DESK + 4
  const [mx, my] = iso(0.5, y1 - 0.35, top)
  return (
    <g className="iso-coffee">
      <Shadow iso={iso} x0={0.05} y0={y0 - 0.05} x1={0.95} y1={y1 + 0.1} />
      <Box iso={iso} kind="iso-cabinet" x0={0.06} y0={y0} x1={0.8} y1={y1} z0={0} z1={top} />
      {/* the machine: its body, a spout, and the cup under it */}
      <Box iso={iso} kind="iso-machine" x0={0.1} y0={y0 + 0.15} x1={0.58} y1={y0 + 0.75} z0={top} z1={top + 26} />
      <Box iso={iso} kind="iso-machine-front" x0={0.58} y0={y0 + 0.28} x1={0.62} y1={y0 + 0.62} z0={top + 12} z1={top + 22} />
      <Mug cx={iso(0.55, y0 + 0.45, top)[0]} cy={iso(0.55, y0 + 0.45, top)[1]} />
      <Mug cx={mx} cy={my} />
      <Mug cx={mx - 9} cy={my - 3} />
    </g>
  )
}

/** A plant in a pot standing at (x, y), on the floor or on something z high; size scales it. */
export function Plant({ iso, x, y, z = 0, size = 1 }: { iso: Iso; x: number; y: number; z?: number; size?: number }) {
  const [px, py] = iso(x, y, z)
  const s = (v: number) => (v * size).toFixed(1)
  const at = (dx: number, dy: number) => `${(px + dx * size).toFixed(1)} ${(py + dy * size).toFixed(1)}`
  return (
    <g className="iso-plant">
      <ellipse className="iso-plant-shadow" cx={px} cy={py} rx={s(13)} ry={s(6)} />
      <path className="iso-pot" d={`M${at(-10, -20)} L${at(-7.5, 0)} Q${at(0, 3)} ${at(7.5, 0)} L${at(10, -20)} Z`} />
      <ellipse className="iso-pot-rim" cx={px} cy={py - 20 * size} rx={s(10)} ry={s(3.6)} />
      <g className="iso-leaves">
        <path d={`M${at(0, -21)} C${at(-22, -30)} ${at(-20, -52)} ${at(-6, -58)} C${at(-10, -44)} ${at(-6, -32)} ${at(0, -21)} Z`} />
        <path d={`M${at(0, -21)} C${at(20, -28)} ${at(22, -50)} ${at(8, -62)} C${at(10, -46)} ${at(6, -32)} ${at(0, -21)} Z`} />
        <path d={`M${at(0, -21)} C${at(-8, -40)} ${at(-2, -64)} ${at(3, -70)} C${at(6, -54)} ${at(4, -36)} ${at(0, -21)} Z`} />
      </g>
    </g>
  )
}

/** The whiteboard on the left wall, with a few charts and notes on it and its markers on a tray. */
export function Whiteboard({ iso, room }: { iso: Iso; room: Room }) {
  const { y0, y1 } = room.board
  const [z0, z1] = [34, 84]
  const x = 0.03
  // Drawn in the wall's plane: u along it toward the back, v down; (0, 0) is its top front corner.
  const [ox, oy] = iso(x, y1 - 0.08, z1 - 3)
  const w = (y1 - y0 - 0.16) * 32
  return (
    <g className="iso-whiteboard">
      <polygon className="iso-board-frame" points={pts(iso(x, y0, z0), iso(x, y1, z0), iso(x, y1, z1), iso(x, y0, z1))} />
      <polygon className="iso-board" points={pts(iso(x, y0 + 0.08, z0 + 3), iso(x, y1 - 0.08, z0 + 3), iso(x, y1 - 0.08, z1 - 3), iso(x, y0 + 0.08, z1 - 3))} />
      <g transform={`matrix(1 -0.5 0 1 ${ox.toFixed(1)} ${oy.toFixed(1)})`} fill="none" strokeLinecap="round" strokeLinejoin="round">
        <path className="iso-ink-blue" d={`M6 7 h${(w * 0.32).toFixed(1)} M6 14 h${(w * 0.22).toFixed(1)} M6 19 h${(w * 0.26).toFixed(1)}`} />
        <path className="iso-ink-red" d="M8 34 q 8 -10 18 -4 l -3 -4 m 3 4 l -5 1" />
        <path className="iso-ink-green" d={`M${(w * 0.6).toFixed(1)} 38 v-10 m7 10 v-17 m7 17 v-24 m7 24 v-14`} />
        <path className="iso-ink-blue" d={`M${(w * 0.56).toFixed(1)} 40 h${(w * 0.4).toFixed(1)}`} />
      </g>
      <Box iso={iso} kind="iso-board-tray" x0={x} y0={y0 + 0.25} x1={x + 0.14} y1={y1 - 0.25} z0={z0 - 2.5} z1={z0} />
      <line className="iso-ink-red iso-marker" x1={iso(0.09, y1 - 0.5, z0 + 1)[0]} y1={iso(0.09, y1 - 0.5, z0 + 1)[1]} x2={iso(0.09, y1 - 0.75, z0 + 1)[0]} y2={iso(0.09, y1 - 0.75, z0 + 1)[1]} />
      <line className="iso-ink-blue iso-marker" x1={iso(0.09, y1 - 0.85, z0 + 1)[0]} y1={iso(0.09, y1 - 0.85, z0 + 1)[1]} x2={iso(0.09, y1 - 1.1, z0 + 1)[0]} y2={iso(0.09, y1 - 1.1, z0 + 1)[1]} />
    </g>
  )
}

/** The water cooler against the left wall: a cabinet with taps, and a bottle of water on it. */
export function WaterCooler({ iso, room }: { iso: Iso; room: Room }) {
  const c = room.cooler
  const top = 36
  const [cx, cy] = iso(0.38, c, top)
  const tap = (dy: number, kind: string) => {
    const [tx, ty] = iso(0.64, c + dy, 25)
    return <rect className={kind} x={tx - 1.6} y={ty - 1.4} width={3.2} height={3.4} rx={0.8} />
  }
  return (
    <g className="iso-cooler">
      <Shadow iso={iso} x0={0.08} y0={c - 0.32} x1={0.75} y1={c + 0.36} />
      <Box iso={iso} kind="iso-cooler-box" x0={0.12} y0={c - 0.26} x1={0.64} y1={c + 0.26} z0={0} z1={top} />
      <polygon className="iso-cooler-recess" points={pts(iso(0.64, c - 0.2, 14), iso(0.64, c + 0.2, 14), iso(0.64, c + 0.2, 28), iso(0.64, c - 0.2, 28))} />
      {tap(-0.1, 'iso-tap-cold')}
      {tap(0.1, 'iso-tap-hot')}
      <ellipse className="iso-cooler-collar" cx={cx} cy={cy - 1} rx={9.5} ry={4} />
      <path
        className="iso-bottle"
        d={`M${cx - 9} ${cy - 2} L${cx - 9} ${cy - 21} Q${cx - 9} ${cy - 28} ${cx - 3} ${cy - 28} L${cx - 3} ${cy - 31} L${cx + 3} ${cy - 31} L${cx + 3} ${cy - 28} Q${cx + 9} ${cy - 28} ${cx + 9} ${cy - 21} L${cx + 9} ${cy - 2} Z`}
      />
      <path className="iso-water" d={`M${cx - 9} ${cy - 2} L${cx - 9} ${cy - 17} Q${cx} ${cy - 14} ${cx + 9} ${cy - 17} L${cx + 9} ${cy - 2} Z`} />
      <path className="iso-bottle-shine" d={`M${cx - 6} ${cy - 5} L${cx - 6} ${cy - 22}`} />
    </g>
  )
}

/** The printer against the left wall, on a cabinet, with a print in its tray. */
export function Printer({ iso, room }: { iso: Iso; room: Room }) {
  const { y0, y1 } = room.printer
  const top = 24
  const [lx, ly] = iso(0.72, y1 - 0.22, top + 9)
  return (
    <g className="iso-printer">
      <Shadow iso={iso} x0={0.05} y0={y0 - 0.05} x1={0.9} y1={y1 + 0.1} />
      <Box iso={iso} kind="iso-cabinet" x0={0.08} y0={y0} x1={0.78} y1={y1} z0={0} z1={top} />
      <Box iso={iso} kind="iso-printer-body" x0={0.12} y0={y0 + 0.1} x1={0.72} y1={y1 - 0.1} z0={top} z1={top + 13} />
      <Box iso={iso} kind="iso-printer-lid" x0={0.14} y0={y0 + 0.14} x1={0.5} y1={y1 - 0.14} z0={top + 13} z1={top + 15} />
      <polygon className="iso-printed" points={pts(iso(0.72, y0 + 0.3, top + 5), iso(0.95, y0 + 0.3, top + 3), iso(0.95, y1 - 0.38, top + 3), iso(0.72, y1 - 0.38, top + 5))} />
      <circle className="iso-printer-light" cx={lx} cy={ly} r={1.6} />
    </g>
  )
}

/** The lounge's rug, under the sofa's front and its table. */
export function Rug({ iso, room }: { iso: Iso; room: Room }) {
  const { x0, x1, y0, y1 } = room.lounge.rug
  const i = 0.16
  return (
    <g className="iso-rug">
      <polygon className="iso-rug-base" points={pts(iso(x0, y0), iso(x1, y0), iso(x1, y1), iso(x0, y1))} />
      <polygon className="iso-rug-line" points={pts(iso(x0 + i, y0 + i), iso(x1 - i, y0 + i), iso(x1 - i, y1 - i), iso(x0 + i, y1 - i))} />
    </g>
  )
}

/** The lounge's sofa, its back against the window wall, with a cushion. */
export function Sofa({ iso, room }: { iso: Iso; room: Room }) {
  const { x0, x1, y0, y1 } = room.lounge.sofa
  const arm = 0.28
  const mid = (x0 + x1) / 2
  const feet = [x0 + 0.05, x1 - 0.15].flatMap((fx) => [y0 + 0.05, y1 - 0.15].map((fy) => [fx, fy] as const))
  return (
    <g className="iso-sofa">
      <Shadow iso={iso} x0={x0} y0={y0} x1={x1 + 0.1} y1={y1 + 0.12} />
      {feet.map(([fx, fy]) => (
        <Box key={`${fx}-${fy}`} iso={iso} kind="iso-leg" x0={fx} y0={fy} x1={fx + 0.1} y1={fy + 0.1} z0={0} z1={4} />
      ))}
      <Box iso={iso} kind="iso-sofa" x0={x0} y0={y0} x1={x1} y1={y0 + arm} z0={4} z1={32} />
      <Box iso={iso} kind="iso-sofa" x0={x0} y0={y0} x1={x0 + arm} y1={y1} z0={4} z1={21} />
      <Box iso={iso} kind="iso-sofa-seat" x0={x0 + arm} y0={y0 + arm} x1={x1 - arm} y1={y1} z0={4} z1={13} />
      <line className="iso-seam" x1={iso(mid, y0 + arm, 13)[0]} y1={iso(mid, y0 + arm, 13)[1]} x2={iso(mid, y1, 13)[0]} y2={iso(mid, y1, 13)[1]} />
      <line className="iso-seam" x1={iso(mid, y0 + arm, 14)[0]} y1={iso(mid, y0 + arm, 14)[1]} x2={iso(mid, y0 + arm, 31)[0]} y2={iso(mid, y0 + arm, 31)[1]} />
      <Box iso={iso} kind="iso-pillow" x0={x0 + arm + 0.05} y0={y0 + arm} x1={x0 + arm + 0.4} y1={y0 + arm + 0.14} z0={13} z1={27} />
      <Box iso={iso} kind="iso-sofa" x0={x1 - arm} y0={y0} x1={x1} y1={y1} z0={4} z1={21} />
    </g>
  )
}

/** The low table in front of the sofa, with a magazine and a mug on it. */
export function CoffeeTable({ iso, room }: { iso: Iso; room: Room }) {
  const { x0, x1, y0, y1 } = room.lounge.table
  const top = 13
  const legs = [x0 + 0.06, x1 - 0.14].flatMap((lx) => [y0 + 0.06, y1 - 0.14].map((ly) => [lx, ly] as const))
  const [mx, my] = iso(x1 - 0.3, y0 + 0.3, top)
  return (
    <g className="iso-table">
      <Shadow iso={iso} x0={x0} y0={y0} x1={x1 + 0.08} y1={y1 + 0.1} />
      {legs.map(([lx, ly]) => (
        <Box key={`${lx}-${ly}`} iso={iso} kind="iso-leg" x0={lx} y0={ly} x1={lx + 0.08} y1={ly + 0.08} z0={0} z1={top - 2} />
      ))}
      <Box iso={iso} kind="iso-table-top" x0={x0} y0={y0} x1={x1} y1={y1} z0={top - 2} z1={top} />
      <polygon className="iso-magazine" points={pts(iso(x0 + 0.2, y0 + 0.18, top), iso(x0 + 0.62, y0 + 0.12, top), iso(x0 + 0.68, y1 - 0.12, top), iso(x0 + 0.26, y1 - 0.06, top))} />
      <Mug cx={mx} cy={my} />
    </g>
  )
}

/** Books on a shelf: each as wide (in hundredths of a tile) and tall as given; 0 wide leaves a gap. */
const SHELVES: [number, number][][] = [
  [[12, 17], [9, 15], [11, 18], [10, 16], [0, 0], [13, 14], [9, 17], [12, 16]],
  [[10, 15], [12, 18], [9, 14], [11, 17], [12, 15], [0, 0], [0, 0], [10, 18], [11, 13]],
  [[0, 0], [13, 16], [10, 18], [9, 15], [12, 17], [10, 14], [11, 16]],
  [[11, 17], [9, 13], [12, 16], [0, 0], [10, 18], [13, 15], [9, 16]],
]

/** The bookshelf at the aisle's back end: four shelves of books, and a plant on top, against the window wall. */
export function Bookshelf({ iso, room }: { iso: Iso; room: Room }) {
  const { x0, x1, y0, y1 } = room.lounge.shelf
  const rows = 4
  const height = rows * 23 + 4
  const face = (a: number, b: number, s: number, e: number, kind: string, key?: string) => (
    <polygon key={key} className={kind} points={pts(iso(a, y1, s), iso(b, y1, s), iso(b, y1, e), iso(a, y1, e))} />
  )
  let n = 0
  return (
    <g className="iso-bookshelf">
      <Shadow iso={iso} x0={x0} y0={y0} x1={x1 + 0.12} y1={y1 + 0.14} />
      <Box iso={iso} kind="iso-shelf" x0={x0} y0={y0} x1={x1} y1={y1} z0={0} z1={height} />
      {SHELVES.slice(0, rows).map((books, k) => {
        const s = 5 + k * 23
        let x = x0 + 0.08
        return (
          <g key={k}>
            {face(x0 + 0.07, x1 - 0.07, s, s + 20, 'iso-shelf-back')}
            {books.map(([w, h], b) => {
              const at = x
              x += (w || 9) / 100 + 0.012
              return w === 0 || x > x1 - 0.07 ? null : face(at, at + w / 100, s, s + h, `iso-book iso-book-${(n++ % 5) + 1}`, String(b))
            })}
          </g>
        )
      })}
      <Plant iso={iso} x={x0 + 0.35} y={(y0 + y1) / 2} z={height} size={0.42} />
    </g>
  )
}

/** The toggles on the control panel, from the top: on or off; the last turns on while the panel is pointed at. */
const SWITCHES = [true, false, true, false]

/**
 * The control panel on the left wall, where the settings are: a small
 * screen, and rows of switches, as in a settings page. Pointed at (hover),
 * it lights up and its last switch turns on; the button over it opens the
 * settings (see Office).
 */
export function ControlPanel({ iso, room, hover }: { iso: Iso; room: Room; hover: boolean }) {
  const { y0, y1 } = room.panel
  const [z0, z1] = [28, 84]
  const x = 0.14
  // Drawn on its face: u along the wall toward the back, v down; (0, 0) is its top front corner.
  const [ox, oy] = iso(x, y1, z1)
  const w = (y1 - y0) * T
  const h = z1 - z0
  return (
    <g className={`iso-panel${hover ? ' is-hover' : ''}`}>
      <Box iso={iso} kind="iso-panel-box" x0={0.02} y0={y0} x1={x} y1={y1} z0={z0} z1={z1} />
      <g transform={`matrix(1 -0.5 0 1 ${ox.toFixed(1)} ${oy.toFixed(1)})`}>
        <rect className="iso-panel-face" x={2} y={2} width={w - 4} height={h - 4} rx={3} />
        <rect className="iso-panel-screen" x={6} y={6} width={w - 12} height={12} rx={1.5} />
        <path className="iso-panel-graph" d={`M9 14 l5 -3 l4 2 l5 -5 l4 3 l${(w - 36).toFixed(1)} -2`} />
        {SWITCHES.map((on, k) => {
          const y = 25 + k * 8.5
          const lit = on || (hover && k === SWITCHES.length - 1)
          return (
            <g key={k} className={lit ? 'is-on' : undefined}>
              <rect className="iso-panel-label" x={6} y={y - 1} width={w * (k % 2 ? 0.34 : 0.44)} height={2.4} rx={1.2} />
              <rect className="iso-panel-switch" x={w - 19} y={y - 3.2} width={13} height={6.8} rx={3.4} />
              <circle className="iso-panel-knob" cx={lit ? w - 9.6 : w - 15.4} cy={y + 0.2} r={2.6} />
            </g>
          )
        })}
      </g>
    </g>
  )
}
