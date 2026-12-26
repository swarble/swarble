import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { api, ApiError, type Info, type Provider, type RunnerInfo, type RunnerInstall, type RunnerSignIn } from './api'
import { ago } from './format'
import { t } from './i18n'
import { AlertIcon, CheckIcon, PlusIcon, RefreshIcon, ServerIcon } from './icons'
import { Dialog, errorText, PageHead, Switch } from './ui'

// What the page says of each AI provider: what it is, the color of its
// tile, and where an admin makes a key.
const about = (): Record<string, { text: string; tone: string; keyURL?: string; keyWhere?: string }> => ({
  anthropic: {
    text: t.providers.about.anthropic,
    tone: 'amber',
    keyURL: 'https://console.anthropic.com/settings/keys',
    keyWhere: t.providers.keyWhere.anthropic,
  },
  openai: {
    text: t.providers.about.openai,
    tone: 'green',
    keyURL: 'https://platform.openai.com/api-keys',
    keyWhere: t.providers.keyWhere.openai,
  },
  google: {
    text: t.providers.about.google,
    tone: 'blue',
    keyURL: 'https://aistudio.google.com/apikey',
    keyWhere: t.providers.keyWhere.google,
  },
  ollama: { text: t.providers.about.ollama, tone: 'slate' },
})

// What the page says of each runner: what it is, and where to read more.
const runnerAbout = (): Record<string, { text: string; url: string; site: string }> => ({
  claude: { text: t.providers.runnerAbout.claude, url: 'https://claude.com/claude-code', site: 'claude.com' },
  opencode: {
    text: t.providers.runnerAbout.opencode,
    url: 'https://opencode.ai',
    site: 'opencode.ai',
  },
  codex: { text: t.providers.runnerAbout.codex, url: 'https://developers.openai.com/codex', site: 'openai.com' },
})

// signInCommand signs runner id in to its providers by itself. Codex signs
// in in a browser; on a server or in Docker, which have none, with a code.
function signInCommand(info: Info, id: string) {
  switch (id) {
    case 'claude':
      return 'claude auth login' // i18n-ignore: commands
    case 'opencode':
      return 'opencode auth login' // i18n-ignore
    case 'codex':
      return info.docker || info.agent_user ? 'codex login --device-auth' : 'codex login' // i18n-ignore
  }
  return ''
}

// signInText says what a runner's own sign-in is.
const signInText = (): Record<string, string> => ({
  claude: t.providers.signInWith.claude,
  opencode: t.providers.signInWith.opencode,
  codex: t.providers.signInWith.codex,
})

// asAgentUser is command as it runs as the user that runs agents: in Docker,
// in Swarble's container; on a server set up by install.sh, as its agent
// user; else as whoever runs Swarble, in a terminal.
function asAgentUser(info: Info, command: string) {
  if (info.docker) return `docker compose exec swarble ${command}` // i18n-ignore: commands
  if (info.agent_user) return `sudo -u ${info.agent_user} -H ${command}` // i18n-ignore
  return command
}

// installCommand installs runner r in a terminal, as the user that runs
// agents: in Docker, into Swarble's volume. It is what Install runs.
function installCommand(info: Info, r: RunnerInfo) {
  const url = r.install_script
  if (info.docker) return `docker compose exec swarble sh -c 'curl -fsSL ${url} | ${r.install_shell}'` // i18n-ignore: commands
  return `curl -fsSL ${url} | ${info.agent_user ? `sudo -u ${info.agent_user} -H ` : ''}${r.install_shell}` // i18n-ignore
}

const Tile = ({ p }: { p: { id: string; name: string } }) => <span className={`tile tone-${about()[p.id]?.tone ?? 'slate'}`}>{p.name[0]}</span>

// Providers is the admins' section of AI: the company's API keys, each to
// check, change or remove, and adding another, in a few steps; then the
// runners on this computer, how each stands and what it thinks with.
// onChanged tells the office that what agents can run on changed (fresh:
// check the runners again).
export function Providers({ info, onChanged, hasAgents }: { info: Info | null; onChanged: (fresh?: boolean) => void; hasAgents: boolean }) {
  const [providers, setProviders] = useState<Provider[]>([])
  // The dialog open: adding a provider, or changing one (its ID).
  const [adding, setAdding] = useState<string | null>(null)
  const [checking, setChecking] = useState(false)
  const [error, setError] = useState('')
  // The install of a runner going on, or the last: one at a time.
  const [install, setInstall] = useState<RunnerInstall | null>(null)
  // The sign-in of a runner going on, or the last: one at a time too.
  const [signIn, setSignIn] = useState<RunnerSignIn | null>(null)

  const load = useCallback(() => api.providers().then(setProviders, (e: Error) => setError(e.message)), [])
  useEffect(() => {
    load()
    api.runnerInstall().then(setInstall, () => {})
    api.runnerSignIn().then(setSignIn, () => {})
  }, [load])
  // While a runner installs, ask how it goes each second; once it is done,
  // check the runners again, which finds it.
  useEffect(() => {
    if (!install?.running) return
    const timer = setTimeout(async () => {
      const next = await api.runnerInstall().catch(() => install)
      setInstall(next)
      if (next && !next.running) onChanged(true)
    }, 1000)
    return () => clearTimeout(timer)
  }, [install, onChanged])
  async function startInstall(id: string) {
    setInstall(await api.installRunner(id))
  }
  // While a runner signs in, ask how it goes each second, as the person
  // signs in on its page; once it is done, check the runners again.
  useEffect(() => {
    if (!signIn?.running) return
    const timer = setTimeout(async () => {
      const next = await api.runnerSignIn().catch(() => signIn)
      setSignIn(next)
      if (!next?.running) onChanged(true)
    }, 1000)
    return () => clearTimeout(timer)
  }, [signIn, onChanged])
  const signInActions: SignInActions = {
    start: async (id) => setSignIn(await api.signInRunner(id)),
    paste: async (id, code) => setSignIn(await api.pasteSignInCode(id, code)),
    cancel: async (id) => {
      await api.cancelSignIn(id).catch(() => {})
      setSignIn(null)
    },
  }

  const changed = () => {
    load()
    onChanged()
  }
  async function checkAgain() {
    setChecking(true)
    await Promise.resolve(onChanged(true))
    setTimeout(() => setChecking(false), 600)
  }
  const added = providers.filter((p) => p.added)
  const answering = (id: string) => !!info?.providers.find((p) => p.id === id)?.ready
  // Who uses a provider: the runners that work with it.
  const usedBy = (id: string) => t.providers.or(info?.runners.filter((r) => r.providers.includes(id)).map((r) => r.name) ?? [])
  const anyReady = info?.runners.some((r) => Object.values(r.ready).some(Boolean))

  return (
    <section className="settings-section">
      <PageHead
        title={t.providers.page.title}
        actions={
          <button className="primary" onClick={() => setAdding('')}>
            <PlusIcon /> {t.providers.page.addKey}
          </button>
        }
      >
        {t.providers.page.about}
      </PageHead>
      {anyReady && !hasAgents && (
        <p className="banner ok">
          <CheckIcon />
          <span>{t.providers.page.next(<a href="#/new">{t.providers.page.firstAgentLink}</a>)}</span>
        </p>
      )}
      {error && <p className="form-error">{error}</p>}

      <h2 className="section-label">{t.providers.page.keys}</h2>
      {added.length === 0 ? (
        <div className="empty-note">
          <p>{t.providers.page.noKeys}</p>
          <button className="primary" onClick={() => setAdding('')}>
            <PlusIcon /> {t.providers.page.addKey}
          </button>
        </div>
      ) : (
        <div className="rows">
          {added.map((p) => (
            <AddedProvider
              key={p.id}
              provider={p}
              answering={answering(p.id)}
              usedBy={usedBy(p.id)}
              onChange={() => setAdding(p.id)}
              onRemoved={changed}
            />
          ))}
        </div>
      )}
      <p className="muted small">{t.providers.page.keysNote}</p>

      <div className="section-head">
        <h2 className="section-label">{t.providers.page.runners}</h2>
        <button className="ghost small-btn" onClick={checkAgain} disabled={checking}>
          <RefreshIcon size={14} /> {checking ? t.common.checking : t.providers.page.checkAgain}
        </button>
      </div>
      <div className="rows">
        {info?.runners.map((r) => (
          <RunnerRow
            key={r.id}
            runner={r}
            info={info}
            onChanged={(fresh) => onChanged(fresh)}
            install={install}
            onInstall={startInstall}
            signIn={signIn}
            signInActions={signInActions}
          />
        ))}
      </div>
      <p className="muted small">{t.providers.page.runnersNote}</p>

      {adding !== null && (
        <AddProvider
          providers={providers}
          start={adding || undefined}
          answering={answering}
          usedBy={usedBy}
          hasAgents={hasAgents}
          onSaved={changed}
          onClose={() => setAdding(null)}
        />
      )}
    </section>
  )
}

// readyText says what a runner thinks with, for each of its providers.
const readyText = () => ({
  key: t.providers.runner.byKey,
  'sign-in': t.providers.runner.bySignIn,
  local: t.providers.runner.byLocal,
  '': t.providers.runner.byNothing,
})

// RunnerRow is a runner on this computer: what it is, whether it is
// installed, what it is signed in to, and what it thinks with for each
// provider it runs; and a switch that turns it on or off, once it is
// installed. One that isn't installed has a button that installs it, and
// one that isn't signed in a button that signs it in, each with the command
// that does so in a terminal. onChanged tells the page it changed (fresh:
// check the runners again); install is the install of a runner going on,
// or the last, which onInstall starts; signIn, the sign-in of a runner
// going on, or the last, which signInActions start, go on with, and cancel.
function RunnerRow({
  runner: r,
  info,
  onChanged,
  install,
  onInstall,
  signIn,
  signInActions,
}: {
  runner: RunnerInfo
  info: Info
  onChanged: (fresh?: boolean) => void
  install: RunnerInstall | null
  onInstall: (id: string) => Promise<void>
  signIn: RunnerSignIn | null
  signInActions: SignInActions
}) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const name = (id: string) => info.providers.find((p) => p.id === id)?.name ?? id
  const ready = r.providers.filter((id) => r.ready[id])
  const about = runnerAbout()[r.id]
  const status = !r.path
    ? { tone: 'queued', text: t.providers.runner.notInstalled }
    : !r.enabled
      ? { tone: '', text: t.providers.runner.turnedOff }
      : ready.length
        ? { tone: 'done', text: t.providers.runner.ready }
        : { tone: 'queued', text: t.providers.runner.needsSignIn }
  async function toggle(on: boolean) {
    setBusy(true)
    setError('')
    try {
      await api.setRunner(r.id, on)
      onChanged()
    } catch (err) {
      setError(errorText(err))
    }
    setBusy(false)
  }
  const [signingOut, setSigningOut] = useState(false)
  // signOut signs r out of what it is signed in to by itself, once the
  // person agrees, saying what its agents think with after.
  async function signOut() {
    const account = r.account || r.signed_in.map(name).join(', ')
    const lost = r.providers.filter((id) => r.ready[id] === 'sign-in').map(name)
    const said = [
      t.providers.signOut.confirm(r.name, account),
      lost.length ? t.providers.signOut.thenNothing(lost) : t.providers.signOut.thenKeys,
    ]
    if (!info.docker && !info.agent_user) said.push(t.providers.signOut.sameUser(r.name))
    if (!confirm(said.join('\n\n'))) return
    setBusy(true)
    setSigningOut(true)
    setError('')
    try {
      await api.signOutRunner(r.id)
    } catch (err) {
      setError(errorText(err))
    }
    await Promise.resolve(onChanged(true))
    setSigningOut(false)
    setBusy(false)
  }
  return (
    <div className={`row runner-row${r.path && !r.enabled ? ' is-off' : ''}`}>
      <span className={`tile tone-${r.enabled && r.path ? (ready.length ? 'green' : 'amber') : 'slate'}`}>
        <ServerIcon size={18} />
      </span>
      <div className="row-text">
        <strong>
          {r.name}
          {r.version && <span className="muted small"> {r.version}</span>}
        </strong>
        {about && (
          <p className="runner-about">
            {about.text}{' '}
            <a href={about.url} target="_blank" rel="noreferrer">
              {about.site} ↗
            </a>
          </p>
        )}
        {r.in_image && <p className="muted small">{t.providers.runner.inImage}</p>}
        {r.path ? (
          <>
            {r.signed_in.length > 0 && !(signIn?.running && signIn.runner === r.id) ? (
              <div className="runner-signed-in">
                <p>
                  {r.account ? t.providers.runner.signedInAs(<strong>{r.account}</strong>) : t.providers.runner.signedInTo(r.signed_in.map(name))}
                </p>
                {r.sign_in && (
                  <button className="ghost small-btn" onClick={signOut} disabled={busy}>
                    {signingOut ? t.providers.signOut.signingOut : t.providers.signOut.button}
                  </button>
                )}
              </div>
            ) : r.sign_in ? (
              <SignInRunner
                runner={r}
                info={info}
                signIn={signIn?.runner === r.id ? signIn : null}
                other={!!signIn?.running && signIn.runner !== r.id}
                actions={signInActions}
              />
            ) : (
              <p>
                {t.providers.runner.notSignedIn(
                  signInText()[r.id],
                  <code>{asAgentUser(info, signInCommand(info, r.id))}</code>,
                  <strong>{t.providers.page.checkAgain}</strong>,
                )}
              </p>
            )}
            <div className="chips ready-chips">
              {r.providers.map((id) => (
                <span
                  key={id}
                  className={`chip${r.ready[id] ? ' chip-on' : ''}`}
                  title={t.providers.runner.providerBy(name(id), readyText()[r.ready[id] ?? ''])}
                >
                  {r.ready[id] ? <CheckIcon size={12} /> : null}
                  {t.providers.runner.providerBy(name(id), readyText()[r.ready[id] ?? ''])}
                </span>
              ))}
            </div>
            {!r.enabled && <p>{t.providers.runner.off}</p>}
          </>
        ) : (
          <InstallRunner runner={r} info={info} install={install?.runner === r.id ? install : null} other={!!install?.running && install.runner !== r.id} onInstall={onInstall} />
        )}
        {error && <p className="form-error">{error}</p>}
      </div>
      <div className="runner-side">
        <span className={`badge ${status.tone}`}>{status.text}</span>
        <Switch
          checked={!!r.path && r.enabled}
          onChange={toggle}
          disabled={busy || !r.path}
          label={r.path ? t.providers.runner.switchOn(r.name) : t.providers.runner.switchNotInstalled(r.name)}
          hideLabel
        />
      </div>
    </div>
  )
}

// InstallRunner installs runner r, which isn't installed, with a click: its
// own installer runs on this computer, as the user that runs agents, and
// the lines it writes show as it goes. install is r's install going on, or
// its last; other says another runner installs now. The command that does
// the same in a terminal is under it.
function InstallRunner({
  runner: r,
  info,
  install,
  other,
  onInstall,
}: {
  runner: RunnerInfo
  info: Info
  install: RunnerInstall | null
  other: boolean
  onInstall: (id: string) => Promise<void>
}) {
  const [error, setError] = useState('')
  const running = !!install?.running
  async function start() {
    setError('')
    try {
      await onInstall(r.id)
    } catch (err) {
      setError(errorText(err))
    }
  }
  const failed = !running && install?.error ? install.error : error
  return (
    <div className="runner-install">
      <div className="runner-install-head">
        <button className="primary small-btn" onClick={start} disabled={running || other} title={other ? t.providers.runner.anotherInstalls : undefined}>
          {running ? t.providers.runner.installing : t.providers.runner.installButton(r.name)}
        </button>
        <span className="muted small">
          {running ? t.providers.runner.installingNote : info.docker ? t.providers.runner.installNoteDocker : t.providers.runner.installNote}
        </span>
      </div>
      {failed && <p className="form-error">{failed}</p>}
      {install && install.log.length > 0 && (running || install.error) && (
        <pre className="install-log" aria-live="polite">
          {install.log.slice(-8).join('\n')}
        </pre>
      )}
      <p className="muted small">
        {info.docker && r.image_setting
          ? t.providers.runner.orInImage(<code>{`${r.image_setting}=true docker compose up -d --build`}</code>) // i18n-ignore: commands
          : t.providers.runner.orInTerminal(<code>{installCommand(info, r)}</code>, <strong>{t.providers.page.checkAgain}</strong>)}
      </p>
    </div>
  )
}

// SignInActions start a runner's sign-in (by its ID), pass it the code its
// sign-in page showed, and cancel it.
type SignInActions = {
  start: (id: string) => Promise<void>
  paste: (id: string, code: string) => Promise<void>
  cancel: (id: string) => Promise<void>
}

// linkText is how the page shows url, a page to sign in on: its address, if
// it is short enough to read, and to type on another device.
function linkText(url: string) {
  try {
    const u = new URL(url)
    if (!u.search && u.host.length + u.pathname.length <= 48) return u.host + u.pathname
  } catch {
    // not an address: as a page
  }
  return t.providers.signIn.page
}

// SignInRunner signs runner r in to its plan with a click: its own sign-in
// runs on this computer, as the user that runs agents, and prints a page to
// sign in on, which the person opens in their own browser. There they enter
// the code the runner printed, or copy the code that page shows, to paste
// here. signIn is r's sign-in going on, or its last; other says another
// runner signs in now. The command that does the same in a terminal is
// under it.
function SignInRunner({
  runner: r,
  info,
  signIn,
  other,
  actions,
}: {
  runner: RunnerInfo
  info: Info
  signIn: RunnerSignIn | null
  other: boolean
  actions: SignInActions
}) {
  const [code, setCode] = useState('')
  const [error, setError] = useState('')
  const [sending, setSending] = useState(false)
  // A code went to the runner, which hasn't answered yet.
  const [sent, setSent] = useState(false)
  const answer = signIn?.answer ?? ''
  useEffect(() => {
    if (answer) setSent(false) // it answered
  }, [answer])
  const plan = r.sign_in?.plan ?? ''

  async function act(f: () => Promise<void>) {
    setError('')
    try {
      await f()
    } catch (err) {
      setError(errorText(err))
    }
  }
  async function paste(e: FormEvent) {
    e.preventDefault()
    setSending(true)
    await act(async () => {
      await actions.paste(r.id, code)
      setCode('')
      setSent(true)
    })
    setSending(false)
  }

  if (signIn?.running) {
    return (
      <div className="runner-install">
        {!signIn.url ? (
          <p className="muted small">{t.providers.signIn.starting}</p>
        ) : (
          <ol className="sign-in-steps">
            <li>
              {t.providers.signIn.open(
                <a href={signIn.url} target="_blank" rel="noreferrer">
                  {linkText(signIn.url)} ↗
                </a>,
                signIn.plan,
              )}
            </li>
            {signIn.paste ? (
              <li>
                {t.providers.signIn.pasteStep}
                <form className="sign-in-paste" onSubmit={paste}>
                  <input
                    value={code}
                    onChange={(e) => setCode(e.target.value)}
                    aria-label={t.providers.signIn.codeLabel}
                    autoComplete="off"
                    spellCheck={false}
                  />
                  <button className="primary small-btn" disabled={!code.trim() || sending || sent}>
                    {t.providers.signIn.send}
                  </button>
                </form>
                {sent ? (
                  <p className="muted small">{t.providers.signIn.checking}</p>
                ) : (
                  answer && <p className="form-error">{answer}</p>
                )}
              </li>
            ) : (
              signIn.code && (
                <li>
                  {t.providers.signIn.enterStep(<code className="sign-in-code">{signIn.code}</code>)}
                  <p className="muted small">{t.providers.signIn.waiting}</p>
                </li>
              )
            )}
          </ol>
        )}
        {!signIn.paste && r.sign_in?.provider === 'openai' && <p className="muted small">{t.providers.signIn.chatgptNote}</p>}
        <div className="runner-install-head">
          <button className="ghost small-btn" onClick={() => act(() => actions.cancel(r.id))}>
            {t.common.cancel}
          </button>
          {signIn.by && <span className="muted small">{t.providers.signIn.startedBy(signIn.by)}</span>}
        </div>
        {error && <p className="form-error">{error}</p>}
      </div>
    )
  }
  const failed = signIn?.error || error
  return (
    <div className="runner-install">
      <p>{t.providers.runner.notSignedInYet}</p>
      <div className="runner-install-head">
        <button
          className="primary small-btn"
          onClick={() => act(() => actions.start(r.id))}
          disabled={other}
          title={other ? t.providers.signIn.another : undefined}
        >
          {t.providers.signIn.button(plan)}
        </button>
        <span className="muted small">{t.providers.signIn.note(plan)}</span>
      </div>
      {failed && <p className="form-error">{failed}</p>}
      <p className="muted small">
        {t.providers.runner.orInTerminal(<code>{asAgentUser(info, signInCommand(info, r.id))}</code>, <strong>{t.providers.page.checkAgain}</strong>)}
      </p>
    </div>
  )
}

// AddedProvider is an added provider: how it is set up, a check that it
// works, and changing or removing it.
function AddedProvider({
  provider: p,
  answering,
  usedBy,
  onChange,
  onRemoved,
}: {
  provider: Provider
  answering: boolean
  usedBy: string
  onChange: () => void
  onRemoved: () => void
}) {
  const [check, setCheck] = useState<{ ok: boolean; text: string } | null>(null)
  const [checking, setChecking] = useState(false)

  async function run() {
    setChecking(true)
    try {
      const r = await api.models(p.id, true)
      setCheck(r.error ? { ok: false, text: r.error } : { ok: true, text: t.providers.added.works(r.models.length) })
    } catch (err) {
      setCheck({ ok: false, text: errorText(err) })
    }
    setChecking(false)
  }

  async function remove() {
    if (!confirm(t.providers.added.confirmRemove(p.name))) return
    await api.removeProvider(p.id).catch(() => {})
    onRemoved()
  }

  return (
    <div className="row">
      <Tile p={p} />
      <div className="row-text">
        <strong>
          {p.name}{' '}
          {p.local && (
            <span className={`badge ${answering ? 'done' : 'queued'}`}>{answering ? t.providers.added.answering : t.providers.added.notAnswering}</span>
          )}
        </strong>
        <p className="clamp-1">
          {p.local ? <code>{p.address}</code> : <code>{p.key_hint}</code>} · {t.providers.added.added(p.updated_by, ago(p.updated_at))}
        </p>
        <p>{t.providers.added.usedBy(usedBy)}</p>
        {check && <p className={check.ok ? 'form-ok' : 'form-error'}>{check.text}</p>}
      </div>
      <div className="row-actions">
        <button className="ghost small-btn" onClick={run} disabled={checking}>
          {checking ? t.common.checking : t.providers.added.check}
        </button>
        <button className="ghost small-btn" onClick={onChange}>
          {p.local ? t.providers.added.changeAddress : t.providers.added.replaceKey}
        </button>
        <button className="ghost small-btn" onClick={remove}>
          {t.common.remove}
        </button>
      </div>
    </div>
  )
}

// AddProvider adds an AI provider, or changes one (start), in steps:
// choose the provider, give its key or address, which Swarble checks with
// it, and see what it gives agents.
function AddProvider({
  providers,
  start,
  answering,
  usedBy,
  hasAgents,
  onSaved,
  onClose,
}: {
  providers: Provider[]
  start?: string
  answering: (id: string) => boolean
  usedBy: (id: string) => string
  hasAgents: boolean
  onSaved: () => void
  onClose: () => void
}) {
  const [chosen, setChosen] = useState<Provider | undefined>(() => providers.find((p) => p.id === start))
  const [value, setValue] = useState(() => (chosen?.local ? chosen.address : ''))
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<{ text: string; canForce: boolean } | null>(null)
  const [done, setDone] = useState<{ provider: Provider; models: string[] } | null>(null)

  function choose(p: Provider) {
    setChosen(p)
    setValue(p.local ? p.address : '')
    setError(null)
  }

  async function connect(e?: FormEvent, force = false) {
    e?.preventDefault()
    if (!chosen) return
    setBusy(true)
    setError(null)
    try {
      const r = await api.setProvider(chosen.id, chosen.local ? { address: value, force } : { key: value, force })
      setDone(r)
      onSaved()
    } catch (err) {
      setError({ text: errorText(err), canForce: err instanceof ApiError && err.status === 502 })
    }
    setBusy(false)
  }

  const step = done ? 3 : chosen ? 2 : 1
  const info = chosen && about()[chosen.id]
  const title = done
    ? t.providers.add.isAdded(done.provider.name)
    : chosen
      ? chosen.added
        ? t.providers.add.changing(chosen.name)
        : t.providers.add.adding(chosen.name)
      : t.providers.add.title

  return (
    <Dialog title={title} onClose={onClose} wide>
      <ol className="steps" aria-label={t.providers.add.steps}>
        {[t.providers.add.stepProvider, chosen?.local ? t.providers.add.stepAddress : t.providers.add.apiKey, t.common.done].map((label, i) => (
          <li key={label} aria-current={step === i + 1 ? 'step' : undefined} className={step > i + 1 ? 'done' : undefined}>
            <span className="step-dot">{step > i + 1 ? <CheckIcon size={13} /> : i + 1}</span>
            {label}
          </li>
        ))}
      </ol>

      {step === 1 && (
        <div className="choices">
          {providers.map((p) => (
            <button key={p.id} type="button" className="choice" onClick={() => choose(p)}>
              <Tile p={p} />
              <span>
                <strong>
                  {p.name}
                  {p.added ? ` · ${t.providers.add.isAddedMark}` : p.local && answering(p.id) ? ` · ${t.providers.add.foundMark}` : ''}
                </strong>
                <small>{about()[p.id]?.text}</small>
              </span>
            </button>
          ))}
        </div>
      )}

      {step === 2 && chosen && (
        <form className="form" onSubmit={connect}>
          <p className="muted">{info?.text}</p>
          {chosen.local ? (
            <label className="field">
              <span>{t.providers.add.ollamaAddress}</span>
              <input value={value} onChange={(e) => setValue(e.target.value)} placeholder="http://127.0.0.1:11434" required data-autofocus /* i18n-ignore: an address */ />
              <span className="field-help">{t.providers.add.ollamaHelp(<code>http://127.0.0.1:11434</code>) /* i18n-ignore */}</span>
            </label>
          ) : (
            <label className="field">
              <span>{t.providers.add.apiKey}</span>
              <input
                type="password"
                value={value}
                onChange={(e) => setValue(e.target.value)}
                placeholder={t.providers.add.pasteKey(chosen.name)}
                autoComplete="off"
                required
                data-autofocus
              />
              <span className="field-help">
                {t.providers.add.makeKey(
                  info?.keyWhere ?? '',
                  info?.keyURL && (
                    <a href={info.keyURL} target="_blank" rel="noreferrer">
                      {t.common.open} ↗
                    </a>
                  ),
                )}
                {chosen.has_key && ` ${t.providers.add.replacesKey(chosen.key_hint)}`}
              </span>
            </label>
          )}
          {error && (
            <p className="banner err">
              <AlertIcon />
              <span>
                {error.text}
                {error.canForce && (
                  <>
                    {' '}
                    <button type="button" className="link-btn" onClick={() => connect(undefined, true)}>
                      {t.providers.add.saveAnyway}
                    </button>
                  </>
                )}
              </span>
            </p>
          )}
          <div className="form-actions">
            {!start && (
              <button type="button" className="ghost push-left" onClick={() => setChosen(undefined)}>
                {t.providers.add.back}
              </button>
            )}
            <button type="button" className="ghost" onClick={onClose}>
              {t.common.cancel}
            </button>
            <button className="primary" disabled={busy || !value.trim()}>
              {busy ? t.common.checking : t.providers.add.checkAndSave}
            </button>
          </div>
        </form>
      )}

      {step === 3 && done && (
        <div className="form">
          <p className="banner ok">
            <CheckIcon />
            <span>
              {done.models.length
                ? t.providers.add.answered(done.provider.name, done.models.length, usedBy(done.provider.id))
                : t.providers.add.savedUnchecked(usedBy(done.provider.id))}
            </span>
          </p>
          {done.models.length > 0 && (
            <div className="field">
              <span>{t.providers.add.models}</span>
              <div className="chips models">
                {done.models.map((m) => (
                  <span key={m} className="chip">
                    {m}
                  </span>
                ))}
              </div>
              <span className="field-help">{t.providers.add.pickModel}</span>
            </div>
          )}
          <div className="form-actions">
            <button
              type="button"
              className="ghost push-left"
              onClick={() => {
                setDone(null)
                setChosen(undefined)
              }}
            >
              {t.providers.add.addAnother}
            </button>
            {hasAgents ? (
              <button className="primary" onClick={onClose}>
                {t.common.done}
              </button>
            ) : (
              <a className="primary" href="#/new">
                {t.providers.add.startFirstAgent}
              </a>
            )}
          </div>
        </div>
      )}
    </Dialog>
  )
}
