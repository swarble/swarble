import { useCallback, useEffect, useState } from 'react'
import { api, roles, type Invite, type Role, type User } from './api'
import { PersonFace } from './avatars'
import { ago } from './format'
import { PlusIcon } from './icons'
import { can, roleAbout, roleName } from './roles'
import { CopyField, Dialog, errorText, PageHead } from './ui'

// People is the admins' section of the people who can sign in: invite
// links, roles, profiles, and removing someone. Only an owner changes an
// owner, or makes one.
export function People({ me, onChanged }: { me: User; onChanged?: () => void }) {
  const [users, setUsers] = useState<User[]>([])
  const [invites, setInvites] = useState<Invite[]>([])
  const [inviting, setInviting] = useState(false)
  const [editing, setEditing] = useState<User | null>(null)
  const [error, setError] = useState('')
  const owner = can(me, 'owner')
  // The roles me may give: an owner only by an owner.
  const giveable = roles.filter((r) => r !== 'owner' || owner)

  const load = useCallback(() => {
    api.users().then(setUsers, (e: Error) => setError(e.message))
    api.invites().then(setInvites, () => {})
    onChanged?.()
  }, [onChanged])
  useEffect(() => {
    load()
  }, [load])

  // act runs a change, shows what went wrong if it did, and reloads.
  const act = (change: () => Promise<unknown>) => {
    setError('')
    change().then(load, (e: Error) => setError(e.message))
  }

  return (
    <section className="settings-section">
      <PageHead
        title="People"
        actions={
          <button className="primary" onClick={() => setInviting(true)}>
            <PlusIcon /> Invite someone
          </button>
        }
      >
        The people of the company who can sign in, and their roles. Each role does everything the ones under it do: a user works in the office; an
        editor also makes and changes agents, their skills and schedules, and the memory; an admin also manages people, AI and the server; an owner
        also manages the owners. Agents are told each person’s title and what they say about themselves.
      </PageHead>
      {error && <p className="form-error">{error}</p>}

      <div className="rows">
        {users.map((u) => (
          <div key={u.id} className="row">
            <PersonFace person={u} size={40} />
            <div className="row-text">
              <strong className="clamp-1">
                {u.name}
                {u.id === me.id && <span className="muted"> (you)</span>}
              </strong>
              <p className="clamp-1">
                {u.title && `${u.title} · `}
                {u.email} · {u.id === me.id ? 'active now' : `last active ${ago(u.last_active_at)}`}
              </p>
            </div>
            {u.id === me.id || (u.role === 'owner' && !owner) ? (
              <span className="badge">{roleName[u.role]}</span>
            ) : (
              <>
                <label className="field">
                  <span className="visually-hidden">Role of {u.name}</span>
                  <select value={u.role} onChange={(e) => act(() => api.setRole(u.id, e.target.value as Role))}>
                    {giveable.map((r) => (
                      <option key={r} value={r}>
                        {roleName[r]}
                      </option>
                    ))}
                  </select>
                </label>
                <button className="ghost small-btn" onClick={() => setEditing(u)}>
                  Profile
                </button>
                <button
                  className="ghost small-btn"
                  onClick={() => confirm(`Remove ${u.name}? They won't be able to sign in. Their runs stay.`) && act(() => api.deleteUser(u.id))}
                >
                  Remove
                </button>
              </>
            )}
          </div>
        ))}
        {invites.map((i) => (
          <div key={`invite-${i.id}`} className="row">
            <span className="tile">?</span>
            <div className="row-text">
              <strong>Invited {roleName[i.role]?.toLowerCase() ?? i.role}, not joined yet</strong>
              <p>
                By {i.invited_by || 'an admin'}, {ago(i.created_at)}. The link works until {new Date(i.expires_at).toLocaleDateString()}.
              </p>
            </div>
            <button className="ghost small-btn" onClick={() => act(() => api.cancelInvite(i.id))}>
              Cancel invite
            </button>
          </div>
        ))}
      </div>
      {inviting && (
        <InviteDialog
          roles={giveable}
          onClose={() => {
            setInviting(false)
            load()
          }}
        />
      )}
      {editing && (
        <ProfileDialog
          user={editing}
          onSave={(p) => api.setProfile(editing.id, p)}
          onClose={() => {
            setEditing(null)
            load()
          }}
        />
      )}
    </section>
  )
}

// ProfileDialog changes a person's title and what they say about
// themselves, which agents are told: onSave saves them.
export function ProfileDialog({
  user,
  onSave,
  onClose,
}: {
  user: User
  onSave: (p: { title: string; about: string }) => Promise<unknown>
  onClose: () => void
}) {
  const [title, setTitle] = useState(user.title)
  const [about, setAbout] = useState(user.about)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function save() {
    setBusy(true)
    setError('')
    try {
      await onSave({ title, about })
      onClose()
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }
  return (
    <Dialog title={`${user.name}’s profile`} onClose={onClose}>
      <ProfileFields title={title} about={about} onTitle={setTitle} onAbout={setAbout} />
      {error && <p className="form-error">{error}</p>}
      <div className="form-actions">
        <button className="ghost" onClick={onClose}>
          Cancel
        </button>
        <button className="primary" onClick={save} disabled={busy}>
          Save
        </button>
      </div>
    </Dialog>
  )
}

// ProfileFields are a person's title and what they say about themselves.
export function ProfileFields({
  title,
  about,
  onTitle,
  onAbout,
}: {
  title: string
  about: string
  onTitle: (s: string) => void
  onAbout: (s: string) => void
}) {
  return (
    <>
      <label className="field">
        <span>Title</span>
        <input value={title} onChange={(e) => onTitle(e.target.value)} maxLength={60} placeholder="Head of marketing" />
        <span className="field-help">What they do, in a few words. Agents and people see it beside their name.</span>
      </label>
      <label className="field">
        <span>About</span>
        <textarea
          value={about}
          onChange={(e) => onAbout(e.target.value)}
          maxLength={500}
          rows={4}
          placeholder="What I work on, and what to ask me about."
        />
        <span className="field-help">Every agent is told it, so it knows whom to ask what. At most 500 characters.</span>
      </label>
    </>
  )
}

// InviteDialog makes an invite link for one of roles, and shows it to copy.
function InviteDialog({ roles, onClose }: { roles: Role[]; onClose: () => void }) {
  const [role, setRole] = useState<Role>('editor')
  const [link, setLink] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function create() {
    setBusy(true)
    setError('')
    try {
      const { token } = await api.createInvite(role)
      setLink(`${location.origin}/#/join/${token}`)
    } catch (err) {
      setError(errorText(err))
    }
    setBusy(false)
  }

  return (
    <Dialog title="Invite someone" onClose={onClose}>
      {link ? (
        <>
          <p>Send this link to them yourself: Swarble doesn’t send email. They choose their name and password when they open it.</p>
          <CopyField value={link} label="Invite link" />
          <p className="muted small">It works once, for 7 days.</p>
          <div className="form-actions">
            <button className="primary" onClick={onClose}>
              Done
            </button>
          </div>
        </>
      ) : (
        <>
          <div className="choices">
            {[...roles].reverse().map((r) => (
              <button key={r} type="button" className="choice" aria-pressed={role === r} onClick={() => setRole(r)}>
                <span>
                  <strong>{roleName[r]}</strong>
                  <small>{roleAbout[r]}</small>
                </span>
              </button>
            ))}
          </div>
          {error && <p className="form-error">{error}</p>}
          <div className="form-actions">
            <button className="ghost" onClick={onClose}>
              Cancel
            </button>
            <button className="primary" onClick={create} disabled={busy}>
              Create invite link
            </button>
          </div>
        </>
      )}
    </Dialog>
  )
}
