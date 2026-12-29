import { useCallback, useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { api, ApiError, type Info, type Provider, type RunnerInfo, type RunnerInstall, type RunnerSignIn } from './api'
import { ago } from './format'
import { t } from './i18n'
import { AlertIcon, CheckIcon, ChevronIcon, RefreshIcon } from './icons'
import { ClaudeLogo, GeminiLogo, OllamaLogo, OpenCodeLogo } from './logos'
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

// Logo is a provider's or runner's mark, for its tile.
type Logo = (props: { size?: number }) => ReactNode

// The marks of the providers that have one here (see logos.tsx).
const logos: Record<string, Logo> = { anthropic: ClaudeLogo, google: GeminiLogo, ollama: OllamaLogo }

// The runners of a provider of their own, a card each: the runner, the
// provider whose models it runs, and its words.
const families = () => [
  {
    runner: 'claude',
    provider: 'anthropic',
    tone: 'amber',
    ...t.providers.family.claude,
    url: 'https://claude.com/claude-code',
    site: 'claude.com',
  },
  {
    runner: 'codex',
    provider: 'openai',
    tone: 'green',
    ...t.providers.family.codex,
    url: 'https://developers.openai.com/codex',
    site: 'openai.com',
  },
]

// The providers of opencode's card, in its order, with their words: those
// that have no runner of their own.
const opencodeRows = () => [
  { id: 'google', ...t.providers.opencode.rows.google },
  { id: 'ollama', ...t.providers.opencode.rows.ollama },
]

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

// Tile is a provider's or runner's square: its mark, or else its letter.
const Tile = ({ letter, tone, logo: Mark }: { letter: string; tone: string; logo?: Logo }) => (
  <span className={`tile tone-${tone}${Mark ? ' has-logo' : ''}`}>{Mark ? <Mark /> : letter}</span>
)

// SignInActions start a runner's sign-in (by its ID), pass it the code its
// sign-in page showed, and cancel it.
type SignInActions = {
  start: (id: string) => Promise<void>
  paste: (id: string, code: string) => Promise<void>
  cancel: (id: string) => Promise<void>
}

// Page is what the cards share: what Swarble says of this computer, the
// install and the sign-in of a runner going on, or the last (one at a time
// each), the company's providers, and what changes them.
type Page = {
  info: Info
  install: RunnerInstall | null
  onInstall: (id: string) => Promise<void>
  signIn: RunnerSignIn | null
  signInActions: SignInActions
  // onChanged tells the office what agents can run on changed (fresh:
  // check the runners again).
  onChanged: (fresh?: boolean) => void
  provider: (id: string) => Provider | undefined
  answering: (id: string) => boolean
  // usedBy says which runners use a provider: "Claude Code or opencode".
  usedBy: (id: string) => string
  // edit opens the dialog that adds a provider's key or address, or
  // changes it; onRemoved, that one was removed.
  edit: (id: string) => void
  onRemoved: () => void
}

// Providers is the admins' section of AI: a card for each runner, how it
// stands, and the steps to make it ready. Claude Code and Codex, the
// runners of Anthropic and OpenAI, come first: install it, then pay with a
// plan of yours or the company's API key. Then opencode, which runs
// Gemini with the company's Google key, and open models on Ollama.
export function Providers({ info, onChanged, hasAgents }: { info: Info | null; onChanged: (fresh?: boolean) => void; hasAgents: boolean }) {
  const { page, dialog, error } = usePage(info, onChanged, hasAgents)
  const [checking, setChecking] = useState(false)
  async function checkAgain() {
    setChecking(true)
    await Promise.resolve(onChanged(true))
    setTimeout(() => setChecking(false), 600)
  }
  if (!page) return null

  const runner = (id: string) => page.info.runners.find((r) => r.id === id)
  const opencode = runner('opencode')
  const anyReady = page.info.runners.some((r) => Object.values(r.ready).some(Boolean))

  return (
    <section className="settings-section">
      <PageHead
        title={t.providers.page.title}
        actions={
          <button className="ghost" onClick={checkAgain} disabled={checking}>
            <RefreshIcon size={14} /> {checking ? t.common.checking : t.providers.page.checkAgain}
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

      <h2 className="section-label">{t.providers.page.own}</h2>
      {families().map((f) => {
        const r = runner(f.runner)
        return r && <FamilyCard key={f.runner} family={f} runner={r} page={page} />
      })}

      {opencode && (
        <>
          <h2 className="section-label">{t.providers.page.every}</h2>
          <OpenCodeCard runner={opencode} page={page} />
        </>
      )}
      <p className="muted small">{t.providers.page.keysNote}</p>
      {dialog}
    </section>
  )
}

// usePage is what the cards of Settings → AI share, and setup's AI step
// (see Page): the company's providers; the install and the sign-in of a
// runner going on, which it follows each second, checking the runners again
// once each ends; and the dialog that adds a provider's key or address, or
// changes it, while one is open. page is null until info is there.
function usePage(info: Info | null, onChanged: (fresh?: boolean) => void, hasAgents: boolean) {
  const [providers, setProviders] = useState<Provider[]>([])
  // The dialog open: the provider whose key or address it adds or changes.
  const [editing, setEditing] = useState<string | null>(null)
  const [error, setError] = useState('')
  const [install, setInstall] = useState<RunnerInstall | null>(null)
  const [signIn, setSignIn] = useState<RunnerSignIn | null>(null)

  const load = useCallback(() => api.providers().then(setProviders, (e: Error) => setError(e.message)), [])
  useEffect(() => {
    load()
    api.runnerInstall().then(setInstall, () => {})
    api.runnerSignIn().then(setSignIn, () => {})
  }, [load])
  useEffect(() => {
    if (!install?.running) return
    const timer = setTimeout(async () => {
      const next = await api.runnerInstall().catch(() => install)
      setInstall(next)
      if (next && !next.running) onChanged(true)
    }, 1000)
    return () => clearTimeout(timer)
  }, [install, onChanged])
  useEffect(() => {
    if (!signIn?.running) return
    const timer = setTimeout(async () => {
      const next = await api.runnerSignIn().catch(() => signIn)
      setSignIn(next)
      if (!next?.running) onChanged(true)
    }, 1000)
    return () => clearTimeout(timer)
  }, [signIn, onChanged])

  const changed = () => {
    load()
    onChanged()
  }
  if (!info) return { page: null, dialog: null, error }
  const page: Page = {
    info,
    install,
    onInstall: async (id) => setInstall(await api.installRunner(id)),
    signIn,
    signInActions: {
      start: async (id) => setSignIn(await api.signInRunner(id)),
      paste: async (id, code) => setSignIn(await api.pasteSignInCode(id, code)),
      cancel: async (id) => {
        await api.cancelSignIn(id).catch(() => {})
        setSignIn(null)
      },
    },
    onChanged,
    provider: (id) => providers.find((p) => p.id === id),
    answering: (id) => !!info.providers.find((p) => p.id === id)?.ready,
    usedBy: (id) => t.providers.or(info.runners.filter((r) => r.providers.includes(id)).map((r) => r.name)),
    edit: setEditing,
    onRemoved: changed,
  }
  const edited = editing ? page.provider(editing) : undefined
  const dialog = edited ? (
    <KeyDialog provider={edited} usedBy={page.usedBy(edited.id)} hasAgents={hasAgents} onSaved={changed} onClose={() => setEditing(null)} />
  ) : null
  return { page, dialog, error }
}

// What setup's AI step offers: what agents think with, the runner that
// runs it, and its words.
const setupChoices = () => [
  { provider: 'anthropic', runner: 'claude', ...t.providers.setup.claude, letter: 'C', tone: 'amber', logo: ClaudeLogo as Logo | undefined },
  { provider: 'openai', runner: 'codex', ...t.providers.setup.gpt, letter: 'G', tone: 'green', logo: undefined },
  { provider: 'google', runner: 'opencode', ...t.providers.setup.gemini, letter: 'G', tone: 'blue', logo: GeminiLogo },
  { provider: 'ollama', runner: 'opencode', ...t.providers.setup.local, letter: 'L', tone: 'slate', logo: OllamaLogo },
]

// Thinks is what an agent thinks with: a runner, and a provider it runs.
export type Thinks = { runner: string; provider: string }

// SetupAI is setup's AI step, a simpler Settings → AI: the owner picks what
// agents think with, then sets it up as its card would. Its runner is
// installed with a click if it isn't; then Claude and GPT pay with a plan
// signed in to, or the company's API key, and Gemini takes a key, local
// models an address. onDone says what was set up, or null to skip it.
export function SetupAI({ info, onChanged, onDone }: { info: Info | null; onChanged: (fresh?: boolean) => void; onDone: (thinks: Thinks | null) => void }) {
  const { page, dialog, error } = usePage(info, onChanged, false)
  const [picked, setPicked] = useState('anthropic')
  if (!page) return <p className="muted">{t.common.loading}</p>
  const choices = setupChoices()
  const c = choices.find((x) => x.provider === picked) ?? choices[0]
  const r = page.info.runners.find((x) => x.id === c.runner)
  const done = !!r?.ready[c.provider]
  const s = t.providers.setup
  return (
    <div className="setup-ai">
      <div className="setup-ai-choices" role="radiogroup" aria-label={s.pick}>
        {choices.map((x) => (
          <label key={x.provider} className={`setup-ai-choice${picked === x.provider ? ' is-picked' : ''}`}>
            <input type="radio" name="setup-ai" checked={picked === x.provider} onChange={() => setPicked(x.provider)} />
            <Tile letter={x.letter} tone={x.tone} logo={x.logo} />
            <span>
              <strong>{x.title}</strong>
              <small>{x.about}</small>
            </span>
          </label>
        ))}
      </div>
      {r && (
        <ol className="ai-steps">
          <Step n={1} done={!!r.path} title={t.providers.steps.install(r.name)}>
            <InstallStep runner={r} page={page} />
          </Step>
          {r.path &&
            (r.sign_in?.provider === c.provider ? (
              <Step n={2} done={done} title={t.providers.steps.pay}>
                <PayChoice runner={r} provider={c.provider} others={[]} page={page} />
              </Step>
            ) : (
              <Step n={2} done={done} title={c.provider === 'ollama' ? s.address : s.key}>
                <ProviderSetting provider={c.provider} page={page} />
              </Step>
            ))}
        </ol>
      )}
      {error && <p className="form-error">{error}</p>}
      {dialog}
      <div className="form-actions">
        <button type="button" className="ghost" onClick={() => onDone(null)}>
          {s.skip}
        </button>
        <button type="button" className="primary" disabled={!done} onClick={() => onDone({ runner: c.runner, provider: c.provider })}>
          {s.next}
        </button>
      </div>
    </div>
  )
}

// statusOf is how runner r stands, as its card's badge says it.
function statusOf(r: RunnerInfo) {
  if (!r.path) return { tone: 'queued', text: t.providers.status.notInstalled }
  if (!r.enabled) return { tone: '', text: t.providers.status.turnedOff }
  if (Object.values(r.ready).some(Boolean)) return { tone: 'done', text: t.providers.status.ready }
  if (unchecked(r)) return { tone: '', text: t.common.checking }
  const s = t.providers.status
  return { tone: 'queued', text: r.pays === 'plan' ? s.needsSignIn : r.pays === 'key' ? s.needsKey : s.needsPay }
}

// ready says runner r has something to think with: a run on it can start.
const ready = (r: RunnerInfo) => Object.values(r.ready).some(Boolean)

// unchecked says runner r's first check hasn't answered yet: what it is
// signed in to is still unknown. Swarble checks it in the background, and
// the page asks again.
const unchecked = (r: RunnerInfo) => r.checking && !r.version

// isOn says runner r's switch is on: its agents can run on it, as it is
// installed, turned on, and has something to think with.
const isOn = (r: RunnerInfo) => !!r.path && r.enabled && ready(r)

// useCard is how runner r's card shows: open or folded, and whether the
// admin is setting it up. A card whose runner is on starts open, the
// others folded. Turning the switch on for one that can't run yet opens it
// to be set up, with the switch on meanwhile; until it has something to
// think with, it is off and folded again the next time the page opens.
function useCard(r: RunnerInfo) {
  const [open, setOpen] = useState(() => isOn(r))
  const [settingUp, setSettingUp] = useState(false)
  return { open, toggle: () => setOpen(!open), setOpen, settingUp, setSettingUp }
}

// Fold is what a card shows (see useCard): open, its steps; folded, only
// its head, with the line its summary says.
type Fold = ReturnType<typeof useCard> & { summary: string }

// CardHead is the head of a runner's card: what it is, how it stands, a
// switch that turns it on or off, and a button that folds the card or opens
// it, as a click on the head does. Folded, it says the runner's line
// instead of what it is. Turned on, the card opens, to be set up if it
// can't run yet.
function CardHead({
  runner: r,
  page,
  letter,
  tone,
  logo,
  title,
  fold,
  children,
}: {
  runner: RunnerInfo
  page: Page
  letter: string
  tone: string
  logo?: Logo
  title: string
  fold: Fold
  children: ReactNode
}) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const status = statusOf(r)
  async function toggle(on: boolean) {
    setError('')
    fold.setOpen(on)
    fold.setSettingUp(on && !isOn(r))
    // Swarble keeps only what an admin turned off: a runner is on until
    // then, and runs once it has something to think with.
    const turnOn = on && !!r.path && !r.enabled
    const turnOff = !on && isOn(r)
    if (!turnOn && !turnOff) return
    setBusy(true)
    try {
      await api.setRunner(r.id, on)
      page.onChanged()
    } catch (err) {
      setError(errorText(err))
    }
    setBusy(false)
  }
  // A click on the head folds the card, or opens it, unless it was on
  // something of its own: a link, the switch.
  const clicked = (e: React.MouseEvent) => {
    if (!(e.target as HTMLElement).closest('a, button, input, label')) fold.toggle()
  }
  return (
    <div className="ai-card-head" onClick={clicked}>
      <Tile letter={letter} tone={r.path && r.enabled ? tone : 'slate'} logo={logo} />
      <div className="row-text">
        <strong>{title}</strong>
        <p className="runner-about">{fold.open ? children : fold.summary}</p>
        {r.path && !r.enabled && <p>{t.providers.status.off}</p>}
        {error && <p className="form-error">{error}</p>}
      </div>
      <div className="ai-card-side">
        <span className={`badge ${status.tone}`}>{status.text}</span>
        {/* On when its agents can run on it, or while it is being set up. */}
        <Switch
          checked={isOn(r) || fold.settingUp}
          onChange={toggle}
          disabled={busy}
          label={isOn(r) ? t.providers.status.switchOn(r.name) : t.providers.status.switchSetUp(r.name)}
          hideLabel
        />
        <button
          className="icon-btn ai-card-fold"
          aria-expanded={fold.open}
          aria-label={fold.open ? t.providers.page.fold(title) : t.providers.page.unfold(title)}
          title={fold.open ? t.providers.page.fold(title) : t.providers.page.unfold(title)}
          onClick={fold.toggle}
        >
          <ChevronIcon size={16} />
        </button>
      </div>
    </div>
  )
}

// runnerLine is a folded card's line: the runner, with its version, and
// how, what it thinks with now.
function runnerLine(r: RunnerInfo, how: string) {
  if (!r.path) return t.providers.summary.notInstalled(r.name)
  const name = r.version ? `${r.name} ${r.version}` : r.name
  return t.providers.summary.line(name, unchecked(r) ? t.providers.summary.checking : how)
}

// Step is a numbered step of a runner's card: its title over what it
// takes. A done one shows a check for its number.
function Step({ n, done, title, children }: { n: number; done: boolean; title: string; children: ReactNode }) {
  return (
    <li className={done ? 'done' : undefined}>
      <span className="step-dot">{done ? <CheckIcon size={13} /> : n}</span>
      <div className="ai-step">
        <strong>{title}</strong>
        {children}
      </div>
    </li>
  )
}

// FamilyCard is the card of a runner of a provider of its own, Claude Code
// or Codex: first install it, then choose how it pays, with a plan of
// yours (its own sign-in) or the company's API key for the provider.
function FamilyCard({ family: f, runner: r, page }: { family: ReturnType<typeof families>[number]; runner: RunnerInfo; page: Page }) {
  const others = page.info.runners.filter((o) => o.id !== r.id && o.providers.includes(f.provider)).map((o) => o.name)
  const card = useCard(r)
  const s = t.providers.summary
  const by = r.ready[f.provider]
  const how = by === 'key' ? s.key : by === 'sign-in' ? s.plan(r.sign_in?.plan ?? '') : r.ready.ollama ? s.local : s.nothing
  return (
    <div className={`card ai-card${r.path && !r.enabled ? ' is-off' : ''}${card.open ? '' : ' is-folded'}`}>
      <CardHead
        runner={r}
        page={page}
        letter={f.title[0]}
        tone={f.tone}
        logo={logos[f.provider]}
        title={f.title}
        fold={{ ...card, summary: runnerLine(r, how) }}
      >
        {f.about}{' '}
        <a href={f.url} target="_blank" rel="noreferrer">
          {f.site} ↗
        </a>
      </CardHead>
      {card.open && (
        <ol className="ai-steps">
          <Step n={1} done={!!r.path} title={t.providers.steps.install(r.name)}>
            <InstallStep runner={r} page={page} />
          </Step>
          <Step n={2} done={!!r.ready[f.provider]} title={t.providers.steps.pay}>
            <PayChoice runner={r} provider={f.provider} others={others} page={page} />
            {r.providers.includes('ollama') && <p className="muted small">{t.providers.family.codexLocal}</p>}
          </Step>
        </ol>
      )}
    </div>
  )
}

// PayChoice is how runner r pays for provider's models: one of two, picked
// like a radio. A plan of yours is its own sign-in; the company's API key
// is the provider's, which others may use too. The way picked opens with
// what it takes, and a run pays that way only; the other says what it has
// already, so picking it back is instant.
function PayChoice({ runner: r, provider, others, page }: { runner: RunnerInfo; provider: string; others: string[]; page: Page }) {
  // The way just picked shows at once, while Swarble saves it.
  const [picking, setPicking] = useState<string | null>(null)
  const [error, setError] = useState('')
  const p = page.provider(provider)
  const chosen = picking ?? r.pays
  async function choose(pays: string) {
    if (pays === chosen) return
    setPicking(pays)
    setError('')
    try {
      await api.setRunnerPays(r.id, pays)
      await Promise.resolve(page.onChanged())
    } catch (err) {
      setError(errorText(err))
    }
    setPicking(null)
  }
  const ways = [
    {
      pays: 'plan',
      title: t.providers.plan.title(r.sign_in?.plan ?? ''),
      about: t.providers.plan.about,
      has: r.signed_in.includes(provider) ? t.providers.pays.signedIn : '',
      body: <PlanBody runner={r} provider={provider} page={page} />,
    },
    {
      pays: 'key',
      title: t.providers.key.title,
      about: t.providers.key.about(t.providers.or(others)),
      has: p?.added ? t.providers.pays.keyAdded : '',
      body: <ProviderSetting provider={provider} page={page} />,
    },
  ]
  return (
    <div className="pay-choice" role="radiogroup" aria-label={t.providers.steps.pay}>
      {ways.map((w) => {
        const picked = chosen === w.pays
        const using = picked && !picking && !!r.ready[provider]
        return (
          <div key={w.pays} className={`pay-choice-option${picked ? ' is-picked' : ''}`}>
            <label className="pay-choice-head">
              <input type="radio" name={`pays-${r.id}`} checked={picked} onChange={() => choose(w.pays)} disabled={!!picking} />
              <span className="pay-choice-text">
                <strong>{w.title}</strong>
                <small>{w.about}</small>
              </span>
              {using ? (
                <span className="chip chip-on">
                  <CheckIcon size={12} /> {t.providers.plan.inUse}
                </span>
              ) : picked && !picking && !unchecked(r) ? (
                <span className="chip">{t.providers.pays.notYet}</span>
              ) : (
                w.has && <span className="chip">{w.has}</span>
              )}
            </label>
            {picked && <div className="pay-choice-body">{w.body}</div>}
          </div>
        )
      })}
      {error && <p className="form-error">{error}</p>}
    </div>
  )
}

// OpenCodeCard is opencode's card: install it, then what it thinks with, a
// row for each provider whose models it runs.
function OpenCodeCard({ runner: r, page }: { runner: RunnerInfo; page: Page }) {
  const name = (id: string) => page.info.providers.find((p) => p.id === id)?.name ?? id
  const card = useCard(r)
  const rows = opencodeRows().filter((row) => r.providers.includes(row.id))
  // Its own sign-ins to the providers it runs: one made in a terminal to
  // another provider isn't used.
  const own = r.signed_in.filter((id) => r.providers.includes(id))
  const how = t.providers.summary.thinksWith(rows.filter((row) => r.ready[row.id]).map((row) => row.title))
  return (
    <div className={`card ai-card${r.path && !r.enabled ? ' is-off' : ''}${card.open ? '' : ' is-folded'}`}>
      <CardHead runner={r} page={page} letter="o" tone="violet" logo={OpenCodeLogo} title={r.name} fold={{ ...card, summary: runnerLine(r, how) }}>
        {t.providers.opencode.about}{' '}
        <a href="https://opencode.ai" target="_blank" rel="noreferrer">
          {/* i18n-ignore: a site */}
          opencode.ai ↗
        </a>
      </CardHead>
      {card.open && (
        <ol className="ai-steps">
          <Step n={1} done={!!r.path} title={t.providers.steps.install(r.name)}>
            <InstallStep runner={r} page={page} />
          </Step>
          <Step n={2} done={Object.values(r.ready).some(Boolean)} title={t.providers.steps.thinksWith}>
            <div className="rows">
              {rows.map((row) => (
                <OpenCodeProvider key={row.id} row={row} runner={r} page={page} />
              ))}
            </div>
            {own.length > 0 && <SignedIn runner={r} page={page} text={t.providers.opencode.signedIn(own.map(name))} />}
          </Step>
        </ol>
      )}
    </div>
  )
}

// OpenCodeProvider is a provider in opencode's card: what opencode thinks
// with for it now, and setting that up. Its ChatGPT sign-in is in OpenAI's.
function OpenCodeProvider({ row, runner: r, page }: { row: ReturnType<typeof opencodeRows>[number]; runner: RunnerInfo; page: Page }) {
  const p = page.provider(row.id)
  const by = r.ready[row.id] ?? ''
  const signsIn = r.path && !unchecked(r) && r.sign_in?.provider === row.id && !r.signed_in.includes(row.id)
  return (
    <div className="row ai-provider-row">
      <Tile letter={row.title[0]} tone={about()[row.id]?.tone ?? 'slate'} logo={logos[row.id]} />
      <div className="row-text">
        <strong>
          {row.title} <span className="muted small">{p?.name}</span>
        </strong>
        <p>{row.text}</p>
        <ProviderSetting provider={row.id} page={page} quiet />
        {row.id === 'ollama' && !p?.added && !by && (
          <p>
            {t.providers.opencode.getOllama(
              <a href="https://ollama.com" target="_blank" rel="noreferrer">
                {/* i18n-ignore: a site */}
                ollama.com ↗
              </a>,
            )}
          </p>
        )}
        {signsIn && <SignInRunner runner={r} page={page} />}
      </div>
      <span className={`chip${by ? ' chip-on' : ''}`}>
        {by ? <CheckIcon size={12} /> : null}
        {t.providers.opencode.by[by]}
      </span>
    </div>
  )
}

// InstallStep is how runner r stands on this computer: installed, with its
// version; or a button that installs it with a click (its own installer
// runs, as the user that runs agents, and the lines it writes show as it
// goes), with the command that does the same in a terminal under it.
function InstallStep({ runner: r, page }: { runner: RunnerInfo; page: Page }) {
  const { info } = page
  const [error, setError] = useState('')
  if (r.path) {
    return (
      <p className="muted small">
        {t.providers.install.installed(r.version)}
        {r.in_image && ` ${t.providers.install.inImage}`}
      </p>
    )
  }
  const install = page.install?.runner === r.id ? page.install : null
  const other = !!page.install?.running && page.install.runner !== r.id
  const running = !!install?.running
  async function start() {
    setError('')
    try {
      await page.onInstall(r.id)
    } catch (err) {
      setError(errorText(err))
    }
  }
  const failed = !running && install?.error ? install.error : error
  return (
    <div className="runner-install">
      <div className="runner-install-head">
        <button className="primary small-btn" onClick={start} disabled={running || other} title={other ? t.providers.install.another : undefined}>
          {running ? t.providers.install.installing : t.providers.install.button(r.name)}
        </button>
        <span className="muted small">
          {running ? t.providers.install.installingNote : info.docker ? t.providers.install.noteDocker : t.providers.install.note}
        </span>
      </div>
      {failed && <p className="form-error">{failed}</p>}
      {install && install.log.length > 0 && (running || install.error) && (
        <pre className="install-log" aria-live="polite">
          {install.log.slice(-8).join('\n')}
        </pre>
      )}
      <p className="muted small">{t.providers.install.orInTerminal(<code>{installCommand(info, r)}</code>, <strong>{t.providers.page.checkAgain}</strong>)}</p>
    </div>
  )
}

// PlanBody is paying with a plan of yours: runner r's own sign-in to
// provider. Once r is installed, it signs it in with a click, or shows who
// it is signed in as, with a button that signs it out.
function PlanBody({ runner: r, provider, page }: { runner: RunnerInfo; provider: string; page: Page }) {
  const signingIn = !!page.signIn?.running && page.signIn.runner === r.id
  return (
    <>
      {!r.path ? (
        <p className="muted small">{t.providers.plan.installFirst(r.name)}</p>
      ) : unchecked(r) && !signingIn ? (
        <p className="muted small">{t.common.checking}</p>
      ) : r.signed_in.includes(provider) && !signingIn ? (
        <SignedIn
          runner={r}
          page={page}
          text={r.account ? t.providers.plan.signedInAs(<strong>{r.account}</strong>) : t.providers.plan.signedInTo(r.signed_in.map((id) => page.info.providers.find((p) => p.id === id)?.name ?? id))}
        />
      ) : (
        <SignInRunner runner={r} page={page} />
      )}
    </>
  )
}

// SignedIn says what runner r is signed in to by itself, with a button
// that signs it out, once the person agrees, saying what its agents think
// with after.
function SignedIn({ runner: r, page, text }: { runner: RunnerInfo; page: Page; text: ReactNode }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const name = (id: string) => page.info.providers.find((p) => p.id === id)?.name ?? id
  async function signOut() {
    const account = r.account || r.signed_in.map(name).join(', ')
    const lost = r.providers.filter((id) => r.ready[id] === 'sign-in').map(name)
    const said = [t.providers.signOut.confirm(r.name, account), lost.length ? t.providers.signOut.thenNothing(lost) : t.providers.signOut.thenKeys]
    if (!page.info.docker && !page.info.agent_user) said.push(t.providers.signOut.sameUser(r.name))
    if (!confirm(said.join('\n\n'))) return
    setBusy(true)
    setError('')
    try {
      await api.signOutRunner(r.id)
    } catch (err) {
      setError(errorText(err))
    }
    await Promise.resolve(page.onChanged(true))
    setBusy(false)
  }
  return (
    <div className="runner-signed-in">
      <p>{text}</p>
      {/* Every runner signs out by itself: opencode too, of what it keeps. */}
      <button className="ghost small-btn" onClick={signOut} disabled={busy}>
        {busy ? t.providers.signOut.signingOut : t.providers.signOut.button}
      </button>
      {error && <p className="form-error">{error}</p>}
    </div>
  )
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
// here. One runner signs in at a time. The command that does the same in a
// terminal is under it.
function SignInRunner({ runner: r, page }: { runner: RunnerInfo; page: Page }) {
  const { info, signInActions: actions } = page
  const signIn = page.signIn?.runner === r.id ? page.signIn : null
  const other = !!page.signIn?.running && page.signIn.runner !== r.id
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
  const terminal = (
    <p className="muted small">
      {t.providers.install.orInTerminal(<code>{asAgentUser(info, signInCommand(info, r.id))}</code>, <strong>{t.providers.page.checkAgain}</strong>)}
    </p>
  )
  if (!r.sign_in) return terminal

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
                  <input value={code} onChange={(e) => setCode(e.target.value)} aria-label={t.providers.signIn.codeLabel} autoComplete="off" spellCheck={false} />
                  <button className="primary small-btn" disabled={!code.trim() || sending || sent}>
                    {t.providers.signIn.send}
                  </button>
                </form>
                {sent ? <p className="muted small">{t.providers.signIn.checking}</p> : answer && <p className="form-error">{answer}</p>}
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
        {!signIn.paste && r.sign_in.provider === 'openai' && <p className="muted small">{t.providers.signIn.chatgptNote}</p>}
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
      <div className="runner-install-head">
        <button className="primary small-btn" onClick={() => act(() => actions.start(r.id))} disabled={other} title={other ? t.providers.signIn.another : undefined}>
          {t.providers.signIn.button(plan)}
        </button>
        <span className="muted small">{t.providers.signIn.note(plan)}</span>
      </div>
      {failed && <p className="form-error">{failed}</p>}
      {terminal}
    </div>
  )
}

// ProviderSetting is the company's key for a provider, or for Ollama its
// address: a button that adds it (quiet: not the page's main one); or how
// it is set up, with a check that it works, and changing or removing it.
function ProviderSetting({ provider: id, page, quiet = false }: { provider: string; page: Page; quiet?: boolean }) {
  const p = page.provider(id)
  const [check, setCheck] = useState<{ ok: boolean; text: string } | null>(null)
  const [checking, setChecking] = useState(false)
  if (!p) return null
  if (!p.added) {
    return (
      <div>
        <button className={`${quiet ? 'ghost' : 'primary'} small-btn`} onClick={() => page.edit(id)}>
          {p.local ? t.providers.key.setAddress : t.providers.key.add}
        </button>
      </div>
    )
  }
  async function run() {
    setChecking(true)
    try {
      const r = await api.models(id, true)
      setCheck(r.error ? { ok: false, text: r.error } : { ok: true, text: t.providers.added.works(r.models.length) })
    } catch (err) {
      setCheck({ ok: false, text: errorText(err) })
    }
    setChecking(false)
  }
  async function remove() {
    if (!p || !confirm(t.providers.added.confirmRemove(p.name))) return
    await api.removeProvider(id).catch(() => {})
    page.onRemoved()
  }
  const answering = page.answering(id)
  return (
    <div className="key-line">
      <p>
        {p.local ? <code>{p.address}</code> : <code>{p.key_hint}</code>}{' '}
        {p.local && <span className={`badge ${answering ? 'done' : 'queued'}`}>{answering ? t.providers.added.answering : t.providers.added.notAnswering}</span>} ·{' '}
        {t.providers.added.added(p.updated_by, ago(p.updated_at))}
      </p>
      <div className="key-line-actions">
        <button className="ghost small-btn" onClick={run} disabled={checking}>
          {checking ? t.common.checking : t.providers.added.check}
        </button>
        <button className="ghost small-btn" onClick={() => page.edit(id)}>
          {p.local ? t.providers.added.changeAddress : t.providers.added.replaceKey}
        </button>
        <button className="ghost small-btn" onClick={remove}>
          {t.common.remove}
        </button>
      </div>
      {check && <p className={check.ok ? 'form-ok' : 'form-error'}>{check.text}</p>}
    </div>
  )
}

// KeyDialog adds a provider's key, or for Ollama its address, or changes
// it, in two steps: give it, which Swarble checks with the provider, and
// see the models it gives agents. usedBy says which runners use it.
function KeyDialog({
  provider: p,
  usedBy,
  hasAgents,
  onSaved,
  onClose,
}: {
  provider: Provider
  usedBy: string
  hasAgents: boolean
  onSaved: () => void
  onClose: () => void
}) {
  const [value, setValue] = useState(p.local ? p.address : '')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<{ text: string; canForce: boolean } | null>(null)
  const [done, setDone] = useState<{ provider: Provider; models: string[] } | null>(null)

  async function connect(e?: FormEvent, force = false) {
    e?.preventDefault()
    setBusy(true)
    setError(null)
    try {
      const r = await api.setProvider(p.id, p.local ? { address: value, force } : { key: value, force })
      setDone(r)
      onSaved()
    } catch (err) {
      setError({ text: errorText(err), canForce: err instanceof ApiError && err.status === 502 })
    }
    setBusy(false)
  }

  const step = done ? 2 : 1
  const info = about()[p.id]
  const title = done ? t.providers.add.isAdded(p.name) : p.added ? t.providers.add.changing(p.name) : t.providers.add.adding(p.name)

  return (
    <Dialog title={title} onClose={onClose} wide>
      <ol className="steps" aria-label={t.providers.add.steps}>
        {[p.local ? t.providers.add.stepAddress : t.providers.add.apiKey, t.common.done].map((label, i) => (
          <li key={label} aria-current={step === i + 1 ? 'step' : undefined} className={step > i + 1 ? 'done' : undefined}>
            <span className="step-dot">{step > i + 1 ? <CheckIcon size={13} /> : i + 1}</span>
            {label}
          </li>
        ))}
      </ol>

      {step === 1 && (
        <form className="form" onSubmit={connect}>
          <p className="muted">{info?.text}</p>
          {p.local ? (
            <label className="field">
              <span>{t.providers.add.ollamaAddress}</span>
              <input value={value} onChange={(e) => setValue(e.target.value)} placeholder="http://127.0.0.1:11434" required data-autofocus /* i18n-ignore: an address */ />
              <span className="field-help">{t.providers.add.ollamaHelp(<code>http://127.0.0.1:11434</code>) /* i18n-ignore */}</span>
            </label>
          ) : (
            <label className="field">
              <span>{t.providers.add.apiKey}</span>
              <input type="password" value={value} onChange={(e) => setValue(e.target.value)} placeholder={t.providers.add.pasteKey(p.name)} autoComplete="off" required data-autofocus />
              <span className="field-help">
                {t.providers.add.makeKey(
                  info?.keyWhere ?? '',
                  info?.keyURL && (
                    <a href={info.keyURL} target="_blank" rel="noreferrer">
                      {t.common.open} ↗
                    </a>
                  ),
                )}
                {p.has_key && ` ${t.providers.add.replacesKey(p.key_hint)}`}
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
            <button type="button" className="ghost" onClick={onClose}>
              {t.common.cancel}
            </button>
            <button className="primary" disabled={busy || !value.trim()}>
              {busy ? t.common.checking : t.providers.add.checkAndSave}
            </button>
          </div>
        </form>
      )}

      {step === 2 && done && (
        <div className="form">
          <p className="banner ok">
            <CheckIcon />
            <span>{done.models.length ? t.providers.add.answered(done.provider.name, done.models.length, usedBy) : t.providers.add.savedUnchecked(usedBy)}</span>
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
