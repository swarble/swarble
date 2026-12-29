import { useEffect, useState } from 'react'
import { api, type MacAppStatus, type UpdateStatus } from './api'
import { ago } from './format'
import { t } from './i18n'
import { AlertIcon, CheckIcon, ExternalIcon, RefreshIcon } from './icons'
import { CopyField, Dialog, errorText, PageHead, Switch } from './ui'

// How long Swarble has to come back with its new version before the dialog
// says it hasn't, and how often it asks.
const BACK_WITHIN_MS = 120000
const ASK_EVERY_MS = 1000

const sleep = (ms: number) => new Promise((done) => setTimeout(done, ms))

// Updates is Settings → Updates, for admins: the version of Swarble that
// runs, whether a newer release is out, and a button that installs it and
// restarts, where Swarble can replace its own program. Where it can't (in
// Docker, a development build, or a program it may not write), it says the
// command that does it. On a Mac whose app runs Swarble, a second card says
// whether Swarble for Mac is the one that goes with this Swarble (MacAppCard).
export function Updates({ onStatus }: { onStatus: (s: UpdateStatus) => void }) {
  const [status, setStatus] = useState<UpdateStatus | null>(null)
  const [checking, setChecking] = useState(false)
  const [installing, setInstalling] = useState(false)
  const [error, setError] = useState('')

  const show = (s: UpdateStatus) => {
    setStatus(s)
    onStatus(s)
  }
  useEffect(() => {
    api.update().then(show, (e) => setError(errorText(e)))
  }, []) // eslint-disable-line react-hooks/exhaustive-deps

  async function check() {
    setChecking(true)
    setError('')
    try {
      show(await api.update(true))
    } catch (e) {
      setError(errorText(e))
    }
    setChecking(false)
  }

  async function toggle(on: boolean) {
    setError('')
    try {
      show(await api.setUpdateCheck(on))
    } catch (e) {
      setError(errorText(e))
    }
  }

  return (
    <section className="settings-section">
      <PageHead title={t.updates.title}>{t.updates.about}</PageHead>
      {status && (
        <div className="card form update-card">
          <div className="update-head">
            <div>
              <span className="muted small">{t.updates.thisSwarble}</span>
              <h2 className="update-version">{status.current}</h2>
            </div>
            {status.available ? (
              <span className="badge update-new">{t.updates.isOut(status.latest ?? '')}</span>
            ) : status.latest && status.latest === status.base ? (
              <span className="badge update-latest">{t.updates.upToDate}</span>
            ) : null}
          </div>

          <UpdateLine status={status} />

          {status.available && status.can_install && (
            <div className="form-actions">
              <button type="button" className="primary" onClick={() => setInstalling(true)}>
                {t.updates.updateToButton(status.latest ?? '')}
              </button>
            </div>
          )}
          {!status.can_install && status.how_to && (status.available || !status.base) && (
            <div className="update-howto">
              <p className="small">{status.how_to}</p>
              {status.command && <CopyField value={status.command} label={t.updates.command} />}
            </div>
          )}

          <div className="update-foot">
            <span className="muted small">
              {status.checked_at ? t.updates.checked(ago(Date.parse(status.checked_at))) : t.updates.notChecked}
            </span>
            <button type="button" className="ghost small-btn" onClick={check} disabled={checking}>
              <RefreshIcon size={14} /> {checking ? t.common.checking : t.updates.checkNow}
            </button>
          </div>
        </div>
      )}
      {error && <p className="form-error">{error}</p>}

      {status?.app && <MacAppCard app={status.app} />}

      {status && (
        <div className="card form">
          <Switch checked={status.check} onChange={toggle} label={t.updates.checkDaily} />
          <p className="muted small">{t.updates.checkDailyAbout}</p>
        </div>
      )}

      {installing && status && <InstallDialog status={status} onClose={() => setInstalling(false)} />}
    </section>
  )
}

/** What the check found, in a sentence, with a link to what changed. */
function UpdateLine({ status }: { status: UpdateStatus }) {
  if (status.no_release) return <p className="muted small">{t.updates.noRelease}</p>
  if (status.error && !status.latest) {
    return (
      <p className="banner err">
        <AlertIcon />
        <span>{t.updates.checkFailed(status.error)}</span>
      </p>
    )
  }
  if (!status.latest) return <p className="muted small">{t.updates.notCheckedYet}</p>
  const notes = status.notes && (
    <a href={status.notes} target="_blank" rel="noreferrer">
      {t.updates.whatsNew} <ExternalIcon size={12} />
    </a>
  )
  // A build from the code after a release says which.
  const built = !status.release && status.base ? <>{t.updates.builtAfter(status.base, status.ahead ?? 0)} </> : null
  if (status.available) {
    return (
      <p className="banner info">
        <span>
          {built}
          {t.updates.swarbleIsOut(<strong>{status.latest}</strong>)} {notes}
        </span>
      </p>
    )
  }
  return (
    <p className="muted small">
      {built}
      {status.release && status.current === status.latest ? t.updates.isLatest : t.updates.latestIs(status.latest)} {notes}
    </p>
  )
}

// InstallDialog asks before installing the latest release, installs it,
// waits until Swarble is back as a new process with it, and then loads the
// page again, for the new version's web UI.
function InstallDialog({ status, onClose }: { status: UpdateStatus; onClose: () => void }) {
  const [phase, setPhase] = useState<'ask' | 'installing' | 'restarting' | 'back'>('ask')
  const [error, setError] = useState('')

  async function install() {
    setPhase('installing')
    setError('')
    let answer: Awaited<ReturnType<typeof api.installUpdate>>
    try {
      answer = await api.installUpdate()
    } catch (e) {
      setError(errorText(e))
      setPhase('ask')
      return
    }
    if (!answer.restart) {
      setError(t.updates.install.inPlace(answer.to))
      setPhase('ask')
      return
    }
    setPhase('restarting')
    for (const deadline = Date.now() + BACK_WITHIN_MS; Date.now() < deadline; ) {
      await sleep(ASK_EVERY_MS)
      const state = await api.state().catch(() => null) // not back yet
      if (state && state.boot !== answer.boot) {
        setPhase('back')
        return
      }
    }
    setError(t.updates.install.notBack)
  }

  const busy = phase === 'installing' || phase === 'restarting'
  return (
    <Dialog
      title={phase === 'back' ? t.updates.install.backTitle(status.latest ?? '') : t.updates.install.title(status.latest ?? '')}
      onClose={busy ? () => {} : onClose}
      footer={
        phase === 'back' ? (
          <button className="primary" onClick={() => window.location.reload()} data-autofocus>
            {t.updates.install.load}
          </button>
        ) : (
          <>
            <button className="ghost" onClick={onClose} disabled={busy}>
              {t.common.cancel}
            </button>
            <button className="primary" onClick={install} disabled={busy}>
              {phase === 'installing'
                ? t.updates.install.downloading
                : phase === 'restarting'
                  ? t.updates.install.restarting
                  : t.updates.install.button(status.latest ?? '')}
            </button>
          </>
        )
      }
    >
      {phase === 'back' ? (
        <p className="banner ok">
          <CheckIcon />
          <span>{t.updates.install.back}</span>
        </p>
      ) : (
        <>
          <p>{t.updates.install.about(status.latest ?? '', status.current)}</p>
          <p className="muted small">{t.updates.install.keeps}</p>
        </>
      )}
      {error && <p className="form-error">{error}</p>}
    </Dialog>
  )
}

// MacAppCard is Swarble for Mac on the Updates page: the app's version, and
// whether the one that goes with this Swarble is newer. A release of Swarble
// brings a new app only when the app changed; its version is that release's.
// Swarble puts it in place itself where the app's folder takes files, and
// otherwise links to its disk image.
function MacAppCard({ app }: { app: MacAppStatus }) {
  const [installing, setInstalling] = useState(false)
  const notes = (
    <a href={app.notes} target="_blank" rel="noreferrer">
      {t.updates.whatsNew} <ExternalIcon size={12} />
    </a>
  )
  return (
    <div className="card form update-card">
      <div className="update-head">
        <div>
          <span className="muted small">{t.updates.app.title}</span>
          <h2 className="update-version">{app.version}</h2>
        </div>
        {!app.release ? (
          <span className="badge">{t.updates.app.devBuild}</span>
        ) : app.available ? (
          <span className="badge update-new">{t.updates.isOut(app.latest)}</span>
        ) : (
          <span className="badge update-latest">{t.updates.upToDate}</span>
        )}
      </div>

      {!app.release ? (
        <p className="muted small">{t.updates.app.dev}</p>
      ) : app.available ? (
        <p className="banner info">
          <span>
            {t.updates.app.isOut(<strong>{app.latest}</strong>)} {notes}
          </span>
        </p>
      ) : (
        <p className="muted small">{t.updates.app.current}</p>
      )}

      {app.available && app.can_install && (
        <div className="form-actions">
          <button type="button" className="primary" onClick={() => setInstalling(true)}>
            {t.updates.app.updateButton(app.latest)}
          </button>
        </div>
      )}
      {app.available && !app.can_install && (
        <div className="update-howto">
          {app.how_to && <p className="small">{app.how_to}</p>}
          {app.download && (
            <div className="form-actions">
              <a className="primary" href={app.download}>
                {t.updates.app.download(app.latest)}
              </a>
            </div>
          )}
        </div>
      )}

      {installing && <MacAppDialog app={app} onClose={() => setInstalling(false)} />}
    </div>
  )
}

// MacAppDialog asks before putting the new app in place, and says when it
// is. In the app's own window, the page goes as the app quits to open again.
function MacAppDialog({ app, onClose }: { app: MacAppStatus; onClose: () => void }) {
  const [phase, setPhase] = useState<'ask' | 'installing' | 'done'>('ask')
  const [done, setDone] = useState('')
  const [error, setError] = useState('')

  async function install() {
    setPhase('installing')
    setError('')
    try {
      const answer = await api.installAppUpdate()
      setDone(answer.running ? t.updates.app.install.reopens(answer.to) : t.updates.app.install.inPlace(answer.to))
      setPhase('done')
    } catch (e) {
      setError(errorText(e))
      setPhase('ask')
    }
  }

  const busy = phase === 'installing'
  return (
    <Dialog
      title={t.updates.app.install.title(app.latest)}
      onClose={busy ? () => {} : phase === 'done' ? () => window.location.reload() : onClose}
      footer={
        phase === 'done' ? (
          <button className="primary" onClick={() => window.location.reload()} data-autofocus>
            {t.common.close}
          </button>
        ) : (
          <>
            <button className="ghost" onClick={onClose} disabled={busy}>
              {t.common.cancel}
            </button>
            <button className="primary" onClick={install} disabled={busy}>
              {busy ? t.updates.app.install.downloading : t.updates.app.install.button(app.latest)}
            </button>
          </>
        )
      }
    >
      {phase === 'done' ? (
        <p className="banner ok">
          <CheckIcon />
          <span>{done}</span>
        </p>
      ) : (
        <>
          <p>{t.updates.app.install.about(app.latest, app.version)}</p>
          <p className="muted small">{t.updates.app.install.keeps}</p>
        </>
      )}
      {error && <p className="form-error">{error}</p>}
    </Dialog>
  )
}
