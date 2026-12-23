import { useState, type CSSProperties } from 'react'
import type { User } from './api'
import { usePeople } from './peopleContext'

/**
 * Cartoon faces for agents, like the profile pictures of people on a team
 * (people themselves show as their initials). Each face is a combination of
 * skin, hair, brows, expression and accessories, drawn as one small SVG
 * over the agent's color. People pick an agent's face and color; until they
 * do, both come from its ID, so they don't change by themselves. A face that
 * is alive (in the office) blinks and looks around, and shows how its agent
 * is doing (its mood), whatever its own expression.
 */

type Hair =
  | 'short'
  | 'side'
  | 'buzz'
  | 'bald'
  | 'curly'
  | 'afro'
  | 'long'
  | 'bob'
  | 'bun'
  | 'ponytail'
  | 'spiky'
  | 'wavy'
  | 'braids'
  | 'quiff'
type Mouth = 'smile' | 'grin' | 'calm' | 'smirk' | 'open' | 'flat' | 'pursed'
type Brows = 'soft' | 'flat' | 'arched' | 'thick'

/** How an agent is doing, which its face shows over its own expression: on its work, at a question, stuck, or away (its Mac is offline). */
export type Mood = 'focused' | 'puzzled' | 'worried' | 'asleep'

export interface Face {
  id: string
  skin: string
  hair: Hair
  hairColor: string
  shirt: string
  mouth: Mouth
  /** 'soft' when not given. */
  brows?: Brows
  glasses?: 'round' | 'square'
  beard?: 'full' | 'stubble' | 'mustache'
  earrings?: boolean
  freckles?: boolean
  hat?: 'beanie' | 'cap'
}

const skin = {
  porcelain: '#fbe0cf',
  light: '#f5cdb0',
  peach: '#efbf98',
  tan: '#dda57a',
  olive: '#c99063',
  brown: '#a86d45',
  deep: '#7c4a2d',
  ebony: '#5a3420',
}

const hair = {
  black: '#1f1a17',
  dark: '#3b2619',
  brown: '#6b4226',
  chestnut: '#8a4b2a',
  auburn: '#a8462c',
  ginger: '#cf6a32',
  blond: '#e2bc6a',
  platinum: '#efe2c2',
  gray: '#a7a29a',
  silver: '#d5d3cf',
}

const shirt = {
  navy: '#2f4572',
  teal: '#2a8c88',
  mustard: '#d8a23a',
  coral: '#e2735e',
  forest: '#3d7a4d',
  plum: '#7a4a86',
  sky: '#5b9bd5',
  charcoal: '#44474d',
  rose: '#d96f8f',
  sand: '#c9b18b',
  white: '#f3f1ec',
  red: '#c8453b',
}

/** The collection, in the order the picker shows it. */
export const faces: Face[] = [
  { id: 'f01', skin: skin.light, hair: 'short', hairColor: hair.brown, shirt: shirt.navy, mouth: 'calm' },
  { id: 'f02', skin: skin.peach, hair: 'long', hairColor: hair.dark, shirt: shirt.coral, mouth: 'smile', brows: 'arched', earrings: true },
  { id: 'f03', skin: skin.brown, hair: 'afro', hairColor: hair.black, shirt: shirt.mustard, mouth: 'grin', brows: 'thick' },
  { id: 'f04', skin: skin.porcelain, hair: 'bob', hairColor: hair.ginger, shirt: shirt.teal, mouth: 'pursed', freckles: true },
  { id: 'f05', skin: skin.tan, hair: 'side', hairColor: hair.black, shirt: shirt.charcoal, mouth: 'smirk', brows: 'flat', glasses: 'square' },
  { id: 'f06', skin: skin.deep, hair: 'braids', hairColor: hair.black, shirt: shirt.plum, mouth: 'smile', brows: 'arched', earrings: true },
  { id: 'f07', skin: skin.light, hair: 'bald', hairColor: hair.gray, shirt: shirt.forest, mouth: 'flat', brows: 'thick', beard: 'full', glasses: 'round' },
  { id: 'f08', skin: skin.olive, hair: 'bun', hairColor: hair.dark, shirt: shirt.sky, mouth: 'calm', glasses: 'round' },
  { id: 'f09', skin: skin.peach, hair: 'quiff', hairColor: hair.blond, shirt: shirt.red, mouth: 'smirk', brows: 'flat' },
  { id: 'f10', skin: skin.ebony, hair: 'buzz', hairColor: hair.black, shirt: shirt.white, mouth: 'flat', brows: 'thick', beard: 'stubble' },
  { id: 'f11', skin: skin.porcelain, hair: 'ponytail', hairColor: hair.blond, shirt: shirt.rose, mouth: 'smile' },
  { id: 'f12', skin: skin.tan, hair: 'curly', hairColor: hair.chestnut, shirt: shirt.navy, mouth: 'calm', brows: 'arched', glasses: 'round' },
  { id: 'f13', skin: skin.light, hair: 'wavy', hairColor: hair.auburn, shirt: shirt.forest, mouth: 'pursed', brows: 'arched', earrings: true },
  { id: 'f14', skin: skin.brown, hair: 'short', hairColor: hair.black, shirt: shirt.coral, mouth: 'smirk', brows: 'thick', beard: 'mustache' },
  { id: 'f15', skin: skin.olive, hair: 'long', hairColor: hair.black, shirt: shirt.sand, mouth: 'flat', brows: 'flat', glasses: 'square' },
  { id: 'f16', skin: skin.peach, hair: 'spiky', hairColor: hair.brown, shirt: shirt.teal, mouth: 'open', brows: 'arched' },
  { id: 'f17', skin: skin.deep, hair: 'short', hairColor: hair.black, shirt: shirt.sky, mouth: 'grin', brows: 'thick', beard: 'full' },
  { id: 'f18', skin: skin.light, hair: 'bob', hairColor: hair.silver, shirt: shirt.plum, mouth: 'calm', brows: 'flat', glasses: 'round' },
  { id: 'f19', skin: skin.tan, hair: 'buzz', hairColor: hair.dark, shirt: shirt.mustard, mouth: 'flat', hat: 'beanie' },
  { id: 'f20', skin: skin.tan, hair: 'side', hairColor: hair.platinum, shirt: shirt.charcoal, mouth: 'smile', brows: 'flat' },
  { id: 'f21', skin: skin.ebony, hair: 'afro', hairColor: hair.dark, shirt: shirt.rose, mouth: 'calm', brows: 'arched', earrings: true },
  { id: 'f22', skin: skin.olive, hair: 'quiff', hairColor: hair.black, shirt: shirt.forest, mouth: 'smirk', brows: 'thick', beard: 'stubble' },
  { id: 'f23', skin: skin.peach, hair: 'wavy', hairColor: hair.chestnut, shirt: shirt.navy, mouth: 'smirk', freckles: true },
  { id: 'f24', skin: skin.brown, hair: 'bun', hairColor: hair.black, shirt: shirt.coral, mouth: 'grin', brows: 'arched' },
  { id: 'f25', skin: skin.light, hair: 'short', hairColor: hair.blond, shirt: shirt.red, mouth: 'calm', brows: 'flat', hat: 'cap' },
  { id: 'f26', skin: skin.deep, hair: 'ponytail', hairColor: hair.dark, shirt: shirt.teal, mouth: 'pursed', glasses: 'square' },
  { id: 'f27', skin: skin.tan, hair: 'bald', hairColor: hair.dark, shirt: shirt.sand, mouth: 'calm', brows: 'thick', beard: 'full' },
  { id: 'f28', skin: skin.porcelain, hair: 'curly', hairColor: hair.ginger, shirt: shirt.sky, mouth: 'open', brows: 'arched', freckles: true },
  { id: 'f29', skin: skin.olive, hair: 'braids', hairColor: hair.brown, shirt: shirt.mustard, mouth: 'calm', brows: 'flat' },
  { id: 'f30', skin: skin.peach, hair: 'side', hairColor: hair.gray, shirt: shirt.navy, mouth: 'flat', brows: 'thick', glasses: 'square', beard: 'mustache' },
  { id: 'f31', skin: skin.ebony, hair: 'long', hairColor: hair.black, shirt: shirt.white, mouth: 'smirk', brows: 'arched' },
  { id: 'f32', skin: skin.light, hair: 'spiky', hairColor: hair.auburn, shirt: shirt.plum, mouth: 'grin', glasses: 'round' },
]

/** A stable number from a string, to give agents without a pick a face. */
function hash(s: string) {
  let h = 2166136261
  for (let i = 0; i < s.length; i++) h = Math.imul(h ^ s.charCodeAt(i), 16777619)
  return h >>> 0
}

/** Who a face is of: an agent, its ID and what was picked for it, if anything. */
export type Looks = { id: string; avatar?: string; color?: string }

const byId = new Map(faces.map((f) => [f.id, f]))

/** The face of agent a: the one picked for it, or else the one its ID gives it. */
export function faceOf(a: Looks): Face {
  return (a.avatar && byId.get(a.avatar)) || faces[hash(a.id || 'agent') % faces.length]
}

/**
 * The face a new agent with ID id gets until someone picks one: '' for the
 * one its ID gives it, unless another agent has that (taken); then one that
 * nobody has, if there is one.
 */
export function freeFaceFor(id: string, taken: string[]): string {
  const own = faceOf({ id })
  if (!taken.includes(own.id)) return ''
  const free = faces.filter((f) => !taken.includes(f.id))
  return free.length ? free[faces.indexOf(own) % free.length].id : ''
}

/** The colors agents wear: each sets --tone (see .tone-*). */
export const tones = ['blue', 'violet', 'teal', 'amber', 'rose', 'green', 'orange', 'slate'] as const

/** The color of agent a: the one picked for it, or else the one its ID gives it. */
export const toneOf = (a: Looks): string =>
  a.color && (tones as readonly string[]).includes(a.color) ? a.color : tones[(hash(a.id || 'agent') >>> 5) % tones.length]

/** Mixes a color with black (amount > 0) or white (amount < 0). */
export function shade(hex: string, amount: number) {
  const n = parseInt(hex.slice(1), 16)
  const mix = (c: number) => Math.round(amount > 0 ? c * (1 - amount) : c + (255 - c) * -amount)
  const r = mix(n >> 16)
  const g = mix((n >> 8) & 255)
  const b = mix(n & 255)
  return `#${((r << 16) | (g << 8) | b).toString(16).padStart(6, '0')}`
}

/** Hair drawn behind the head: the parts that fall past it. */
function BackHair({ f }: { f: Face }) {
  const c = f.hairColor
  switch (f.hair) {
    case 'long':
      return <path fill={c} d="M17.2 29C15.6 15 23.6 9.8 32 9.8S48.4 15 46.8 29L48.4 49.5C44.5 52 40 51 37.8 47.6H26.2C24 51 19.5 52 15.6 49.5Z" />
    case 'bob':
      return <path fill={c} d="M16.4 31.5C15.2 15.2 23.5 10.4 32 10.4S48.8 15.2 47.6 31.5C47.6 37.5 46.6 41.5 44.2 42.6H19.8C17.4 41.5 16.4 37.5 16.4 31.5Z" />
    case 'afro':
      return (
        <g fill={c}>
          <circle cx="32" cy="23.5" r="17" />
          <circle cx="18.5" cy="30" r="7.5" />
          <circle cx="45.5" cy="30" r="7.5" />
        </g>
      )
    case 'wavy':
      return (
        <path
          fill={c}
          d="M17 30C15.6 15.5 23.6 10.2 32 10.2S48.4 15.5 47 30C48.6 33.5 47.4 37 48.6 40.5C46.4 43.6 42.8 43.2 41.2 41H22.8C21.2 43.2 17.6 43.6 15.4 40.5C16.6 37 15.4 33.5 17 30Z"
        />
      )
    case 'braids':
      return (
        <g fill={c}>
          <path d="M17.6 29C16.2 15.6 24 10.4 32 10.4S47.8 15.6 46.4 29Z" />
          <rect x="15" y="27" width="5" height="22" rx="2.5" />
          <rect x="44" y="27" width="5" height="22" rx="2.5" />
          <g fill={shade(c, -0.18)} opacity="0.55">
            <rect x="15.6" y="33" width="3.8" height="1.2" rx="0.6" />
            <rect x="15.6" y="39" width="3.8" height="1.2" rx="0.6" />
            <rect x="15.6" y="45" width="3.8" height="1.2" rx="0.6" />
            <rect x="44.6" y="33" width="3.8" height="1.2" rx="0.6" />
            <rect x="44.6" y="39" width="3.8" height="1.2" rx="0.6" />
            <rect x="44.6" y="45" width="3.8" height="1.2" rx="0.6" />
          </g>
        </g>
      )
    case 'ponytail':
      return <path fill={c} d="M43.5 17.5C52.5 17 55.5 28 51.8 41.5C50.8 44.6 47.6 44.8 47.8 41.2C48.6 33.6 47.6 26.4 42.2 22.4Z" />
    case 'bun':
      return <circle fill={c} cx="32" cy="11.2" r="5.6" />
    default:
      return null
  }
}

/** Hair drawn over the head. */
function FrontHair({ f }: { f: Face }) {
  const c = f.hairColor
  switch (f.hair) {
    case 'short':
      return <path fill={c} d="M18.7 29.5C17.4 18.4 24 12.6 32 12.6S46.6 18.4 45.3 29.5C44.4 24.4 42 21.4 38.2 20.4 33.2 22.4 26.4 22.2 22.6 20.8 20.4 22.6 19.2 25.6 18.7 29.5Z" />
    case 'side':
      return <path fill={c} d="M18.6 30.5C16.8 17.2 25 11.6 33 12 41 12.3 47.6 18 45.4 28.6 44.2 23.4 41.6 19.8 36.6 18.6 31.2 20.8 25.2 23.8 21.2 26.4 20 27.4 19.2 28.8 18.6 30.5Z" />
    case 'buzz':
      return (
        <path
          fill={c}
          opacity="0.9"
          d="M19.3 27.5C19 18 25 13.6 32 13.6S45 18 44.7 27.5C43.4 21.4 39 18.8 32 18.8S20.6 21.4 19.3 27.5Z"
        />
      )
    case 'bald':
      return (
        <g fill={c}>
          <path d="M18.9 33C18.4 28 19.2 25 20.6 23.6L21.8 30.2Z" />
          <path d="M45.1 33C45.6 28 44.8 25 43.4 23.6L42.2 30.2Z" />
        </g>
      )
    case 'curly':
      return (
        <g fill={c}>
          <path d="M18.8 29C17.6 19 24.4 13.4 32 13.4S46.4 19 45.2 29C43 23.6 38.6 21 32 21S21 23.6 18.8 29Z" />
          <circle cx="20.6" cy="23.2" r="4.4" />
          <circle cx="24.6" cy="17.8" r="4.8" />
          <circle cx="30.6" cy="15" r="5.2" />
          <circle cx="37" cy="15.6" r="5" />
          <circle cx="42" cy="19.6" r="4.6" />
          <circle cx="44.2" cy="25" r="3.6" />
          <circle cx="19.2" cy="27.6" r="3.2" />
        </g>
      )
    case 'afro':
      return <path fill={c} d="M19 27C20.6 21.6 25.6 19.4 32 19.4S43.4 21.6 45 27C45.4 21 41 14.8 32 14.8S18.6 21 19 27Z" />
    case 'long':
    case 'wavy':
      return <path fill={c} d="M18.6 31C17.4 16.4 25 12 32 12.4 39 12 46.6 16.4 45.4 31 44 24 40 19.2 32 18.6 24 19.2 20 24 18.6 31Z" />
    case 'bob':
      return <path fill={c} d="M18.8 29C18 17.2 24.6 12.6 32 12.6S46 17.2 45.2 29C45 25.4 44.2 23.2 43 22.2 36 23.8 28 23.8 21 22.2 19.8 23.2 19 25.4 18.8 29Z" />
    case 'bun':
    case 'ponytail':
    case 'braids':
      return <path fill={c} d="M18.8 28.5C18.2 17.6 25 13.4 32 13.4S45.8 17.6 45.2 28.5C43.6 22.6 39.6 19.6 32 19.4 24.4 19.6 20.4 22.6 18.8 28.5Z" />
    case 'spiky':
      return (
        <path
          fill={c}
          d="M18.7 28.5 18.8 20.4 22 21.4 22.8 14.6 26.8 17.2 29.4 11.6 32.6 16.2 36 11.6 38.2 17.2 42 14.6 42.6 21.4 45.3 20.4 45.3 28.5C43 23.4 38.2 21.4 32 21.4S21 23.4 18.7 28.5Z"
        />
      )
    case 'quiff':
      return (
        <path
          fill={c}
          d="M18.8 29C18 20.6 21.6 15.6 26 14 29.4 10.4 37.6 9.8 41.8 13.8 45.6 17 46 23 45.2 29 44 24.2 41.6 21.6 38.6 21 34 22 27.6 21.6 23.2 20.8 20.8 22.8 19.4 25.4 18.8 29Z"
        />
      )
  }
}

/** The mouth: its own expression, unless a mood shows instead (pressed while focused, a small "o" at a question, down when worried). */
function Mouth({ f, mood }: { f: Face; mood?: Mood }) {
  const lip = shade(f.skin, 0.55)
  const line = (d: string, width = 1.4) => <path fill="none" stroke={lip} strokeWidth={width} strokeLinecap="round" d={d} />
  switch (mood) {
    case 'focused':
      return line('M29.6 38.1Q32 38.5 34.4 37.8')
    case 'puzzled':
      return <ellipse fill={shade(f.skin, 0.62)} cx="33" cy="38.4" rx="1.3" ry="1.5" />
    case 'worried':
      return line('M29 39.1Q32 37.3 35 39.1')
    case 'asleep':
      return line('M30.2 38.2Q32 38.9 33.8 38.2', 1.2)
  }
  switch (f.mouth) {
    case 'grin':
      return (
        <g>
          <path fill={shade(f.skin, 0.62)} d="M27.6 36.4C29.4 37.4 34.6 37.4 36.4 36.4 36 39.8 34.2 41.4 32 41.4S28 39.8 27.6 36.4Z" />
          <path fill="#fff" d="M28.6 36.9C30.4 37.6 33.6 37.6 35.4 36.9L35.2 38H28.8Z" />
        </g>
      )
    case 'open':
      return <ellipse fill={shade(f.skin, 0.62)} cx="32" cy="38.2" rx="2.4" ry="1.9" />
    case 'calm':
      return line('M29.2 37.7Q32 38.7 34.8 37.7')
    case 'smirk':
      return line('M28.8 38Q32.4 39.2 35.6 36.8')
    case 'flat':
      return line('M29.2 38Q32 38.3 34.8 38')
    case 'pursed':
      return line('M30.4 38.1Q32 38.7 33.6 38.1', 1.5)
    default:
      return line('M28.6 37Q32 39.8 35.4 37', 1.5)
  }
}

/** The brows: their own shape, or the mood's (drawn together while focused, one up at a question, raised in the middle when worried). */
function browsPath(f: Face, mood?: Mood) {
  switch (mood) {
    case 'focused':
      return 'M24.6 26.1Q27.2 25.5 29.6 26.9M34.4 26.9Q36.8 25.5 39.4 26.1'
    case 'puzzled':
      return 'M24.6 25.2Q27 23.4 29.4 24.9M34.6 26.4Q37 25.7 39.4 26.6'
    case 'worried':
      return 'M24.6 26.6Q27 26.3 29.4 25.1M34.6 25.1Q37 26.3 39.4 26.6'
  }
  switch (f.brows) {
    case 'flat':
      return 'M24.7 26.2Q27 25.7 29.4 26M34.6 26Q37 25.7 39.3 26.2'
    case 'arched':
      return 'M24.4 26.6Q26.8 24.2 29.4 25.8M34.6 25.8Q37.2 24.2 39.6 26.6'
    default:
      return 'M24.6 26.4Q27 25 29.4 26.2M34.6 26.2Q37 25 39.4 26.4'
  }
}

/** The eyes: open, looking down at the screen while focused, or closed while asleep. The pupils look around on their own (face-look). */
function Eyes({ mood }: { mood?: Mood }) {
  if (mood === 'asleep') {
    return <path fill="none" stroke="#241b16" strokeWidth="1.3" strokeLinecap="round" d="M25.4 30.8Q27 32 28.6 30.8M35.4 30.8Q37 32 38.6 30.8" />
  }
  const down = mood === 'focused'
  const dx = down ? -0.5 : mood === 'puzzled' ? 0.4 : 0
  const dy = down ? 0.6 : mood === 'puzzled' ? -0.3 : 0
  return (
    <g className="face-eyes">
      <g className="face-look" transform={dx || dy ? `translate(${dx} ${dy})` : undefined}>
        <g fill="#241b16">
          <ellipse cx="27" cy="30.8" rx="1.45" ry={down ? 1.5 : 1.85} />
          <ellipse cx="37" cy="30.8" rx="1.45" ry={down ? 1.5 : 1.85} />
        </g>
        <g fill="#fff" opacity="0.85">
          <circle cx="27.5" cy="30.1" r="0.45" />
          <circle cx="37.5" cy="30.1" r="0.45" />
        </g>
      </g>
    </g>
  )
}

function Beard({ f }: { f: Face }) {
  const c = f.hairColor
  switch (f.beard) {
    case 'full':
      return (
        <path
          fill={c}
          d="M19.6 31C19.6 41.4 25 46.6 32 46.6S44.4 41.4 44.4 31C43.6 36.6 41 39.8 37.2 39.4 35.6 38.4 33.8 37.8 32 37.8S28.4 38.4 26.8 39.4C23 39.8 20.4 36.6 19.6 31ZM28.6 39.8C30 41.8 34 41.8 35.4 39.8 34.4 39.4 33.2 39.2 32 39.2S29.6 39.4 28.6 39.8Z"
          fillRule="evenodd"
        />
      )
    case 'stubble':
      return (
        <path
          fill={c}
          opacity="0.28"
          d="M19.8 32C20.2 41.2 25.4 45.6 32 45.6S43.8 41.2 44.2 32C42.4 37.8 38.4 40.6 32 40.6S21.6 37.8 19.8 32Z"
        />
      )
    case 'mustache':
      return <path fill={c} d="M27.4 35.8C29.4 34 31 34.6 32 35.4 33 34.6 34.6 34 36.6 35.8 34.8 36.8 33.2 36.8 32 36.2 30.8 36.8 29.2 36.8 27.4 35.8Z" />
    default:
      return null
  }
}

function Glasses({ f }: { f: Face }) {
  if (!f.glasses) return null
  const frame = '#2b2724'
  return (
    <g fill="rgb(255 255 255 / 0.18)" stroke={frame} strokeWidth="1.15">
      {f.glasses === 'round' ? (
        <>
          <circle cx="27" cy="30.6" r="3.7" />
          <circle cx="37" cy="30.6" r="3.7" />
        </>
      ) : (
        <>
          <rect x="22.8" y="27.6" width="8.4" height="6" rx="1.6" />
          <rect x="32.8" y="27.6" width="8.4" height="6" rx="1.6" />
        </>
      )}
      <path fill="none" d="M30.6 30.2Q32 29.2 33.4 30.2M23.3 30 19.6 29.2M40.7 30 44.4 29.2" />
    </g>
  )
}

function Hat({ f }: { f: Face }) {
  if (f.hat === 'beanie') {
    const c = f.shirt === '#d8a23a' ? '#c8453b' : '#d8a23a'
    return (
      <g>
        <path fill={c} d="M17.4 25.4C17.4 14.4 24 9.4 32 9.4S46.6 14.4 46.6 25.4Z" />
        <rect fill={shade(c, 0.15)} x="16.6" y="22.4" width="30.8" height="5.4" rx="2.7" />
        <circle fill={shade(c, -0.25)} cx="32" cy="8.6" r="3" />
      </g>
    )
  }
  if (f.hat === 'cap') {
    return (
      <g>
        <path fill="#2f4572" d="M17.8 24.6C17.8 14.6 24.4 10.6 32 10.6S46.2 14.6 46.2 24.6Z" />
        <path fill="#243759" d="M30 24.6H50.6C51.6 24.6 51.8 26.4 50.6 26.8 45 28.2 36 28 30 26.6Z" />
        <circle fill="#243759" cx="32" cy="10.8" r="1.4" />
      </g>
    )
  }
  return null
}

/** When a live face blinks and looks around: its own rhythm, from its ID, so faces don't move together. */
function liveRhythm(id: string): CSSProperties {
  const h = hash(id)
  return { '--blink': `${4 + (h % 4) + ((h >>> 3) % 10) / 10}s`, '--blink-delay': `-${(h >>> 6) % 7}s`, '--look-delay': `-${(h >>> 9) % 13}s` } as CSSProperties
}

/**
 * One face as an SVG, filling its box: a head with shoulders, or just the
 * head (bust false), for a figure whose body is drawn on its own. Inside
 * another SVG, box places it there instead. A live face blinks and looks
 * around; mood shows how its agent is doing.
 */
export function FaceArt({
  face: f,
  bust = true,
  box,
  live = false,
  mood,
}: {
  face: Face
  bust?: boolean
  box?: { x: number; y: number; size: number }
  live?: boolean
  mood?: Mood
}) {
  const skinShade = shade(f.skin, 0.12)
  // Placed in another SVG, it keeps its own size: face-art fills a box.
  const cls = [box ? '' : 'face-art', live ? 'face-live' : '', mood ? `mood-${mood}` : ''].filter(Boolean).join(' ') || undefined
  const place = box ? { x: box.x, y: box.y, width: box.size, height: box.size, className: cls } : { className: cls }
  return (
    <svg viewBox="5 6 54 54" {...place} style={live ? liveRhythm(f.id) : undefined} aria-hidden="true" focusable="false">
      <BackHair f={f} />
      {bust && (
        <>
          {/* shoulders and neck */}
          <path fill={f.shirt} d="M8 64C9 52.4 18 47.2 32 47.2S55 52.4 56 64Z" />
          <path fill={shade(f.shirt, 0.18)} d="M26 47.6C28.2 50.4 35.8 50.4 38 47.6 36 47.3 34 47.2 32 47.2S28 47.3 26 47.6Z" />
          <path fill={skinShade} d="M26.6 37.6H37.4V45.6C37.4 49.6 26.6 49.6 26.6 45.6Z" />
        </>
      )}
      {/* ears and head */}
      <ellipse fill={skinShade} cx="19.2" cy="31.4" rx="2.7" ry="3.5" />
      <ellipse fill={skinShade} cx="44.8" cy="31.4" rx="2.7" ry="3.5" />
      <ellipse fill={f.skin} cx="32" cy="29.6" rx="13" ry="14.6" />
      {f.earrings && (
        <g fill="#e6b84a">
          <circle cx="19" cy="35.8" r="1.2" />
          <circle cx="45" cy="35.8" r="1.2" />
        </g>
      )}
      <Beard f={f} />
      {/* face */}
      {f.freckles && (
        <g fill={shade(f.skin, 0.3)} opacity="0.7">
          <circle cx="24.4" cy="34.2" r="0.55" />
          <circle cx="26" cy="35.2" r="0.55" />
          <circle cx="23.6" cy="35.8" r="0.5" />
          <circle cx="39.6" cy="34.2" r="0.55" />
          <circle cx="38" cy="35.2" r="0.55" />
          <circle cx="40.4" cy="35.8" r="0.5" />
        </g>
      )}
      <g fill="#ff8a7a" opacity={f.mouth === 'grin' || f.mouth === 'smile' ? 0.2 : 0.12}>
        <ellipse cx="24.2" cy="35.4" rx="2.4" ry="1.6" />
        <ellipse cx="39.8" cy="35.4" rx="2.4" ry="1.6" />
      </g>
      <Eyes mood={mood} />
      <path
        className="face-brows"
        fill="none"
        stroke={shade(f.hairColor === hair.platinum || f.hairColor === hair.silver ? hair.gray : f.hairColor, 0.1)}
        strokeWidth={f.brows === 'thick' ? 1.9 : 1.35}
        strokeLinecap="round"
        d={browsPath(f, mood)}
      />
      <path fill="none" stroke={shade(f.skin, 0.28)} strokeWidth="1.1" strokeLinecap="round" d="M32.4 31.6Q30.8 34.4 32.6 34.9" />
      <Mouth f={f} mood={mood} />
      <FrontHair f={f} />
      <Hat f={f} />
      <Glasses f={f} />
    </svg>
  )
}

/**
 * An agent's picture: its face over its color, in a circle. size is in
 * pixels; without one, CSS sizes it. A live one blinks and shows mood (see
 * FaceArt).
 */
export function AgentFace({ agent, size, title, live, mood }: { agent: Looks; size?: number; title?: string; live?: boolean; mood?: Mood }) {
  const style: CSSProperties | undefined = size ? { width: size, height: size } : undefined
  return (
    <span className={`face tone-${toneOf(agent)}`} style={style} title={title} aria-hidden={title ? undefined : true}>
      <FaceArt face={faceOf(agent)} live={live} mood={mood} />
    </span>
  )
}

/** Up to two initials of a name: "Ada Lovelace" is AL, "Ada" A. */
export function initialsOf(name = '') {
  const words = name.trim().split(/\s+/).filter(Boolean)
  if (words.length === 0) return '?'
  const first = [...words[0]][0]
  const last = words.length > 1 ? [...words[words.length - 1]][0] : ''
  return (first + last).toUpperCase()
}

/** The Gravatar hashes with no picture: their people show their initials, without asking Gravatar again. */
const noGravatar = new Set<string>()

/**
 * A person's picture: their Gravatar, from their email, over their
 * initials in a color of their own, which show while it loads and when they
 * have none. It is person's, or else that of the person of the office whose
 * ID is id (see PeopleContext).
 */
export function PersonFace({ name, id, person, size }: { name?: string; id?: number; person?: Pick<User, 'id' | 'name' | 'gravatar'>; size?: number }) {
  const people = usePeople()
  const [, setMissing] = useState('')
  const who = person ?? people.find((p) => p.id === id)
  const hash = who?.gravatar ?? ''
  const style: CSSProperties | undefined = size ? { width: size, height: size } : undefined
  return (
    <span className={`face person-face tone-${toneOf({ id: `person-${who?.id ?? id ?? 0}` })}`} style={style} aria-hidden="true">
      {initialsOf(name ?? who?.name)}
      {hash && !noGravatar.has(hash) && (
        <img
          src={`https://gravatar.com/avatar/${hash}?s=${Math.round((size ?? 32) * 2)}&d=blank`}
          alt=""
          loading="lazy"
          referrerPolicy="no-referrer"
          onError={() => {
            noGravatar.add(hash)
            setMissing(hash)
          }}
        />
      )}
    </span>
  )
}
