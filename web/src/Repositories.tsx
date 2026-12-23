import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { api, ApiError, type Agent, type Repository } from './api'
import { AgentFace } from './avatars'
import { ago } from './format'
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
    if (!confirm(`Remove ${r.name}? Agents stop getting it; their copies stay in their workspaces.`)) return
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
        title="Code repositories"
        actions={
          admin && (
            <button className="primary" onClick={() => setEditing(null)}>
              <PlusIcon /> Add a repository
            </button>
          )
        }
      >
        The code agents work on. Each agent picked for a repository, in its settings, has a copy of its own in its workspace
        (<code>code/</code>), brought up to date before each task while it holds no work of the agent’s. Agents change code on
        a branch of their own, and push it when they can.
      </PageHead>
      {error && <p className="form-error">{error}</p>}
      {repos.length === 0 ? (
        <div className="empty-note">
          <p>{admin ? 'No repositories yet.' : 'No repositories yet: an admin adds them.'}</p>
          {admin && (
            <button className="primary" onClick={() => setEditing(null)}>
              <PlusIcon /> Add a repository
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
                    {r.branch && <> · from {r.branch}</>}
                    {r.has_token && ' · with a token'}
                  </p>
                  <p className="clamp-1">
                    {users.length ? `${users.map((a) => a.name).join(', ')} work${users.length === 1 ? 's' : ''} on it` : 'No agent works on it yet'} · added
                    {r.added_by ? ` by ${r.added_by}` : ''} {ago(r.added_at)}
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
                      Change
                    </button>
                    <button className="ghost small-btn" onClick={() => remove(r)}>
                      Remove
                    </button>
                  </div>
                )}
              </div>
            )
          })}
        </div>
      )}
      <p className="muted small">Pick the repositories of an agent in its settings: Edit, on its page.</p>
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
    <Dialog title={repo ? `Change ${repo.name}` : 'Add a code repository'} onClose={onClose} wide>
      <form className="form" onSubmit={save}>
        <div className="segmented" role="group" aria-label="Where it is">
          <button type="button" aria-pressed={where === 'git'} onClick={() => setWhere('git')}>
            On GitHub or another git host
          </button>
          <button type="button" aria-pressed={where === 'folder'} onClick={() => setWhere('folder')}>
            In a folder on this computer
          </button>
        </div>
        <label className="field">
          <span>{where === 'git' ? 'Address' : 'Folder'}</span>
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
            {where === 'git'
              ? 'Its HTTPS address, or its SSH one (git@github.com:acme/website.git), which uses the SSH keys of the user that runs agents.'
              : 'The full path of a git repository on this computer. Agents clone it, and push their branches back to it, for you to merge.'}
          </span>
        </label>
        <div className="field-row">
          <label className="field">
            <span>Name</span>
            <input
              value={name}
              onChange={(e) => {
                setName(e.target.value.toLowerCase().replace(/[^a-z0-9-]+/g, '-'))
                setNamed(true)
              }}
              placeholder="website"
              disabled={!!repo}
              required
            />
            <span className="field-help">Its folder: code/{name || 'website'}</span>
          </label>
          <label className="field">
            <span>Branch</span>
            <input value={branch} onChange={(e) => setBranch(e.target.value)} placeholder="its own: main" />
            <span className="field-help">Agents start from it.</span>
          </label>
        </div>
        {where === 'git' && (
          <label className="field">
            <span>Token, for a private repository</span>
            <input
              type="password"
              value={token}
              onChange={(e) => setToken(e.target.value)}
              className="mono"
              placeholder={repo?.has_token ? 'Leave it empty to keep the one it has' : 'None: a public repository, or SSH'}
              autoComplete="off"
            />
            <span className="field-help">
              A GitHub fine-grained token for this repository, with Contents read and write: agents clone with it, and push
              their branches. Kept encrypted; agents that work on the repository can read it.
            </span>
          </label>
        )}
        {repo?.has_token && (
          <label className="check">
            <input type="checkbox" checked={clearToken} onChange={(e) => setClearToken(e.target.checked)} />
            Remove its token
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
                    Save it anyway
                  </button>
                </>
              )}
            </span>
          </p>
        )}
        <div className="form-actions">
          <button type="button" className="ghost" onClick={onClose}>
            Cancel
          </button>
          <button className="primary" disabled={busy || !url.trim() || !name}>
            {busy ? 'Checking…' : repo ? 'Check and save' : 'Check and add'}
          </button>
        </div>
      </form>
    </Dialog>
  )
}
