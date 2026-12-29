import { useContext, useEffect, useState, type FormEvent } from 'react'
import { Access } from './Access'
import { ArtifactsOn } from './Artifacts'
import { api, backupURL, type Agent, type Budget, type DataUsage, type Info, type Language, type UpdateStatus, type User } from './api'
import { LanguageField } from './Auth'
import { locale, t } from './i18n'
import { money, size } from './format'
import { AlertIcon, DownloadIcon } from './icons'
import { Integrations } from './Integrations'
import { Memory } from './Memory'
import { Modules } from './ModuleSettings'
import { People, ProfileFields } from './People'
import { Providers } from './Providers'
import { Repositories } from './Repositories'
import { RestartButton } from './Restart'
import { RulesCard } from './Rules'
import { Secrets } from './Secrets'
import { can, roleWithArticle } from './roles'
import { Dialog, errorText, PageHead } from './ui'
import { Updates } from './Updates'

export const settingsSections = ['company', 'people', 'memory', 'modules', 'updates', 'ai', 'access', 'repositories', 'integrations', 'secrets', 'account'] as const
export type SettingsSection = (typeof settingsSections)[number]

// wideSections need the whole page: a list beside what is picked in it.
const wideSections: SettingsSection[] = ['memory']

// Settings is the settings' page: the section picked in the sidebar, and
// in it what sub names (a note of the memory, say). The company's people,
// AI, computer access and secrets are for admins to change; everyone has
// their own account.
export function Settings({
  section,
  sub,
  user,
  company,
  language,
  languages,
  info,
  agents,
  onAgents,
  onInfo,
  onUser,
  onPeople,
  onCompany,
  onLanguage,
  onReset,
  onUpdate,
}: {
  section: SettingsSection
  sub: string
  user: User
  company: string
  language: string
  languages: Language[]
  info: Info | null
  agents: Agent[]
  onAgents: () => void
  onInfo: (fresh?: boolean) => void
  onUser: (u: User) => void
  /** The people changed: their faces and names are read again. */
  onPeople?: () => void
  onCompany: (name: string) => void
  /** The company's language changed: the UI turns to it. */
  onLanguage: (code: string) => void
  onReset: () => void
  /** What the updates page found, for the note in the sidebar. */
  onUpdate?: (s: UpdateStatus) => void
}) {
  const admin = can(user, 'admin')
  const adminOnly = <p className="empty-note">{t.settings.adminOnly}</p>
  return (
    <div className={wideSections.includes(section) ? 'page' : 'page page-narrow'}>
      {section === 'company' && (
        <CompanySection
          company={company}
          language={language}
          languages={languages}
          admin={admin}
          owner={can(user, 'owner')}
          canRestart={!!info?.can_restart}
          onRestarted={() => onInfo(true)}
          onCompany={onCompany}
          onLanguage={onLanguage}
          onReset={onReset}
        />
      )}
      {section === 'people' && (admin ? <People me={user} onChanged={onPeople} /> : adminOnly)}
      {section === 'memory' && <Memory sub={sub} admin={admin} agents={agents} />}
      {section === 'updates' && (admin ? <Updates onStatus={(st) => onUpdate?.(st)} /> : adminOnly)}
      {section === 'modules' && info && <Modules info={info} admin={admin} agents={agents} onChanged={onInfo} />}
      {section === 'ai' && (admin ? <Providers info={info} onChanged={onInfo} hasAgents={agents.length > 0} /> : adminOnly)}
      {section === 'access' && (admin ? info && <Access info={info} onChanged={onInfo} /> : adminOnly)}
      {section === 'repositories' && <Repositories admin={admin} agents={agents} onChanged={onAgents} />}
      {section === 'integrations' && <Integrations admin={admin} agents={agents} onChanged={onAgents} />}
      {section === 'secrets' && (admin ? <Secrets /> : adminOnly)}
      {section === 'account' && <AccountSection user={user} onUser={onUser} />}
    </div>
  )
}

// CompanySection is the company's name, its language, and its rules,
// which every agent follows; and for admins, out of the way under Advanced,
// restarting Swarble, where it keeps everything, with a backup to download,
// and resetting the server.
function CompanySection({
  company,
  language,
  languages,
  admin,
  owner,
  canRestart,
  onRestarted,
  onCompany,
  onLanguage,
  onReset,
}: {
  company: string
  language: string
  languages: Language[]
  admin: boolean
  /** Only an owner resets the server. */
  owner: boolean
  canRestart: boolean
  onRestarted: () => void
  onCompany: (n: string) => void
  onLanguage: (code: string) => void
  onReset: () => void
}) {
  const [name, setName] = useState(company)
  const [lang, setLang] = useState(language)
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null)
  const [busy, setBusy] = useState(false)
  const [resetting, setResetting] = useState(false)

  async function save(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setNotice(null)
    try {
      const r = await api.setCompany({ name, language: lang })
      onCompany(r.company)
      setNotice({ ok: true, text: t.common.saved })
      if (r.language !== language) onLanguage(r.language)
    } catch (err) {
      setNotice({ ok: false, text: errorText(err) })
    }
    setBusy(false)
  }

  return (
    <section className="settings-section">
      <PageHead title={t.settings.company.title}>
        {t.settings.company.about(company)}
        {!admin && ` ${t.settings.company.onlyAdminChanges}`}
      </PageHead>
      <form className="card form" onSubmit={save}>
        <label className="field">
          <span>{t.common.name}</span>
          <input value={name} onChange={(e) => setName(e.target.value)} maxLength={100} disabled={!admin} required />
        </label>
        <LanguageField languages={languages} value={lang} onChange={setLang} help={t.settings.languageHelp} disabled={!admin} />
        {notice && <p className={notice.ok ? 'form-ok' : 'form-error'}>{notice.text}</p>}
        {admin && (
          <div className="form-actions">
            <button className="primary" disabled={busy || !name.trim() || (name.trim() === company && lang === language)}>
              {t.common.save}
            </button>
          </div>
        )}
      </form>

      <BudgetCard admin={admin} />

      <RulesCard admin={admin} />

      {admin && (
        <details className="settings-advanced">
          <summary>{t.settings.company.advanced}</summary>
          {canRestart && (
            <div className="card form">
              <div>
                <h2>{t.settings.company.restart}</h2>
                {/* i18n-ignore: a command, as typed */}
                <p className="muted small">{t.settings.company.restartAbout(<code>swarble config</code>)}</p>
              </div>
              <div className="form-actions">
                <RestartButton onBack={onRestarted} label={t.settings.company.restartButton} className="ghost" />
              </div>
            </div>
          )}
          <DataCard owner={owner} />
          <section className="danger-zone" aria-labelledby="reset-heading">
            <h2 id="reset-heading">{t.settings.company.resetTitle}</h2>
            <p className="muted small">{t.settings.company.resetAbout}</p>
            {owner ? (
              <button type="button" className="danger-link" onClick={() => setResetting(true)}>
                {t.settings.company.resetButton}
              </button>
            ) : (
              <p className="muted small">{t.settings.company.onlyOwnerResets}</p>
            )}
          </section>
        </details>
      )}
      {resetting && <ResetDialog company={company} onClose={() => setResetting(false)} onReset={onReset} />}
    </section>
  )
}

// BudgetCard shows what agents' runs cost this month, and the company's
// monthly budget for all of them together, which an admin sets.
function BudgetCard({ admin }: { admin: boolean }) {
  const [budget, setBudget] = useState<Budget | null>(null)
  const [value, setValue] = useState('')
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null)
  const [busy, setBusy] = useState(false)
  const show = (b: Budget) => {
    setBudget(b)
    setValue(b.budget ? String(b.budget) : '')
  }
  useEffect(() => {
    api.budget().then(show, (e: Error) => setNotice({ ok: false, text: e.message }))
  }, [])

  async function save(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setNotice(null)
    try {
      show(await api.saveBudget(Number(value) || 0))
      setNotice({ ok: true, text: t.common.saved })
    } catch (err) {
      setNotice({ ok: false, text: errorText(err) })
    }
    setBusy(false)
  }

  const used = budget && budget.budget > 0 ? Math.min(1, budget.spent / budget.budget) : 0
  const month = new Date().toLocaleDateString(locale(), { month: 'long' })
  return (
    <form className="card form" onSubmit={save}>
      <div>
        <h2>{t.settings.budget.title}</h2>
        <p className="muted small">{t.settings.budget.about}</p>
      </div>
      {budget && (
        <div className="budget-meter">
          <span>
            {budget.budget > 0
              ? t.settings.budget.spentOf(month, <strong>{money(budget.spent)}</strong>, money(budget.budget))
              : t.settings.budget.spent(month, <strong>{money(budget.spent)}</strong>)}
          </span>
          {budget.budget > 0 && (
            <span className={`meter${used >= 1 ? ' is-full' : used >= 0.8 ? ' is-near' : ''}`} aria-hidden="true">
              <span style={{ width: `${used * 100}%` }} />
            </span>
          )}
        </div>
      )}
      <label className="field">
        <span>{t.settings.budget.monthly}</span>
        <input
          type="number"
          min="0"
          step="any"
          inputMode="decimal"
          placeholder={t.settings.budget.noLimit}
          value={value}
          onChange={(e) => setValue(e.target.value)}
          disabled={!admin}
        />
        <span className="field-help">{t.settings.budget.monthlyHelp}</span>
      </label>
      {notice && <p className={notice.ok ? 'form-ok' : 'form-error'}>{notice.text}</p>}
      {admin && (
        <div className="form-actions">
          <button className="primary" disabled={busy || !budget || (Number(value) || 0) === budget.budget}>
            {t.common.save}
          </button>
        </div>
      )}
    </form>
  )
}

// dataNames say what each part of the data folder holds.
const dataNames = (): Record<string, string> => t.settings.data.parts

// DataCard shows where Swarble keeps everything, the room each part takes,
// and, for the owner, downloads a backup of all of it.
function DataCard({ owner }: { owner: boolean }) {
  const [data, setData] = useState<DataUsage | null>(null)
  const [error, setError] = useState('')
  useEffect(() => {
    api.data().then(setData, (e: Error) => setError(e.message))
  }, [])
  const total = data?.parts.reduce((n, p) => n + p.bytes, 0) ?? 0
  return (
    <div className="card form">
      <div>
        <h2>{t.settings.data.title}</h2>
        <p className="muted small">
          {t.settings.data.about(
            <code>swarble config set data</code>, // i18n-ignore: commands and a folder, as typed
            <code>swarble restart</code>, // i18n-ignore
            <code>/var/lib/swarble</code>, // i18n-ignore
            <code>swarble config set files</code>, // i18n-ignore
          )}
        </p>
      </div>
      {error && <p className="form-error">{error}</p>}
      {data && (
        <>
          <code className="data-folder">{data.folder}</code>
          {!data.files.folder.startsWith(data.folder + '/') && (
            <p className="muted small">{t.settings.data.filesIn(<code>{data.files.folder}</code>)}</p>
          )}
          <div className="rows data-parts">
            {data.parts
              .filter((p) => p.bytes > 0 || p.name !== 'certs')
              .map((p) => (
                <div key={p.name} className="row">
                  <div className="row-text">
                    <strong>
                      <code>{p.name}</code>
                    </strong>
                    <p>{dataNames()[p.name]}</p>
                  </div>
                  <span className="muted small">{size(p.bytes)}</span>
                </div>
              ))}
          </div>
          <div className="form-actions">
            <span className="muted small push-left">{t.settings.data.inAll(size(total))}</span>
            {owner && (
              <a className="ghost" href={backupURL} download>
                <DownloadIcon /> {t.settings.data.download}
              </a>
            )}
          </div>
          {/* i18n-ignore: a command and a file name, as typed */}
          {owner && <p className="muted small">{t.settings.data.backupAbout(<code>swarble config set data</code>, <code>secret.key</code>)}</p>}
        </>
      )}
    </div>
  )
}

// ResetDialog resets the server, once the company's name is typed and the
// admin accepts that every one of the company's files goes too: it says
// where they are, and how many.
function ResetDialog({ company, onClose, onReset }: { company: string; onClose: () => void; onReset: () => void }) {
  const [typed, setTyped] = useState('')
  const [filesGo, setFilesGo] = useState(false)
  const [files, setFiles] = useState<DataUsage['files'] | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const artifacts = useContext(ArtifactsOn)
  const ready = typed.trim().toLowerCase() === company.toLowerCase() && filesGo

  useEffect(() => {
    api.data().then((d) => setFiles(d.files), (e: Error) => setError(e.message))
  }, [])

  async function reset(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await api.reset(typed, filesGo)
      onReset()
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }

  const count = files ? t.settings.reset.fileCount(files.count, files.count.toLocaleString(locale())) : t.settings.reset.everyFile
  const allFiles = <strong>{t.settings.reset.allFiles}</strong>
  return (
    <Dialog title={t.settings.reset.title} onClose={onClose}>
      <form className="form" onSubmit={reset}>
        <p>{t.settings.reset.goesForGood}</p>
        <ul className="muted small" style={{ margin: 0, paddingLeft: 20 }}>
          <li>{t.settings.reset.accounts}</li>
          <li>{t.settings.reset.agents}</li>
          {artifacts && <li>{t.settings.reset.artifacts}</li>}
          <li>{t.settings.reset.rest}</li>
          <li>
            {files
              ? t.settings.reset.allFilesIn(allFiles, count, <code>{files.folder}</code>, files.count > 0 ? size(files.bytes) : undefined)
              : allFiles}
          </li>
        </ul>
        <p className="banner err" role="alert">
          <AlertIcon />
          <span>
            <strong>{t.settings.reset.filesDeleted}</strong> {t.settings.reset.filesDeletedAbout}
          </span>
        </p>
        <label className="check">
          <input type="checkbox" checked={filesGo} onChange={(e) => setFilesGo(e.target.checked)} />
          <span>
            <strong>{t.settings.reset.deleteFiles}</strong>
            <small>{files ? t.settings.reset.countIn(count, files.folder) : t.settings.reset.everyFileIn}</small>
          </span>
        </label>
        <p className="muted small">{t.settings.reset.setupAgain}</p>
        <label className="field">
          <span>{t.settings.reset.typeToConfirm(company)}</span>
          <input value={typed} onChange={(e) => setTyped(e.target.value)} autoComplete="off" data-autofocus />
        </label>
        {error && <p className="form-error">{error}</p>}
        <div className="form-actions">
          <button type="button" className="ghost" onClick={onClose}>
            {t.common.cancel}
          </button>
          <button className="danger-btn" disabled={busy || !ready}>
            {busy ? t.settings.reset.resetting : t.settings.reset.resetButton}
          </button>
        </div>
      </form>
    </Dialog>
  )
}

// AccountSection is the person's own account: their name, their profile in
// the company, which agents are told, and their password.
function AccountSection({ user, onUser }: { user: User; onUser: (u: User) => void }) {
  const [name, setName] = useState(user.name)
  const [title, setTitle] = useState(user.title)
  const [about, setAbout] = useState(user.about)
  const [current, setCurrent] = useState('')
  const [password, setPassword] = useState('')
  const [notice, setNotice] = useState<{ form: 'name' | 'password'; ok: boolean; text: string } | null>(null)
  const [busy, setBusy] = useState(false)
  const changed = name.trim() !== user.name || title.trim() !== user.title || about.trim() !== user.about

  async function save(e: FormEvent, form: 'name' | 'password') {
    e.preventDefault()
    setBusy(true)
    setNotice(null)
    try {
      onUser(await api.updateMe(form === 'name' ? { name, title, about } : { password, current_password: current }))
      if (form === 'password') {
        setCurrent('')
        setPassword('')
      }
      setNotice({ form, ok: true, text: form === 'name' ? t.common.saved : t.settings.account.passwordChanged })
    } catch (err) {
      setNotice({ form, ok: false, text: errorText(err) })
    }
    setBusy(false)
  }
  const said = (form: 'name' | 'password') => notice?.form === form && <p className={notice.ok ? 'form-ok' : 'form-error'}>{notice.text}</p>

  return (
    <section className="settings-section">
      <PageHead title={t.settings.account.title}>{t.settings.account.signedInAs(user.email, roleWithArticle(user.role))}</PageHead>
      <form className="card form" onSubmit={(e) => save(e, 'name')}>
        <label className="field">
          <span>{t.settings.account.yourName}</span>
          <input value={name} onChange={(e) => setName(e.target.value)} autoComplete="name" required />
          <span className="field-help">{t.settings.account.yourNameHelp}</span>
        </label>
        <ProfileFields title={title} about={about} onTitle={setTitle} onAbout={setAbout} />
        {said('name')}
        <div className="form-actions">
          <button className="primary" disabled={busy || !name.trim() || !changed}>
            {t.common.save}
          </button>
        </div>
      </form>
      <form className="card form" onSubmit={(e) => save(e, 'password')}>
        <h2>{t.settings.account.changePassword}</h2>
        <div className="field-row">
          <label className="field">
            <span>{t.settings.account.currentPassword}</span>
            <input type="password" value={current} onChange={(e) => setCurrent(e.target.value)} autoComplete="current-password" required />
          </label>
          <label className="field">
            <span>{t.settings.account.newPassword}</span>
            <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" minLength={8} required />
          </label>
        </div>
        <span className="field-help">{t.settings.account.passwordHelp}</span>
        {said('password')}
        <div className="form-actions">
          <button className="primary" disabled={busy || !current || password.length < 8}>
            {t.settings.account.changePasswordButton}
          </button>
        </div>
      </form>
    </section>
  )
}
