import { useEffect, useRef, useSyncExternalStore } from 'react'
import type { Unread } from '../api'
import type { Presence } from './Office'
import type { Act } from './strolls'

// The office's sounds, made with the Web Audio API as they play, so there
// are no files to load: the steps of whoever is up, what they do where they
// go (the coffee machine, the water cooler, the printer, a marker on the
// whiteboard, a chat, the sofa, a book, the watering can), typing at the
// desks of those at work, and a chime when an agent says something, asks,
// finishes or fails. Each comes from where it happens, left or right. A
// browser plays a page's sounds only once someone has clicked or typed on
// it, so until then the office is quiet. The office starts muted; turning its
// sounds on or off is kept in this browser. Only the office in sight is heard:
// not another page, or a dialog over it.

/** stored reads the setting of key kept in this browser, one of allowed, or fallback. */
function stored<T extends string>(key: string, allowed: readonly T[], fallback: T): T {
  try {
    const v = localStorage.getItem(key)
    return allowed.includes(v as T) ? (v as T) : fallback
  } catch {
    return fallback
  }
}

/** store keeps value as the setting of key in this browser, if it can. */
function store(key: string, value: string) {
  try {
    localStorage.setItem(key, value)
  } catch {
    // storage unavailable: it resets on reload
  }
}

const mutedKey = 'swarble.office.muted'
/** How loud the office is at most. */
const VOLUME = 1
/** Seconds between steps: as the legs swing (iso-step in styles.css), and hurrying back to the desk. */
const STEP = 0.44
const HURRY_STEP = 0.26
/** How likely one at work types a few keys in a second. */
const TYPING = 0.3
/** How long after the office opens what changes at the desks makes no sound: it is still loading. */
const SETTLE = 4000
/** An agent's finishing makes no sound this soon after another of its sounds (what it said, usually). */
const QUIET_AFTER = 4000

let muted = stored(mutedKey, ['on', 'off'], 'on') === 'on'
/** Whether the office is in sight (see setHeard). */
let heard = false
let ctx: AudioContext | null = null
let master: GainNode | null = null
let noise: AudioBuffer | null = null
const watchers = new Set<() => void>()

/** Starts the sound, on someone's click or key as browsers want; nothing while muted. */
function wake() {
  if (muted) return
  try {
    if (!ctx) {
      ctx = new AudioContext()
      master = ctx.createGain()
      master.gain.value = heard ? VOLUME : 0
      // Sounds that come together stay clear of clipping.
      const limit = ctx.createDynamicsCompressor()
      limit.threshold.value = -8
      limit.ratio.value = 12
      master.connect(limit).connect(ctx.destination)
    }
    if (ctx.state === 'suspended') void ctx.resume().catch(() => {})
  } catch {
    // no sound in this browser
  }
}

/** Turns what plays up or down, as muted and heard say. */
function level() {
  if (ctx && master) master.gain.setTargetAtTime(muted || !heard ? 0 : VOLUME, ctx.currentTime, 0.03)
}

function setMuted(on: boolean) {
  muted = on
  store(mutedKey, on ? 'on' : 'off')
  level()
  wake()
  watchers.forEach((w) => w())
}

/** Says whether the office is in sight: out of it, no sound starts, and what is playing goes quiet. */
function setHeard(on: boolean) {
  heard = on
  level()
}

/** Whether the office is muted, and how to change it; sounds start on the first click or key while it is open. */
export function useMuted(): [boolean, (on: boolean) => void] {
  const on = useSyncExternalStore(
    (w) => {
      watchers.add(w)
      return () => watchers.delete(w)
    },
    () => muted,
  )
  useEffect(() => {
    document.addEventListener('pointerdown', wake, true)
    document.addEventListener('keydown', wake, true)
    return () => {
      document.removeEventListener('pointerdown', wake, true)
      document.removeEventListener('keydown', wake, true)
    }
  }, [])
  return [on, setMuted]
}

/** The audio, when a sound may play now: not muted, the office and the page in sight, and the sound started. */
function live() {
  return !muted && heard && ctx && master && ctx.state === 'running' && !document.hidden ? ctx : null
}

/** The sources a sound started, to stop what hasn't played yet. */
type Started = AudioScheduledSourceNode[]

const stopAll = (started: Started) => () =>
  started.forEach((s) => {
    try {
      s.stop()
    } catch {
      // stopped already
    }
  })

/** Where a sound goes: at volume, from pan (-1 left to 1 right). */
function out(c: AudioContext, volume: number, pan: number): GainNode {
  const g = c.createGain()
  g.gain.value = volume
  const p = c.createStereoPanner()
  p.pan.value = Math.max(-1, Math.min(1, pan))
  g.connect(p).connect(master!)
  return g
}

/** A second of white noise, made once. */
function whiteNoise(c: AudioContext) {
  if (!noise) {
    noise = c.createBuffer(1, c.sampleRate, c.sampleRate)
    const d = noise.getChannelData(0)
    for (let i = 0; i < d.length; i++) d[i] = Math.random() * 2 - 1
  }
  return noise
}

/** How a sound comes and goes: up to peak in attack, held there for hold, then dying away in decay (seconds). */
interface Shape {
  peak: number
  attack?: number
  hold?: number
  decay: number
}

const lengthOf = (s: Shape) => (s.attack ?? 0.005) + (s.hold ?? 0) + s.decay

/** Shapes gain p from t, and returns when it is silent again. */
function shape(p: AudioParam, t: number, s: Shape) {
  const up = t + (s.attack ?? 0.005)
  p.setValueAtTime(0.0001, t)
  p.exponentialRampToValueAtTime(s.peak, up)
  p.setValueAtTime(s.peak, up + (s.hold ?? 0))
  p.exponentialRampToValueAtTime(0.0001, t + lengthOf(s))
  return t + lengthOf(s)
}

/** Gain p wobbling rate times a second, between 1 - depth and 1. */
function wobble(c: AudioContext, started: Started, p: AudioParam, t: number, end: number, rate: number, depth: number) {
  const lfo = c.createOscillator()
  lfo.type = 'triangle'
  lfo.frequency.value = rate
  const d = c.createGain()
  d.gain.value = depth / 2
  p.value = 1 - depth / 2
  lfo.connect(d).connect(p)
  lfo.start(t)
  lfo.stop(end)
  started.push(lfo)
}

interface Hiss extends Shape {
  /** The filter: its kind, its frequency (moving to "to" as it sounds) and Q. */
  type: BiquadFilterType
  freq: number
  to?: number
  q?: number
  /** Wobbles this many times a second, by depth (see wobble). */
  rate?: number
  depth?: number
}

/** Filtered noise at t: a thud, a swish, a hiss or a squeak. */
function hiss(c: AudioContext, to: AudioNode, started: Started, t: number, h: Hiss) {
  const src = c.createBufferSource()
  src.buffer = whiteNoise(c)
  src.loop = true
  const f = c.createBiquadFilter()
  f.type = h.type
  f.Q.value = h.q ?? 1
  f.frequency.setValueAtTime(h.freq, t)
  const g = c.createGain()
  const end = shape(g.gain, t, h)
  if (h.to) f.frequency.exponentialRampToValueAtTime(h.to, end)
  let last: AudioNode = g
  if (h.rate) {
    const w = c.createGain()
    wobble(c, started, w.gain, t, end, h.rate, h.depth ?? 0.5)
    g.connect(w)
    last = w
  }
  src.connect(f).connect(g)
  last.connect(to)
  src.start(t, Math.random() * 0.8)
  src.stop(end + 0.02)
  started.push(src)
}

interface Tone extends Shape {
  wave?: OscillatorType
  /** Its frequency, gliding to "to" in glide (or as long as it sounds). */
  freq: number
  to?: number
  glide?: number
  /** A filter it goes through: low-pass at this frequency, or band-pass with q. */
  filter?: number
  q?: number
}

/** A tone at t: a thump, a bubble, a beep, a chime or a voice. */
function tone(c: AudioContext, to: AudioNode, started: Started, t: number, n: Tone) {
  const osc = c.createOscillator()
  osc.type = n.wave ?? 'sine'
  osc.frequency.setValueAtTime(n.freq, t)
  const g = c.createGain()
  const end = shape(g.gain, t, n)
  if (n.to) osc.frequency.exponentialRampToValueAtTime(n.to, t + (n.glide ?? lengthOf(n)))
  let from: AudioNode = osc
  if (n.filter) {
    const f = c.createBiquadFilter()
    f.type = n.q ? 'bandpass' : 'lowpass'
    f.frequency.value = n.filter
    if (n.q) f.Q.value = n.q
    from = osc.connect(f)
  }
  from.connect(g).connect(to)
  osc.start(t)
  osc.stop(end + 0.02)
  started.push(osc)
}

/** v, a little more or less by up to spread (0.2 is 20%). */
const vary = (v: number, spread: number) => v * (1 + (Math.random() * 2 - 1) * spread)

/** Plays sound from pan, if one may play now; returns how to stop what hasn't played yet. */
function play(volume: number, pan: number, sound: (c: AudioContext, to: AudioNode, started: Started, t: number) => void) {
  const c = live()
  if (!c) return undefined
  const started: Started = []
  sound(c, out(c, volume, pan), started, c.currentTime + 0.02)
  return stopAll(started)
}

/** A footstep at t: a quiet, padded step on the carpet, never quite the same. */
function step(c: AudioContext, to: AudioNode, started: Started, t: number, left: boolean) {
  hiss(c, to, started, t, { type: 'lowpass', freq: vary(left ? 500 : 440, 0.12), q: 0.5, peak: vary(0.1, 0.15), attack: 0.02, decay: 0.12 })
  tone(c, to, started, t, { freq: vary(85, 0.08), to: 50, peak: vary(0.07, 0.15), attack: 0.015, decay: 0.1 })
}

/** The steps of a walk of ms milliseconds, in step with its legs. */
export function playSteps(ms: number, pan: number, hurry = false) {
  const every = hurry ? HURRY_STEP : STEP
  return play(hurry ? 1.15 : 1, pan, (c, to, started, t) => {
    for (let k = 1; k * every <= ms / 1000; k++) step(c, to, started, t + k * every - 0.02, k % 2 === 0)
  })
}

/** What an agent out of its chair does at a place it stays at for ms milliseconds, as it sounds. */
export function playAct(act: Act | undefined, ms: number, pan: number) {
  const stay = ms / 1000
  switch (act) {
    case 'coffee':
      // The machine grinds, the coffee runs into the cup, and it beeps when it's ready.
      return play(1, pan, (c, to, started, t) => {
        hiss(c, to, started, t + 0.3, { type: 'bandpass', freq: 700, q: 1.2, peak: 0.22, attack: 0.05, hold: 0.9, decay: 0.12, rate: 22, depth: 0.6 })
        hiss(c, to, started, t + 1.5, { type: 'bandpass', freq: 650, to: 1300, q: 4, peak: 0.19, attack: 0.25, hold: 1.4, decay: 0.3 })
        tone(c, to, started, t + Math.min(3.7, stay - 0.4), { freq: 1760, peak: 0.14, decay: 0.12 })
      })
    case 'water':
      // The bottle glugs as it fills the cup.
      return play(1, pan, (c, to, started, t) => {
        let at = t + 0.4
        for (let i = 0; i < 4; i++) {
          tone(c, to, started, at, { freq: vary(230, 0.15), to: vary(560, 0.2), peak: 0.17, attack: 0.01, decay: 0.11 })
          at += vary(0.21, 0.25)
        }
      })
    case 'print':
      // The printer whirs line by line, then the paper slides out.
      return play(1, pan, (c, to, started, t) => {
        tone(c, to, started, t + 0.2, { wave: 'sawtooth', freq: 92, filter: 650, peak: 0.12, attack: 0.08, hold: 1.7, decay: 0.15 })
        hiss(c, to, started, t + 0.2, { type: 'bandpass', freq: 1400, q: 1.5, peak: 0.05, attack: 0.08, hold: 1.7, decay: 0.15, rate: 7, depth: 0.7 })
        hiss(c, to, started, t + 2.1, { type: 'bandpass', freq: 2600, to: 1200, q: 0.8, peak: 0.09, attack: 0.05, decay: 0.45 })
      })
    case 'draw':
      // A marker squeaks over the whiteboard, stroke by stroke.
      return play(1, pan, (c, to, started, t) => {
        for (let at = 0.4; at < stay - 0.6; at += vary(0.7, 0.35)) {
          const freq = vary(3800, 0.2)
          hiss(c, to, started, t + at, { type: 'bandpass', freq, to: freq * 0.85, q: 9, peak: 0.25, attack: 0.03, hold: vary(0.18, 0.6), decay: 0.05 })
        }
      })
    case 'talk':
      // A murmur of two voices, taking turns.
      return play(1, pan, (c, to, started, t) => {
        let at = 0.3
        for (let turn = 0; at < stay - 0.8; turn++) {
          const voice = turn % 2 ? 190 : 135
          for (let n = 3 + Math.floor(Math.random() * 4); n > 0 && at < stay - 0.4; n--) {
            const f = vary(voice, 0.12)
            tone(c, to, started, t + at, { wave: 'sawtooth', freq: f, to: vary(f, 0.1), filter: vary(800, 0.25), q: 2.5, peak: 0.17, attack: 0.02, hold: vary(0.07, 0.4), decay: 0.06 })
            at += vary(0.17, 0.25)
          }
          at += vary(0.6, 0.3)
        }
      })
    case 'sit':
      // The sofa's cushion gives under it.
      return play(1, pan, (c, to, started, t) => {
        hiss(c, to, started, t + 0.05, { type: 'lowpass', freq: 420, q: 0.7, peak: 0.23, attack: 0.02, decay: 0.32 })
        tone(c, to, started, t + 0.05, { freq: 85, to: 50, peak: 0.15, attack: 0.01, decay: 0.16 })
      })
    case 'read':
      // A page turns now and then.
      return play(1, pan, (c, to, started, t) => {
        for (let at = 0.5; at < stay - 0.5; at += vary(2.6, 0.3)) {
          hiss(c, to, started, t + at, { type: 'bandpass', freq: 3200, to: 1400, q: 0.7, peak: 0.14, attack: 0.05, decay: 0.28 })
        }
      })
    case 'water-plant':
      // Water trickles out of the can, drop by drop.
      return play(1, pan, (c, to, started, t) => {
        hiss(c, to, started, t + 0.4, { type: 'bandpass', freq: 1900, q: 1.4, peak: 0.05, attack: 0.3, hold: Math.max(0.5, stay - 1.6), decay: 0.4 })
        for (let at = 0.5; at < stay - 0.8; at += vary(0.11, 0.5)) {
          const f = vary(1900, 0.35)
          tone(c, to, started, t + at, { freq: f, to: f * 0.6, peak: 0.07, attack: 0.002, decay: 0.05 })
        }
      })
  }
  // At a window it just looks out.
  return undefined
}

/** A few keys typed at a desk, now or within the next second. */
function playTyping(pan: number) {
  play(0.9, pan, (c, to, started, t) => {
    let at = t + Math.random()
    for (let n = 3 + Math.floor(Math.random() * 7); n > 0; n--) {
      const space = Math.random() < 0.15
      hiss(c, to, started, at, { type: 'bandpass', freq: vary(space ? 1500 : 3000, 0.25), q: 1.2, peak: space ? 0.15 : 0.1, attack: 0.001, decay: 0.03 })
      hiss(c, to, started, at, { type: 'bandpass', freq: vary(600, 0.2), q: 2, peak: 0.06, attack: 0.001, decay: 0.035 })
      at += vary(0.11, 0.4)
    }
  })
}

/** Something new said: two quick notes, up, like a message coming in. */
const playMessage = (pan: number) =>
  play(1, pan, (c, to, started, t) => {
    tone(c, to, started, t, { wave: 'triangle', freq: 880, peak: 0.3, decay: 0.16 })
    tone(c, to, started, t + 0.09, { wave: 'triangle', freq: 1318.5, peak: 0.3, decay: 0.32 })
  })

/** A question: a rising "hm?". */
const playQuestion = (pan: number) =>
  play(1, pan, (c, to, started, t) => {
    tone(c, to, started, t, { wave: 'triangle', freq: 494, to: 784, glide: 0.22, peak: 0.3, attack: 0.02, hold: 0.12, decay: 0.2 })
  })

/** Work done: a bell's ding. */
const playDone = (pan: number) =>
  play(1, pan, (c, to, started, t) => {
    tone(c, to, started, t, { freq: 1046.5, peak: 0.26, decay: 1.1 })
    tone(c, to, started, t, { freq: 1046.5 * 2.76, peak: 0.045, decay: 0.35 })
  })

/** A run that failed: a low bonk, going down. */
const playFailed = (pan: number) =>
  play(1, pan, (c, to, started, t) => {
    tone(c, to, started, t, { wave: 'triangle', freq: 233, to: 175, peak: 0.27, decay: 0.22 })
    tone(c, to, started, t + 0.17, { wave: 'triangle', freq: 175, to: 131, peak: 0.27, decay: 0.38 })
  })

/** A desk as its sounds need it: whose, where its sounds come from, and whether its agent is out for a stroll. */
export interface DeskSound {
  id: string
  pan: number
  away: boolean
}

/**
 * The sounds of the desks: a chime when an agent says something new, a
 * "hm?" when it asks a question, a bonk when its run fails, a ding when it
 * finishes its work (unless what it said just chimed), and now and then a
 * few keys typed while it works at its desk. Quiet (the office is there, but
 * not in sight), it keeps up with what happens, but nothing in the office
 * plays, the steps of those up neither.
 */
export function useDeskSounds(desks: DeskSound[], presence: ReadonlyMap<string, Presence>, unread: ReadonlyMap<string, Unread>, quiet = false) {
  const was = useRef(new Map<string, { status: Presence['status']; asking: number; said: number }>())
  const last = useRef(new Map<string, number>())
  const opened = useRef(Date.now())
  const now = useRef({ desks, presence, quiet })
  now.current = { desks, presence, quiet }

  useEffect(() => {
    setHeard(!quiet)
    return () => setHeard(false)
  }, [quiet])

  // What changed at the desks since the last time.
  useEffect(() => {
    const at = Date.now()
    const settled = at - opened.current > SETTLE
    for (const d of now.current.desks) {
      const pr = presence.get(d.id)
      if (!pr) continue
      const said = unread.get(d.id)?.count ?? 0
      const before = was.current.get(d.id)
      was.current.set(d.id, { status: pr.status, asking: pr.asking.length, said })
      if (!before || !settled || now.current.quiet) continue
      const cue = (sound: (pan: number) => void) => {
        sound(d.pan)
        last.current.set(d.id, at)
      }
      if (pr.asking.length > before.asking) cue(playQuestion)
      else if (said > before.said) cue(playMessage)
      else if (pr.status === 'failed' && before.status !== 'failed') cue(playFailed)
      else if (before.status === 'working' && pr.status !== 'working' && at - (last.current.get(d.id) ?? 0) > QUIET_AFTER) cue(playDone)
    }
  }, [presence, unread])

  // Those at work type now and then.
  useEffect(() => {
    const timer = window.setInterval(() => {
      const { desks, presence, quiet } = now.current
      if (quiet) return
      for (const d of desks) {
        if (!d.away && presence.get(d.id)?.status === 'working' && Math.random() < TYPING) playTyping(d.pan)
      }
    }, 1000)
    return () => window.clearInterval(timer)
  }, [])
}
