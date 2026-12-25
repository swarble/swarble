import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { api, ApiError, type Agent, type Repository } from './api'
import { AgentFace } from './avatars'
import { ago } from './format'
import { t } from './i18n'
import { AlertIcon, BranchIcon, PlusIcon } from './icons'
import { Dialog, errorText, PageHead } from './ui'

// Repositories is the section of the code repositories agents work on: on
// GitHub or another git host, or in a folder of this computer. Everyone sees
// them, and picks them for agents; admins add, change and remove them.
// onChanged tells the office.
export function Repositories({ admin, agents, onChanged }: { admin: boolean; agents: Agent[]; onChanged: () => void }) {
  const [repos, setRepos] = useState<Repository[]>([])
  // The dialog open: a new repository (null), or one to change.
  const [editing, setEditing] = useState<Repository | null | undefined>(undefined)
  const [error, setError] = useState('')

  const load = useCallback(() => api.repositories().then(setRepos, (e: Error) => setError(e.message)), [])
  useEffect(() => {
    load()
  }, [load])

  async function remove(r: Repository) {
    if (!confirm(t.repositories.confirmRemove(r.name))) return
    try {
      await api.deleteRepository(r.name)
      load()
      onChanged()
    } catch (err) {
      setError(errorText(err))
    }
  }

  return (
    <section className="settings-section">
      <PageHead
        title={t.repositories.title}
        actions={
          admin && (
            <button className="primary" onClick={() => setEditing(null)}>
              <PlusIcon /> {t.repositories.add}
            </button>
          )
        }
      >
        {t.repositories.about(<code>code/</code>) /* i18n-ignore */}
      </PageHead>
      {error && <p className="form-error">{error}</p>}
      {repos.length === 0 ? (
        <div className="empty-note">
          <p>{admin ? t.repositories.none : t.repositories.noneAdminAdds}</p>
          {admin && (
            <button className="primary" onClick={() => setEditing(null)}>
              <PlusIcon /> {t.repositories.add}
            </button>
          )}
        </div>
      ) : (
        <div className="rows">
          {repos.map((r) => {
            const users = agents.filter((a) => a.repositories?.includes(r.name))
            return (
              <div key={r.name} className="row">
                <span className="tile tone-teal">
                  <BranchIcon size={18} />
                </span>
                <div className="row-text">
                  <strong>{r.name}</strong>
                  <p className="clamp-1">
                    <code>{r.url}</code>
                    {r.branch && <> · {t.repositories.fromBranch(r.branch)}</>}
                    {r.has_token && ` · ${t.repositories.withToken}`}
                  </p>
                  <p className="clamp-1">
                    {t.repositories.workOnIt(users.map((a) => a.name))} · {t.repositories.added(r.added_by, ago(r.added_at))}
                  </p>
                </div>
                <div className="faces">
                  {users.slice(0, 4).map((a) => (
                    <a key={a.id} href={`#/agents/${a.id}/edit`} title={a.name}>
                      <AgentFace agent={a} />
                    </a>
                  ))}
                </div>
                {admin && (
                  <div className="row-actions">
                    <button className="ghost small-btn" onClick={() => setEditing(r)}>
                      {t.common.change}
                    </button>
                    <button className="ghost small-btn" onClick={() => remove(r)}>
                      {t.common.remove}
                    </button>
                  </div>
                )}
              </div>
            )
          })}
        </div>
      )}
      <p className="muted small">{t.repositories.pickNote}</p>
      {editing !== undefined && (
        <RepositoryDialog
          repo={editing}
          onClose={() => setEditing(undefined)}
          onSaved={() => {
            setEditing(undefined)
            load()
            onChanged()
          }}
        />
      )}
    </section>
  )
}

// nameOf is a repository's name from its address: its last part, as a
// folder name ("https://github.com/acme/Web-Site.git" is web-site).
function nameOf(url: string) {
  const last = url.replace(/\/+$/, '').replace(/\.git$/, '').split(/[/:]/).at(-1) ?? ''
  return last
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
}

// RepositoryDialog adds a repository, or changes repo if it is given. Swarble
// checks that it reaches it first, as the user that runs agents.
function RepositoryDialog({ repo, onClose, onSaved }: { repo: Repository | null; onClose: () => void; onSaved: () => void }) {
  const [where, setWhere] = useState<'git' | 'folder'>(repo?.url.startsWith('/') ? 'folder' : 'git')
  const [url, setUrl] = useState(repo?.url ?? '')
  const [name, setName] = useState(repo?.name ?? '')
  const [named, setNamed] = useState(!!repo)
  const [branch, setBranch] = useState(repo?.branch ?? '')
  const [token, setToken] = useState('')
  const [clearToken, setClearToken] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<{ text: string; canForce: boolean } | null>(null)

  async function save(e?: FormEvent, force = false) {
    e?.preventDefault()
    setBusy(true)
    setError(null)
    try {
      if (repo) await api.updateRepository(repo.name, { url, branch, token, clear_token: clearToken, force })
      else await api.addRepository({ name, url, branch, token, force })
      onSaved()
    } catch (err) {
      setError({ text: errorText(err), canForce: err instanceof ApiError && err.status === 502 })
      setBusy(false)
    }
  }

  return (
    <Dialog title={repo ? t.repositories.dialog.change(repo.name) : t.repositories.dialog.title} onClose={onClose} wide>
      <form className="form" onSubmit={save}>
        <div className="segmented" role="group" aria-label={t.repositories.dialog.where}>
          <button type="button" aria-pressed={where === 'git'} onClick={() => setWhere('git')}>
            {t.repositories.dialog.onGit}
          </button>
          <button type="button" aria-pressed={where === 'folder'} onClick={() => setWhere('folder')}>
            {t.repositories.dialog.inFolder}
          </button>
        </div>
        <label className="field">
          <span>{where === 'git' ? t.repositories.dialog.address : t.repositories.dialog.folder}</span>
          <input
            value={url}
            onChange={(e) => {
              setUrl(e.target.value)
              if (!named) setName(nameOf(e.target.value))
            }}
            className="mono"
            placeholder={where === 'git' ? 'https://github.com/acme/website' : '/Users/you/code/website'}
            required
            data-autofocus
          />
          <span className="field-help">
            {where === 'git' ? t.repositories.dialog.addressHelp('git@github.com:acme/website.git') : t.repositories.dialog.folderHelp}
          </span>
        </label>
        <div className="field-row">
          <label className="field">
            <span>{t.common.name}</span>
            <input
              value={name}
              onChange={(e) => {
                setName(e.target.value.toLowerCase().replace(/[^a-z0-9-]+/g, '-'))
                setNamed(true)
              }}
              placeholder="website" // i18n-ignore: a folder name, as typed
              disabled={!!repo}
              required
            />
            <span className="field-help">{t.repositories.dialog.nameHelp(`code/${name || 'website'}`)}</span>
          </label>
          <label className="field">
            <span>{t.repositories.dialog.branch}</span>
            <input value={branch} onChange={(e) => setBranch(e.target.value)} placeholder={t.repositories.dialog.branchExample} />
            <span className="field-help">{t.repositories.dialog.branchHelp}</span>
          </label>
        </div>
        {where === 'git' && (
          <label className="field">
            <span>{t.repositories.dialog.token}</span>
            <input
              type="password"
              value={token}
              onChange={(e) => setToken(e.target.value)}
              className="mono"
              placeholder={repo?.has_token ? t.repositories.dialog.keepToken : t.repositories.dialog.noToken}
              autoComplete="off"
            />
            <span className="field-help">{t.repositories.dialog.tokenHelp}</span>
          </label>
        )}
        {repo?.has_token && (
          <label className="check">
            <input type="checkbox" checked={clearToken} onChange={(e) => setClearToken(e.target.checked)} />
            {t.repositories.dialog.removeToken}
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
                  <button type="button" className="link-btn" onClick={() => save(undefined, true)}>
                    {t.repositories.dialog.saveAnyway}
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
          <button className="primary" disabled={busy || !url.trim() || !name}>
            {busy ? t.common.checking : repo ? t.repositories.dialog.checkAndSave : t.repositories.dialog.checkAndAdd}
          </button>
        </div>
      </form>
    </Dialog>
  )
}
