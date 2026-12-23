import { useState } from 'react'
import { api } from './api'
import { CheckIcon, RefreshIcon } from './icons'
import { Dialog, errorText } from './ui'

// How long Swarble has to come back before the dialog says it hasn't, and
// how often it asks.
const BACK_WITHIN_MS = 60000
const ASK_EVERY_MS = 700

const sleep = (ms: number) => new Promise((done) => setTimeout(done, ms))

// RestartButton restarts Swarble, once confirmed in a dialog. onBack is
// called once it is back.
export function RestartButton({ onBack, label = 'Restart Swarble', className = 'ghost small-btn' }: { onBack: () => void; label?: string; className?: string }) {
  const [open, setOpen] = useState(false)
  return (
    <>
      <button type="button" className={className} onClick={() => setOpen(true)}>
        <RefreshIcon size={14} /> {label}
      </button>
      {open && <RestartDialog onClose={() => setOpen(false)} onBack={onBack} />}
    </>
  )
}

// RestartDialog asks before restarting Swarble, restarts it, and waits until
// it answers again as a new process: GET /api/state then says another boot.
function RestartDialog({ onClose, onBack }: { onClose: () => void; onBack: () => void }) {
  const [phase, setPhase] = useState<'ask' | 'restarting' | 'back'>('ask')
  const [error, setError] = useState('')

  async function restart() {
    setPhase('restarting')
    setError('')
    let boot: number
    try {
      boot = (await api.restart()).boot
    } catch (err) {
      setError(errorText(err))
      setPhase('ask')
      return
    }
    for (const deadline = Date.now() + BACK_WITHIN_MS; Date.now() < deadline; ) {
      await sleep(ASK_EVERY_MS)
      const state = await api.state().catch(() => null) // not back yet
      if (state && state.boot !== boot) {
        setPhase('back')
        onBack()
        return
      }
    }
    setError('Swarble hasn’t come back within a minute. Its log says why: swarble logs, or docker compose logs in Docker.')
  }

  return (
    <Dialog
      title={phase === 'back' ? 'Swarble is back' : 'Restart Swarble?'}
      onClose={onClose}
      footer={
        phase === 'back' ? (
          <button className="primary" onClick={onClose} data-autofocus>
            Done
          </button>
        ) : (
          <>
            <button className="ghost" onClick={onClose}>
              {phase === 'restarting' ? 'Close' : 'Cancel'}
            </button>
            <button className="primary" onClick={restart} disabled={phase === 'restarting'}>
              {phase === 'restarting' ? 'Restarting…' : 'Restart'}
            </button>
          </>
        )
      }
    >
      {phase === 'back' ? (
        <p className="banner ok">
          <CheckIcon />
          <span>It restarted, and found the runners again.</span>
        </p>
      ) : (
        <p>
          It stops and starts again in a few seconds, finding newly installed runners and reading its settings again. Runs going
          now stop; queued ones start once it is back.
        </p>
      )}
      {error && <p className="form-error">{error}</p>}
    </Dialog>
  )
}
