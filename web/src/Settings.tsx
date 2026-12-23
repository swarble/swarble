import { useEffect, useState, type FormEvent } from 'react'
import { Access } from './Access'
import { api, backupURL, type Agent, type Budget, type DataUsage, type Info, type User } from './api'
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

export const settingsSections = ['company', 'people', 'memory', 'modules', 'ai', 'access', 'repositories', 'integrations', 'secrets', 'account'] as const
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
  info,
  agents,
  onAgents,
  onInfo,
  onUser,
  onPeople,
  onCompany,
  onReset,
}: {
  section: SettingsSection
  sub: string
  user: User
  company: string
  info: Info | null
  agents: Agent[]
  onAgents: () => void
  onInfo: (fresh?: boolean) => void
  onUser: (u: User) => void
  /** The people changed: their faces and names are read again. */
  onPeople?: () => void
  onCompany: (name: string) => void
  onReset: () => void
}) {
  const admin = can(user, 'admin')
  const adminOnly = <p className="empty-note">Only an admin can see this.</p>
  return (
    <div className={wideSections.includes(section) ? 'page' : 'page page-narrow'}>
      {section === 'company' && (
        <CompanySection
          company={company}
          admin={admin}
          owner={can(user, 'owner')}
          canRestart={!!info?.can_restart}
          onRestarted={() => onInfo(true)}
          onCompany={onCompany}
          onReset={onReset}
        />
      )}
      {section === 'people' && (admin ? <People me={user} onChanged={onPeople} /> : adminOnly)}
      {section === 'memory' && <Memory sub={sub} admin={admin} agents={agents} />}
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

// CompanySection is the company's name and its rules, which every agent
// follows; and for admins, out of the way under Advanced, restarting
// Swarble, where it keeps everything, with a backup to download, and
// resetting the server.
function CompanySection({
  company,
  admin,
  owner,
  canRestart,
  onRestarted,
  onCompany,
  onReset,
}: {
  company: string
  admin: boolean
  /** Only an owner resets the server. */
  owner: boolean
  canRestart: boolean
  onRestarted: () => void
  onCompany: (n: string) => void
  onReset: () => void
}) {
  const [name, setName] = useState(company)
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null)
  const [busy, setBusy] = useState(false)
  const [resetting, setResetting] = useState(false)

  async function save(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setNotice(null)
    try {
      const r = await api.setCompany(name)
      onCompany(r.company)
      setNotice({ ok: true, text: 'Saved.' })
    } catch (err) {
      setNotice({ ok: false, text: errorText(err) })
    }
    setBusy(false)
  }

  return (
    <section className="settings-section">
      <PageHead title="Company">
        {company}’s name, on the office wall, its budget for what agents spend, and its rules, which every agent is told.
        {!admin && ' Only an admin can change them.'}
      </PageHead>
      <form className="card form" onSubmit={save}>
        <label className="field">
          <span>Name</span>
          <input value={name} onChange={(e) => setName(e.target.value)} maxLength={100} disabled={!admin} required />
        </label>
        {notice && <p className={notice.ok ? 'form-ok' : 'form-error'}>{notice.text}</p>}
        {admin && (
          <div className="form-actions">
            <button className="primary" disabled={busy || !name.trim() || name.trim() === company}>
              Save
            </button>
          </div>
        )}
      </form>

      <BudgetCard admin={admin} />

      <RulesCard admin={admin} />

      {admin && (
        <details className="settings-advanced">
          <summary>Advanced</summary>
          {canRestart && (
            <div className="card form">
              <div>
                <h2>Restart</h2>
                <p className="muted small">
                  Stops Swarble and starts it again, as after installing a runner or changing its settings with{' '}
                  <code>swarble config</code>. Runs going now stop; it is back in a few seconds.
                </p>
              </div>
              <div className="form-actions">
                <RestartButton onBack={onRestarted} label="Restart Swarble…" className="ghost" />
              </div>
            </div>
          )}
          <DataCard />
          <section className="danger-zone" aria-labelledby="reset-heading">
            <h2 id="reset-heading">Reset this server</h2>
            <p className="muted small">
              Deletes everything on it and starts again from setup, as on a new install: people, agents, runs, files, the
              memory, the AI providers’ keys, the secrets, the code repositories and the integrations. This can’t be undone.
            </p>
            {owner ? (
              <button type="button" className="danger-link" onClick={() => setResetting(true)}>
                Reset the server…
              </button>
            ) : (
              <p className="muted small">Only an owner resets the server.</p>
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
      setNotice({ ok: true, text: 'Saved.' })
    } catch (err) {
      setNotice({ ok: false, text: errorText(err) })
    }
    setBusy(false)
  }

  const used = budget && budget.budget > 0 ? Math.min(1, budget.spent / budget.budget) : 0
  const month = new Date().toLocaleDateString('en-US', { month: 'long' })
  return (
    <form className="card form" onSubmit={save}>
      <div>
        <h2>Budget</h2>
        <p className="muted small">
          What all agents’ runs may cost in a calendar month, together. Once they have, no run starts until the next month or until the
          budget is raised, and a Claude Code run stops when it gets there. An agent can have a budget of its own too, on its edit page.
        </p>
      </div>
      {budget && (
        <div className="budget-meter">
          <span>
            Spent in {month}: <strong>{money(budget.spent)}</strong>
            {budget.budget > 0 && ` of ${money(budget.budget)}`}
          </span>
          {budget.budget > 0 && (
            <span className={`meter${used >= 1 ? ' is-full' : used >= 0.8 ? ' is-near' : ''}`} aria-hidden="true">
              <span style={{ width: `${used * 100}%` }} />
            </span>
          )}
        </div>
      )}
      <label className="field">
        <span>Monthly budget, in US dollars</span>
        <input
          type="number"
          min="0"
          step="any"
          inputMode="decimal"
          placeholder="No limit"
          value={value}
          onChange={(e) => setValue(e.target.value)}
          disabled={!admin}
        />
        <span className="field-help">
          A run costs what its runner reports. With a runner’s own sign-in, which a plan pays for, that is what the run would cost with an API
          key.
        </span>
      </label>
      {notice && <p className={notice.ok ? 'form-ok' : 'form-error'}>{notice.text}</p>}
      {admin && (
        <div className="form-actions">
          <button className="primary" disabled={busy || !budget || (Number(value) || 0) === budget.budget}>
            Save
          </button>
        </div>
      )}
    </form>
  )
}

// dataNames say what each part of the data folder holds.
const dataNames: Record<string, string> = {
  'swarble.db': 'People, runs, settings, keys, secrets, repositories and integrations (SQLite)',
  agents: 'The agents: their instructions and skills',
  workspaces: 'Where each agent works, which only it sees: its scratch files, memory, code and sessions',
  memory: 'The company memory',
  files: 'The company’s files, which every person and agent shares: what people upload and agents make',
  artifacts: 'The artifacts: the pages agents published, every version, and the data their sources gave last',
  'secret.key': 'The key that encrypts the API keys, secrets and tokens',
  certs: 'The HTTPS certificates',
}

// DataCard shows where Swarble keeps everything, the room each part takes,
// and downloads a backup of all of it.
function DataCard() {
  const [data, setData] = useState<DataUsage | null>(null)
  const [error, setError] = useState('')
  useEffect(() => {
    api.data().then(setData, (e: Error) => setError(e.message))
  }, [])
  const total = data?.parts.reduce((n, p) => n + p.bytes, 0) ?? 0
  return (
    <div className="card form">
      <div>
        <h2>Data</h2>
        <p className="muted small">
          Everything Swarble keeps is in one folder on this server, and nowhere else: this database, and these files.
          Copying the folder copies all of it. To keep it in another folder, run <code>swarble config set data</code> and
          that folder, then <code>swarble restart</code> (install.sh keeps it in <code>/var/lib/swarble</code>). The
          company’s files may have a folder of their own: <code>swarble config set files</code> and that folder.
        </p>
      </div>
      {error && <p className="form-error">{error}</p>}
      {data && (
        <>
          <code className="data-folder">{data.folder}</code>
          {!data.files.folder.startsWith(data.folder + '/') && (
            <p className="muted small">
              The company’s files are in <code>{data.files.folder}</code>.
            </p>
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
                    <p>{dataNames[p.name]}</p>
                  </div>
                  <span className="muted small">{size(p.bytes)}</span>
                </div>
              ))}
          </div>
          <div className="form-actions">
            <span className="muted small push-left">{size(total)} in all.</span>
            <a className="ghost" href={backupURL} download>
              <DownloadIcon /> Download a backup
            </a>
          </div>
          <p className="muted small">
            The backup is the whole folder, as a .tar.gz: unpack it, and have Swarble use the folder in it with{' '}
            <code>swarble config set data</code>. It holds <code>secret.key</code>, which decrypts the AI keys, tokens and integrations’ settings
            in it: keep it as safe as this server. Secrets go in it without their values: enter them again after a restore.
          </p>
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

  const count = files ? (files.count === 1 ? '1 file' : `${files.count.toLocaleString()} files`) : 'every file'
  return (
    <Dialog title="Reset this server?" onClose={onClose}>
      <form className="form" onSubmit={reset}>
        <p>Everything on it goes for good:</p>
        <ul className="muted small" style={{ margin: 0, paddingLeft: 20 }}>
          <li>everyone’s account and sign-in, yours too, and the invite links</li>
          <li>every agent, with its skills, workspace, memory and runs; a run going now stops</li>
          <li>the artifacts agents published, with every version</li>
          <li>the company memory, the AI providers’ keys, the secrets, the code repositories and the integrations</li>
          <li>
            <strong>all of the company’s files</strong>
            {files && (
              <>
                : {count}
                {files.count > 0 && `, ${size(files.bytes)},`} in <code>{files.folder}</code>
              </>
            )}
          </li>
        </ul>
        <p className="banner err" role="alert">
          <AlertIcon />
          <span>
            <strong>The company’s files are deleted too.</strong> Every file people uploaded and agents made goes, in every folder,
            with no copy kept. To keep them, copy the folder elsewhere first, or download a backup.
          </span>
        </p>
        <label className="check">
          <input type="checkbox" checked={filesGo} onChange={(e) => setFilesGo(e.target.checked)} />
          <span>
            <strong>Delete all of the company’s files too</strong>
            <small>{files ? `${count} in ${files.folder}` : 'Every file in the company’s files folder'}</small>
          </span>
        </label>
        <p className="muted small">Then the next person to open Swarble sets it up again, as on a new install.</p>
        <label className="field">
          <span>Type {company} to confirm</span>
          <input value={typed} onChange={(e) => setTyped(e.target.value)} autoComplete="off" data-autofocus />
        </label>
        {error && <p className="form-error">{error}</p>}
        <div className="form-actions">
          <button type="button" className="ghost" onClick={onClose}>
            Cancel
          </button>
          <button className="danger-btn" disabled={busy || !ready}>
            {busy ? 'Resetting…' : 'Reset the server'}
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
      setNotice({ form, ok: true, text: form === 'name' ? 'Saved.' : 'Your password is changed. You are signed out everywhere else.' })
    } catch (err) {
      setNotice({ form, ok: false, text: errorText(err) })
    }
    setBusy(false)
  }
  const said = (form: 'name' | 'password') => notice?.form === form && <p className={notice.ok ? 'form-ok' : 'form-error'}>{notice.text}</p>

  return (
    <section className="settings-section">
      <PageHead title="My account">
        You sign in as {user.email}, {roleWithArticle(user.role)}.
      </PageHead>
      <form className="card form" onSubmit={(e) => save(e, 'name')}>
        <label className="field">
          <span>Your name</span>
          <input value={name} onChange={(e) => setName(e.target.value)} autoComplete="name" required />
          <span className="field-help">On the runs you start.</span>
        </label>
        <ProfileFields title={title} about={about} onTitle={setTitle} onAbout={setAbout} />
        {said('name')}
        <div className="form-actions">
          <button className="primary" disabled={busy || !name.trim() || !changed}>
            Save
          </button>
        </div>
      </form>
      <form className="card form" onSubmit={(e) => save(e, 'password')}>
        <h2>Change your password</h2>
        <div className="field-row">
          <label className="field">
            <span>Current password</span>
            <input type="password" value={current} onChange={(e) => setCurrent(e.target.value)} autoComplete="current-password" required />
          </label>
          <label className="field">
            <span>New password</span>
            <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" minLength={8} required />
          </label>
        </div>
        <span className="field-help">At least 8 characters.</span>
        {said('password')}
        <div className="form-actions">
          <button className="primary" disabled={busy || !current || password.length < 8}>
            Change password
          </button>
        </div>
      </form>
    </section>
  )
}
