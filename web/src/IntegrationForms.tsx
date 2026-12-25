import { useCallback, useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { api, type Integration, type IntegrationTest, type IntegrationType, type TelegramChat, type TelegramLink } from './api'
import { t } from './i18n'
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
  type: kind,
  integration: i,
  intro,
  hide = [],
  onClose,
  onSaved,
}: ConnectProps & { intro?: ReactNode; hide?: string[] }) {
  const [name, setName] = useState(i?.name ?? '')
  const [values, setValues] = useState<Record<string, string>>(() =>
    Object.fromEntries(kind.fields.map((f) => [f.key, f.secret ? '' : (i?.values[f.key] ?? f.default ?? '')])),
  )
  const [busy, setBusy] = useState(false)
  const [result, setResult] = useState<IntegrationTest | null>(null)
  const secretSet = (key: string) => !!i?.secrets_set[key]
  const set = (key: string, v: string) => setValues((x) => ({ ...x, [key]: v }))

  // Secret fields left empty keep the stored value, so they aren't sent; nor is what Swarble fills in by itself.
  const typed = kind.fields.filter((f) => !f.by_connect)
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
      const saved = i ? await api.updateIntegration(i.id, { name, values: payload() }) : await api.addIntegration({ type: kind.type, name, values: payload() })
      onSaved(saved)
    })
  }

  const test = () =>
    act(async () => {
      const res = await api.testIntegration(i ? { id: i.id, values: payload() } : { type: kind.type, values: payload() })
      setResult(res)
      // What follows from the connection fills its (non-secret) settings.
      const fill = Object.entries(res.fill ?? {}).filter(([k]) => kind.fields.some((f) => f.key === k && !f.secret))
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
    <Dialog title={i ? t.integrationForms.shared.change(i.name) : t.integrationForms.generic.title(kind.name)} onClose={onClose} wide>
      <form className="form" onSubmit={save}>
        <p className="muted small">{kind.description}</p>
        {intro}
        {shown.map((f, n) => {
          const help = (f.help || f.help_url) && (
            <span className="field-help">
              {f.help}{' '}
              {f.help_url && (
                <a href={f.help_url} target="_blank" rel="noreferrer">
                  {t.common.open} ↗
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
                  {!f.required && <span className="muted optional"> {t.common.optional}</span>}
                </span>
              </label>
              {f.kind === 'select' ? (
                <select id={`field-${f.key}`} value={values[f.key]} onChange={(e) => set(f.key, e.target.value)}>
                  {!f.required && <option value="">{t.integrationForms.generic.none}</option>}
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
                  placeholder={f.secret && secretSet(f.key) ? t.integrationForms.generic.savedTypeNew : f.placeholder}
                  autoComplete={f.secret ? 'new-password' : 'off'}
                  spellCheck={false}
                  data-autofocus={!i && n === 0 ? true : undefined}
                />
              )}
              {help}
              {picks && (
                <div className="picker" role="group" aria-label={t.integrationForms.generic.pick(f.label)}>
                  <p className="small">{t.integrationForms.generic.found(listOf(values[f.key]).length === 0)}</p>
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
        <NameField name={name} onChange={setName} adding={!i} placeholder={t.integrationForms.generic.namePlaceholder(kind.name)} />
        {result && <p className={result.ok ? 'banner ok' : 'banner err' /* i18n-ignore: class names */}>{result.message}</p>}
        <div className="form-actions">
          <button type="button" className="ghost" onClick={onClose} disabled={busy}>
            {t.common.cancel}
          </button>
          <button type="button" className={result?.ok ? 'ghost' : 'primary'} onClick={test} disabled={busy || missing}>
            {busy && !result ? t.integrationForms.shared.connecting : result?.ok ? t.integrationForms.generic.testAgain : t.common.connect}
          </button>
          <button className={result?.ok ? 'primary' : 'ghost'} disabled={busy || missing}>
            {i ? t.common.save : t.integrationForms.shared.add(kind.name)}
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
        {t.common.name}
        {adding && <span className="muted optional"> {t.common.optional}</span>}
      </span>
      <input value={name} onChange={(e) => onChange(e.target.value)} maxLength={60} placeholder={placeholder} required={!adding} />
      <span className="field-help">{t.integrationForms.shared.nameHelp}</span>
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
        placeholder={saved ? t.integrationForms.shared.keySaved : (placeholder ?? t.integrationForms.shared.keyPaste)}
        spellCheck={false}
        autoComplete="off"
      />
      <span className="connect-row">
        <button type="button" className="ghost small-btn" onClick={() => pick.current?.click()}>
          {t.integrationForms.shared.chooseFile}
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
        {account && <span className="muted small">{t.integrationForms.shared.keyOf(<code>{account}</code>)}</span>}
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
    <div className={result.ok ? 'banner ok' : 'banner err' /* i18n-ignore: class names */} role="status">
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

/** A list to pick from, as a connection test found it, with a filter when it is long, which filterLabel names. */
function Picker<T>({
  intro,
  items,
  keyOf,
  text,
  picked,
  onToggle,
  render,
  filterLabel,
}: {
  intro: ReactNode
  items: T[]
  keyOf: (x: T) => string
  text: (x: T) => string
  picked: (x: T) => boolean
  onToggle: (x: T, on: boolean) => void
  render: (x: T) => ReactNode
  filterLabel: string
}) {
  const [filter, setFilter] = useState('')
  if (items.length === 0) return null
  const shown = filter ? items.filter((x) => text(x).toLowerCase().includes(filter.toLowerCase())) : items
  return (
    <div className="picker">
      <p className="small">{intro}</p>
      {items.length > 8 && (
        <input className="picker-filter" value={filter} onChange={(e) => setFilter(e.target.value)} placeholder={filterLabel} aria-label={filterLabel} />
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
        {shown.length === 0 && <li className="muted small">{t.integrationForms.shared.nothingMatches}</li>}
      </ul>
    </div>
  )
}

/** The buttons at a connect dialog's foot. */
function ConnectActions({ busy, ready, adding, name, onClose }: { busy: boolean; ready: boolean; adding: boolean; name: string; onClose: () => void }) {
  return (
    <div className="form-actions">
      <button type="button" className="ghost" onClick={onClose} disabled={busy}>
        {t.common.cancel}
      </button>
      <button className="primary" disabled={busy || !ready}>
        {adding ? t.integrationForms.shared.add(name) : t.common.save}
      </button>
    </div>
  )
}

/** The button that tests a connection, and what to do first if it can't yet. */
function ConnectButton({ busy, ready, result, notReady, before }: { busy: boolean; ready: boolean; result: IntegrationTest | null; notReady: string; before?: string }) {
  return (
    <div className="connect-row">
      <button type="submit" formNoValidate name="connect" className={result?.ok ? 'ghost' : 'primary'} disabled={busy || !ready}>
        {busy && !result ? t.integrationForms.shared.connecting : result?.ok ? t.integrationForms.shared.connectAgain : t.common.connect}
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
export function JiraConnect({ type: kind, integration: i, onClose, onSaved }: ConnectProps) {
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
        setResult(await api.testIntegration(i ? { id: i.id, values: values() } : { type: kind.type, values: values() }))
      })
      return
    }
    void act(async () => onSaved(i ? await api.updateIntegration(i.id, { name, values: values() }) : await api.addIntegration({ type: kind.type, name, values: values() })))
  }

  const togglePick = (key: string, on: boolean) => setProjects((on ? [...picked.filter((k) => k !== key), key] : picked.filter((k) => k !== key)).join(', '))
  const listed = (result?.ok ? result.projects : undefined) ?? []
  const label = siteOf(site).split('.')[0]

  return (
    <Dialog title={i ? t.integrationForms.shared.change(i.name) : t.integrationForms.jira.title} onClose={onClose} wide>
      <form className="form" onSubmit={submit}>
        <p className="muted small">{t.integrationForms.jira.about}</p>
        <ol className="connect-flow">
          <Step title={t.integrationForms.jira.siteStep} done={!!siteOf(site)}>
            <label className="field">
              <input
                value={site}
                onChange={(e) => setSite(e.target.value)}
                onBlur={() => setSite((v) => siteOf(v))}
                // i18n-ignore: an example address
                placeholder="your-company.atlassian.net"
                aria-label={t.integrationForms.jira.site}
                spellCheck={false}
                autoComplete="off"
                data-autofocus={i ? undefined : true}
              />
              <span className="field-help">{t.integrationForms.jira.siteHelp}</span>
            </label>
          </Step>
          <Step title={t.integrationForms.jira.tokenStep} done={!!email.trim() && (!!token.trim() || tokenSaved)}>
            <ol className="how-to">
              <li>
                {t.integrationForms.jira.openTokens((words) => (
                  <Out href={kind.fields.find((f) => f.key === 'api_token')?.help_url ?? 'https://id.atlassian.com/manage-profile/security/api-tokens'}>
                    {words}
                  </Out>
                ))}
              </li>
              <li>{t.integrationForms.jira.createToken}</li>
              <li>{t.integrationForms.jira.copyToken}</li>
            </ol>
            <div className="field-row">
              <label className="field">
                <span>{t.integrationForms.jira.email}</span>
                {/* i18n-ignore: an example address */}
                <input value={email} onChange={(e) => setEmail(e.target.value)} placeholder="you@company.com" type="email" autoComplete="off" spellCheck={false} />
              </label>
              <label className="field">
                <span>{t.integrationForms.jira.token}</span>
                <input
                  type="password"
                  className="mono"
                  value={token}
                  onChange={(e) => setToken(e.target.value)}
                  placeholder={tokenSaved ? t.integrationForms.shared.savedPasteNew : t.integrationForms.jira.pasteToken}
                  autoComplete="new-password"
                  spellCheck={false}
                />
              </label>
            </div>
          </Step>
          <Step title={t.integrationForms.jira.connectStep} done={!!result?.ok}>
            <ConnectButton busy={busy} ready={ready} result={result} notReady={t.integrationForms.jira.notReady} />
            <TestResultLine result={result} hint={t.integrationForms.jira.hint} />
            <Picker
              intro={t.integrationForms.jira.pick}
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
              filterLabel={t.integrationForms.jira.filter}
            />
            <label className="field">
              <span>
                {t.integrationForms.jira.projects} <span className="muted optional">{t.common.optional}</span>
              </span>
              {/* i18n-ignore: example project keys */}
              <input className="mono" value={projects} onChange={(e) => setProjects(e.target.value)} placeholder="PROJ, OPS" spellCheck={false} autoComplete="off" />
              <span className="field-help">{t.integrationForms.jira.projectsHelp(listed.length > 0)}</span>
            </label>
          </Step>
        </ol>
        <NameField
          name={name}
          onChange={setName}
          adding={!i}
          placeholder={label ? t.integrationForms.jira.named(`${label.charAt(0).toUpperCase()}${label.slice(1)}`) : t.integrationForms.jira.example}
        />
        <details className="details-note">
          <summary>{t.integrationForms.jira.whyToken}</summary>
          <p className="muted small">{t.integrationForms.jira.whyTokenAbout}</p>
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
export function GitHubConnect({ type: kind, integration: i, onClose, onSaved }: ConnectProps) {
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
        const res = await api.testIntegration(i ? { id: i.id, values: values() } : { type: kind.type, values: values() })
        setResult(res)
        if (res.ok && res.account) setAccount(res.account.login)
      })
      return
    }
    void act(async () => onSaved(i ? await api.updateIntegration(i.id, { name, values: values() }) : await api.addIntegration({ type: kind.type, name, values: values() })))
  }

  const togglePick = (repo: string, on: boolean) =>
    setRepos((on ? [...picked.filter((r) => !sameRepo(r, repo)), repo] : picked.filter((r) => !sameRepo(r, repo))).join(', '))
  const listed = (result?.ok ? result.repositories : undefined) ?? []
  const owner = picked[0]?.split('/')[0] || account

  return (
    <Dialog title={i ? t.integrationForms.shared.change(i.name) : t.integrationForms.github.title} onClose={onClose} wide>
      <form className="form" onSubmit={submit}>
        <p className="muted small">{t.integrationForms.github.about}</p>
        <ol className="connect-flow">
          <Step title={t.integrationForms.github.tokenStep} done={ready}>
            <ol className="how-to">
              <li>
                {t.integrationForms.github.openTokenPage((words) => (
                  <Out href={kind.fields.find((f) => f.key === 'token')?.help_url ?? 'https://github.com/settings/personal-access-tokens/new'}>{words}</Out>
                ))}
              </li>
              <li>{t.integrationForms.github.nameToken}</li>
              <li>{t.integrationForms.github.permissions}</li>
              <li>{t.integrationForms.github.generate}</li>
            </ol>
            <label className="field">
              <span>{t.integrationForms.github.token}</span>
              <input
                type="password"
                className="mono"
                value={token}
                onChange={(e) => setToken(e.target.value)}
                placeholder={tokenSaved ? t.integrationForms.shared.savedPasteNew : 'github_pat_…' /* i18n-ignore: how a token starts */}
                autoComplete="new-password"
                spellCheck={false}
                data-autofocus={i ? undefined : true}
              />
            </label>
          </Step>
          <Step title={t.integrationForms.github.connectStep} done={!!result?.ok}>
            <ConnectButton
              busy={busy}
              ready={ready}
              result={result}
              notReady={t.integrationForms.github.notReady}
              before={account ? t.integrationForms.github.connectedBefore(account) : undefined}
            />
            <TestResultLine result={result} hint={t.integrationForms.github.hint} />
            <Picker
              intro={t.integrationForms.github.pick}
              items={listed}
              keyOf={(r) => r.full_name}
              text={(r) => `${r.full_name} ${r.description ?? ''}`}
              picked={(r) => picked.some((x) => sameRepo(x, r.full_name))}
              onToggle={(r, on) => togglePick(r.full_name, on)}
              render={(r) => (
                <>
                  <code>{r.full_name}</code>
                  <span className="muted small">{r.private ? t.integrationForms.github.private : t.integrationForms.github.public}</span>
                </>
              )}
              filterLabel={t.integrationForms.github.filter}
            />
            <label className="field">
              <span>
                {t.integrationForms.github.repos} <span className="muted optional">{t.common.optional}</span>
              </span>
              {/* i18n-ignore: example repositories */}
              <input className="mono" value={repos} onChange={(e) => setRepos(e.target.value)} placeholder="acme/web, acme/api" spellCheck={false} autoComplete="off" />
              <span className="field-help">{t.integrationForms.github.reposHelp(listed.length > 0)}</span>
            </label>
          </Step>
        </ol>
        <NameField
          name={name}
          onChange={setName}
          adding={!i}
          placeholder={owner ? t.integrationForms.github.named(`${owner.charAt(0).toUpperCase()}${owner.slice(1)}`) : t.integrationForms.github.example}
        />
        <details className="details-note">
          <summary>{t.integrationForms.github.whyToken}</summary>
          <p className="muted small">{t.integrationForms.github.whyTokenAbout}</p>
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
export function GoogleCalendarConnect({ type: kind, integration: i, onClose, onSaved }: ConnectProps) {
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
        setResult(await api.testIntegration(i ? { id: i.id, values: values() } : { type: kind.type, values: values() }))
      })
      return
    }
    void act(async () => onSaved(i ? await api.updateIntegration(i.id, { name, values: values() }) : await api.addIntegration({ type: kind.type, name, values: values() })))
  }

  return (
    <Dialog title={i ? t.integrationForms.shared.change(i.name) : t.integrationForms.googleCalendar.title} onClose={onClose} wide>
      <form className="form" onSubmit={submit}>
        <p className="muted small">{t.integrationForms.googleCalendar.about}</p>
        <ol className="connect-flow">
          <Step title={t.integrationForms.serviceAccount.step} done={ready}>
            <ol className="how-to">
              <li>
                {t.integrationForms.googleCalendar.turnOnApi((words) => (
                  <Out href="https://console.cloud.google.com/apis/library/calendar-json.googleapis.com">{words}</Out>
                ))}
              </li>
              <li>
                {t.integrationForms.serviceAccount.open((words) => (
                  <Out href={kind.fields.find((f) => f.key === 'service_account_key')?.help_url ?? 'https://console.cloud.google.com/iam-admin/serviceaccounts'}>
                    {words}
                  </Out>
                ))}
              </li>
              <li>{t.integrationForms.serviceAccount.makeKey}</li>
            </ol>
            <ServiceAccountKeyField sa={sa} onChosen={() => setResult(null)} />
          </Step>
          <Step title={t.integrationForms.googleCalendar.shareStep} done={picked.length > 0}>
            <ol className="how-to">
              <li>
                {t.integrationForms.googleCalendar.openSettings((words) => (
                  <a href="https://calendar.google.com/calendar/r/settings" target="_blank" rel="noreferrer">
                    {words}
                  </a>
                ))}
              </li>
              <li>{t.integrationForms.googleCalendar.shareWith(account && <code>{account}</code>)}</li>
              <li>{t.integrationForms.googleCalendar.copyId}</li>
            </ol>
            {account && <CopyField value={account} label={t.integrationForms.serviceAccount.email} />}
            <label className="field">
              <span>{t.integrationForms.googleCalendar.calendars}</span>
              {/* i18n-ignore: an example calendar ID */}
              <input className="mono" value={calendars} onChange={(e) => setCalendars(e.target.value)} placeholder="you@gmail.com" spellCheck={false} autoComplete="off" />
              <span className="field-help">{t.integrationForms.googleCalendar.calendarsHelp}</span>
            </label>
          </Step>
          <Step title={t.integrationForms.googleCalendar.connectStep} done={!!result?.ok}>
            <ConnectButton busy={busy} ready={ready && picked.length > 0} result={result} notReady={t.integrationForms.googleCalendar.notReady} />
            <TestResultLine result={result} hint={t.integrationForms.googleCalendar.hint} />
          </Step>
        </ol>
        <NameField name={name} onChange={setName} adding={!i} placeholder={t.integrationForms.googleCalendar.namePlaceholder} />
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
          {sa.ready ? t.integrationForms.serviceAccount.chooseAnother : t.integrationForms.serviceAccount.chooseFile}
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
            {sa.pasted
              ? t.integrationForms.shared.keyOf(<code>{sa.account}</code>)
              : t.integrationForms.serviceAccount.savedKeyOf(<code>{sa.account}</code>)}
          </span>
        )}
      </div>
      <label className="field">
        <span>
          {t.integrationForms.serviceAccount.pasteIt} <span className="muted optional">{t.integrationForms.serviceAccount.wholeFile}</span>
        </span>
        <input
          type="password"
          className="mono"
          value={sa.key}
          onChange={(e) => sa.setKey(e.target.value)}
          placeholder={sa.saved ? t.integrationForms.shared.savedPasteNew : '{ "type": "service_account", … }' /* i18n-ignore: how a key starts */}
          autoComplete="new-password"
          spellCheck={false}
        />
        {sa.wrong && <span className="form-error">{t.integrationForms.serviceAccount.notAKey}</span>}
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
export function GoogleAnalyticsConnect({ type: kind, integration: i, onClose, onSaved }: ConnectProps) {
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
        setResult(await api.testIntegration(i ? { id: i.id, values: values() } : { type: kind.type, values: values() }))
      })
      return
    }
    void act(async () => onSaved(i ? await api.updateIntegration(i.id, { name, values: values() }) : await api.addIntegration({ type: kind.type, name, values: values() })))
  }

  const togglePick = (id: string, on: boolean) => setProperties((on ? [...picked.filter((p) => p !== id), id] : picked.filter((p) => p !== id)).join(', '))
  const listed = result?.ok && result.field === 'properties' ? (result.choices ?? []) : []

  return (
    <Dialog title={i ? t.integrationForms.shared.change(i.name) : t.integrationForms.googleAnalytics.title} onClose={onClose} wide>
      <form className="form" onSubmit={submit}>
        <p className="muted small">{t.integrationForms.googleAnalytics.about}</p>
        <ol className="connect-flow">
          <Step title={t.integrationForms.serviceAccount.step} done={sa.ready}>
            <ol className="how-to">
              <li>
                {t.integrationForms.googleAnalytics.turnOnApis(
                  (words) => <Out href="https://console.cloud.google.com/apis/library/analyticsdata.googleapis.com">{words}</Out>,
                  (words) => <Out href="https://console.cloud.google.com/apis/library/analyticsadmin.googleapis.com">{words}</Out>,
                )}
              </li>
              <li>
                {t.integrationForms.serviceAccount.open((words) => (
                  <Out href={kind.fields.find((f) => f.key === 'service_account_key')?.help_url ?? 'https://console.cloud.google.com/iam-admin/serviceaccounts'}>
                    {words}
                  </Out>
                ))}
              </li>
              <li>{t.integrationForms.serviceAccount.makeKey}</li>
            </ol>
            <ServiceAccountKeyField sa={sa} onChosen={() => setResult(null)} />
          </Step>
          <Step title={t.integrationForms.googleAnalytics.addStep} done={listed.length > 0}>
            <ol className="how-to">
              <li>
                {t.integrationForms.googleAnalytics.openAccess((words) => (
                  <a href="https://analytics.google.com/analytics/web/" target="_blank" rel="noreferrer">
                    {words}
                  </a>
                ))}
              </li>
              <li>{t.integrationForms.googleAnalytics.addUser(sa.account && <code>{sa.account}</code>)}</li>
            </ol>
            {sa.account && <CopyField value={sa.account} label={t.integrationForms.serviceAccount.email} />}
          </Step>
          <Step title={t.integrationForms.googleAnalytics.connectStep} done={!!result?.ok}>
            <ConnectButton busy={busy} ready={sa.ready} result={result} notReady={t.integrationForms.googleAnalytics.notReady} />
            <TestResultLine result={result} hint={t.integrationForms.googleAnalytics.hint} />
            <Picker
              intro={t.integrationForms.googleAnalytics.pick}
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
              filterLabel={t.integrationForms.googleAnalytics.filter}
            />
            <label className="field">
              <span>
                {t.integrationForms.googleAnalytics.properties} <span className="muted optional">{t.common.optional}</span>
              </span>
              <input
                className="mono"
                value={properties}
                onChange={(e) => setProperties(e.target.value)}
                placeholder="123456789, 987654321"
                spellCheck={false}
                autoComplete="off"
              />
              <span className="field-help">{t.integrationForms.googleAnalytics.propertiesHelp(listed.length > 0)}</span>
            </label>
          </Step>
        </ol>
        <NameField name={name} onChange={setName} adding={!i} placeholder={t.integrationForms.googleAnalytics.namePlaceholder} />
        <ConnectActions busy={busy} ready={sa.ready && (!i || !!name.trim())} adding={!i} name="Google Analytics" onClose={onClose} />
      </form>
    </Dialog>
  )
}

/**
 * Connects an Apple Account's iCloud calendars, or a CalDAV server's, in two steps: the account with an app-specific
 * password (with how to make one for iCloud), and a connection test that lists its calendars to pick the ones agents work on.
 */
export function CalDAVConnect({ type: kind, integration: i, onClose, onSaved }: ConnectProps) {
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
        setResult(await api.testIntegration(i ? { id: i.id, values: values() } : { type: kind.type, values: values() }))
      })
      return
    }
    void act(async () => onSaved(i ? await api.updateIntegration(i.id, { name, values: values() }) : await api.addIntegration({ type: kind.type, name, values: values() })))
  }

  const isPicked = (n: string) => picked.some((p) => p.toLowerCase() === n.toLowerCase())
  const togglePick = (n: string, on: boolean) =>
    setCalendars((on ? [...picked.filter((p) => p.toLowerCase() !== n.toLowerCase()), n] : picked.filter((p) => p.toLowerCase() !== n.toLowerCase())).join(', '))
  const listed = (result?.ok ? result.calendars : undefined) ?? []
  const host = server.trim().replace(/^https?:\/\//i, '').split('/')[0]

  return (
    <Dialog title={i ? t.integrationForms.shared.change(i.name) : t.integrationForms.caldav.title} onClose={onClose} wide>
      <form className="form" onSubmit={submit}>
        <p className="muted small">{t.integrationForms.caldav.about}</p>
        <ol className="connect-flow">
          <Step title={other ? t.integrationForms.caldav.accountStep : t.integrationForms.caldav.passwordStep} done={ready}>
            {other ? (
              <label className="field">
                <span>{t.integrationForms.caldav.server}</span>
                {/* i18n-ignore: an example address */}
                <input value={server} onChange={(e) => setServer(e.target.value)} placeholder="dav.example.com" spellCheck={false} autoComplete="off" />
                <span className="field-help">{t.integrationForms.caldav.serverHelp}</span>
              </label>
            ) : (
              <ol className="how-to">
                <li>
                  {t.integrationForms.caldav.openAccount((words) => (
                    <Out href={kind.fields.find((f) => f.key === 'password')?.help_url ?? 'https://account.apple.com/account/manage/section/security'}>
                      {words}
                    </Out>
                  ))}
                </li>
                <li>{t.integrationForms.caldav.makePassword}</li>
                <li>{t.integrationForms.caldav.copyPassword}</li>
              </ol>
            )}
            <div className="field-row">
              <label className="field">
                <span>{other ? t.integrationForms.caldav.userName : t.integrationForms.caldav.appleEmail}</span>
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
                <span>{other ? t.integrationForms.caldav.password : t.integrationForms.caldav.appPassword}</span>
                <input
                  type="password"
                  className="mono"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder={passwordSaved ? t.integrationForms.shared.savedPasteNew : other ? t.integrationForms.caldav.otherPassword : 'abcd-efgh-ijkl-mnop'}
                  autoComplete="new-password"
                  spellCheck={false}
                />
              </label>
            </div>
            <span className="field-help">
              <button type="button" className="link-btn" onClick={() => setOther(!other)}>
                {other ? t.integrationForms.caldav.useICloud : t.integrationForms.caldav.otherServer}
              </button>
            </span>
          </Step>
          <Step title={t.integrationForms.caldav.connectStep} done={!!result?.ok}>
            <ConnectButton
              busy={busy}
              ready={ready}
              result={result}
              notReady={other ? t.integrationForms.caldav.notReadyOther : t.integrationForms.caldav.notReady}
            />
            <TestResultLine result={result} hint={other ? undefined : t.integrationForms.caldav.hint} />
            <Picker
              intro={t.integrationForms.caldav.pick}
              items={listed}
              keyOf={(c) => c.id}
              text={(c) => c.name}
              picked={(c) => isPicked(c.name)}
              onToggle={(c, on) => togglePick(c.name, on)}
              render={(c) => (
                <>
                  <span className="picker-text">{c.name}</span>
                  {c.time_zone && <span className="muted small">{c.time_zone}</span>}
                  {c.read_only && <span className="chip">{t.integrationForms.caldav.readOnly}</span>}
                </>
              )}
              filterLabel={t.integrationForms.caldav.filter}
            />
            <label className="field">
              <span>
                {t.integrationForms.caldav.calendars} <span className="muted optional">{t.common.optional}</span>
              </span>
              <input
                value={calendars}
                onChange={(e) => setCalendars(e.target.value)}
                placeholder={t.integrationForms.caldav.calendarsExample}
                spellCheck={false}
                autoComplete="off"
              />
              <span className="field-help">{t.integrationForms.caldav.calendarsHelp(listed.length > 0)}</span>
            </label>
          </Step>
        </ol>
        <NameField
          name={name}
          onChange={setName}
          adding={!i}
          placeholder={
            other ? (host ? t.integrationForms.caldav.namedAfter(host) : t.integrationForms.caldav.workCalendar) : t.integrationForms.caldav.iCloudCalendar
          }
        />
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
      {t.integrationForms.slack.moreChannels(<code>/invite</code>) /* i18n-ignore: a Slack command */}
    </p>
  ) : (
    <ol className="how-to">
      <li>
        {t.integrationForms.slack.createApp((words) => (
          <a className="ghost small-btn" href={slackNewAppURL(manifest)} target="_blank" rel="noreferrer">
            <SlackMark /> {words}
          </a>
        ))}
      </li>
      <li>{t.integrationForms.slack.install}</li>
      <li>{t.integrationForms.slack.copyToken(<code>xoxb-</code>) /* i18n-ignore: how a token starts */}</li>
      <li>{t.integrationForms.slack.invite(<code>/invite @Swarble</code>) /* i18n-ignore: a Slack command */}</li>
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
            <summary>{t.integrationForms.slack.manifest}</summary>
            <p className="muted small">
              {t.integrationForms.slack.manifestAbout((words) => (
                <a href="https://api.slack.com/apps" target="_blank" rel="noreferrer">
                  {words}
                </a>
              ))}
            </p>
            <pre className="manifest">{manifest}</pre>
            <button type="button" className="ghost small-btn" onClick={() => void copy()}>
              {copied ? t.integrationForms.slack.copied : t.integrationForms.slack.copyManifest}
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
export function TelegramConnect({ type: kind, integration: i, onClose, onSaved }: ConnectProps) {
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
          setNotice(t.integrationForms.telegram.linked(linked.name || linked.id))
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
        const res = await api.testIntegration(current ? { id: current.id, values: values() } : { type: kind.type, values: values() })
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
      const saved = await api.addIntegration({ type: kind.type, name, values: values() })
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
    if (!id || !confirm(t.integrationForms.telegram.unlinkConfirm(c.name || c.id))) return
    void act(async () => {
      await api.unlinkTelegramChat(id, c.id)
      await load(id)
    })
  }
  // One added here is in the list the dialog goes back to, whether or not it is saved again.
  const close = () => (current && !i ? onSaved(current) : onClose())

  return (
    <Dialog title={i ? t.integrationForms.shared.change(i.name) : t.integrationForms.telegram.title} onClose={close} wide>
      <form className="form" onSubmit={submit}>
        <p className="muted small">{kind.description}</p>
        <ol className="connect-flow">
          <Step title={t.integrationForms.telegram.botStep} done={tokenSaved}>
            {!tokenSaved && (
              <ol className="how-to">
                <li>
                  {t.integrationForms.telegram.newBot(
                    (words) => <Out href="https://t.me/BotFather">{words}</Out>,
                    <code>/newbot</code>, // i18n-ignore: a command of @BotFather's
                  )}
                </li>
                <li>{t.integrationForms.telegram.copyToken}</li>
                <li>
                  {t.integrationForms.telegram.privacy(<code>/setprivacy</code>) /* i18n-ignore: a command of @BotFather's */}
                </li>
              </ol>
            )}
            <label className="field">
              <span>{t.integrationForms.telegram.token}</span>
              <input
                type="password"
                className="mono"
                value={token}
                onChange={(e) => setToken(e.target.value)}
                placeholder={tokenSaved ? t.integrationForms.telegram.tokenSaved(bot) : '123456789:AAH…' /* i18n-ignore: how a token looks */}
                autoComplete="new-password"
                spellCheck={false}
                data-autofocus={current ? undefined : true}
              />
              <span className="field-help">{t.integrationForms.telegram.tokenHelp}</span>
            </label>
            <ConnectButton busy={busy} ready={ready} result={result} notReady={t.integrationForms.telegram.notReady} />
            <TestResultLine result={result} />
          </Step>
          <Step title={t.integrationForms.telegram.groupsStep} done={!!chats?.length}>
            {!current || !tokenSaved ? (
              <p className="muted small">{t.integrationForms.telegram.saveFirst}</p>
            ) : (
              <>
                {chatsError ? (
                  <p className="banner err">{t.integrationForms.telegram.cantReach(chatsError)}</p>
                ) : chats === null ? (
                  <p className="muted small">{t.integrationForms.telegram.loading}</p>
                ) : chats.length === 0 ? (
                  <p className="muted small">{t.integrationForms.telegram.noChats}</p>
                ) : (
                  <div className="rows">
                    {chats.map((c) => (
                      <div key={c.id} className="row">
                        <div className="row-text">
                          <strong className="clamp-1">{c.name || c.id}</strong>
                          <p>
                            {c.type === 'private'
                              ? t.integrationForms.telegram.privateChat
                              : c.type === 'channel'
                                ? t.integrationForms.telegram.channel
                                : t.integrationForms.telegram.group}{' '}
                            · {c.id}
                          </p>
                        </div>
                        <div className="row-actions">
                          <button type="button" className="ghost small-btn" onClick={() => unlink(c)} disabled={busy}>
                            {t.integrationForms.telegram.unlink}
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
                        {t.integrationForms.telegram.openTelegram(
                          (words) => (
                            <a className="primary small-btn" href={link.group_link} target="_blank" rel="noreferrer">
                              <TelegramMark /> {words}
                            </a>
                          ),
                          <strong>{link.bot}</strong>,
                        )}
                      </li>
                      <li>{t.integrationForms.telegram.addYourself(link.bot)}</li>
                    </ol>
                    <CopyField value={link.command} label={t.integrationForms.telegram.command} />
                    {!link.reads_groups && <p className="muted small">{t.integrationForms.telegram.privacyOn}</p>}
                    <p className="small muted">
                      <span className="typing" aria-hidden="true">
                        <i />
                        <i />
                        <i />
                      </span>{' '}
                      {t.integrationForms.telegram.waiting((words) => (
                        <a href={link.chat_link} target="_blank" rel="noreferrer">
                          {words}
                        </a>
                      ))}{' '}
                      <button type="button" className="link-btn" onClick={() => setLink(null)}>
                        {t.common.cancel}
                      </button>
                    </p>
                  </div>
                ) : (
                  <div className="connect-row">
                    <button type="button" className={chats?.length ? 'ghost' : 'primary'} onClick={() => void newLink()} disabled={busy}>
                      <TelegramMark /> {chats?.length ? t.integrationForms.telegram.addAnother : t.integrationForms.telegram.addBot(bot)}
                    </button>
                  </div>
                )}
                {notice && <p className="banner ok">{notice}</p>}
              </>
            )}
          </Step>
        </ol>
        <NameField name={name} onChange={setName} adding={!current} placeholder={t.integrationForms.telegram.namePlaceholder} />
        <div className="form-actions">
          <button type="button" className="ghost" onClick={close} disabled={busy}>
            {current ? t.common.close : t.common.cancel}
          </button>
          <button className="primary" disabled={busy || !ready || (!!current && !name.trim())}>
            {current ? t.common.save : t.integrationForms.telegram.add}
          </button>
        </div>
      </form>
    </Dialog>
  )
}
