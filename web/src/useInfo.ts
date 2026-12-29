import { useCallback, useEffect, useRef, useState } from 'react'
import { api, type Info } from './api'

// useInfo is what an agent can run on and do (GET /api/info), and what
// reads it again: fresh, it checks the runners again first. A runner not
// checked lately is checked in the background, and says checking: it asks
// again until none does. An answer to an older question never replaces a
// newer one.
export function useInfo() {
  const [info, setInfo] = useState<Info | null>(null)
  const ask = useRef({ asked: 0, shown: 0, timer: 0 })
  const reload = useCallback((fresh = false) => {
    const load = (fresh: boolean): Promise<void> => {
      const a = ask.current
      const n = ++a.asked
      return api.info(fresh).then(
        (i) => {
          if (n < a.shown) return
          a.shown = n
          setInfo(i)
          window.clearTimeout(a.timer)
          if (i.runners.some((r) => r.checking)) a.timer = window.setTimeout(() => load(false), 700)
        },
        () => {},
      )
    }
    return load(fresh)
  }, [])
  useEffect(() => () => window.clearTimeout(ask.current.timer), [])
  return [info, reload] as const
}
