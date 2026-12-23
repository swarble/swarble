import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { api, ApiError, type Info, type Provider, type RunnerInfo } from './api'
import { ago } from './format'
import { AlertIcon, CheckIcon, PlusIcon, RefreshIcon, ServerIcon } from './icons'
import { RestartButton } from './Restart'
import { Dialog, errorText, PageHead, Switch } from './ui'

// What the page says of each AI provider: what it is, the color of its
// tile, and where an admin makes a key.
const about: Record<string, { text: string; tone: string; keyURL?: string; keyWhere?: string }> = {
  anthropic: {
    text: 'Claude models. Agents use them with Claude Code or opencode.',
    tone: 'amber',
    keyURL: 'https://console.anthropic.com/settings/keys',
    keyWhere: 'Anthropic Console → API keys',
  },
  openai: {
    text: 'GPT models. Agents use them with opencode.',
    tone: 'green',
    keyURL: 'https://platform.openai.com/api-keys',
    keyWhere: 'OpenAI Platform → API keys',
  },
  google: {
    text: 'Gemini models. Agents use them with opencode.',
    tone: 'blue',
    keyURL: 'https://aistudio.google.com/apikey',
    keyWhere: 'Google AI Studio → API keys',
  },
  ollama: { text: 'Open models on a computer of yours: no key, nothing to pay per run. Agents use them with opencode.', tone: 'slate' },
}

// What the page says of each runner: what it is, and where to read more.
const runnerAbout: Record<string, { text: string; url: string; site: string }> = {
  claude: { text: 'Anthropic’s agent tool. It runs Claude models.', url: 'https://claude.com/claude-code', site: 'claude.com' },
  opencode: {
    text: 'An open-source agent tool. It runs models from OpenAI, Google, Anthropic and Ollama.',
    url: 'https://opencode.ai',
    site: 'opencode.ai',
  },
}

// installScripts install each runner: the script to pipe to bash.
const installScripts: Record<string, string> = {
  claude: 'https://claude.ai/install.sh',
  opencode: 'https://opencode.ai/v2/install',
}

// signInCommands sign each runner in to its providers by itself.
const signInCommands: Record<string, string> = {
  claude: 'claude auth login',
  opencode: 'opencode auth login',
}

// signInText says what a runner's own sign-in is.
const signInText: Record<string, string> = {
  claude: 'a Claude plan or an Anthropic Console account',
  opencode: 'a Claude or ChatGPT plan, say',
}

// asAgentUser is command as it runs as the user that runs agents: in Docker,
// in Swarble's container; on a server set up by install.sh, as its agent
// user; else as whoever runs Swarble, in a terminal.
function asAgentUser(info: Info, command: string) {
  if (info.docker) return `docker compose exec swarble ${command}`
  if (info.agent_user) return `sudo -u ${info.agent_user} -H ${command}`
  return command
}

// installCommand installs runner id as the user that runs agents.
const installCommand = (info: Info, id: string) => `curl -fsSL ${installScripts[id]} | ${info.agent_user ? `sudo -u ${info.agent_user} -H ` : ''}bash`

const Tile = ({ p }: { p: { id: string; name: string } }) => <span className={`tile tone-${about[p.id]?.tone ?? 'slate'}`}>{p.name[0]}</span>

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

  const load = useCallback(() => api.providers().then(setProviders, (e: Error) => setError(e.message)), [])
  useEffect(() => {
    load()
  }, [load])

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
  const usedBy = (id: string) =>
    info?.runners
      .filter((r) => r.providers.includes(id))
      .map((r) => r.name)
      .join(' or ') ?? ''
  const anyReady = info?.runners.some((r) => Object.values(r.ready).some(Boolean))

  return (
    <section className="settings-section">
      <PageHead
        title="AI"
        actions={
          <button className="primary" onClick={() => setAdding('')}>
            <PlusIcon /> Add an API key
          </button>
        }
      >
        Agents think with the company’s API key for a provider or, without one, with a runner’s own sign-in.
      </PageHead>
      {anyReady && !hasAgents && (
        <p className="banner ok">
          <CheckIcon />
          <span>
            Next: <a href="#/new">start your first agent from a template</a>.
          </span>
        </p>
      )}
      {error && <p className="form-error">{error}</p>}

      <h2 className="section-label">API keys</h2>
      {added.length === 0 ? (
        <div className="empty-note">
          <p>No API keys yet. Add one to have the company pay as it goes, instead of a runner’s sign-in.</p>
          <button className="primary" onClick={() => setAdding('')}>
            <PlusIcon /> Add an API key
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
      <p className="muted small">Kept encrypted on this server. Set a spending limit for each key in the provider’s console.</p>

      <div className="section-head">
        <h2 className="section-label">Runners</h2>
        <button className="ghost small-btn" onClick={checkAgain} disabled={checking}>
          <RefreshIcon size={14} /> {checking ? 'Checking…' : 'Check again'}
        </button>
      </div>
      <div className="rows">
        {info?.runners.map((r) => (
          <RunnerRow key={r.id} runner={r} info={info} onChanged={(fresh) => onChanged(fresh)} />
        ))}
      </div>
      <p className="muted small">
        Runners are the agent tools that do the work, on this computer. Turn one off to keep agents from using it: theirs wait
        until it is on again.
      </p>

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
const readyText = { key: 'the company’s key', 'sign-in': 'its own sign-in', local: 'answering', '': 'nothing yet' }

// RunnerRow is a runner on this computer: what it is, whether it is
// installed, what it is signed in to, and what it thinks with for each
// provider it runs; and a switch that turns it on or off, once it is
// installed. onChanged tells the page it changed (fresh: check the runners
// again, as after a restart).
function RunnerRow({ runner: r, info, onChanged }: { runner: RunnerInfo; info: Info; onChanged: (fresh?: boolean) => void }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const name = (id: string) => info.providers.find((p) => p.id === id)?.name ?? id
  const ready = r.providers.filter((id) => r.ready[id])
  const about = runnerAbout[r.id]
  const status = !r.path
    ? { tone: 'queued', text: 'Not installed' }
    : !r.enabled
      ? { tone: '', text: 'Turned off' }
      : ready.length
        ? { tone: 'done', text: 'Ready' }
        : { tone: 'queued', text: 'Needs a sign-in or a key' }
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
        {r.path ? (
          <>
            {r.signed_in.length > 0 ? (
              <p>
                Signed in{r.account ? <> as <strong>{r.account}</strong></> : ` to ${r.signed_in.map(name).join(', ')}`}.
              </p>
            ) : (
              <p>
                Not signed in. To think with {signInText[r.id]}: <code>{asAgentUser(info, signInCommands[r.id])}</code>, then{' '}
                <strong>Check again</strong>.
              </p>
            )}
            <div className="chips ready-chips">
              {r.providers.map((id) => (
                <span key={id} className={`chip${r.ready[id] ? ' chip-on' : ''}`} title={`${name(id)}: ${readyText[r.ready[id] ?? '']}`}>
                  {r.ready[id] ? <CheckIcon size={12} /> : null}
                  {name(id)}: {readyText[r.ready[id] ?? '']}
                </span>
              ))}
            </div>
            {!r.enabled && <p>Turned off: its agents wait until it is on again.</p>}
          </>
        ) : info.docker ? (
          <p>
            Not in this image. Swarble’s image comes with it: build it again with <code>docker compose build</code>.
          </p>
        ) : (
          <>
            <p>
              To install it, in a terminal: <code>{installCommand(info, r.id)}</code>
            </p>
            {info.can_restart && (
              <div className="runner-restart">
                Then restart Swarble, so that it finds it. <RestartButton onBack={() => onChanged(true)} />
              </div>
            )}
          </>
        )}
        {error && <p className="form-error">{error}</p>}
      </div>
      <div className="runner-side">
        <span className={`badge ${status.tone}`}>{status.text}</span>
        <Switch
          checked={!!r.path && r.enabled}
          onChange={toggle}
          disabled={busy || !r.path}
          label={r.path ? `${r.name} on` : `${r.name} isn’t installed`}
          hideLabel
        />
      </div>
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
      setCheck(r.error ? { ok: false, text: r.error } : { ok: true, text: `Works: ${r.models.length} models.` })
    } catch (err) {
      setCheck({ ok: false, text: errorText(err) })
    }
    setChecking(false)
  }

  async function remove() {
    if (!confirm(`Remove ${p.name}? Agents that use it stop working until it is added again.`)) return
    await api.removeProvider(p.id).catch(() => {})
    onRemoved()
  }

  return (
    <div className="row">
      <Tile p={p} />
      <div className="row-text">
        <strong>
          {p.name}{' '}
          {p.local && <span className={`badge ${answering ? 'done' : 'queued'}`}>{answering ? 'Answering' : 'Not answering'}</span>}
        </strong>
        <p className="clamp-1">
          {p.local ? <code>{p.address}</code> : <code>{p.key_hint}</code>} · added{p.updated_by ? ` by ${p.updated_by}` : ''} {ago(p.updated_at)}
        </p>
        <p>Used by agents on {usedBy}.</p>
        {check && <p className={check.ok ? 'form-ok' : 'form-error'}>{check.text}</p>}
      </div>
      <div className="row-actions">
        <button className="ghost small-btn" onClick={run} disabled={checking}>
          {checking ? 'Checking…' : 'Check'}
        </button>
        <button className="ghost small-btn" onClick={onChange}>
          {p.local ? 'Change address' : 'Replace key'}
        </button>
        <button className="ghost small-btn" onClick={remove}>
          Remove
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
  const info = chosen && about[chosen.id]
  const title = done ? `${done.provider.name} is added` : chosen ? (chosen.added ? `Change ${chosen.name}` : `Add ${chosen.name}`) : 'Add an AI provider'

  return (
    <Dialog title={title} onClose={onClose} wide>
      <ol className="steps" aria-label="Steps">
        {['Provider', chosen?.local ? 'Address' : 'API key', 'Done'].map((label, i) => (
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
                  {p.added ? ' · added' : p.local && answering(p.id) ? ' · found' : ''}
                </strong>
                <small>{about[p.id]?.text}</small>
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
              <span>Address of Ollama</span>
              <input value={value} onChange={(e) => setValue(e.target.value)} placeholder="http://127.0.0.1:11434" required data-autofocus />
              <span className="field-help">
                Where Ollama answers. On this server, it is <code>http://127.0.0.1:11434</code>; on another computer of yours,
                that computer’s address.
              </span>
            </label>
          ) : (
            <label className="field">
              <span>API key</span>
              <input
                type="password"
                value={value}
                onChange={(e) => setValue(e.target.value)}
                placeholder={`Paste the ${chosen.name} API key`}
                autoComplete="off"
                required
                data-autofocus
              />
              <span className="field-help">
                Make one in {info?.keyWhere}{' '}
                {info?.keyURL && (
                  <a href={info.keyURL} target="_blank" rel="noreferrer">
                    Open ↗
                  </a>
                )}
                . Use a key for the company, not a personal one.
                {chosen.has_key && ` It replaces the key ${chosen.key_hint}.`}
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
                      Save it anyway
                    </button>
                  </>
                )}
              </span>
            </p>
          )}
          <div className="form-actions">
            {!start && (
              <button type="button" className="ghost push-left" onClick={() => setChosen(undefined)}>
                Back
              </button>
            )}
            <button type="button" className="ghost" onClick={onClose}>
              Cancel
            </button>
            <button className="primary" disabled={busy || !value.trim()}>
              {busy ? 'Checking…' : 'Check and save'}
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
                ? `${done.provider.name} answered, with ${done.models.length} models. Agents on ${usedBy(done.provider.id)} can use it now.`
                : `Saved. Swarble couldn’t check it now; agents on ${usedBy(done.provider.id)} use it as soon as it answers.`}
            </span>
          </p>
          {done.models.length > 0 && (
            <div className="field">
              <span>Its models</span>
              <div className="chips models">
                {done.models.map((m) => (
                  <span key={m} className="chip">
                    {m}
                  </span>
                ))}
              </div>
              <span className="field-help">Pick one for each agent, in its settings.</span>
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
              Add another
            </button>
            {hasAgents ? (
              <button className="primary" onClick={onClose}>
                Done
              </button>
            ) : (
              <a className="primary" href="#/new">
                Start your first agent
              </a>
            )}
          </div>
        </div>
      )}
    </Dialog>
  )
}
