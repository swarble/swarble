import { useCallback, useEffect, useLayoutEffect, useRef, useState, type RefObject } from 'react'

/**
 * Moving around the office floor: drag it or scroll to pan, and zoom with a
 * pinch, ⌘ or Ctrl and the scroll wheel, or the buttons. The floor (stage) moves within its frame (viewport), the whole
 * of the page it is on, by a CSS transform from where it rests in the frame,
 * set here straight on the element so a gesture doesn't render the office
 * again; React hears only what the buttons need to know.
 */

/** How the floor is looked at: moved by x and y pixels, and scaled by k. */
type View = { x: number; y: number; k: number }

const REST: View = { x: 0, y: 0, k: 1 }
const MIN = 0.5
const MAX = 3
/** How much each button press zooms. */
const STEP = 1.4
/** How far a press moves before it is a drag, not a click. */
const SLOP = 5
/** How much of the floor stays in view however it is moved. */
const KEEP = 0.25

/** The view the office had when it last showed, so it comes back as it was. */
let kept: View = REST

const atRest = (v: View) => Math.abs(v.k - 1) < 0.001 && Math.abs(v.x) < 0.5 && Math.abs(v.y) < 0.5

/** Where the floor rests in its frame (left, top), how big it is there, and how big the frame is. */
type Fit = { left: number; top: number; sw: number; sh: number; w: number; h: number }

/** v, scaled within MIN and MAX, and moved so that some of the floor stays in its frame. */
function clamp(v: View, f: Fit): View {
  const k = Math.min(MAX, Math.max(MIN, v.k))
  const [cw, ch] = [f.sw * k, f.sh * k]
  const [mx, my] = [Math.min(cw, f.w) * KEEP, Math.min(ch, f.h) * KEEP]
  return { k, x: Math.min(f.w - mx - f.left, Math.max(mx - cw - f.left, v.x)), y: Math.min(f.h - my - f.top, Math.max(my - ch - f.top, v.y)) }
}

/** Where stage rests in frame, untransformed. */
function fitOf(frame: HTMLElement, stage: HTMLElement): Fit {
  const box = stage.offsetParent instanceof HTMLElement && stage.offsetParent !== frame ? stage.offsetParent : null
  return {
    left: stage.offsetLeft + (box?.offsetLeft ?? 0),
    top: stage.offsetTop + (box?.offsetTop ?? 0),
    sw: stage.offsetWidth,
    sh: stage.offsetHeight,
    w: frame.clientWidth,
    h: frame.clientHeight,
  }
}

/** v zoomed to k about the point (px, py) of the frame, which stays where it is. */
const zoomAt = (v: View, k: number, px: number, py: number): View => {
  k = Math.min(MAX, Math.max(MIN, k))
  return { k, x: px - ((px - v.x) * k) / v.k, y: py - ((py - v.y) * k) / v.k }
}

/** What the controls show: whether the floor is moved, and whether it can zoom further. */
export interface PanZoom {
  moved: boolean
  canZoomIn: boolean
  canZoomOut: boolean
  /** A drag or a pinch is going on. */
  active: boolean
  zoomIn: () => void
  zoomOut: () => void
  /** Back to the whole office, as it was. */
  fit: () => void
}

/** Safari's pinch on a trackpad, which other browsers send as a wheel with Ctrl. */
interface GestureEvent extends UIEvent {
  scale: number
  clientX: number
  clientY: number
}

export function usePanZoom(viewport: RefObject<HTMLElement | null>, stage: RefObject<HTMLElement | null>): PanZoom {
  const view = useRef<View>(kept)
  const [shown, setShown] = useState({ moved: !atRest(kept), k: kept.k, active: false })

  const apply = useCallback(
    (v: View, ease = false) => {
      const frame = viewport.current
      const st = stage.current
      if (!frame || !st) return
      v = clamp(v, fitOf(frame, st))
      view.current = kept = v
      st.classList.toggle('is-easing', ease)
      st.style.transform = atRest(v) ? '' : `translate(${v.x}px, ${v.y}px) scale(${v.k})`
      // Render again only when what the buttons show changes.
      setShown((s) => {
        const moved = !atRest(v)
        return s.moved === moved && (s.k <= MIN) === (v.k <= MIN) && (s.k >= MAX) === (v.k >= MAX) ? s : { ...s, moved, k: v.k }
      })
    },
    [viewport, stage],
  )

  // The floor shows as it was left, and stays in its frame as the window changes.
  useLayoutEffect(() => {
    apply(view.current)
    const frame = viewport.current
    if (!frame) return
    const ro = new ResizeObserver(() => apply(view.current))
    ro.observe(frame)
    if (stage.current) ro.observe(stage.current)
    return () => ro.disconnect()
  }, [apply, viewport, stage])

  useEffect(() => {
    const frame = viewport.current
    if (!frame) return
    // A point of the page, from where the floor rests: what the transform moves and scales about.
    const local = (x: number, y: number) => {
      const r = frame.getBoundingClientRect()
      const f = stage.current ? fitOf(frame, stage.current) : null
      return [x - r.left - (f?.left ?? 0), y - r.top - (f?.top ?? 0)] as const
    }
    const setActive = (active: boolean) => setShown((s) => (s.active === active ? s : { ...s, active }))

    // The wheel: with ⌘ or Ctrl (and a trackpad's pinch), it zooms where it points; else it pans the floor, which fills the page.
    const wheel = (e: WheelEvent) => {
      const unit = e.deltaMode === 1 ? 16 : e.deltaMode === 2 ? frame.clientHeight : 1
      if (e.ctrlKey || e.metaKey) {
        e.preventDefault()
        // A trackpad's pinch moves a few pixels at a time; a wheel's notch, a hundred.
        const dy = Math.max(-30, Math.min(30, e.deltaY * unit))
        apply(zoomAt(view.current, view.current.k * Math.exp(-dy * 0.01), ...local(e.clientX, e.clientY)))
      } else {
        e.preventDefault()
        apply({ ...view.current, x: view.current.x - e.deltaX * unit, y: view.current.y - e.deltaY * unit })
      }
    }

    // Safari's pinch: its scale counts from where the gesture started.
    let gesture: View | null = null
    const gestureStart = (e: Event) => {
      if (pointers.size > 0) return
      e.preventDefault()
      gesture = view.current
    }
    const gestureChange = (e: Event) => {
      if (!gesture || pointers.size > 0) return
      e.preventDefault()
      const g = e as GestureEvent
      apply(zoomAt(gesture, gesture.k * g.scale, ...local(g.clientX, g.clientY)))
    }
    const gestureEnd = () => {
      gesture = null
    }

    // Pointers: one drags the floor, two pinch it. A press that doesn't move is a click, as before.
    const pointers = new Map<number, { x: number; y: number }>()
    let drag: { x: number; y: number; from: View; moving: boolean } | null = null
    let pinch: { d: number; mx: number; my: number; from: View } | null = null
    const startPinch = () => {
      const [a, b] = [...pointers.values()]
      const [mx, my] = local((a.x + b.x) / 2, (a.y + b.y) / 2)
      pinch = { d: Math.hypot(a.x - b.x, a.y - b.y) || 1, mx, my, from: view.current }
    }
    const down = (e: PointerEvent) => {
      if ((e.pointerType === 'mouse' && e.button !== 0) || (e.target as Element).closest('.iso-controls, .iso-mute')) return
      pointers.set(e.pointerId, { x: e.clientX, y: e.clientY })
      if (pointers.size === 1) {
        drag = { x: e.clientX, y: e.clientY, from: view.current, moving: false }
      } else if (pointers.size === 2) {
        drag = null
        startPinch()
        frame.setPointerCapture(e.pointerId)
        setActive(true)
      }
    }
    const move = (e: PointerEvent) => {
      const p = pointers.get(e.pointerId)
      if (!p) return
      p.x = e.clientX
      p.y = e.clientY
      if (pinch && pointers.size >= 2) {
        const [a, b] = [...pointers.values()]
        const [mx, my] = local((a.x + b.x) / 2, (a.y + b.y) / 2)
        const zoomed = zoomAt(pinch.from, (pinch.from.k * Math.hypot(a.x - b.x, a.y - b.y)) / pinch.d, pinch.mx, pinch.my)
        apply({ ...zoomed, x: zoomed.x + mx - pinch.mx, y: zoomed.y + my - pinch.my })
        return
      }
      if (!drag) return
      const [dx, dy] = [e.clientX - drag.x, e.clientY - drag.y]
      if (!drag.moving) {
        if (Math.hypot(dx, dy) < SLOP) return
        drag.moving = true
        frame.setPointerCapture(e.pointerId)
        setActive(true)
      }
      apply({ ...drag.from, x: drag.from.x + dx, y: drag.from.y + dy })
    }
    const up = (e: PointerEvent) => {
      if (!pointers.delete(e.pointerId)) return
      const dragged = drag?.moving || pinch !== null
      if (pointers.size === 1 && pinch) {
        // One finger left of a pinch goes on dragging from where it is.
        const [p] = [...pointers.values()]
        drag = { x: p.x, y: p.y, from: view.current, moving: true }
        pinch = null
        return
      }
      if (pointers.size > 0) return
      drag = null
      pinch = null
      setActive(false)
      if (dragged && e.type === 'pointerup') {
        // The click that ends a drag clicks nothing.
        const swallow = (c: MouseEvent) => {
          c.stopPropagation()
          c.preventDefault()
        }
        frame.addEventListener('click', swallow, { capture: true, once: true })
        window.setTimeout(() => frame.removeEventListener('click', swallow, { capture: true }), 0)
      }
    }

    frame.addEventListener('wheel', wheel, { passive: false })
    frame.addEventListener('gesturestart', gestureStart)
    frame.addEventListener('gesturechange', gestureChange)
    frame.addEventListener('gestureend', gestureEnd)
    frame.addEventListener('pointerdown', down)
    frame.addEventListener('pointermove', move)
    frame.addEventListener('pointerup', up)
    frame.addEventListener('pointercancel', up)
    return () => {
      frame.removeEventListener('wheel', wheel)
      frame.removeEventListener('gesturestart', gestureStart)
      frame.removeEventListener('gesturechange', gestureChange)
      frame.removeEventListener('gestureend', gestureEnd)
      frame.removeEventListener('pointerdown', down)
      frame.removeEventListener('pointermove', move)
      frame.removeEventListener('pointerup', up)
      frame.removeEventListener('pointercancel', up)
    }
  }, [apply, viewport, stage])

  /** Zooms by factor about the middle of where the floor rests. */
  const zoomBy = (factor: number) => {
    const frame = viewport.current
    const st = stage.current
    if (frame && st) {
      const f = fitOf(frame, st)
      apply(zoomAt(view.current, view.current.k * factor, f.sw / 2, f.sh / 2), true)
    }
  }
  return {
    moved: shown.moved,
    canZoomIn: shown.k < MAX - 0.001,
    canZoomOut: shown.k > MIN + 0.001,
    active: shown.active,
    zoomIn: () => zoomBy(STEP),
    zoomOut: () => zoomBy(1 / STEP),
    fit: () => apply(REST, true),
  }
}
