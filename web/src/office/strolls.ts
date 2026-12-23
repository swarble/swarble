import { useEffect, useRef, useState } from 'react'

// Now and then an idle agent gets up from its desk for a stroll: to the
// coffee corner and back with a coffee, to the water cooler for a drink, to
// the printer for its prints, to the whiteboard to draw, to a window to look
// out, to a colleague's desk for a chat, or to the lounge, to sit on the
// sofa with its phone, read at the bookshelf or water the plant. Strolls go
// along the ways between the furniture: behind a row of chairs, the lane
// along the left wall, the way along the window wall, and the aisle between
// the desks and the lounge. An agent that gives a colleague work walks
// over to its desk with the papers, hands them over, and walks back (an
// errand), whatever it is doing.

/** A point on the floor, in tiles: x along the window wall, y along the left wall. */
export type Spot = [number, number]

/** What an agent does where a stroll takes it. */
export type Act = 'coffee' | 'water' | 'print' | 'draw' | 'look' | 'talk' | 'sit' | 'read' | 'water-plant'

/** What it carries on the way back. */
export type Carry = 'cup' | 'papers'

/** A part of a stroll: walking from one spot to the next, or staying at one. */
export interface Leg {
  from: Spot
  to: Spot
  ms: number
  /** Staying where it got to, doing act there. */
  still?: boolean
  act?: Act
  /** What it carries back. */
  carry?: Carry
}

/** An agent out of its chair. */
export interface Stroll {
  /** The agent's ID. */
  id: string
  /** Where it went: one agent at a time goes to a place. */
  place: string
  legs: Leg[]
  /** The leg it is on, and when it started it. */
  at: number
  since: number
  /** Tells strolls apart, so each leg is drawn afresh. */
  n: number
  /** Hurrying back to its desk: something came up for it to do. */
  back?: boolean
  /** Taking a colleague work it gave: it goes, whatever comes up. */
  errand?: boolean
}

/** Work an agent gave a colleague, for it to take over to its desk. */
export interface Errand {
  /** The agent that gave it. */
  id: string
  /** The colleague. */
  to: string
  /** Tells errands apart: the work's ID. */
  key: number
  /** When it was given, in Unix milliseconds. */
  at: number
}

/** Somewhere strolls go, and what an agent does there. */
export interface Place {
  /** Tells places apart. */
  name: string
  act: Act
  /** Where it stands, or sits. */
  at: Spot
  /** The way it comes by: the lane along the left wall, the way along the window wall, or the aisle beside the lounge. */
  via: 'lane' | 'windows' | 'aisle'
  /** The spots between the way and where it stands. */
  path: Spot[]
  /** How long it stays, in milliseconds. */
  stay: number
  carry?: Carry
}

/** The room as strolls need it. */
export interface Floor {
  /** Where each agent's desk is: the corner of its place, as the office lays it out. */
  desks: { id: string; x: number; y: number }[]
  places: Place[]
  /** The lane along the left wall (its x), the way along the window wall (its y), and the aisle (its x). */
  lane: number
  windowWay: number
  aisle: number
  /** How far the furniture reaches along x and y: walking past one's front, a leg ends there, so it is drawn in front of it once past it. */
  fronts: Reach[]
}

/** How far a piece of furniture reaches: someone further along x or y is in front of it. */
export interface Reach {
  x1: number
  y1: number
}

/** The way behind a row of chairs, from the row's y. */
const BEHIND = 0.15
/** Tiles a second. */
const SPEED = 1.6
/** How much faster an agent goes back to its desk when something comes up. */
const HURRY = 2.5
/** How often a stroll may start, and how likely it does then. */
const EVERY = 6000
const CHANCE = 0.4
/** How soon after the office opens someone gets up: before the first EVERY, so the office is seen to move. */
const SOON = 2500
/** Work given longer ago than this, in milliseconds, isn't walked over: it was given before anyone looked. */
const ERRAND_FOR = 60_000
/** How long an agent stays at a colleague's desk, handing work over. */
const HAND_OVER = 3500

/** How often each thing to do is picked, against the others. */
const LIKES: Record<Act, number> = { coffee: 4, water: 2, print: 1.5, draw: 1.5, look: 2, talk: 2.5, sit: 3, read: 2, 'water-plant': 1 }

/** Where an agent sits, and the way behind its chair. */
const seatOf = (d: { x: number; y: number }): Spot => [d.x + 2, d.y + 1]
const behindOf = (d: { x: number; y: number }): Spot => [d.x + 2, d.y + BEHIND]

/**
 * The legs of walking along path, a leg between each two spots, cut where
 * a leg crosses the front of something beside or behind it (fronts), so
 * each is drawn in its place.
 */
function walk(path: Spot[], fronts: Reach[], carry?: Carry): Leg[] {
  const out: Leg[] = []
  for (let i = 1; i < path.length; i++) {
    const [a, b] = [path[i - 1], path[i]]
    const across = (y: number): Spot => [a[0] + ((b[0] - a[0]) * (y - a[1])) / (b[1] - a[1]), y]
    const cuts = [...new Set(fronts.filter((f) => f.y1 > Math.min(a[1], b[1]) && f.y1 < Math.max(a[1], b[1]) && across(f.y1)[0] < f.x1).map((f) => f.y1))]
    cuts.sort((p, q) => (b[1] > a[1] ? p - q : q - p))
    let from = a
    for (const to of [...cuts.map(across), b]) {
      const tiles = Math.hypot(to[0] - from[0], to[1] - from[1])
      if (tiles > 0.01) out.push({ from, to, ms: Math.max(250, (tiles / SPEED) * 1000), carry })
      from = to
    }
  }
  return out
}

/** A stroll there and back: along path, a while at its end doing act, and back the same way. */
function thereAndBack(path: Spot[], stay: number, act: Act, fronts: Reach[], carry?: Carry): Leg[] {
  const end = path[path.length - 1]
  return [...walk(path, fronts), { from: end, to: end, ms: stay, still: true, act }, ...walk([...path].reverse(), fronts, carry)]
}

/** Picks one of options, each as likely as its weight. */
function pick<T>(options: [T, number][]): T | undefined {
  let r = Math.random() * options.reduce((n, [, w]) => n + w, 0)
  for (const [o, w] of options) {
    if ((r -= w) < 0) return o
  }
  return options[options.length - 1]?.[0]
}

/**
 * Where agent id strolls to, if it has a desk, and the way there: a place
 * nobody else is at (busy names those that are), or a colleague.
 */
function plan(floor: Floor, id: string, busy: ReadonlySet<string>): { place: string; legs: Leg[] } | null {
  const d = floor.desks.find((x) => x.id === id)
  if (!d) return null
  const seat = seatOf(d)
  const behind = behindOf(d)
  const lane: Spot = [floor.lane, behind[1]]
  const first = Math.min(...floor.desks.map((x) => x.y))
  const others = floor.desks.filter((x) => x.id !== id && !busy.has(`desk-${x.id}`))
  const free = floor.places.filter((p) => !busy.has(p.name))
  const acts = [...new Set(free.map((p) => p.act))]
  const act = pick<Act>([...acts.map((a): [Act, number] => [a, LIKES[a]]), ...(others.length > 0 ? [['talk', LIKES.talk] as [Act, number]] : [])])
  if (!act) return null
  if (act === 'talk') {
    const c = others[Math.floor(Math.random() * others.length)]
    return { place: `desk-${c.id}`, legs: thereAndBack(toDesk(floor, d, c), 6000, 'talk', floor.fronts) }
  }
  const choices = free.filter((p) => p.act === act)
  const p = choices[Math.floor(Math.random() * choices.length)]
  let path: Spot[]
  if (p.via === 'windows') {
    path = d.y === first ? [seat, behind, [behind[0], floor.windowWay], p.at] : [seat, behind, lane, [floor.lane, floor.windowWay], p.at]
  } else if (p.via === 'aisle') {
    path = [seat, behind, [floor.aisle, behind[1]], ...p.path, p.at]
  } else {
    path = [seat, behind, lane, [floor.lane, p.at[1]], ...p.path, p.at]
  }
  return { place: p.name, legs: thereAndBack(tidy(path), p.stay, p.act, floor.fronts, p.carry) }
}

/** The way from desk d to a colleague's, desk c: beside its chair, behind its desk. */
function toDesk(floor: Floor, d: { x: number; y: number }, c: { x: number; y: number }): Spot[] {
  const [seat, behind] = [seatOf(d), behindOf(d)]
  const beside: Spot = [c.x + 0.7, c.y + 1]
  const way: Spot = [c.x + 0.7, c.y + BEHIND]
  return tidy(c.y === d.y ? [seat, behind, way, beside] : [seat, behind, [floor.lane, behind[1]], [floor.lane, c.y + BEHIND], way, beside])
}

/** An errand: to the colleague's desk with the papers, a while there handing them over, and back. */
function errandLegs(floor: Floor, d: { x: number; y: number }, c: { x: number; y: number }): Leg[] {
  const path = toDesk(floor, d, c)
  const end = path[path.length - 1]
  return [...walk(path, floor.fronts, 'papers'), { from: end, to: end, ms: HAND_OVER, still: true, act: 'talk' }, ...walk([...path].reverse(), floor.fronts)]
}

/** A path without the steps that go nowhere. */
const tidy = (path: Spot[]) => path.filter((s, i) => i === 0 || Math.hypot(s[0] - path[i - 1][0], s[1] - path[i - 1][1]) > 0.01)

/** Where a stroll has got to: along the leg it is on, or where it stays. */
function whereNow(s: Stroll, now: number): Spot {
  const leg = s.legs[s.at]
  if (leg.still) return leg.to
  const f = Math.min(1, Math.max(0, (now - s.since) / leg.ms))
  return [leg.from[0] + (leg.to[0] - leg.from[0]) * f, leg.from[1] + (leg.to[1] - leg.from[1]) * f]
}

/**
 * Stroll s turned back to its desk, from where it is now, at a hurry: on the
 * way there it turns around, at its place it leaves at once, on its way back
 * it goes on. Each leg goes back along the one it came by, so it is drawn
 * in its place.
 */
function homeward(s: Stroll, now: number, n: number): Stroll {
  const stay = s.legs.findIndex((l) => l.still)
  const here = whereNow(s, now)
  let legs: Leg[]
  if (s.at > stay) {
    legs = [{ ...s.legs[s.at], from: here }, ...s.legs.slice(s.at + 1)]
  } else if (s.at === stay) {
    legs = s.legs.slice(stay + 1)
  } else {
    const turned = s.legs
      .slice(0, s.at)
      .reverse()
      .map((l): Leg => ({ from: l.to, to: l.from, ms: l.ms }))
    legs = [{ from: here, to: s.legs[s.at].from, ms: s.legs[s.at].ms }, ...turned]
  }
  // Each leg takes what its length takes at a hurry.
  const quick = legs.map((l) => ({ ...l, ms: Math.max(150, (Math.hypot(l.to[0] - l.from[0], l.to[1] - l.from[1]) / SPEED / HURRY) * 1000) }))
  return { ...s, legs: quick.length > 0 ? quick : [{ from: here, to: here, ms: 0 }], at: 0, since: now, n, back: true }
}

/** Whether the person looking asked for less motion. */
function useReducedMotion() {
  const [reduced, setReduced] = useState(() => window.matchMedia('(prefers-reduced-motion: reduce)').matches)
  useEffect(() => {
    const m = window.matchMedia('(prefers-reduced-motion: reduce)')
    const changed = () => setReduced(m.matches)
    m.addEventListener('change', changed)
    return () => m.removeEventListener('change', changed)
  }, [])
  return reduced
}

/** How many may be up at once: one in a small office, two in a bigger one, three in a big one. */
const most = (desks: number) => (desks > 10 ? 3 : desks > 3 ? 2 : 1)

/**
 * The strolls going on in the office: soon after it opens, then now and
 * then, one of the idle agents (idle: by ID, those free to get up) takes
 * one, a few at a time at most (see most). One that gets work, or anything
 * else to show at its desk, hurries back to its chair (see homeward). An
 * agent that gave a colleague work a moment ago takes it over (errands),
 * once it is at its desk. A room laid out anew starts without any; so does
 * one for someone who asked for less motion.
 */
export function useStrolls(floor: Floor, idle: ReadonlySet<string>, errands: Errand[] = []): Stroll[] {
  const [strolls, setStrolls] = useState<Stroll[]>([])
  const reduced = useReducedMotion()
  const current = useRef(strolls)
  current.current = strolls
  const count = useRef(0)
  const room = JSON.stringify(floor)
  const free = [...idle].sort().join()
  const plans = useRef({ floor, idle })
  plans.current = { floor, idle }

  // A new room, or less motion: everyone sits down.
  useEffect(() => setStrolls([]), [room, reduced])

  // Someone with something to do hurries back to their desk, but from an errand. (free names idle's members.)
  useEffect(() => {
    const { idle } = plans.current
    if (!current.current.some((s) => !idle.has(s.id) && !s.back && !s.errand)) return
    const now = Date.now()
    setStrolls((list) => list.map((s) => (idle.has(s.id) || s.back || s.errand ? s : homeward(s, now, ++count.current))))
  }, [free])

  // Work given a moment ago is taken over, by each agent at its desk; one
  // out on a stroll takes it once back.
  const walked = useRef(new Set<number>())
  const due = errands.map((e) => e.key).join()
  const out = strolls.map((s) => s.id).join()
  useEffect(() => {
    if (reduced || errands.length === 0) return
    const { floor } = plans.current
    const now = Date.now()
    const going = new Set(current.current.map((s) => s.id))
    const add: Stroll[] = []
    for (const e of errands) {
      if (walked.current.has(e.key) || going.has(e.id)) continue
      walked.current.add(e.key)
      const [d, c] = [floor.desks.find((x) => x.id === e.id), floor.desks.find((x) => x.id === e.to)]
      if (!d || !c || now - e.at > ERRAND_FOR || document.hidden) continue
      going.add(e.id)
      add.push({ id: e.id, place: `desk-${e.to}`, legs: errandLegs(floor, d, c), at: 0, since: now, n: ++count.current, errand: true })
    }
    if (add.length > 0) setStrolls((l) => [...l, ...add])
    // due names the errands, and out who is out: when either changes, look again.
  }, [due, out, reduced])

  // Soon, then now and then, someone gets up.
  useEffect(() => {
    if (reduced) return
    const getUp = (chance: number) => {
      const { floor, idle } = plans.current
      const list = current.current
      if (document.hidden || list.length >= most(floor.desks.length) || Math.random() > chance) return
      // Nobody goes where someone else is, nor to the desk of someone who is up; one with a visitor stays.
      const busy = new Set(list.flatMap((s) => [s.place, `desk-${s.id}`]))
      const ready = [...idle].filter((id) => !busy.has(`desk-${id}`) && floor.desks.some((d) => d.id === id))
      if (ready.length === 0) return
      const id = ready[Math.floor(Math.random() * ready.length)]
      const trip = plan(floor, id, busy)
      if (!trip || trip.legs.length === 0) return
      setStrolls((l) => [...l, { id, place: trip.place, legs: trip.legs, at: 0, since: Date.now(), n: ++count.current }])
    }
    const soon = window.setTimeout(() => getUp(1), SOON)
    const timer = window.setInterval(() => getUp(CHANCE), EVERY)
    return () => {
      window.clearTimeout(soon)
      window.clearInterval(timer)
    }
  }, [reduced])

  // Each stroll goes on to its next leg, and ends back at the desk.
  useEffect(() => {
    const timers = strolls.map((s) =>
      window.setTimeout(
        () =>
          setStrolls((list) =>
            list.flatMap((x) => (x.n !== s.n || x.at !== s.at ? [x] : x.at + 1 < x.legs.length ? [{ ...x, at: x.at + 1, since: Date.now() }] : [])),
          ),
        Math.max(0, s.legs[s.at].ms - (Date.now() - s.since)),
      ),
    )
    return () => timers.forEach((t) => window.clearTimeout(t))
  }, [strolls])

  return strolls
}
