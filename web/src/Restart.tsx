import { useState } from 'react'
import { api } from './api'
import { t } from './i18n'
import { CheckIcon, RefreshIcon } from './icons'
import { Dialog, errorText } from './ui'

// How long Swarble has to come back before the dialog says it hasn't, and
// how often it asks.
const BACK_WITHIN_MS = 60000
const ASK_EVERY_MS = 700

const sleep = (ms: number) => new Promise((done) => setTimeout(done, ms))

// RestartButton restarts Swarble, once confirmed in a dialog. onBack is
// called once it is back.
export function RestartButton({ onBack, label, className = 'ghost small-btn' }: { onBack: () => void; label?: string; className?: string }) {
  const [open, setOpen] = useState(false)
  return (
    <>
      <button type="button" className={className} onClick={() => setOpen(true)}>
        <RefreshIcon size={14} /> {label ?? t.restart.button}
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
    setError(t.restart.notBack('swarble logs', 'docker compose logs')) // i18n-ignore: commands
  }

  return (
    <Dialog
      title={phase === 'back' ? t.restart.back : t.restart.ask}
      onClose={onClose}
      footer={
        phase === 'back' ? (
          <button className="primary" onClick={onClose} data-autofocus>
            {t.common.done}
          </button>
        ) : (
          <>
            <button className="ghost" onClick={onClose}>
              {phase === 'restarting' ? t.common.close : t.common.cancel}
            </button>
            <button className="primary" onClick={restart} disabled={phase === 'restarting'}>
              {phase === 'restarting' ? t.restart.restarting : t.restart.restart}
            </button>
          </>
        )
      }
    >
      {phase === 'back' ? (
        <p className="banner ok">
          <CheckIcon />
          <span>{t.restart.backAbout}</span>
        </p>
      ) : (
        <p>{t.restart.about}</p>
      )}
      {error && <p className="form-error">{error}</p>}
    </Dialog>
  )
}
