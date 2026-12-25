import { useEffect, useLayoutEffect, useRef, type CSSProperties, type ReactNode } from 'react'
import { FaceArt, shade, type Face } from '../avatars'
import { Mug } from './furniture'
import type { Iso, Pt } from './room'
import type { Leg, Stroll } from './strolls'
import { playAct, playSteps } from './sounds'

/** How high a walker's head reaches over its feet, and how much lower it is sitting down. */
const TOP = 95
const SIT = 14

/** An arm from the shoulder through the elbow to the hand, in the color of the shirt, with the hand at its end. */
function Arm({ points, color, skin, near = false }: { points: number[]; color: string; skin: string; near?: boolean }) {
  const [hx, hy] = points.slice(-2)
  return (
    <>
      <polyline fill="none" stroke={color} strokeWidth={near ? 6.5 : 6.2} strokeLinecap="round" strokeLinejoin="round" points={points.join(' ')} />
      <circle fill={skin} cx={hx} cy={hy} r={near ? 3.2 : 3} />
    </>
  )
}

/** A paper cup, its rim at (x, y). */
const PaperCup = ({ x, y }: { x: number; y: number }) => <path className="iso-paper-cup" d={`M${x - 2.6} ${y} L${x - 1.7} ${y + 6} L${x + 1.7} ${y + 6} L${x + 2.6} ${y} Z`} />

/** A few printed sheets held at (x, y). */
const Prints = ({ x, y }: { x: number; y: number }) => (
  <g className="iso-prints">
    <polygon points={`${x - 3},${y - 10} ${x + 7},${y - 12} ${x + 8},${y + 2} ${x - 2},${y + 4}`} />
    <polygon points={`${x - 5},${y - 8} ${x + 5},${y - 10} ${x + 6},${y + 4} ${x - 4},${y + 6}`} />
  </g>
)

/**
 * An agent on a stroll, on the leg of it it is on: standing, from its feet
 * at the leg's start, walking to its end in the leg's time, or staying
 * there, doing what it came for: getting a coffee, drinking from a paper
 * cup, taking its prints, drawing on the whiteboard, looking out of a
 * window, talking to a colleague, sitting on the sofa with its phone,
 * reading at the bookshelf, or watering the plant. Each leg is drawn
 * afresh, so it goes from where the last one ended. It walks back with what
 * it got: a coffee, or its prints. Its steps, and what it does, sound from
 * where it is (pan, -1 left to 1 right); hurrying back to its desk, it
 * walks faster.
 */
export function Walker({ stroll, face, iso, pan }: { stroll: Stroll; face: Face; iso: Iso; pan: (x: number) => number }) {
  const ref = useRef<SVGGElement>(null)
  const leg = stroll.legs[stroll.at]
  const [fx, fy] = iso(...leg.from)
  const [tx, ty] = iso(...leg.to)
  const heard = useRef({ pan: pan((fx + tx) / 2), hurry: !!stroll.back })
  heard.current = { pan: pan((fx + tx) / 2), hurry: !!stroll.back }
  useEffect(() => {
    const { pan, hurry } = heard.current
    return leg.still ? playAct(leg.act, leg.ms, pan) : playSteps(leg.ms, pan, hurry)
  }, [leg])
  useLayoutEffect(() => {
    const g = ref.current
    if (!g || leg.still) return
    // Laid out where it starts before it moves, so the move is seen.
    g.getBoundingClientRect()
    g.style.transition = `transform ${leg.ms}ms linear` // i18n-ignore: CSS
    g.style.transform = `translate(${tx}px, ${ty}px)`
  }, [leg, tx, ty])
  const shirt = face.shirt
  const fold = shade(shirt, 0.2)
  const skin = face.skin
  const act = leg.still ? leg.act : undefined
  const sit = act === 'sit'
  // Arms hanging down, for walking (they swing) and standing.
  const farDown = <Arm points={[-12, -52, -14, -30]} color={fold} skin={skin} />
  const nearDown = <Arm points={[12, -52, 14, -30]} color={shirt} skin={skin} near />
  let arms: ReactNode
  // What it holds in front of its face, drawn over it.
  let over: ReactNode = null
  switch (act) {
    case 'coffee':
      // Reaching for the coffee machine beside it.
      arms = (
        <>
          <Arm points={[-12, -52, -21, -43, -28, -46]} color={fold} skin={skin} />
          {nearDown}
        </>
      )
      break
    case 'print':
      arms = (
        <>
          <Arm points={[-12, -52, -20, -42, -27, -41]} color={fold} skin={skin} />
          {nearDown}
        </>
      )
      break
    case 'water':
      // Sips from a paper cup, and lowers it again.
      arms = (
        <>
          {farDown}
          <g className="iso-sip-low">
            <PaperCup x={9} y={-43} />
            <Arm points={[12, -52, 16, -40, 9, -37]} color={shirt} skin={skin} near />
          </g>
        </>
      )
      over = (
        <g className="iso-sip-high">
          <Arm points={[12, -52, 17, -45, 7, -61]} color={shirt} skin={skin} near />
          <PaperCup x={5} y={-70} />
        </g>
      )
      break
    case 'draw':
      // A marker on the whiteboard, up and to its left.
      arms = (
        <>
          <g transform="translate(-12 -52)">
            <g className="iso-scribble">
              <Arm points={[0, 0, -10, -11, -15, -26]} color={fold} skin={skin} />
              <line className="iso-ink-blue iso-marker" x1={-15} y1={-26} x2={-18} y2={-31} />
            </g>
          </g>
          {nearDown}
        </>
      )
      break
    case 'talk':
      // A hand that goes with what it says.
      arms = (
        <>
          {farDown}
          <g transform="translate(12 -52)">
            <g className="iso-gesture">
              <Arm points={[0, 0, 6, 12, 10, 1]} color={shirt} skin={skin} near />
            </g>
          </g>
        </>
      )
      break
    case 'sit':
    case 'read': {
      // Its phone, or a book, in both hands.
      const held = sit ? (
        <g className="iso-phone">
          <rect x={-3.5} y={-47} width={8} height={11} rx={1.6} transform="rotate(-8 0 -41)" />
          <rect className="iso-phone-screen" x={-2.3} y={-45.6} width={5.6} height={8} rx={0.8} transform="rotate(-8 0 -41)" />
        </g>
      ) : (
        <g className="iso-book-open">
          <polygon className="iso-book-cover" points="-13,-48 0,-45 13,-48 13,-37 0,-34 -13,-37" />
          <polygon className="iso-book-page" points="-12,-47.5 0,-44.5 0,-35 -12,-38" />
          <polygon className="iso-book-page" points="0,-44.5 12,-47.5 12,-38 0,-35" />
          <path className="iso-book-lines" d="M-10 -44 l7 1.6 M-10 -41.5 l7 1.6 M2 -42.4 l7 -1.6 M2 -39.9 l7 -1.6" />
        </g>
      )
      arms = (
        <>
          <Arm points={sit ? [-12, -52, -14, -40, -3, -39] : [-12, -52, -16, -42, -12, -39]} color={fold} skin={skin} />
          {held}
          <Arm points={sit ? [12, -52, 15, -40, 5, -38] : [12, -52, 16, -42, 12, -39]} color={shirt} skin={skin} near />
        </>
      )
      break
    }
    case 'water-plant':
      // A watering can held out over the plant behind it.
      arms = (
        <>
          {farDown}
          <g className="iso-can">
            <path className="iso-can-spout" d="M33 -45 L44 -55" />
            <path className="iso-can-handle" d="M24 -49 q 5 -8 10 0" />
            <path className="iso-can-body" d="M23 -48 L35 -48 L34 -38 L24 -38 Z" />
            <circle className="iso-drop" cx={45} cy={-53} r={1.2} />
            <circle className="iso-drop iso-drop-2" cx={44} cy={-53} r={1.1} />
          </g>
          <Arm points={[12, -52, 19, -47, 25, -47]} color={shirt} skin={skin} near />
        </>
      )
      break
    default:
      arms = (
        <>
          <g className="iso-limb iso-limb-b">{farDown}</g>
          <g className="iso-limb iso-limb-a iso-arm-carry">
            {leg.carry === 'papers' ? (
              <>
                <Arm points={[12, -52, 15, -42, 10, -36]} color={shirt} skin={skin} near />
                <Prints x={8} y={-38} />
              </>
            ) : leg.carry === 'cup' ? (
              <>
                <line stroke={shirt} strokeWidth={6.5} strokeLinecap="round" x1={12} y1={-52} x2={14} y2={-31} />
                <Mug cx={14} cy={-31} />
                <circle fill={skin} cx={14} cy={-29.5} r={3.2} />
              </>
            ) : (
              nearDown
            )}
          </g>
        </>
      )
  }
  const cls = ['iso-walker', leg.still ? '' : 'is-walking', stroll.back ? 'is-hurrying' : '', leg.carry && !leg.still ? 'is-carrying' : '', act ? `act-${act}` : '']
    .filter(Boolean)
    .join(' ')
  return (
    <g ref={ref} className={cls} style={{ transform: `translate(${fx}px, ${fy}px)` }}>
      {sit ? (
        // Sitting: its legs bent, the knees toward the room, its feet on the floor.
        <g className="iso-sit-legs">
          <polyline className="iso-trousers" fill="none" points="-4.5,-14 -16,-8 -17,4" />
          <polyline className="iso-trousers" fill="none" points="4.5,-12 -7,-6 -8,6" />
          <ellipse className="iso-shoe" cx={-18.5} cy={5} rx={3.8} ry={2.2} />
          <ellipse className="iso-shoe" cx={-9.5} cy={7} rx={3.8} ry={2.2} />
        </g>
      ) : (
        <>
          <ellipse className="iso-walker-shadow" cx={0} cy={0} rx={11} ry={4.5} />
          {/* legs, each swinging from the hip as it walks */}
          <g className="iso-limb iso-limb-a">
            <line className="iso-trousers" x1={-4.5} y1={-27} x2={-4.5} y2={-3} />
            <ellipse className="iso-shoe" cx={-4.5} cy={-1.5} rx={3.8} ry={2.2} />
          </g>
          <g className="iso-limb iso-limb-b">
            <line className="iso-trousers" x1={4.5} y1={-27} x2={4.5} y2={-3} />
            <ellipse className="iso-shoe" cx={4.5} cy={-1.5} rx={3.8} ry={2.2} />
          </g>
        </>
      )}
      <g transform={sit ? `translate(0 ${SIT})` : undefined}>
        <g className="iso-upper">
          {/* the neck reaches into the head, so the head sits on it */}
          <path fill={shade(skin, 0.12)} d="M-4.5 -65 L4.5 -65 L4.5 -55 L-4.5 -55 Z" />
          <path fill={shirt} d="M-11 -23 L-12.5 -45 Q-13.5 -56 -5 -57 L5 -57 Q13.5 -56 12.5 -45 L11 -23 Z" />
          <path fill={fold} d="M-5 -57 Q0 -50 5 -57 Z" />
          {arms}
          <g className="iso-walker-head">
            <FaceArt face={face} bust={false} box={{ x: -23, y: -TOP, size: 46 }} live />
          </g>
          {over}
        </g>
      </g>
    </g>
  )
}

/**
 * A walker's name tag, right over its head, with what it does (role), as at
 * its desk: HTML, like the names at the desks, so it reads the same at any size. It moves with the walker, in
 * the same time and at the same pace (the projection keeps a straight walk
 * straight on the screen), and sits lower with it on the sofa.
 */
export function WalkerName({
  stroll,
  name,
  role,
  iso,
  at,
  depth,
}: {
  stroll: Stroll
  name: string
  role: string
  iso: Iso
  at: (pt: Pt) => CSSProperties
  depth: CSSProperties
}) {
  const ref = useRef<HTMLSpanElement>(null)
  const leg: Leg = stroll.legs[stroll.at]
  const lift = TOP + 1 - (leg.still && leg.act === 'sit' ? SIT : 0)
  const from = at(iso(...leg.from, lift))
  const to = at(iso(...leg.to, lift))
  useLayoutEffect(() => {
    const el = ref.current
    if (!el || leg.still) return
    el.getBoundingClientRect()
    el.style.transition = `left ${leg.ms}ms linear, top ${leg.ms}ms linear` // i18n-ignore: CSS
    el.style.left = String(to.left)
    el.style.top = String(to.top)
  }, [leg, to.left, to.top])
  return (
    <li style={depth} aria-hidden="true">
      <span ref={ref} className="iso-name iso-walker-name" style={from}>
        <span className="iso-name-text">
          {name}
          {role && <span className="iso-name-role"> · {role}</span>}
        </span>
      </span>
    </li>
  )
}
