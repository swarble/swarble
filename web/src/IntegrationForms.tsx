import { useCallback, useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { api, type Integration, type IntegrationTest, type IntegrationType, type TelegramChat, type TelegramLink } from './api'
import { SlackMark, TelegramMark } from './IntegrationMarks'
import { CopyField, Dialog, errorText } from './ui'

// The dialogs that connect each kind of integration, or change one: a
// guided form for each kind, and for the rest the settings as they are
// (GenericIntegrationDialog). Each tests the connection before saving, and
// lists what the account can see, to pick what agents work on.

/** What a dialog that adds an integration of a kind, or changes one, is given. */
export type ConnectProps = {
  type: IntegrationType
  integration?: Integration
  onClose: () => void
  onSaved: (saved: Integration) => void
}

/**
 * Connects an integration from the settings its kind takes: each field as it is (a line, a key file to paste or choose, a
 * checkbox, a choice), with its help; not those Swarble fills in by itself (by_connect), nor those hidden. Testing the
 * connection fills in what follows from it, and offers what it found to pick from, for the setting of what agents work on.
 * intro goes over the fields.
 */
export function GenericIntegrationDialog({
  type: t,
  integration: i,
  intro,
  hide = [],
  onClose,
  onSaved,
}: ConnectProps & { intro?: ReactNode; hide?: string[] }) {
  const [name, setName] = useState(i?.name ?? '')
  const [values, setValues] = useState<Record<string, string>>(() =>
    Object.fromEntries(t.fields.map((f) => [f.key, f.secret ? '' : (i?.values[f.key] ?? f.default ?? '')])),
  )
  const [busy, setBusy] = useState(false)
  const [result, setResult] = useState<IntegrationTest | null>(null)
  const secretSet = (key: string) => !!i?.secrets_set[key]
  const set = (key: string, v: string) => setValues((x) => ({ ...x, [key]: v }))

  // Secret fields left empty keep the stored value, so they aren't sent; nor is what Swarble fills in by itself.
  const typed = t.fields.filter((f) => !f.by_connect)
  const shown = typed.filter((f) => !hide.includes(f.key))
  const payload = () => Object.fromEntries(typed.filter((f) => !(f.secret && values[f.key] === '' && secretSet(f.key))).map((f) => [f.key, values[f.key]]))
  const missing = typed.some((f) => f.required && !values[f.key].trim() && !(f.secret && secretSet(f.key))) || (!!i && !name.trim())

  async function act(action: () => Promise<void>) {
    setBusy(true)
    setResult(null)
    try {
      await action()
    } catch (err) {
      setResult({ ok: false, message: errorText(err) })
    } finally {
      setBusy(false)
    }
  }

  const save = (e: FormEvent) => {
    e.preventDefault()
    void act(async () => {
      const saved = i ? await api.updateIntegration(i.id, { name, values: payload() }) : await api.addIntegration({ type: t.type, name, values: payload() })
      onSaved(saved)
    })
  }

  const test = () =>
    act(async () => {
      const res = await api.testIntegration(i ? { id: i.id, values: payload() } : { type: t.type, values: payload() })
      setResult(res)
      // What follows from the connection fills its (non-secret) settings.
      const fill = Object.entries(res.fill ?? {}).filter(([k]) => t.fields.some((f) => f.key === k && !f.secret))
      if (res.ok && fill.length > 0) setValues((x) => ({ ...x, ...Object.fromEntries(fill) }))
    })

  const choices = result?.ok && result.field ? (result.choices ?? []) : []
  const listOf = (v: string) =>
    v
      .split(',')
      .map((x) => x.trim())
      .filter(Boolean)
  const toggleChoice = (field: string, id: string, on: boolean) => {
    const now = listOf(values[field] ?? '')
    set(field, (on ? [...now.filter((x) => x !== id), id] : now.filter((x) => x !== id)).join(', '))
  }

  return (
    <Dialog title={i ? `Change ${i.name}` : `Connect ${t.name}`} onClose={onClose} wide>
      <form className="form" onSubmit={save}>
        <p className="muted small">{t.description}</p>
        {intro}
        {shown.map((f, n) => {
          const help = (f.help || f.help_url) && (
            <span className="field-help">
              {f.help}{' '}
              {f.help_url && (
                <a href={f.help_url} target="_blank" rel="noreferrer">
                  Open ↗
                </a>
              )}
            </span>
          )
          if (f.kind === 'checkbox') {
            return (
              <div key={f.key} className="field">
                <label className="check">
                  <input type="checkbox" checked={values[f.key] === 'true'} onChange={(e) => set(f.key, e.target.checked ? 'true' : '')} />
                  <span>
                    {f.label}
                    {f.help && <small>{f.help}</small>}
                  </span>
                </label>
              </div>
            )
          }
          const picks = choices.length > 0 && result?.field === f.key
          return (
            <div key={f.key} className="field">
              <label htmlFor={`field-${f.key}`}>
                <span>
                  {f.label}
                  {!f.required && <span className="muted optional"> optional</span>}
                </span>
              </label>
              {f.kind === 'select' ? (
                <select id={`field-${f.key}`} value={values[f.key]} onChange={(e) => set(f.key, e.target.value)}>
                  {!f.required && <option value="">None</option>}
                  {(f.options ?? []).map((o) => (
                    <option key={o.value} value={o.value}>
                      {o.label}
                    </option>
                  ))}
                </select>
              ) : f.kind === 'textarea' ? (
                <KeyField
                  id={`field-${f.key}`}
                  value={values[f.key]}
                  onChange={(v) => set(f.key, v)}
                  secret={f.secret}
                  saved={f.secret && secretSet(f.key)}
                  placeholder={f.placeholder}
                />
              ) : (
                <input
                  id={`field-${f.key}`}
                  type={f.secret ? 'password' : 'text'}
                  className={f.secret || f.list ? 'mono' : undefined}
                  value={values[f.key]}
                  onChange={(e) => set(f.key, e.target.value)}
                  placeholder={f.secret && secretSet(f.key) ? 'Saved. Type a new one to replace it' : f.placeholder}
                  autoComplete={f.secret ? 'new-password' : 'off'}
                  spellCheck={false}
                  data-autofocus={!i && n === 0 ? true : undefined}
                />
              )}
              {help}
              {picks && (
                <div className="picker" role="group" aria-label={`Pick ${f.label.toLowerCase()}`}>
                  <p className="small">
                    Found when connecting: pick those agents work on{listOf(values[f.key]).length === 0 ? ' (none picked is every one)' : ''}.
                  </p>
                  <ul className="picker-list">
                    {choices.map((c) => (
                      <li key={c.id}>
                        <label className={`picker-item${listOf(values[f.key]).includes(c.id) ? ' on' : ''}`}>
                          <input type="checkbox" checked={listOf(values[f.key]).includes(c.id)} onChange={(e) => toggleChoice(f.key, c.id, e.target.checked)} />
                          <span className="picker-text">{c.name}</span>
                          {(c.name !== c.id || c.detail) && (
                            <span className="muted small">
                              {c.name !== c.id && c.id}
                              {c.name !== c.id && c.detail && ' · '}
                              {c.detail}
                            </span>
                          )}
                        </label>
                      </li>
                    ))}
                  </ul>
                </div>
              )}
            </div>
          )
        })}
        <NameField name={name} onChange={setName} adding={!i} placeholder={`Named after the account if empty, like “${t.name}”`} />
        {result && <p className={result.ok ? 'banner ok' : 'banner err'}>{result.message}</p>}
        <div className="form-actions">
          <button type="button" className="ghost" onClick={onClose} disabled={busy}>
            Cancel
          </button>
          <button type="button" className={result?.ok ? 'ghost' : 'primary'} onClick={test} disabled={busy || missing}>
            {busy && !result ? 'Connecting…' : result?.ok ? 'Test again' : 'Connect'}
          </button>
          <button className={result?.ok ? 'primary' : 'ghost'} disabled={busy || missing}>
            {i ? 'Save' : `Add ${t.name}`}
          </button>
        </div>
      </form>
    </Dialog>
  )
}

/** An integration's name, which agents' settings show. */
export function NameField({ name, onChange, adding, placeholder }: { name: string; onChange: (n: string) => void; adding: boolean; placeholder: string }) {
  return (
    <label className="field">
      <span>
        Name{adding && <span className="muted optional"> optional</span>}
      </span>
      <input value={name} onChange={(e) => onChange(e.target.value)} maxLength={60} placeholder={placeholder} required={!adding} />
      <span className="field-help">Agents’ settings show this name, so make it tell your connections apart.</span>
    </label>
  )
}

/**
 * A key file's setting, such as a service account's JSON key: pasted, or read from the file chosen. A service account's
 * key says whose it is.
 */
export function KeyField({
  id,
  value,
  onChange,
  secret,
  saved,
  placeholder,
}: {
  id: string
  value: string
  onChange: (v: string) => void
  secret: boolean
  /** A key is saved already, which an empty field keeps. */
  saved: boolean
  placeholder?: string
}) {
  const pick = useRef<HTMLInputElement>(null)
  const account = keyAccount(value.trim())
  return (
    <>
      <textarea
        id={id}
        className={secret ? 'mono secret-text' : 'mono'}
        rows={3}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={saved ? 'Saved. Paste a new one, or choose its file, to replace it' : (placeholder ?? 'Paste it, or choose its file')}
        spellCheck={false}
        autoComplete="off"
      />
      <span className="connect-row">
        <button type="button" className="ghost small-btn" onClick={() => pick.current?.click()}>
          Choose the file…
        </button>
        <input
          ref={pick}
          type="file"
          accept=".json,.p8,.pem,.txt,application/json,text/plain"
          hidden
          onChange={(e) => {
            const file = e.target.files?.[0]
            if (file && file.size < 64 << 10) void file.text().then((text) => onChange(text.trim()))
            e.target.value = ''
          }}
        />
        {account && (
          <span className="muted small">
            The key of <code>{account}</code>
          </span>
        )}
      </span>
    </>
  )
}

/** The email of the service account whose JSON key this is, or '' if it isn't one. */
export function keyAccount(key: string) {
  try {
    const k = JSON.parse(key) as { type?: unknown; client_email?: unknown }
    return k.type === 'service_account' && typeof k.client_email === 'string' ? k.client_email : ''
  } catch {
    return ''
  }
}

/** A connection test's result: what it connected to, or why it didn't, with what to check. */
function TestResultLine({ result, hint }: { result: IntegrationTest | null; hint?: ReactNode }) {
  if (!result) return null
  return (
    <div className={result.ok ? 'banner ok' : 'banner err'} role="status">
      <span>
        {result.message}
        {!result.ok && hint && <span className="banner-hint">{hint}</span>}
      </span>
    </div>
  )
}

/** Runs what a connect dialog does, keeping its busy state and the result of its test, or why it failed. */
function useConnect() {
  const [busy, setBusy] = useState(false)
  const [result, setResult] = useState<IntegrationTest | null>(null)
  async function act(action: () => Promise<void>) {
    setBusy(true)
    try {
      await action()
    } catch (err) {
      setResult({ ok: false, message: errorText(err) })
    } finally {
      setBusy(false)
    }
  }
  return { busy, result, setResult, act }
}

/** A list to pick from, as a connection test found it, with a filter when it is long. */
function Picker<T>({
  intro,
  items,
  keyOf,
  text,
  picked,
  onToggle,
  render,
  what,
}: {
  intro: ReactNode
  items: T[]
  keyOf: (x: T) => string
  text: (x: T) => string
  picked: (x: T) => boolean
  onToggle: (x: T, on: boolean) => void
  render: (x: T) => ReactNode
  what: string
}) {
  const [filter, setFilter] = useState('')
  if (items.length === 0) return null
  const shown = filter ? items.filter((x) => text(x).toLowerCase().includes(filter.toLowerCase())) : items
  return (
    <div className="picker">
      <p className="small">{intro}</p>
      {items.length > 8 && (
        <input className="picker-filter" value={filter} onChange={(e) => setFilter(e.target.value)} placeholder={`Filter ${what}`} aria-label={`Filter ${what}`} />
      )}
      <ul className="picker-list">
        {shown.map((x) => (
          <li key={keyOf(x)}>
            <label className={`picker-item${picked(x) ? ' on' : ''}`}>
              <input type="checkbox" checked={picked(x)} onChange={(e) => onToggle(x, e.target.checked)} />
              {render(x)}
            </label>
          </li>
        ))}
        {shown.length === 0 && <li className="muted small">Nothing matches.</li>}
      </ul>
    </div>
  )
}

/** The buttons at a connect dialog's foot. */
function ConnectActions({ busy, ready, adding, name, onClose }: { busy: boolean; ready: boolean; adding: boolean; name: string; onClose: () => void }) {
  return (
    <div className="form-actions">
      <button type="button" className="ghost" onClick={onClose} disabled={busy}>
        Cancel
      </button>
      <button className="primary" disabled={busy || !ready}>
        {adding ? `Add ${name}` : 'Save'}
      </button>
    </div>
  )
}

/** The button that tests a connection, and what to do first if it can't yet. */
function ConnectButton({ busy, ready, result, notReady, before }: { busy: boolean; ready: boolean; result: IntegrationTest | null; notReady: string; before?: string }) {
  return (
    <div className="connect-row">
      <button type="submit" formNoValidate name="connect" className={result?.ok ? 'ghost' : 'primary'} disabled={busy || !ready}>
        {busy && !result ? 'Connecting…' : result?.ok ? 'Connect again' : 'Connect'}
      </button>
      {!ready && <span className="muted small">{notReady}</span>}
      {ready && !result && before && <span className="muted small">{before}</span>}
    </div>
  )
}

/** A step of a connect dialog: its title, and done when what it asks for is there. */
function Step({ title, done, children }: { title: string; done: boolean; children: ReactNode }) {
  return (
    <li className={`connect-step${done ? ' done' : ''}`}>
      <h3>{title}</h3>
      {children}
    </li>
  )
}

/** A link that opens a page of the service's, in a new tab. */
function Out({ href, children }: { href: string; children: ReactNode }) {
  return (
    <a className="ghost small-btn" href={href} target="_blank" rel="noreferrer">
      {children} ↗
    </a>
  )
}

/**
 * Which button submitted a connect dialog's form: Connect ("connect") tests the connection, the other saves. Enter in a
 * field tests, as Connect comes first.
 */
function submitter(e: FormEvent) {
  return ((e.nativeEvent as SubmitEvent).submitter as HTMLButtonElement | null)?.name
}

/** "https://Acme.atlassian.net/browse/PROJ-1" → "acme.atlassian.net", as the server does. */
function siteOf(v: string) {
  return v
    .trim()
    .toLowerCase()
    .replace(/^https?:\/\//, '')
    .replace(/[/?#].*$/, '')
}

const keysOf = (v: string) =>
  v
    .split(/[\s,;]+/)
    .map((k) => k.trim().toUpperCase())
    .filter(Boolean)

/**
 * Connects a Jira Cloud site in three steps: the site, an API token (with how to make one), and a connection test that
 * lists the account's projects to pick from.
 */
export function JiraConnect({ type: t, integration: i, onClose, onSaved }: ConnectProps) {
  const [site, setSite] = useState(i?.values.site ?? '')
  const [email, setEmail] = useState(i?.values.email ?? '')
  const [token, setToken] = useState('')
  const [projects, setProjects] = useState(i?.values.projects ?? '')
  const [name, setName] = useState(i?.name ?? '')
  const { busy, result, setResult, act } = useConnect()
  const tokenSaved = !!i?.secrets_set.api_token
  const ready = !!siteOf(site) && !!email.trim() && (!!token.trim() || tokenSaved)
  const picked = keysOf(projects)

  const values = () => {
    const v: Record<string, string> = { site: siteOf(site), email: email.trim(), projects }
    if (token.trim() || !tokenSaved) v.api_token = token.trim()
    return v
  }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (submitter(e) === 'connect') {
      void act(async () => {
        setResult(null)
        setResult(await api.testIntegration(i ? { id: i.id, values: values() } : { type: t.type, values: values() }))
      })
      return
    }
    void act(async () => onSaved(i ? await api.updateIntegration(i.id, { name, values: values() }) : await api.addIntegration({ type: t.type, name, values: values() })))
  }

  const togglePick = (key: string, on: boolean) => setProjects((on ? [...picked.filter((k) => k !== key), key] : picked.filter((k) => k !== key)).join(', '))
  const listed = (result?.ok ? result.projects : undefined) ?? []
  const label = siteOf(site).split('.')[0]

  return (
    <Dialog title={i ? `Change ${i.name}` : 'Connect Jira'} onClose={onClose} wide>
      <form className="form" onSubmit={submit}>
        <p className="muted small">
          Agents work on Jira through an Atlassian account’s API token. They see what the account sees, and create, change, move and comment on
          issues as far as its Jira permissions allow. They can’t delete anything.
        </p>
        <ol className="connect-flow">
          <Step title="Your Jira site" done={!!siteOf(site)}>
            <label className="field">
              <input
                value={site}
                onChange={(e) => setSite(e.target.value)}
                onBlur={() => setSite((v) => siteOf(v))}
                placeholder="your-company.atlassian.net"
                aria-label="Jira site"
                spellCheck={false}
                autoComplete="off"
                data-autofocus={i ? undefined : true}
              />
              <span className="field-help">The address you open Jira at. Pasting any Jira link (like an issue’s) works too.</span>
            </label>
          </Step>
          <Step title="An API token" done={!!email.trim() && (!!token.trim() || tokenSaved)}>
            <ol className="how-to">
              <li>
                <Out href={t.fields.find((f) => f.key === 'api_token')?.help_url ?? 'https://id.atlassian.com/manage-profile/security/api-tokens'}>
                  Open Atlassian API tokens
                </Out>{' '}
                and sign in with the account agents should use. They’ll see what it sees.
              </li>
              <li>
                Click <strong>Create API token</strong>, name it <em>Swarble</em>, choose how long it lasts, and click <strong>Create</strong>.
              </li>
              <li>
                Click <strong>Copy</strong>, and paste the token here with the account’s email.
              </li>
            </ol>
            <div className="field-row">
              <label className="field">
                <span>Account email</span>
                <input value={email} onChange={(e) => setEmail(e.target.value)} placeholder="you@company.com" type="email" autoComplete="off" spellCheck={false} />
              </label>
              <label className="field">
                <span>API token</span>
                <input
                  type="password"
                  className="mono"
                  value={token}
                  onChange={(e) => setToken(e.target.value)}
                  placeholder={tokenSaved ? 'Saved. Paste a new one to replace it' : 'Paste the token'}
                  autoComplete="new-password"
                  spellCheck={false}
                />
              </label>
            </div>
          </Step>
          <Step title="Connect and pick projects" done={!!result?.ok}>
            <ConnectButton busy={busy} ready={ready} result={result} notReady="Fill in the site, email and token first." />
            <TestResultLine
              result={result}
              hint="Check that the site is right, that the email is the account the token belongs to, and that the whole token was pasted. Tokens can expire: make a new one if it’s old."
            />
            <Picker
              intro="Pick the projects agents work on. Their Jira tools reach only these."
              items={listed}
              keyOf={(p) => p.key}
              text={(p) => `${p.key} ${p.name}`}
              picked={(p) => picked.includes(p.key)}
              onToggle={(p, on) => togglePick(p.key, on)}
              render={(p) => (
                <>
                  <code>{p.key}</code>
                  <span className="picker-text">{p.name}</span>
                </>
              )}
              what="projects"
            />
            <label className="field">
              <span>
                Projects to work on <span className="muted optional">optional</span>
              </span>
              <input className="mono" value={projects} onChange={(e) => setProjects(e.target.value)} placeholder="PROJ, OPS" spellCheck={false} autoComplete="off" />
              <span className="field-help">
                {listed.length > 0 ? 'Picked above, or type keys.' : 'Project keys, or connect to pick them from a list.'} Empty means every project the
                account sees.
              </span>
            </label>
          </Step>
        </ol>
        <NameField name={name} onChange={setName} adding={!i} placeholder={label ? `${label.charAt(0).toUpperCase()}${label.slice(1)} Jira` : 'Acme Jira'} />
        <details className="details-note">
          <summary>Why a token, not “Sign in with Atlassian”?</summary>
          <p className="muted small">
            Signing in with Atlassian needs an app registered in Atlassian’s developer console for each Swarble server, with its own secrets and
            callback address. An API token works right away, belongs to one account you choose, and you can revoke it any time on the same
            Atlassian page.
          </p>
        </details>
        <ConnectActions busy={busy} ready={ready && (!i || !!name.trim())} adding={!i} name="Jira" onClose={onClose} />
      </form>
    </Dialog>
  )
}

/** "https://github.com/Acme/Web.git" → "Acme/Web"; a list of them is separated by commas. */
const reposOf = (v: string) =>
  v
    .split(/[\s,;]+/)
    .map((r) =>
      r
        .trim()
        .replace(/^https?:\/\//, '')
        .replace(/^github\.com\//i, '')
        .replace(/\.git$/, '')
        .replace(/\/+$/, ''),
    )
    .filter(Boolean)

const sameRepo = (a: string, b: string) => a.toLowerCase() === b.toLowerCase()

/**
 * Connects a GitHub account in two steps: a fine-grained access token (with what to pick on GitHub's page), and a
 * connection test that lists the repositories it reaches to pick from.
 */
export function GitHubConnect({ type: t, integration: i, onClose, onSaved }: ConnectProps) {
  const [token, setToken] = useState('')
  const [account, setAccount] = useState(i?.values.account ?? '')
  const [repos, setRepos] = useState(i?.values.repos ?? '')
  const [name, setName] = useState(i?.name ?? '')
  const { busy, result, setResult, act } = useConnect()
  const tokenSaved = !!i?.secrets_set.token
  const ready = !!token.trim() || tokenSaved
  const picked = reposOf(repos)

  const values = () => {
    const v: Record<string, string> = { account, repos: picked.join(', ') }
    if (token.trim() || !tokenSaved) v.token = token.trim()
    return v
  }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (submitter(e) === 'connect') {
      void act(async () => {
        setResult(null)
        const res = await api.testIntegration(i ? { id: i.id, values: values() } : { type: t.type, values: values() })
        setResult(res)
        if (res.ok && res.account) setAccount(res.account.login)
      })
      return
    }
    void act(async () => onSaved(i ? await api.updateIntegration(i.id, { name, values: values() }) : await api.addIntegration({ type: t.type, name, values: values() })))
  }

  const togglePick = (repo: string, on: boolean) =>
    setRepos((on ? [...picked.filter((r) => !sameRepo(r, repo)), repo] : picked.filter((r) => !sameRepo(r, repo))).join(', '))
  const listed = (result?.ok ? result.repositories : undefined) ?? []
  const owner = picked[0]?.split('/')[0] || account

  return (
    <Dialog title={i ? `Change ${i.name}` : 'Connect GitHub'} onClose={onClose} wide>
      <form className="form" onSubmit={submit}>
        <p className="muted small">
          Agents read and search repositories, issues and pull requests, open and change issues, open pull requests and comment, with an access
          token that stays in Swarble. They can’t merge or close pull requests. To push code, give an agent a code repository too (Settings → Code
          repositories).
        </p>
        <ol className="connect-flow">
          <Step title="An access token" done={ready}>
            <ol className="how-to">
              <li>
                <Out href={t.fields.find((f) => f.key === 'token')?.help_url ?? 'https://github.com/settings/personal-access-tokens/new'}>
                  Open GitHub’s new token page
                </Out>{' '}
                signed in as the account agents should work as.
              </li>
              <li>
                Name it <em>Swarble</em> and pick when it expires. Under <strong>Repository access</strong>, choose <strong>Only select repositories</strong>{' '}
                and pick the ones agents may work on.
              </li>
              <li>
                Under <strong>Permissions</strong>, set <strong>Contents</strong>, <strong>Issues</strong> and <strong>Pull requests</strong> to{' '}
                <strong>Read and write</strong>.
              </li>
              <li>
                Click <strong>Generate token</strong>, copy it, and paste it here.
              </li>
            </ol>
            <label className="field">
              <span>Access token</span>
              <input
                type="password"
                className="mono"
                value={token}
                onChange={(e) => setToken(e.target.value)}
                placeholder={tokenSaved ? 'Saved. Paste a new one to replace it' : 'github_pat_…'}
                autoComplete="new-password"
                spellCheck={false}
                data-autofocus={i ? undefined : true}
              />
            </label>
          </Step>
          <Step title="Connect and pick repositories" done={!!result?.ok}>
            <ConnectButton busy={busy} ready={ready} result={result} notReady="Paste the token first." before={account ? `Connected before as @${account}.` : undefined} />
            <TestResultLine
              result={result}
              hint="Check that the whole token was pasted and that it hasn’t expired or been revoked. Organizations may need to approve fine-grained tokens before they work."
            />
            <Picker
              intro="Pick the repositories agents work on. Their GitHub tools reach only these."
              items={listed}
              keyOf={(r) => r.full_name}
              text={(r) => `${r.full_name} ${r.description ?? ''}`}
              picked={(r) => picked.some((x) => sameRepo(x, r.full_name))}
              onToggle={(r, on) => togglePick(r.full_name, on)}
              render={(r) => (
                <>
                  <code>{r.full_name}</code>
                  <span className="muted small">{r.private ? 'private' : 'public'}</span>
                </>
              )}
              what="repositories"
            />
            <label className="field">
              <span>
                Repositories to work on <span className="muted optional">optional</span>
              </span>
              <input className="mono" value={repos} onChange={(e) => setRepos(e.target.value)} placeholder="acme/web, acme/api" spellCheck={false} autoComplete="off" />
              <span className="field-help">
                {listed.length > 0 ? 'Picked above, or type owner/name.' : 'owner/name, or connect to pick them from a list.'} Empty means every
                repository the token reaches.
              </span>
            </label>
          </Step>
        </ol>
        <NameField name={name} onChange={setName} adding={!i} placeholder={owner ? `${owner.charAt(0).toUpperCase()}${owner.slice(1)} GitHub` : 'Acme GitHub'} />
        <details className="details-note">
          <summary>Why a token, not “Sign in with GitHub”?</summary>
          <p className="muted small">
            Signing in with GitHub needs an app registered on GitHub for each Swarble server, with its own secret and callback address. A
            fine-grained token works right away, reaches only the repositories and permissions you picked, and you can revoke it any time on
            GitHub’s token page.
          </p>
        </details>
        <ConnectActions busy={busy} ready={ready && (!i || !!name.trim())} adding={!i} name="GitHub" onClose={onClose} />
      </form>
    </Dialog>
  )
}

/** "you@gmail.com, abc@group.calendar.google.com" → the calendar IDs, as the server writes them. */
const calendarIdsOf = (v: string) =>
  v
    .split(/[\s,;]+/)
    .map((x) => x.trim())
    .filter(Boolean)

/** "Home, Work" → the calendar names. */
const calendarNamesOf = (v: string) =>
  v
    .split(',')
    .map((x) => x.trim())
    .filter(Boolean)

/**
 * Connects Google calendars in three steps: a Google Cloud service account's JSON key (with how to make one), sharing the
 * calendars with the service account, and a connection test that finds them.
 */
export function GoogleCalendarConnect({ type: t, integration: i, onClose, onSaved }: ConnectProps) {
  const sa = useServiceAccountKey(i)
  const [calendars, setCalendars] = useState(i?.values.calendars ?? '')
  const [name, setName] = useState(i?.name ?? '')
  const { busy, result, setResult, act } = useConnect()
  const { account, ready } = sa
  const picked = calendarIdsOf(calendars)

  const values = () => ({ ...sa.values(), calendars: picked.join(', ') })

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (submitter(e) === 'connect') {
      void act(async () => {
        setResult(null)
        setResult(await api.testIntegration(i ? { id: i.id, values: values() } : { type: t.type, values: values() }))
      })
      return
    }
    void act(async () => onSaved(i ? await api.updateIntegration(i.id, { name, values: values() }) : await api.addIntegration({ type: t.type, name, values: values() })))
  }

  return (
    <Dialog title={i ? `Change ${i.name}` : 'Connect Google Calendar'} onClose={onClose} wide>
      <form className="form" onSubmit={submit}>
        <p className="muted small">
          Agents find, add and change events on the Google calendars you share with a service account: a Google Cloud account of their own,
          which sees only what you share with it. They can’t delete events or invite people.
        </p>
        <ol className="connect-flow">
          <Step title="A service account" done={ready}>
            <ol className="how-to">
              <li>
                <Out href="https://console.cloud.google.com/apis/library/calendar-json.googleapis.com">Turn on the Google Calendar API</Out> in a Google
                Cloud project of yours. Make one there if you have none; this costs nothing.
              </li>
              <li>
                <Out href={t.fields.find((f) => f.key === 'service_account_key')?.help_url ?? 'https://console.cloud.google.com/iam-admin/serviceaccounts'}>
                  Open Service accounts
                </Out>{' '}
                in that project, click <strong>Create service account</strong>, name it <em>swarble</em>, and click <strong>Done</strong>. It needs no
                roles.
              </li>
              <li>
                Open it, then <strong>Keys</strong> → <strong>Add key</strong> → <strong>Create new key</strong> → <strong>JSON</strong>. A key file
                downloads: choose it here.
              </li>
            </ol>
            <ServiceAccountKeyField sa={sa} onChosen={() => setResult(null)} />
          </Step>
          <Step title="Share your calendars with it" done={picked.length > 0}>
            <ol className="how-to">
              <li>
                In{' '}
                <a href="https://calendar.google.com/calendar/r/settings" target="_blank" rel="noreferrer">
                  Google Calendar ↗
                </a>
                , open the calendar’s <strong>Settings and sharing</strong>.
              </li>
              <li>
                Under <strong>Share with specific people or groups</strong>, add {account ? <code>{account}</code> : 'the service account’s email'} with{' '}
                <strong>Make changes to events</strong>, and click <strong>Send</strong>.
              </li>
              <li>
                Copy its <strong>Calendar ID</strong>, under <strong>Integrate calendar</strong>. Your main calendar’s is your Gmail address.
              </li>
            </ol>
            {account && <CopyField value={account} label="The service account's email" />}
            <label className="field">
              <span>Calendars</span>
              <input className="mono" value={calendars} onChange={(e) => setCalendars(e.target.value)} placeholder="you@gmail.com" spellCheck={false} autoComplete="off" />
              <span className="field-help">Calendar IDs, separated by commas. Agents reach only these, and add events to the first unless they name another.</span>
            </label>
          </Step>
          <Step title="Connect" done={!!result?.ok}>
            <ConnectButton busy={busy} ready={ready && picked.length > 0} result={result} notReady="Choose the key and enter a calendar first." />
            <TestResultLine result={result} hint="Check that each calendar is shared with the service account, and that the Google Calendar API is on in its project." />
          </Step>
        </ol>
        <NameField name={name} onChange={setName} adding={!i} placeholder="Google Calendar" />
        <ConnectActions busy={busy} ready={ready && picked.length > 0 && (!i || !!name.trim())} adding={!i} name="Google Calendar" onClose={onClose} />
      </form>
    </Dialog>
  )
}

/** The service account key of a Google integration's dialog: the one chosen or pasted, else the one saved, and whose it is. */
function useServiceAccountKey(i?: Integration) {
  const [key, setKey] = useState('')
  const saved = !!i?.secrets_set.service_account_key
  const pasted = key.trim()
  const pastedAccount = keyAccount(pasted)
  const wrong = !!pasted && !pastedAccount
  return {
    key,
    setKey,
    saved,
    pasted,
    wrong,
    /** The service account's email: the new key's, or the saved one's. */
    account: pasted ? pastedAccount : (i?.values.account ?? ''),
    ready: (!!pasted || saved) && !wrong,
    /** What the settings sent carry of the key: a new one, or nothing, which keeps the one saved. */
    values: (): Record<string, string> => (pasted || !saved ? { service_account_key: pasted } : {}),
  }
}

/** A service account's JSON key: its file chosen, or the whole of it pasted, with whose key it is. onChosen follows a file chosen. */
function ServiceAccountKeyField({ sa, onChosen }: { sa: ReturnType<typeof useServiceAccountKey>; onChosen: () => void }) {
  const pick = useRef<HTMLInputElement>(null)
  return (
    <>
      <div className="connect-row">
        <button type="button" className={sa.ready ? 'ghost' : 'primary'} onClick={() => pick.current?.click()}>
          {sa.ready ? 'Choose another' : 'Choose the key file'}
        </button>
        <input
          ref={pick}
          type="file"
          accept="application/json,.json"
          hidden
          onChange={(e) => {
            const file = e.target.files?.[0]
            if (file) void file.text().then((text) => (sa.setKey(text.trim()), onChosen()))
            e.target.value = ''
          }}
        />
        {sa.account && (
          <span className="muted small">
            {sa.pasted ? 'The key of' : 'Saved: the key of'} <code>{sa.account}</code>
          </span>
        )}
      </div>
      <label className="field">
        <span>
          Or paste it <span className="muted optional">the whole file</span>
        </span>
        <input
          type="password"
          className="mono"
          value={sa.key}
          onChange={(e) => sa.setKey(e.target.value)}
          placeholder={sa.saved ? 'Saved. Paste a new one to replace it' : '{ "type": "service_account", … }'}
          autoComplete="new-password"
          spellCheck={false}
        />
        {sa.wrong && <span className="form-error">This isn’t a service account’s JSON key. Choose the file, or paste all of it.</span>}
      </label>
    </>
  )
}

/** A property's ID from its ID, its name in the API or a link to its reports, as the server reads it; else what was typed. */
function propertyIdOf(v: string) {
  const id = v.replace(/^properties\//, '')
  if (/^\d+$/.test(id)) return id
  const fragment = v.includes('analytics.google.com') && v.includes('#') ? v.slice(v.indexOf('#') + 1) : ''
  return /(?:^|[^A-Za-z])p(\d+)(?:[/?&#]|$)/.exec(fragment)?.[1] ?? v
}

/** "properties/123 456" → the property IDs, once each. */
const propertyIdsOf = (v: string) =>
  v
    .split(/[\s,;]+/)
    .filter(Boolean)
    .map(propertyIdOf)
    .filter((id, n, all) => all.indexOf(id) === n)

/**
 * Connects Google Analytics in three steps: a Google Cloud service account's JSON key (with how to make one), adding it to
 * the properties as a Viewer, and a connection test that lists the properties it sees to pick from.
 */
export function GoogleAnalyticsConnect({ type: t, integration: i, onClose, onSaved }: ConnectProps) {
  const sa = useServiceAccountKey(i)
  const [properties, setProperties] = useState(i?.values.properties ?? '')
  const [name, setName] = useState(i?.name ?? '')
  const { busy, result, setResult, act } = useConnect()
  const picked = propertyIdsOf(properties)

  const values = () => ({ ...sa.values(), properties: picked.join(', ') })

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (submitter(e) === 'connect') {
      void act(async () => {
        setResult(null)
        setResult(await api.testIntegration(i ? { id: i.id, values: values() } : { type: t.type, values: values() }))
      })
      return
    }
    void act(async () => onSaved(i ? await api.updateIntegration(i.id, { name, values: values() }) : await api.addIntegration({ type: t.type, name, values: values() })))
  }

  const togglePick = (id: string, on: boolean) => setProperties((on ? [...picked.filter((p) => p !== id), id] : picked.filter((p) => p !== id)).join(', '))
  const listed = result?.ok && result.field === 'properties' ? (result.choices ?? []) : []

  return (
    <Dialog title={i ? `Change ${i.name}` : 'Connect Google Analytics'} onClose={onClose} wide>
      <form className="form" onSubmit={submit}>
        <p className="muted small">
          Agents read your Google Analytics 4 properties through a service account: a Google Cloud account of their own, which sees only the
          properties you add it to. They run reports and look up settings; they can’t change anything in Google Analytics.
        </p>
        <ol className="connect-flow">
          <Step title="A service account" done={sa.ready}>
            <ol className="how-to">
              <li>
                In a Google Cloud project of yours, turn on the{' '}
                <Out href="https://console.cloud.google.com/apis/library/analyticsdata.googleapis.com">Google Analytics Data API</Out> and the{' '}
                <Out href="https://console.cloud.google.com/apis/library/analyticsadmin.googleapis.com">Google Analytics Admin API</Out>. Make a
                project there if you have none; this costs nothing.
              </li>
              <li>
                <Out href={t.fields.find((f) => f.key === 'service_account_key')?.help_url ?? 'https://console.cloud.google.com/iam-admin/serviceaccounts'}>
                  Open Service accounts
                </Out>{' '}
                in that project, click <strong>Create service account</strong>, name it <em>swarble</em>, and click <strong>Done</strong>. It needs no
                roles.
              </li>
              <li>
                Open it, then <strong>Keys</strong> → <strong>Add key</strong> → <strong>Create new key</strong> → <strong>JSON</strong>. A key file
                downloads: choose it here.
              </li>
            </ol>
            <ServiceAccountKeyField sa={sa} onChosen={() => setResult(null)} />
          </Step>
          <Step title="Add it to your properties" done={listed.length > 0}>
            <ol className="how-to">
              <li>
                In{' '}
                <a href="https://analytics.google.com/analytics/web/" target="_blank" rel="noreferrer">
                  Google Analytics ↗
                </a>
                , open the property, then <strong>Admin</strong> → <strong>Property access management</strong>.
              </li>
              <li>
                Click <strong>+</strong> → <strong>Add users</strong>, enter {sa.account ? <code>{sa.account}</code> : 'the service account’s email'}, pick the
                role <strong>Viewer</strong>, and click <strong>Add</strong>. Do so for each property agents should read, or once under{' '}
                <strong>Account access management</strong> for all of the account’s.
              </li>
            </ol>
            {sa.account && <CopyField value={sa.account} label="The service account's email" />}
          </Step>
          <Step title="Connect and pick properties" done={!!result?.ok}>
            <ConnectButton busy={busy} ready={sa.ready} result={result} notReady="Choose the key file first." />
            <TestResultLine
              result={result}
              hint="Check that both APIs are on in the service account’s project, and that it was added to the property as a Viewer. Access can take a few minutes to reach it."
            />
            <Picker
              intro="Pick the properties agents work on. Their Google Analytics tools reach only these; none picked is every one."
              items={listed}
              keyOf={(c) => c.id}
              text={(c) => `${c.name} ${c.id} ${c.detail ?? ''}`}
              picked={(c) => picked.includes(c.id)}
              onToggle={(c, on) => togglePick(c.id, on)}
              render={(c) => (
                <>
                  <span className="picker-text">{c.name}</span>
                  <span className="muted small">
                    {c.id}
                    {c.detail && ` · ${c.detail}`}
                  </span>
                </>
              )}
              what="properties"
            />
            <label className="field">
              <span>
                Properties to work on <span className="muted optional">optional</span>
              </span>
              <input
                className="mono"
                value={properties}
                onChange={(e) => setProperties(e.target.value)}
                placeholder="123456789, 987654321"
                spellCheck={false}
                autoComplete="off"
              />
              <span className="field-help">
                {listed.length > 0 ? 'Picked above, or type IDs.' : 'Property IDs, under Admin → Property details, or links to their reports; or connect to pick them from a list.'}{' '}
                Empty means every property the service account sees.
              </span>
            </label>
          </Step>
        </ol>
        <NameField name={name} onChange={setName} adding={!i} placeholder="Google Analytics" />
        <ConnectActions busy={busy} ready={sa.ready && (!i || !!name.trim())} adding={!i} name="Google Analytics" onClose={onClose} />
      </form>
    </Dialog>
  )
}

/**
 * Connects an Apple Account's iCloud calendars, or a CalDAV server's, in two steps: the account with an app-specific
 * password (with how to make one for iCloud), and a connection test that lists its calendars to pick the ones agents work on.
 */
export function CalDAVConnect({ type: t, integration: i, onClose, onSaved }: ConnectProps) {
  const [other, setOther] = useState(!!i?.values.server)
  const [server, setServer] = useState(i?.values.server ?? '')
  const [username, setUsername] = useState(i?.values.username ?? '')
  const [password, setPassword] = useState('')
  const [calendars, setCalendars] = useState(i?.values.calendars ?? '')
  const [name, setName] = useState(i?.name ?? '')
  const { busy, result, setResult, act } = useConnect()
  const passwordSaved = !!i?.secrets_set.password
  const ready = !!username.trim() && (!!password.trim() || passwordSaved) && (!other || !!server.trim())
  const picked = calendarNamesOf(calendars)

  const values = () => {
    const v: Record<string, string> = { server: other ? server.trim() : '', username: username.trim(), calendars: picked.join(', ') }
    if (password.trim() || !passwordSaved) v.password = password.trim()
    return v
  }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (submitter(e) === 'connect') {
      void act(async () => {
        setResult(null)
        setResult(await api.testIntegration(i ? { id: i.id, values: values() } : { type: t.type, values: values() }))
      })
      return
    }
    void act(async () => onSaved(i ? await api.updateIntegration(i.id, { name, values: values() }) : await api.addIntegration({ type: t.type, name, values: values() })))
  }

  const isPicked = (n: string) => picked.some((p) => p.toLowerCase() === n.toLowerCase())
  const togglePick = (n: string, on: boolean) =>
    setCalendars((on ? [...picked.filter((p) => p.toLowerCase() !== n.toLowerCase()), n] : picked.filter((p) => p.toLowerCase() !== n.toLowerCase())).join(', '))
  const listed = (result?.ok ? result.calendars : undefined) ?? []
  const host = server.trim().replace(/^https?:\/\//i, '').split('/')[0]

  return (
    <Dialog title={i ? `Change ${i.name}` : 'Connect Apple Calendar'} onClose={onClose} wide>
      <form className="form" onSubmit={submit}>
        <p className="muted small">
          Agents find, add and change events on your iCloud calendars, the ones Apple Calendar shows, with an app-specific password. They can’t
          delete events or invite people.
        </p>
        <ol className="connect-flow">
          <Step title={other ? 'The account' : 'An app-specific password'} done={ready}>
            {other ? (
              <label className="field">
                <span>Server</span>
                <input value={server} onChange={(e) => setServer(e.target.value)} placeholder="dav.example.com" spellCheck={false} autoComplete="off" />
                <span className="field-help">The CalDAV address the service’s help gives, like dav.fastmail.com.</span>
              </label>
            ) : (
              <ol className="how-to">
                <li>
                  <Out href={t.fields.find((f) => f.key === 'password')?.help_url ?? 'https://account.apple.com/account/manage/section/security'}>
                    Open your Apple Account
                  </Out>{' '}
                  and sign in.
                </li>
                <li>
                  Under <strong>Sign-In and Security</strong>, open <strong>App-Specific Passwords</strong>, click <strong>+</strong>, name it{' '}
                  <em>Swarble</em>, and click <strong>Create</strong>.
                </li>
                <li>Copy the password and paste it here, with your Apple Account’s email. Your Apple Account’s own password doesn’t work here.</li>
              </ol>
            )}
            <div className="field-row">
              <label className="field">
                <span>{other ? 'User name' : 'Apple Account email'}</span>
                <input
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  placeholder={other ? '' : 'you@icloud.com'}
                  spellCheck={false}
                  autoComplete="off"
                  data-autofocus={i ? undefined : true}
                />
              </label>
              <label className="field">
                <span>{other ? 'Password' : 'App-specific password'}</span>
                <input
                  type="password"
                  className="mono"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder={passwordSaved ? 'Saved. Paste a new one to replace it' : other ? 'An app password, if the service has them' : 'abcd-efgh-ijkl-mnop'}
                  autoComplete="new-password"
                  spellCheck={false}
                />
              </label>
            </div>
            <span className="field-help">
              <button type="button" className="link-btn" onClick={() => setOther(!other)}>
                {other ? 'Use iCloud' : 'Another CalDAV server, such as Fastmail or Nextcloud'}
              </button>
            </span>
          </Step>
          <Step title="Connect and pick calendars" done={!!result?.ok}>
            <ConnectButton
              busy={busy}
              ready={ready}
              result={result}
              notReady={other ? 'Enter the server, user name and password first.' : 'Enter the email and password first.'}
            />
            <TestResultLine result={result} hint={other ? undefined : 'Check the email, and that the password is an app-specific one that hasn’t been revoked.'} />
            <Picker
              intro="Pick the calendars agents work on. They reach only these, and add events to the first unless they name another."
              items={listed}
              keyOf={(c) => c.id}
              text={(c) => c.name}
              picked={(c) => isPicked(c.name)}
              onToggle={(c, on) => togglePick(c.name, on)}
              render={(c) => (
                <>
                  <span className="picker-text">{c.name}</span>
                  {c.time_zone && <span className="muted small">{c.time_zone}</span>}
                  {c.read_only && <span className="chip">read only</span>}
                </>
              )}
              what="calendars"
            />
            <label className="field">
              <span>
                Calendars to work on <span className="muted optional">optional</span>
              </span>
              <input value={calendars} onChange={(e) => setCalendars(e.target.value)} placeholder="Home, Work" spellCheck={false} autoComplete="off" />
              <span className="field-help">
                {listed.length > 0 ? 'Picked above, or type calendar names.' : 'Calendar names, or connect to pick them from a list.'} Empty means every
                calendar of the account.
              </span>
            </label>
          </Step>
        </ol>
        <NameField name={name} onChange={setName} adding={!i} placeholder={other ? (host ? `Named after ${host}` : 'Work calendar') : 'iCloud Calendar'} />
        <ConnectActions busy={busy} ready={ready && (!i || !!name.trim())} adding={!i} name="Apple Calendar" onClose={onClose} />
      </form>
    </Dialog>
  )
}

/** Slack's page that makes a new app from manifest, filled in. */
const slackNewAppURL = (manifest: string) => `https://api.slack.com/apps?new_app=1&manifest_yaml=${encodeURIComponent(manifest)}`

/**
 * Connects Slack: a Slack app the company makes for Swarble from a ready manifest, on Slack's page, and installs in its
 * workspace; then its bot token, and a connection test that lists the channels it is in, to pick those agents use.
 */
export function SlackConnect(props: ConnectProps & { manifest: string }) {
  const { manifest, integration: i } = props
  const [copied, setCopied] = useState(false)
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(manifest)
      setCopied(true)
    } catch {
      setCopied(false)
    }
  }
  const intro = i ? (
    <p className="small">
      To give it more channels, invite the app to them in Slack (<code>/invite</code> and its name), then connect again and pick them. Paste a new
      bot token only if the app was installed again.
    </p>
  ) : (
    <ol className="how-to">
      <li>
        <a className="ghost small-btn" href={slackNewAppURL(manifest)} target="_blank" rel="noreferrer">
          <SlackMark /> Create Swarble’s app on Slack ↗
        </a>{' '}
        Pick your workspace, look over what it may do, and click <strong>Create</strong>. You need to be allowed to add apps to the workspace.
      </li>
      <li>
        On the app’s page, under <strong>Install App</strong>, click <strong>Install to</strong> your workspace, then <strong>Allow</strong>.
      </li>
      <li>
        Copy the <strong>Bot User OAuth Token</strong> it shows (it starts with <code>xoxb-</code>) and paste it below.
      </li>
      <li>
        In Slack, invite the app to the channels agents work in: <code>/invite @Swarble</code>. Then connect, and pick them.
      </li>
    </ol>
  )
  return (
    <GenericIntegrationDialog
      {...props}
      hide={['workspace', 'team']}
      intro={
        <>
          {intro}
          <details className="details-note">
            <summary>The app’s manifest</summary>
            <p className="muted small">
              If the link doesn’t fill it in: on{' '}
              <a href="https://api.slack.com/apps" target="_blank" rel="noreferrer">
                Slack’s apps page ↗
              </a>
              , click <strong>Create New App</strong> → <strong>From a manifest</strong>, pick your workspace, and paste this. The app needs no
              address of Swarble’s: agents call Slack, and Slack never calls Swarble.
            </p>
            <pre className="manifest">{manifest}</pre>
            <button type="button" className="ghost small-btn" onClick={() => void copy()}>
              {copied ? 'Copied' : 'Copy the manifest'}
            </button>
          </details>
        </>
      }
    />
  )
}

/**
 * Connects Telegram: a bot the company makes with @BotFather, whose token Swarble tests, then the chats it is added to with
 * links that link each to the integration. It lists the chats linked, which can be unlinked; while a link waits to be
 * used, it looks for the chat it links every few seconds.
 */
export function TelegramConnect({ type: t, integration: i, onClose, onSaved }: ConnectProps) {
  const [current, setCurrent] = useState(i)
  const [name, setName] = useState(i?.name ?? '')
  const [token, setToken] = useState('')
  const [chats, setChats] = useState<TelegramChat[] | null>(null)
  const [chatsError, setChatsError] = useState('')
  const [bot, setBot] = useState(i?.values.bot ?? '')
  const [link, setLink] = useState<TelegramLink | null>(null)
  const [notice, setNotice] = useState('')
  const { busy, result, setResult, act } = useConnect()
  const id = current?.id
  const known = useRef<string[]>([])
  const tokenSaved = !!current?.secrets_set.bot_token
  const ready = !!token.trim() || tokenSaved

  const load = useCallback(async (id: string) => {
    const r = await api.telegramChats(id)
    setChats(r.chats)
    if (r.bot) setBot(r.bot)
    return r.chats
  }, [])
  useEffect(() => {
    if (!id || !tokenSaved) return
    setChatsError('')
    load(id).catch((err) => {
      setChats([])
      setChatsError(errorText(err))
    })
  }, [id, tokenSaved, load])
  // While a link waits to be used, the chats are looked at every few seconds, for the one it links.
  useEffect(() => {
    if (!link || !id) return
    const timer = window.setInterval(async () => {
      try {
        const now = await load(id)
        const linked = now.find((c) => !known.current.includes(c.id))
        if (linked) {
          setLink(null)
          setNotice(`${linked.name || linked.id} is linked: agents can send there now.`)
        }
      } catch {
        // Tried again in a moment.
      }
    }, 3000)
    return () => window.clearInterval(timer)
  }, [link, id, load])

  const values = (): Record<string, string> => (token.trim() ? { bot_token: token.trim() } : {})

  const submit = (e: FormEvent) => {
    e.preventDefault()
    setNotice('')
    if (submitter(e) === 'connect') {
      void act(async () => {
        setResult(null)
        const res = await api.testIntegration(current ? { id: current.id, values: values() } : { type: t.type, values: values() })
        setResult(res)
        if (res.ok && res.fill?.bot) setBot(res.fill.bot)
      })
      return
    }
    void act(async () => {
      if (current) {
        const saved = await api.updateIntegration(current.id, { name, values: values() })
        if (i) return onSaved(saved)
        setCurrent(saved)
        setToken('')
        return
      }
      // A new one stays open, to add its bot to chats.
      const saved = await api.addIntegration({ type: t.type, name, values: values() })
      setCurrent(saved)
      setName(saved.name)
      setToken('')
    })
  }

  const newLink = () =>
    id &&
    act(async () => {
      setNotice('')
      known.current = (chats ?? []).map((c) => c.id)
      setLink(await api.telegramLink(id))
    })
  const unlink = (c: TelegramChat) => {
    if (!id || !confirm(`Unlink ${c.name || c.id}? Agents won’t send there any more, and the bot leaves it.`)) return
    void act(async () => {
      await api.unlinkTelegramChat(id, c.id)
      await load(id)
    })
  }
  // One added here is in the list the dialog goes back to, whether or not it is saved again.
  const close = () => (current && !i ? onSaved(current) : onClose())

  return (
    <Dialog title={i ? `Change ${i.name}` : 'Connect Telegram'} onClose={close} wide>
      <form className="form" onSubmit={submit}>
        <p className="muted small">{t.description}</p>
        <ol className="connect-flow">
          <Step title="A bot of Swarble’s own" done={tokenSaved}>
            {!tokenSaved && (
              <ol className="how-to">
                <li>
                  In Telegram, open <Out href="https://t.me/BotFather">@BotFather</Out> and send <code>/newbot</code>. Name the bot as people should
                  see it, like <em>Acme office</em>, and give it a username that ends in <em>bot</em>.
                </li>
                <li>Copy the token it gives you, and paste it here.</li>
                <li>
                  For agents to read every message of a group, not only replies to the bot: send <code>/setprivacy</code> to @BotFather, pick the
                  bot, and choose <strong>Disable</strong>. Or make the bot an admin of the group.
                </li>
              </ol>
            )}
            <label className="field">
              <span>Bot token</span>
              <input
                type="password"
                className="mono"
                value={token}
                onChange={(e) => setToken(e.target.value)}
                placeholder={tokenSaved ? `Saved${bot ? ` (${bot})` : ''}. Paste a new one to replace it` : '123456789:AAH…'}
                autoComplete="new-password"
                spellCheck={false}
                data-autofocus={current ? undefined : true}
              />
              <span className="field-help">Telegram lets one program at a time hear a bot: give Swarble a bot of its own.</span>
            </label>
            <ConnectButton busy={busy} ready={ready} result={result} notReady="Paste the bot’s token first." />
            <TestResultLine result={result} />
          </Step>
          <Step title="Add it to your groups" done={!!chats?.length}>
            {!current || !tokenSaved ? (
              <p className="muted small">Save the integration first: then add the bot to the groups agents send to, with a link from here.</p>
            ) : (
              <>
                {chatsError ? (
                  <p className="banner err">Swarble can’t reach the bot to list its chats: {chatsError}</p>
                ) : chats === null ? (
                  <p className="muted small">Loading the chats…</p>
                ) : chats.length === 0 ? (
                  <p className="muted small">No chat is linked yet. Agents send only to the chats linked here.</p>
                ) : (
                  <div className="rows">
                    {chats.map((c) => (
                      <div key={c.id} className="row">
                        <div className="row-text">
                          <strong className="clamp-1">{c.name || c.id}</strong>
                          <p>
                            {c.type === 'private' ? 'Private chat' : c.type === 'channel' ? 'Channel' : 'Group'} · {c.id}
                          </p>
                        </div>
                        <div className="row-actions">
                          <button type="button" className="ghost small-btn" onClick={() => unlink(c)} disabled={busy}>
                            Unlink
                          </button>
                        </div>
                      </div>
                    ))}
                  </div>
                )}
                {link ? (
                  <div className="chat-setup">
                    <ol className="how-to">
                      <li>
                        <a className="primary small-btn" href={link.group_link} target="_blank" rel="noreferrer">
                          <TelegramMark /> Open Telegram
                        </a>{' '}
                        and pick the group: Telegram adds <strong>{link.bot}</strong> to it, and Swarble links it.
                      </li>
                      <li>It shows here once it is linked. If it doesn’t, add {link.bot} to the group yourself and send this there:</li>
                    </ol>
                    <CopyField value={link.command} label="The command that links a group" />
                    {!link.reads_groups && (
                      <p className="muted small">The bot gets only commands, replies to it and mentions of it in groups, until its privacy mode is off.</p>
                    )}
                    <p className="small muted">
                      <span className="typing" aria-hidden="true">
                        <i />
                        <i />
                        <i />
                      </span>{' '}
                      Waiting for the bot to be added. The link works once, for an hour. For a private chat with the bot instead,{' '}
                      <a href={link.chat_link} target="_blank" rel="noreferrer">
                        open this one
                      </a>
                      .{' '}
                      <button type="button" className="link-btn" onClick={() => setLink(null)}>
                        Cancel
                      </button>
                    </p>
                  </div>
                ) : (
                  <div className="connect-row">
                    <button type="button" className={chats?.length ? 'ghost' : 'primary'} onClick={() => void newLink()} disabled={busy}>
                      <TelegramMark /> {chats?.length ? 'Add it to another group' : `Add ${bot || 'the bot'} to a group`}
                    </button>
                  </div>
                )}
                {notice && <p className="banner ok">{notice}</p>}
              </>
            )}
          </Step>
        </ol>
        <NameField name={name} onChange={setName} adding={!current} placeholder="Telegram" />
        <div className="form-actions">
          <button type="button" className="ghost" onClick={close} disabled={busy}>
            {current ? 'Close' : 'Cancel'}
          </button>
          <button className="primary" disabled={busy || !ready || (!!current && !name.trim())}>
            {current ? 'Save' : 'Add Telegram'}
          </button>
        </div>
      </form>
    </Dialog>
  )
}
