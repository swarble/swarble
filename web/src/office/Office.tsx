import { Fragment, useRef, useState, type CSSProperties, type ReactNode } from 'react'
import { cardAnchor } from '../AgentCard'
import type { Agent, Handoff, Run, Unread } from '../api'
import { FaceArt, faceOf, shade, toneOf, type Face, type Mood } from '../avatars'
import { plain, postURL, queueText, waits, waitsFor, type Issue } from '../format'
import { locale, t } from '../i18n'
import { ClockIcon, FitIcon, MutedIcon, PlusIcon, SoundIcon, ZoomInIcon, ZoomOutIcon } from '../icons'
import { Bookshelf, Box, CoffeeTable, ControlPanel, Counter, Mug, Plant, Printer, Rug, Sofa, WaterCooler, Whiteboard } from './furniture'
import { usePanZoom, type PanZoom } from './panzoom'
import { DESK, DESK_FRONT, HEAD, HEAD_R, layoutFor, pts, SEAT, SLAB, WALL, type Iso, type Pt, type Room } from './room'
import { useDeskSounds, useMuted } from './sounds'
import { useStrolls, type Errand, type Floor, type Leg, type Reach } from './strolls'
import { Walker, WalkerName } from './Walker'

// The office: the agents as people at their desks, in an isometric room.

/** How an agent is doing, as the office shows it. */
export interface Presence {
  /** working: on a run; queued: a run waits its turn; failed: its last run failed. */
  status: 'working' | 'queued' | 'idle' | 'failed'
  /** Why it can't run, if it can't: its runner isn't installed, or its AI provider isn't set up. */
  blocked: string
  /** What keeps it from working, the worst first: at all, or in part (see issuesOf). */
  issues: Issue[]
  /** Why it dozes: an admin turned its runner off; '' if it doesn't. */
  asleep: string
  /** What it works on, or waits to: the task, while it isn't idle. */
  line: string
  /** It finished a task a moment ago. */
  done: boolean
  /** Its runs whose answer asks something nobody has answered yet, newest first. */
  asking: Run[]
  /** The work it gave colleagues and waits for, oldest first. */
  waiting: Handoff[]
  /** How many of its tasks wait their turn, and since when the oldest has. */
  queued: number
  queuedSince: number
  /** How many tasks it has: the one it works on, and those that wait. */
  todos: number
  /** What it said that the person signed in hasn't read. */
  unread: Unread | null
}

export const IDLE: Presence = {
  status: 'idle',
  blocked: '',
  issues: [],
  asleep: '',
  line: '',
  done: false,
  asking: [],
  waiting: [],
  queued: 0,
  queuedSince: 0,
  todos: 0,
  unread: null,
}

/** From how many tasks an agent's name says how many it has: one or two is no news. */
const SHOWN_QUEUE = 3

/** Whether it waits for an answer, with nothing else to do at its desk: then it waves for someone to come. */
const waiting = (pr: Presence) => pr.asking.length > 0 && pr.status !== 'working' && !pr.blocked && !pr.asleep

/** What an agent's face shows of how it is doing: asleep while its runner is off, worried when it can't work or failed, focused on its work. */
function moodOf(pr: Presence): Mood | undefined {
  if (pr.asleep) return 'asleep'
  if (pr.blocked || pr.status === 'failed') return 'worried'
  if (pr.status === 'working') return 'focused'
  return undefined
}

/** The status pill's text: nothing while idle. */
function statusLabel(pr: Presence) {
  return { working: t.office.status.working, queued: t.office.status.queued, failed: t.office.status.failed, idle: '' }[pr.status]
}

const clip = (s: string, n: number) => (s.length > n ? `${s.slice(0, n - 1).trimEnd()}…` : s)

/**
 * A rhythm of its own for each agent sitting idle: a round between 64 and
 * 80 seconds, and a wait into it, the same for an agent every time, so the
 * agents don't all move together.
 */
function idleRhythm(id: string): CSSProperties {
  let h = 0
  for (const c of id) h = (h * 31 + c.charCodeAt(0)) >>> 0
  const round = 64 + ((h >>> 8) % 17)
  return { '--idle-delay': `-${h % round}s`, '--idle-round': `${round}s` } as CSSProperties
}

/** Whether it waits for colleagues it gave work, with nothing else to show at its desk. */
const waitsOnColleagues = (pr: Presence) => pr.waiting.length > 0 && pr.status === 'idle' && !pr.blocked && pr.asking.length === 0

/** The post of the newest work an agent waits for. */
const postOf = (work: Handoff[]) => `#/posts/${work.at(-1)?.root_id ?? ''}`

/** Whether an agent is free to get up: idle, awake, with nothing to show at its desk or say, and no answer to wait for. */
const free = (pr: Presence) => pr.status === 'idle' && !pr.blocked && !pr.asleep && !pr.unread && pr.asking.length === 0 && pr.waiting.length === 0

/** Where a desk's paper lies, from the desk's corner: on its right, past the mouse. */
type Spread = { x0: number; x1: number; y0: number; y1: number }
const SHEET: Spread = { x0: 2.56, x1: 3.2, y0: 1.98, y1: 2.64 }
/** A desk's mouse pad, right of the laptop at the near edge, and the middle of the mouse on it. */
const PAD: Spread = { x0: 2.6, x1: 3.0, y0: 1.56, y1: 1.9 }
const MOUSE: Pt = [2.8, 1.72]

/**
 * The office: an isometric room with a desk for each agent. The left wall
 * has the company's name, a whiteboard, a water cooler, a printer, the
 * control panel that opens the settings (onSettings) and a coffee corner at
 * its front end; a bookshelf stands at the back of the aisle right of the
 * desks, and a lounge with a sofa in front of them. An agent's desk lights
 * up while it works, and shows loudly when it can't work; one that waits for
 * an answer to its question waves, a "?" over its head, and its plate opens
 * the question; an idle one looks around, sips its coffee, checks its phone,
 * thinks and reads, and now and then gets up for a stroll (see useStrolls),
 * its name over its head, with how many tasks it has once there are more
 * than two. What it said that hasn't been read shows in a speech bubble over
 * it; while its runner is turned off, it dozes, in grey.
 * Clicking an agent opens its card (onOpen, with where its head and name are), and
 * selected marks the agent whose card is open; its plate, when it can't
 * work, says what keeps it, and goes to the fix (onFix). Until there is an agent, an empty desk waits
 * for one, which onNew starts. The office has its sounds (see sounds.ts),
 * with a button at its top left to mute them. The floor fills the page, and
 * can be dragged around and zoomed (see panzoom.ts).
 */
export function Office({
  agents,
  presence,
  company,
  header,
  selected,
  onOpen,
  onFix,
  onNew,
  onSettings,
}: {
  agents: Agent[]
  presence: ReadonlyMap<string, Presence>
  /** Painted on the wall. */
  company: string
  /** Shown over the floor, at its top. */
  header?: ReactNode
  /** The agent whose card is open, if any. */
  selected?: string
  onOpen: (a: Agent, anchor: DOMRect) => void
  /** Goes to the fix of what keeps agent a from working. */
  onFix: (a: Agent, issue: Issue) => void
  /** Starts a new agent, from the empty desk; absent for none. */
  onNew?: () => void
  onSettings: () => void
}) {
  const [hover, setHover] = useState<number | null>(null)
  const [panelHover, setPanelHover] = useState(false)
  const frame = useRef<HTMLElement>(null)
  const stage = useRef<HTMLDivElement>(null)
  const zoom = usePanZoom(frame, stage)
  const freeDesk = agents.length === 0
  const room = layoutFor(agents.length + (freeDesk ? 1 : 0))
  const { vbw, vbh, iso, desks, lounge } = room
  /** Places an overlay at a point of the scene. */
  const at = ([x, y]: Pt): CSSProperties => ({ left: `${(x / vbw) * 100}%`, top: `${(y / vbh) * 100}%` })
  const pr = (a: Agent) => presence.get(a.id) ?? IDLE

  const places = desks.map((d, i) => ({ key: agents[i]?.id ?? 'free', a: agents[i], d }))
  const idle = new Set(agents.filter((a) => free(pr(a))).map((a) => a.id))

  // What stands on the floor, back to front by how far along y it reaches
  // (y1), and how far along x (x1). Someone sitting on the sofa is in front
  // of its back.
  const { sofa, table, plant, shelf } = lounge
  const things: (Reach & { key: string; seat?: number })[] = [
    { key: 'shelf', x1: shelf.x1, y1: shelf.y1 },
    { key: 'sofa', x1: sofa.x1, y1: sofa.y0 + 0.28 },
    { key: 'plant', x1: plant[0] + 0.4, y1: plant[1] + 0.4 },
    { key: 'table', x1: table.x1, y1: table.y1 },
    ...places.map(({ key, d }, i) => ({ key, x1: d.x + 3.3, y1: d.y + DESK_FRONT, seat: i })),
    { key: 'corner', x1: 0.9, y1: room.D - 0.4 },
  ].sort((a, b) => a.y1 - b.y1)

  const floor: Floor = {
    desks: places.flatMap(({ a, d }) => (a ? [{ id: a.id, x: d.x, y: d.y }] : [])),
    places: room.places,
    lane: room.lane,
    windowWay: room.windowWay,
    aisle: room.aisle,
    fronts: things.map(({ x1, y1 }) => ({ x1, y1 })),
  }
  // Work given colleagues lately, for the agents that gave it to take over.
  const errands: Errand[] = agents.flatMap((a) => pr(a).waiting.map((h) => ({ id: a.id, to: h.to_agent, key: h.id, at: h.created_at })))
  // Those out of their chairs: strolling, taking work over, or hurrying back to it.
  const strolls = useStrolls(floor, idle, errands)
  const away = new Set(strolls.map((s) => s.id))
  // Sounds come from where they happen: left, in the middle or right of the room.
  const pan = (x: number) => ((x / vbw) * 2 - 1) * 0.8
  const unread = new Map(agents.flatMap((a) => (pr(a).unread ? [[a.id, pr(a).unread!] as const] : [])))
  useDeskSounds(
    places.flatMap(({ a, d }) => (a ? [{ id: a.id, pan: pan(iso(d.x + 2, d.y + 1)[0]), away: away.has(a.id) }] : [])),
    presence,
    unread,
  )
  // A stroller is drawn just before the first thing that isn't behind it:
  // something is behind it when it is further along x or along y.
  const layerOf = (leg: Leg) => {
    const [x, y] = [(leg.from[0] + leg.to[0]) / 2, (leg.from[1] + leg.to[1]) / 2]
    const i = things.findIndex((t) => x < t.x1 && y < t.y1)
    return i < 0 ? things.length : i
  }
  const walkers = (layer: number) =>
    strolls
      .filter((s) => layerOf(s.legs[s.at]) === layer)
      .map((s) => <Walker key={`${s.n}-${s.at}`} stroll={s} face={faceOf(agents.find((a) => a.id === s.id) ?? { id: s.id })} iso={iso} pan={pan} />)
  // Its name over the names of the desks behind it, under those in front of it.
  const walkerDepth = (leg: Leg) => ({ '--z': things.slice(0, layerOf(leg)).filter((t) => t.seat !== undefined).length * 10 + 7 }) as CSSProperties

  const draw = (key: string) => {
    switch (key) {
      case 'sofa':
        return <Sofa iso={iso} room={room} />
      case 'plant':
        return <Plant iso={iso} x={plant[0]} y={plant[1]} size={1.2} />
      case 'shelf':
        return <Bookshelf iso={iso} room={room} />
      case 'table':
        return <CoffeeTable iso={iso} room={room} />
      case 'corner':
        return <Plant iso={iso} x={0.5} y={room.D - 0.8} />
    }
    const i = places.findIndex((x) => x.key === key)
    const { a, d } = places[i]
    if (!a) return <DeskArt iso={iso} x={d.x} y={d.y} presence={null} hover={hover === i} onClick={onNew} />
    return <DeskArt iso={iso} x={d.x} y={d.y} agent={a} presence={pr(a)} hover={hover === i || selected === a.id} away={away.has(a.id)} />
  }

  const [px0, px1] = [iso(0.14, room.panel.y1)[0], iso(0.14, room.panel.y0)[0]]
  const [py0, py1] = [iso(0.14, room.panel.y0, 84)[1], iso(0.14, room.panel.y1, 28)[1]]
  return (
    <div className="office">
      {/* The floor fills the page; at rest it shows whole in what the bars over it leave. */}
      <section
        ref={frame}
        className={`iso-office${zoom.moved ? ' is-moved' : ''}${zoom.active ? ' is-dragging' : ''}`}
        aria-label={t.office.floor}
        style={{ '--vbw': vbw, '--ratio': vbw / vbh } as CSSProperties}
      >
        <div className="iso-fit">
          <div className="iso-stage" ref={stage}>
            <svg className="iso-svg" viewBox={`0 0 ${vbw} ${vbh}`} aria-hidden="true">
              <defs>
                {/* a screen's light fades out at its edge; WebKit doesn't blur SVG shapes with CSS */}
                <radialGradient id="iso-light">
                  <stop className="iso-light-stop" offset="0" />
                  <stop className="iso-light-stop" offset="0.5" stopOpacity="0.8" />
                  <stop className="iso-light-stop" offset="1" stopOpacity="0" />
                </radialGradient>
              </defs>
              <RoomArt room={room} name={company} />
              <Rug iso={iso} room={room} />
              <Whiteboard iso={iso} room={room} />
              <WaterCooler iso={iso} room={room} />
              <Printer iso={iso} room={room} />
              <ControlPanel iso={iso} room={room} hover={panelHover} />
              <Counter iso={iso} room={room} />
              {things.map((t, i) => (
                <Fragment key={t.key}>
                  {walkers(i)}
                  {draw(t.key)}
                </Fragment>
              ))}
              {walkers(things.length)}
            </svg>
            <ul className="iso-overlays" aria-label={t.office.desks}>
              {places.map(({ a, d }, i) =>
                // Desks further front stack over the ones behind them; the labels over all the heads, in bands (see .iso-overlays).
                a ? (
                  <Seat
                    key={a.id}
                    agent={a}
                    agents={agents}
                    presence={pr(a)}
                    lifted={hover === i}
                    selected={selected === a.id}
                    away={away.has(a.id)}
                    iso={iso}
                    x={d.x}
                    y={d.y}
                    at={at}
                    depth={{ '--z': (i + 1) * 10 } as CSSProperties}
                    vbw={vbw}
                    vbh={vbh}
                    onHover={(on) => setHover(on ? i : null)}
                    onOpen={(anchor) => onOpen(a, anchor)}
                    onFix={(issue) => onFix(a, issue)}
                  />
                ) : (
                  <FreeSeat
                    key="free"
                    iso={iso}
                    x={d.x}
                    y={d.y}
                    at={at}
                    depth={{ '--z': (i + 1) * 10 } as CSSProperties}
                    vbw={vbw}
                    vbh={vbh}
                    lifted={hover === i}
                    onHover={(on) => setHover(on ? i : null)}
                    onNew={onNew}
                  />
                ),
              )}
              {strolls.map((s) => {
                const a = agents.find((x) => x.id === s.id)
                return a ? (
                  <WalkerName key={`${s.n}-${s.at}`} stroll={s} name={a.name} role={a.title} iso={iso} at={at} depth={walkerDepth(s.legs[s.at])} />
                ) : null
              })}
              <li style={{ '--z': 5 } as CSSProperties}>
                <button
                  type="button"
                  className="iso-panel-hit"
                  style={{ ...at([px0, py0]), width: `${((px1 - px0) / vbw) * 100}%`, height: `${((py1 - py0) / vbh) * 100}%` }}
                  onClick={onSettings}
                  onMouseEnter={() => setPanelHover(true)}
                  onMouseLeave={() => setPanelHover(false)}
                  onFocus={() => setPanelHover(true)}
                  onBlur={() => setPanelHover(false)}
                  aria-label={t.office.settings}
                  title={t.office.settingsAbout}
                />
              </li>
            </ul>
          </div>
        </div>
        <MuteButton />
        <ZoomControls zoom={zoom} />
      </section>
      {header && <div className="office-over office-over-top">{header}</div>}
    </div>
  )
}

/** Mutes the office's sounds, or turns them back on. */
function MuteButton() {
  const [muted, setMuted] = useMuted()
  return (
    <button
      type="button"
      className="iso-mute"
      onClick={() => setMuted(!muted)}
      aria-pressed={muted}
      aria-label={t.office.mute}
      title={muted ? t.office.muted : t.office.mute}
    >
      {muted ? <MutedIcon size={16} /> : <SoundIcon size={16} />}
    </button>
  )
}

/** The empty desk's HTML: where a head would be, a "+" that starts an agent, and a plate saying so. */
function FreeSeat({
  iso,
  x,
  y,
  at,
  depth,
  vbw,
  vbh,
  lifted,
  onHover,
  onNew,
}: {
  iso: Iso
  x: number
  y: number
  at: (pt: Pt) => CSSProperties
  depth: CSSProperties
  vbw: number
  vbh: number
  lifted: boolean
  onHover: (on: boolean) => void
  onNew?: () => void
}) {
  if (!onNew) {
    return (
      <li style={depth}>
        <span className="iso-plate iso-plate-free" style={at(iso(x + 2, y + 2.95))}>
          {t.office.freeDesk}
        </span>
      </li>
    )
  }
  return (
    <li className={`iso-free${lifted ? ' is-lifted' : ''}`} style={depth} onMouseEnter={() => onHover(true)} onMouseLeave={() => onHover(false)}>
      <span className="iso-hire-head" style={at(iso(x + 2, y + 1.0, HEAD - 8))} aria-hidden="true">
        <PlusIcon />
      </span>
      <button
        type="button"
        className="iso-hit"
        style={hitBox(iso, x, y, at, vbw, vbh)}
        onClick={onNew}
        aria-label={t.office.freeDeskStart}
      />
      <button type="button" className="iso-plate iso-plate-hire" style={at(iso(x + 2, y + 2.95))} onClick={onNew} tabIndex={-1}>
        {t.office.startFirst}
      </button>
    </li>
  )
}

/** Zooms the floor in and out, and once it is moved, fits the whole office back in. */
function ZoomControls({ zoom }: { zoom: PanZoom }) {
  return (
    <div className="iso-controls" role="group" aria-label={t.office.zoom}>
      <button type="button" onClick={zoom.zoomIn} disabled={!zoom.canZoomIn} aria-label={t.office.zoomIn} title={t.office.zoomInHelp}>
        <ZoomInIcon />
      </button>
      <button type="button" onClick={zoom.zoomOut} disabled={!zoom.canZoomOut} aria-label={t.office.zoomOut} title={t.office.zoomOut}>
        <ZoomOutIcon />
      </button>
      {zoom.moved && (
        <button type="button" onClick={zoom.fit} aria-label={t.office.fit} title={t.office.fitHelp}>
          <FitIcon />
        </button>
      )}
    </div>
  )
}

/** The click target over a desk and who sits at it. */
function hitBox(iso: Iso, x: number, y: number, at: (pt: Pt) => CSSProperties, vbw: number, vbh: number): CSSProperties {
  const left = iso(x + 0.7, y + 2.7)[0]
  const right = iso(x + 3.3, y + 1.5)[0]
  const top = iso(x + 2, y + 1.0, HEAD)[1] - HEAD_R - 20
  const bottom = iso(x + 3.3, y + 2.7)[1]
  return { ...at([left, top]), width: `${((right - left) / vbw) * 100}%`, height: `${((bottom - top) / vbh) * 100}%` }
}

/** The floor, the two back walls, the windows, and the company's name on the left wall. */
function RoomArt({ room, name }: { room: Room; name: string }) {
  const { W, D, iso, windows } = room
  const tiles: ReactNode[] = []
  for (let i = 0; i < W; i++) {
    for (let j = 0; j < D; j++) {
      tiles.push(
        <polygon
          key={`${i}-${j}`}
          className={(i + j) % 2 ? 'iso-tile-b' : 'iso-tile-a'}
          points={pts(iso(i, j), iso(i + 1, j), iso(i + 1, j + 1), iso(i, j + 1))}
        />,
      )
    }
  }
  const wallT = 0.3 // the walls' thickness, in tiles
  // The name runs along the middle of the left wall, over what stands against it.
  const label = t.office.wallName(name || 'Swarble').toLocaleUpperCase(locale()) // i18n-ignore: the brand, when the company has no name
  const fontSize = Math.min(20, ((D - 0.8) * 35) / Math.max(label.length * 0.72, 1))
  const [lx, ly] = iso(0, D / 2, WALL * 0.76)

  return (
    <g>
      {/* the floor's front edges, then the tiles */}
      <polygon className="iso-slab-left" points={pts(iso(0, D), iso(W, D), iso(W, D, -SLAB), iso(0, D, -SLAB))} />
      <polygon className="iso-slab-right" points={pts(iso(W, 0), iso(W, D), iso(W, D, -SLAB), iso(W, 0, -SLAB))} />
      {tiles}
      {/* the left wall (x = 0) with the company's name, and the window wall (y = 0) */}
      <polygon className="iso-wall-left" points={pts(iso(0, 0), iso(0, D), iso(0, D, WALL), iso(0, 0, WALL))} />
      <polygon className="iso-wall-right" points={pts(iso(0, 0), iso(W, 0), iso(W, 0, WALL), iso(0, 0, WALL))} />
      <polygon className="iso-skirting" points={pts(iso(0, 0), iso(0, D), iso(0, D, 7), iso(0, 0, 7))} />
      <polygon className="iso-skirting" points={pts(iso(0, 0), iso(W, 0), iso(W, 0, 7), iso(0, 0, 7))} />
      <text
        className="iso-wall-name"
        transform={`matrix(1 -0.5 0 1 ${lx.toFixed(1)} ${ly.toFixed(1)})`}
        textAnchor="middle"
        dominantBaseline="central"
        fontSize={fontSize.toFixed(1)}
      >
        {label}
      </text>
      {windows.map((a, k) => {
        const b = a + 1.4
        const m = (a + b) / 2
        return (
          <g key={k}>
            <polygon className="iso-frame" points={pts(iso(a, 0, 44), iso(b, 0, 44), iso(b, 0, 114), iso(a, 0, 114))} />
            <polygon className="iso-glass" points={pts(iso(a + 0.09, 0, 49), iso(b - 0.09, 0, 49), iso(b - 0.09, 0, 109), iso(a + 0.09, 0, 109))} />
            <polygon className="iso-shine" points={pts(iso(a + 0.2, 0, 60), iso(a + 0.45, 0, 60), iso(a + 0.8, 0, 104), iso(a + 0.55, 0, 104))} />
            <line className="iso-mullion" x1={iso(m, 0, 49)[0]} y1={iso(m, 0, 49)[1]} x2={iso(m, 0, 109)[0]} y2={iso(m, 0, 109)[1]} />
            <line
              className="iso-mullion"
              x1={iso(a + 0.09, 0, 80)[0]}
              y1={iso(a + 0.09, 0, 80)[1]}
              x2={iso(b - 0.09, 0, 80)[0]}
              y2={iso(b - 0.09, 0, 80)[1]}
            />
            <polygon
              className="iso-sill"
              points={pts(iso(a - 0.06, 0, 44), iso(b + 0.06, 0, 44), iso(b + 0.06, 0.18, 44), iso(a - 0.06, 0.18, 44))}
            />
          </g>
        )
      })}
      {/* the walls' tops and open ends */}
      <polygon className="iso-wall-top" points={pts(iso(-wallT, -wallT, WALL), iso(W, -wallT, WALL), iso(W, 0, WALL), iso(0, 0, WALL))} />
      <polygon className="iso-wall-top" points={pts(iso(-wallT, -wallT, WALL), iso(0, 0, WALL), iso(0, D, WALL), iso(-wallT, D, WALL))} />
      <polygon className="iso-wall-end" points={pts(iso(W, -wallT), iso(W, 0), iso(W, 0, WALL), iso(W, -wallT, WALL))} />
      <polygon className="iso-wall-end" points={pts(iso(-wallT, D), iso(0, D), iso(0, D, WALL), iso(-wallT, D, WALL))} />
    </g>
  )
}

/** A paper lying on a desk at height z, with a few lines written on it. */
function Sheet({ iso, x, y, z }: { iso: Iso; x: number; y: number; z: number }) {
  const { x0, x1, y0, y1 } = SHEET
  const top = z + 0.8
  // Lines along x, a margin in from its edges; the last is shorter.
  const lines = [0.2, 0.34, 0.48, 0.62].map((f, i, all) => {
    const ly = y + y0 + (y1 - y0) * f
    const end = x + x1 - 0.1 - (i === all.length - 1 ? (x1 - x0) * 0.35 : 0)
    return pts(iso(x + x0 + 0.1, ly, top), iso(end, ly, top))
  })
  return (
    <g className="iso-sheet">
      <Box iso={iso} kind="iso-sheet" x0={x + x0} y0={y + y0} x1={x + x1} y1={y + y1} z0={z} z1={top} />
      {lines.map((l) => (
        <polyline key={l} className="iso-sheet-line" points={l} />
      ))}
    </g>
  )
}

/**
 * A desk with a laptop, and a chair behind it. An agent sits on the chair
 * facing out of the room, in the shirt of its face, its hands on the laptop
 * and its mouse (its head is HTML, see Seat); its mug stands on the desk.
 * While it works, its screen lights up over the lid, and it uses its
 * laptop: it types, as lines of what it writes rise off its screen, then
 * takes the mouse, moves it and clicks, and the screen changes; now and
 * then it stops to think and to check a sheet (see the work-* animations).
 * While it waits for an answer, it waves now and then (see the call-*
 * animations). While it is out for a stroll (away), its chair is empty. An
 * empty desk has its chair pushed in.
 */
function DeskArt({
  iso,
  x,
  y,
  agent,
  presence: pr,
  hover,
  away = false,
  onClick,
}: {
  iso: Iso
  x: number
  y: number
  agent?: Agent
  presence: Presence | null
  hover: boolean
  away?: boolean
  onClick?: () => void
}) {
  const empty = !agent
  const cy = empty ? y + 0.45 : y // the chair is pushed in at an empty desk
  const [dx0, dx1] = [0.7, 3.3]
  const legs: [number, number][] = [
    [x + dx0 + 0.08, y + 1.58],
    [x + dx1 - 0.2, y + 1.58],
    [x + dx0 + 0.08, y + 2.5],
    [x + dx1 - 0.2, y + 2.5],
  ]
  const [bx, by] = iso(x + 2, y + 1.0, SEAT)
  const [mx, my] = iso(x + 1.05, y + 1.8, DESK)
  const face = agent ? faceOf(agent) : undefined
  const cls = [
    'iso-desk',
    agent ? `tone-${toneOf(agent)}` : 'iso-desk-free',
    pr ? `is-${pr.status}` : '',
    pr?.blocked ? 'alert-blocked' : '',
    pr?.asleep ? 'is-asleep' : '',
    pr && waiting(pr) ? 'is-asking' : '',
    hover ? 'hover' : '',
    away ? 'is-away' : '',
  ]
    .filter(Boolean)
    .join(' ')
  return (
    <g className={cls} style={agent ? idleRhythm(agent.id) : undefined} onClick={onClick}>
      <polygon
        className="iso-spot"
        points={pts(iso(x + 0.25, y + 0.15), iso(x + 3.75, y + 0.15), iso(x + 3.75, y + 3.45), iso(x + 0.25, y + 3.45))}
      />
      <polygon
        className="iso-shadow"
        points={pts(iso(x + 0.85, y + 1.65), iso(x + 3.45, y + 1.65), iso(x + 3.45, y + 2.9), iso(x + 0.85, y + 2.9))}
      />
      {/* chair: post, seat, back */}
      <Box iso={iso} kind="iso-chair" x0={x + 1.93} y0={cy + 0.86} x1={x + 2.07} y1={cy + 1.0} z0={0} z1={SEAT - 3} />
      <Box iso={iso} kind="iso-chair" x0={x + 1.58} y0={cy + 0.55} x1={x + 2.42} y1={cy + 1.35} z0={SEAT - 3} z1={SEAT} />
      <Box iso={iso} kind="iso-chair-back" x0={x + 1.62} y0={cy + 0.42} x1={x + 2.38} y1={cy + 0.56} z0={SEAT} z1={SEAT + (empty ? 20 : 16)} />
      {/* the body of who sits here; the desk in front hides its lap */}
      {face && !away && <Figure bx={bx} by={by} face={face} />}
      {/* desk: legs and top */}
      {legs.map(([lx, ly]) => (
        <Box key={`${lx}-${ly}`} iso={iso} kind="iso-leg" x0={lx} y0={ly} x1={lx + 0.12} y1={ly + 0.12} z0={0} z1={DESK - 4} />
      ))}
      <Box iso={iso} kind="iso-top" x0={x + dx0} y0={y + 1.5} x1={x + dx1} y1={y + 2.7} z0={DESK - 4} z1={DESK} />
      {/* laptop: the screen faces the agent, so we see the lid's back, the screen's light over it, and the hands on the keys only beside it */}
      <Box iso={iso} kind="iso-laptop" x0={x + 1.6} y0={y + 1.62} x1={x + 2.4} y1={y + 2.12} z0={DESK} z1={DESK + 1.5} />
      {face && <MouseArt iso={iso} x={x} y={y} />}
      {face && !away && <Hands bx={bx} by={by} face={face} mouse={iso(x + MOUSE[0], y + MOUSE[1], DESK + 2)} />}
      {face && <ScreenLight at={iso(x + 2, y + 2.08, DESK + 17)} />}
      <Box iso={iso} kind="iso-lid" x0={x + 1.6} y0={y + 2.08} x1={x + 2.4} y1={y + 2.14} z0={DESK + 1.5} z1={DESK + (empty ? 3 : 18)} />
      {!empty && <circle className="iso-logo" cx={iso(x + 2, y + 2.14, DESK + 10)[0]} cy={iso(x + 2, y + 2.14, DESK + 10)[1]} r={2} />}
      {/* while it works, lines of what it writes rise off its screen */}
      {face && <CodeLines at={iso(x + 1.72, y + 2.1, DESK + 20)} />}
      {/* its mug, which it takes in hand for a sip, and on a stroll */}
      {face && !away && <Mug cx={mx} cy={my} className="iso-desk-mug" />}
      {face && <Sheet iso={iso} x={x} y={y} z={DESK} />}
    </g>
  )
}

/** Lines of what an agent writes, rising off the far edge of its screen at (x, y) one after another, clear of it, fading as they go; they show only while it works. */
function CodeLines({ at: [x, y] }: { at: Pt }) {
  const lines = [
    { dx: -3, w: 13, ink: 'blue' },
    { dx: 0, w: 9, ink: 'green' },
    { dx: -4, w: 16, ink: 'violet' },
    { dx: -1, w: 10, ink: 'amber' },
  ]
  return (
    <g className="iso-code" aria-hidden="true">
      {lines.map((l, i) => (
        <rect key={i} className={`iso-code-line code-${l.ink}`} x={x + l.dx} y={y - 3} width={l.w} height={3.4} rx={1.7} />
      ))}
    </g>
  )
}

/** The tilt of a line along y on the screen: what lies along y, as the mouse does, is drawn turned by it. */
const ALONG_Y = -Math.atan(0.5) * (180 / Math.PI)

/** A desk's mouse on its pad, right of the laptop at (x, y), the desk's corner: where its agent's near hand rests, and what it moves at work. */
function MouseArt({ iso, x, y }: { iso: Iso; x: number; y: number }) {
  const [mx, my] = iso(x + MOUSE[0], y + MOUSE[1], DESK + 1.5)
  const turn = (cy: number) => `rotate(${ALONG_Y.toFixed(1)} ${mx.toFixed(1)} ${cy.toFixed(1)})`
  return (
    <g aria-hidden="true">
      <polygon
        className="iso-pad"
        points={pts(
          iso(x + PAD.x0, y + PAD.y0, DESK),
          iso(x + PAD.x1, y + PAD.y0, DESK),
          iso(x + PAD.x1, y + PAD.y1, DESK),
          iso(x + PAD.x0, y + PAD.y1, DESK),
        )}
      />
      <g className="iso-mouse-move">
        <ellipse className="iso-mouse-side" cx={mx} cy={my + 1.3} rx={4.2} ry={2.5} transform={turn(my + 1.3)} />
        <ellipse className="iso-mouse-top" cx={mx} cy={my} rx={4.2} ry={2.5} transform={turn(my)} />
      </g>
    </g>
  )
}

/** The light of an agent's screen at (x, y), the top of its lid: it shows over the lid while it works, and changes as it clicks. */
function ScreenLight({ at: [x, y] }: { at: Pt }) {
  return (
    <ellipse
      className="iso-screen-light"
      cx={x}
      cy={y}
      rx={15.5}
      ry={5.5}
      transform={`rotate(${(-ALONG_Y).toFixed(1)} ${x.toFixed(1)} ${y.toFixed(1)})`}
    />
  )
}

/** Points in screen coordinates, given as offsets from (bx, by): where a seated agent's body is drawn from. */
const offsets =
  (bx: number, by: number) =>
  (...xy: number[]) =>
    xy.map((v, i) => (i % 2 ? by + v : bx + v).toFixed(1)).join(' ')

/**
 * An agent's body, seated, in screen coordinates from (bx, by), the middle
 * of its seat: a torso in the shirt of its face, a neck the head sits on, and
 * arms. Its arms have their poses: on the laptop and the mouse in front of
 * it (see Hands, drawn over the desk); lifting its mug for a sip; holding its
 * phone; a hand under its chin, thinking; holding up a sheet to read; and
 * waving for someone to come. An idle agent goes through them in turn (see
 * the idle-* animations), one waiting for an answer waves; otherwise its
 * hands stay on the laptop.
 */
function Figure({ bx, by, face }: { bx: number; by: number; face: Face }) {
  const shirt = face.shirt
  const fold = shade(shirt, 0.2)
  const skin = face.skin
  const p = offsets(bx, by)
  // The far arm on the laptop, as most poses keep it.
  const far = (
    <>
      <polyline stroke={fold} strokeWidth="7" points={p(-12, -20, -20, -7, -30, -3)} />
      <circle fill={skin} stroke="none" cx={bx - 31} cy={by - 3} r="3.4" />
    </>
  )
  return (
    <g className="iso-body">
      <path className="iso-neck" fill={shade(skin, 0.12)} d={`M${p(-4.5, -34)} L${p(4.5, -34)} L${p(4.5, -25)} L${p(-4.5, -25)} Z`} />
      <path
        className="iso-torso"
        fill={shirt}
        d={`M${p(-13, 8)} L${p(-15.5, -14)} Q${p(-17, -26.5)} ${p(-6, -27)} L${p(6, -27)} Q${p(17, -26.5)} ${p(15.5, -14)} L${p(13, 8)} Z`}
      />
      <path fill={fold} d={`M${p(-6, -27)} Q${p(0, -19)} ${p(6, -27)} Z`} />
      <path fill="none" stroke={fold} strokeWidth="1.2" strokeLinecap="round" d={`M${p(0, -21)} L${p(0, 6)}`} opacity="0.5" />
      {/* a sip: the near hand brings the mug up beside the chin */}
      <g className="iso-arms iso-pose-sip" fill="none" strokeLinecap="round" strokeLinejoin="round">
        {far}
        <polyline stroke={shirt} strokeWidth="7.5" points={p(12.5, -20, 19, -9, 15, -24)} />
        <Mug cx={bx + 15} cy={by - 24} />
        <circle fill={skin} stroke="none" cx={bx + 15} cy={by - 25} r="3.6" />
      </g>
      {/* its phone, held low in front of it */}
      <g className="iso-arms iso-pose-phone" fill="none" strokeLinecap="round" strokeLinejoin="round">
        {far}
        <polyline stroke={shirt} strokeWidth="7.5" points={p(12.5, -20, 17, -8, 7, -12)} />
        <g className="iso-phone" stroke="none">
          <rect x={bx + 1} y={by - 22} width={8} height={11} rx={1.6} transform={`rotate(10 ${bx + 5} ${by - 16})`} />
          <rect
            className="iso-phone-screen"
            x={bx + 2.2}
            y={by - 20.6}
            width={5.6}
            height={8}
            rx={0.8}
            transform={`rotate(10 ${bx + 5} ${by - 16})`}
          />
        </g>
        <circle fill={skin} stroke="none" cx={bx + 6} cy={by - 12} r="3.6" />
      </g>
      {/* thinking: its jaw on the near hand, its elbow on the desk */}
      <g className="iso-arms iso-pose-think" fill="none" strokeLinecap="round" strokeLinejoin="round">
        {far}
        <polyline stroke={shirt} strokeWidth="7.5" points={p(12.5, -20, 20, -8, 13, -31)} />
        <circle fill={skin} stroke="none" cx={bx + 12} cy={by - 33} r="3.6" />
      </g>
      {/* reading a sheet held up in both hands */}
      <g className="iso-arms iso-pose-read" fill="none" strokeLinecap="round" strokeLinejoin="round">
        <polyline stroke={fold} strokeWidth="7" points={p(-12, -20, -16, -9, -9, -13)} />
        <polygon className="iso-held-sheet" stroke="none" points={p(-10, -29, 9, -31, 11, -12, -8, -10)} />
        <path className="iso-held-lines" d={`M${p(-6, -25)} L${p(6, -26.3)} M${p(-5.6, -21)} L${p(6.4, -22.3)} M${p(-5.2, -17)} L${p(3, -17.9)}`} />
        <polyline stroke={shirt} strokeWidth="7.5" points={p(12.5, -20, 17, -9, 10, -13)} />
        <circle fill={skin} stroke="none" cx={bx - 9} cy={by - 12} r="3.4" />
        <circle fill={skin} stroke="none" cx={bx + 10} cy={by - 13} r="3.6" />
      </g>
      {/* a wave for someone to come, at a question: the near hand up, waving from the elbow */}
      <g className="iso-arms iso-pose-wave" fill="none" strokeLinecap="round" strokeLinejoin="round">
        {far}
        <polyline stroke={shirt} strokeWidth="7.5" points={p(12.5, -20, 21, -27)} />
        <g transform={`translate(${(bx + 21).toFixed(1)} ${(by - 27).toFixed(1)})`}>
          <g className="iso-wave">
            <polyline stroke={shirt} strokeWidth="7" points="0 0 3 -19" />
            <circle fill={skin} stroke="none" cx={3.4} cy={-21} r="3.6" />
          </g>
        </g>
      </g>
    </g>
  )
}

/**
 * A seated agent's arms when its hands are on its laptop, drawn over the
 * desk, so the forearms lie on it, and under the laptop's lid, which hides
 * the keys: the far hand on the keyboard, the near one on the mouse, or both
 * typing (a quick note). At work the near hand goes from the keys to the
 * mouse and back: it types, then moves the mouse and clicks (see the work-*
 * animations).
 */
function Hands({ bx, by, face, mouse: [mx, my] }: { bx: number; by: number; face: Face; mouse: Pt }) {
  const shirt = face.shirt
  const fold = shade(shirt, 0.2)
  const skin = face.skin
  const p = offsets(bx, by)
  const far = (
    <g className="iso-typing">
      <polyline stroke={fold} strokeWidth="7" points={p(-12, -20, -20, -7, -31, -3)} />
      <circle fill={skin} stroke="none" cx={bx - 31} cy={by - 3} r="3.4" />
    </g>
  )
  const keys = (
    <g className="iso-typing iso-typing-near">
      <polyline stroke={shirt} strokeWidth="7.5" points={p(12.5, -20, 16, -5, -20, 2.5)} />
      <circle fill={skin} stroke="none" cx={bx - 20} cy={by + 2.5} r="3.6" />
    </g>
  )
  // The palm over the mouse's back, toward the agent.
  const [hx, hy] = [mx + 1.4, my - 0.8]
  return (
    <>
      <g className="iso-arms iso-pose-rest" fill="none" strokeLinecap="round" strokeLinejoin="round">
        {far}
        <g className="iso-near-keys">{keys}</g>
        <g className="iso-near-mouse">
          <polyline stroke={shirt} strokeWidth="7.5" points={`${p(12.5, -20, 17.5, -4)} ${hx.toFixed(1)} ${hy.toFixed(1)}`} />
          <g className="iso-mouse-move">
            <circle className="iso-click" fill={skin} stroke="none" cx={hx} cy={hy} r="3.6" />
          </g>
        </g>
      </g>
      {/* a quick note: both hands typing */}
      <g className="iso-arms iso-pose-note" fill="none" strokeLinecap="round" strokeLinejoin="round">
        {far}
        {keys}
      </g>
    </>
  )
}

/**
 * An agent's HTML over its desk: a tag over its head with its name and
 * title; its head; and, on the floor in front of the desk, what it is doing,
 * a button that says what keeps it from working, or a link to the question
 * it waits for an answer to. The tag turns green while it works. A click on
 * it opens its card, pointing at its head.
 */
function Seat({
  agent: a,
  agents,
  presence: pr,
  lifted,
  selected,
  away,
  iso,
  x,
  y,
  at,
  depth,
  vbw,
  vbh,
  onHover,
  onOpen,
  onFix,
}: {
  agent: Agent
  /** Every agent, to name the colleagues it waits for. */
  agents: Agent[]
  presence: Presence
  /** Its labels go over every other's: it is pointed at. */
  lifted: boolean
  /** Its card is open. */
  selected: boolean
  /** It is out for a stroll: its chair is empty. */
  away: boolean
  iso: Iso
  x: number
  y: number
  at: (pt: Pt) => CSSProperties
  depth: CSSProperties
  vbw: number
  vbh: number
  onHover: (on: boolean) => void
  onOpen: (anchor: DOMRect) => void
  onFix: (issue: Issue) => void
}) {
  const headRef = useRef<HTMLSpanElement>(null)
  const nameRef = useRef<HTMLSpanElement>(null)
  const label = statusLabel(pr)
  // Its card points at its head and the name tag over it, and stays clear of both.
  const anchor = (fallback: Element) => {
    const [h, n] = [headRef.current?.getBoundingClientRect(), nameRef.current?.getBoundingClientRect()]
    if (!h || !n) return fallback.getBoundingClientRect()
    const [left, top] = [Math.min(h.left, n.left), Math.min(h.top, n.top)]
    return new DOMRect(left, top, Math.max(h.right, n.right) - left, Math.max(h.bottom, n.bottom) - top)
  }
  const head = iso(x + 2, y + 1.0, HEAD)
  const plate = at(iso(x + 2, y + 2.95))
  const asks = waiting(pr)
  // Its question shows on its plate while it dozes too: people answer it meanwhile.
  const question = pr.asking.length > 0 && pr.status !== 'working' && !pr.blocked
  const waitsOn = waitsOnColleagues(pr)
  // What keeps it from working: at all, or else in part, while it has nothing else to show.
  const issue = pr.issues.find((i) => i.level === 'blocked') ?? (pr.status === 'working' || pr.asleep || question || waitsOn ? undefined : pr.issues[0])
  const queue = queueText(pr)
  const said = pr.unread && !away ? pr.unread : null
  // i18n-ignore: class names
  const cls = `iso-seat tone-${toneOf(a)} is-${pr.status}${pr.blocked ? ' alert-blocked' : ''}${pr.asleep ? ' is-asleep' : ''}${asks ? ' is-asking' : ''}${lifted || selected ? ' is-lifted' : ''}${selected ? ' is-selected' : ''}${away ? ' is-away' : ''}`
  return (
    <li className={cls} style={{ ...depth, ...idleRhythm(a.id) }} onMouseEnter={() => onHover(true)} onMouseLeave={() => onHover(false)}>
      <span className="iso-name" style={at(iso(x + 2, y + 1.0, HEAD + HEAD_R + 1))} ref={nameRef}>
        <span className="iso-name-text">
          {a.name}
          {a.title && <span className="iso-name-role"> · {a.title}</span>}
        </span>
        {pr.todos >= SHOWN_QUEUE && (
          <span className="iso-name-count" title={t.office.tasks(pr.todos)}>
            {pr.todos > 99 ? '99+' : pr.todos}
          </span>
        )}
      </span>
      <span className="iso-head" style={at(head)} aria-hidden="true" ref={headRef}>
        <span className={`face tone-${toneOf(a)}`}>
          <FaceArt face={faceOf(a)} bust={false} live mood={moodOf(pr)} />
        </span>
      </span>
      {said && (
        // What it said that hasn't been read: the oldest, and how many; a click opens its card.
        <button
          type="button"
          className="iso-say"
          style={at(iso(x + 2, y + 1.0, HEAD + HEAD_R + 1))}
          onClick={(e) => onOpen(anchor(e.currentTarget))}
          aria-label={t.office.unreadFrom(said.count, a.name, plain(said.text))}
          title={t.office.unread(said.count)}
          {...cardAnchor}
        >
          <span className="iso-say-text">{clip(plain(said.text), 110)}</span>
          {said.count > 1 && <span className="iso-say-count">{said.count}</span>}
        </button>
      )}
      {pr.blocked ? (
        <span className="iso-bubble bubble-alert" style={at(head)} aria-hidden="true">
          !
        </span>
      ) : pr.asleep ? (
        // Its runner is off: it dozes until an admin turns it on.
        <span className="iso-bubble bubble-sleep" style={at(head)} aria-hidden="true" title={pr.asleep}>
          {/* i18n-ignore: a snore, drawn */}
          z<small>z</small>
        </span>
      ) : asks ? (
        // It stopped at a question: a "?" until someone answers.
        <span className="iso-bubble bubble-ask" style={at(head)} aria-hidden="true">
          ?
        </span>
      ) : waitsOn ? (
        // It gave colleagues work: a clock until it comes back.
        <span className="iso-bubble bubble-wait" style={at(head)} aria-hidden="true">
          <ClockIcon size={13} />
        </span>
      ) : pr.status === 'working' ? (
        <span className="iso-bubble bubble-typing" style={at(head)} aria-hidden="true">
          <i />
          <i />
          <i />
        </span>
      ) : pr.done && !away ? (
        <span className="iso-bubble bubble-done" style={at(head)} aria-hidden="true">
          ✓
        </span>
      ) : null}
      <button
        type="button"
        className="iso-hit"
        style={hitBox(iso, x, y, at, vbw, vbh)}
        onClick={(e) => onOpen(anchor(e.currentTarget))}
        aria-haspopup="dialog"
        aria-expanded={selected}
        {...cardAnchor}
        aria-label={t.office.seatLabel({
          name: a.name,
          title: a.title,
          status: label,
          asleep: !!pr.asleep,
          waits: asks ? waits(pr.asking.length) : '',
          waitsFor: waitsOn ? waitsFor(pr.waiting, agents) : '',
          tasks: pr.todos >= SHOWN_QUEUE ? pr.todos : 0,
          away,
        })}
        title={[`${a.name}${a.title ? ` · ${a.title}` : ''}`, pr.asleep, pr.line].filter(Boolean).join('\n')}
      />
      {issue ? (
        <button
          type="button"
          className={`iso-plate iso-plate-issue issue-${issue.level}`}
          style={plate}
          onClick={() => onFix(issue)}
          title={[...pr.issues.map((i) => i.text), `${issue.fixLabel} →`].join('\n')}
        >
          {issue.label} →
        </button>
      ) : question ? (
        <a
          className="iso-plate status-pill status-asking iso-plate-ask"
          style={plate}
          href={`${postURL(pr.asking[0])}/reply`}
          title={t.office.openQuestion}
        >
          <i aria-hidden="true" />
          {waits(pr.asking.length)} →
        </a>
      ) : pr.asleep ? null : waitsOn ? (
        <a
          className="iso-plate status-pill status-waiting iso-plate-ask iso-plate-wait"
          style={plate}
          href={postOf(pr.waiting)}
          title={t.office.openWaitedPost}
        >
          <i aria-hidden="true" />
          {waitsFor(pr.waiting, agents)} →
        </a>
      ) : label ? (
        <span className={`iso-plate status-pill status-${pr.status}`} style={plate} title={queue.long || undefined}>
          <i aria-hidden="true" />
          {pr.status === 'working' && pr.line ? clip(pr.line, 44) : label}
          {pr.status === 'working' && queue.short && <span className={`iso-queue${queue.stuck ? ' is-stuck' : ''}`}> · {queue.short}</span>}
          {pr.status === 'queued' && <span className="iso-queue"> · {t.office.startsInAMoment}</span>}
        </span>
      ) : null}
    </li>
  )
}
