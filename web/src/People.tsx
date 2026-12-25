import { useCallback, useEffect, useState } from 'react'
import { api, roles, type Invite, type Role, type User } from './api'
import { PersonFace } from './avatars'
import { ago } from './format'
import { locale, t } from './i18n'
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
        title={t.people.title}
        actions={
          <button className="primary" onClick={() => setInviting(true)}>
            <PlusIcon /> {t.people.inviteButton}
          </button>
        }
      >
        {t.people.about}
      </PageHead>
      {error && <p className="form-error">{error}</p>}

      <div className="rows">
        {users.map((u) => (
          <div key={u.id} className="row">
            <PersonFace person={u} size={40} />
            <div className="row-text">
              <strong className="clamp-1">
                {u.name}
                {u.id === me.id && <span className="muted"> {t.people.you}</span>}
              </strong>
              <p className="clamp-1">
                {u.title && `${u.title} · `}
                {u.email} · {u.id === me.id ? t.people.activeNow : t.people.lastActive(ago(u.last_active_at))}
              </p>
            </div>
            {u.id === me.id || (u.role === 'owner' && !owner) ? (
              <span className="badge">{roleName(u.role)}</span>
            ) : (
              <>
                <label className="field">
                  <span className="visually-hidden">{t.people.roleOf(u.name)}</span>
                  <select value={u.role} onChange={(e) => act(() => api.setRole(u.id, e.target.value as Role))}>
                    {giveable.map((r) => (
                      <option key={r} value={r}>
                        {roleName(r)}
                      </option>
                    ))}
                  </select>
                </label>
                <button className="ghost small-btn" onClick={() => setEditing(u)}>
                  {t.people.profile}
                </button>
                <button className="ghost small-btn" onClick={() => confirm(t.people.removeConfirm(u.name)) && act(() => api.deleteUser(u.id))}>
                  {t.common.remove}
                </button>
              </>
            )}
          </div>
        ))}
        {invites.map((i) => (
          <div key={`invite-${i.id}`} className="row">
            <span className="tile">?</span>
            <div className="row-text">
              <strong>{t.people.invitedNotJoined(t.roles.withoutArticle[i.role] ?? i.role)}</strong>
              <p>{t.people.invitedBy(i.invited_by || t.people.anAdmin, ago(i.created_at), new Date(i.expires_at).toLocaleDateString(locale()))}</p>
            </div>
            <button className="ghost small-btn" onClick={() => act(() => api.cancelInvite(i.id))}>
              {t.people.cancelInvite}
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
    <Dialog title={t.people.profileOf(user.name)} onClose={onClose}>
      <ProfileFields title={title} about={about} onTitle={setTitle} onAbout={setAbout} />
      {error && <p className="form-error">{error}</p>}
      <div className="form-actions">
        <button className="ghost" onClick={onClose}>
          {t.common.cancel}
        </button>
        <button className="primary" onClick={save} disabled={busy}>
          {t.common.save}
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
        <span>{t.people.titleLabel}</span>
        <input value={title} onChange={(e) => onTitle(e.target.value)} maxLength={60} placeholder={t.people.titleExample} />
        <span className="field-help">{t.people.titleHelp}</span>
      </label>
      <label className="field">
        <span>{t.people.aboutLabel}</span>
        <textarea
          value={about}
          onChange={(e) => onAbout(e.target.value)}
          maxLength={500}
          rows={4}
          placeholder={t.people.aboutExample}
        />
        <span className="field-help">{t.people.aboutHelp}</span>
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
    <Dialog title={t.people.invite.title} onClose={onClose}>
      {link ? (
        <>
          <p>{t.people.invite.sendIt}</p>
          <CopyField value={link} label={t.people.invite.link} />
          <p className="muted small">{t.people.invite.worksOnce}</p>
          <div className="form-actions">
            <button className="primary" onClick={onClose}>
              {t.common.done}
            </button>
          </div>
        </>
      ) : (
        <>
          <div className="choices">
            {[...roles].reverse().map((r) => (
              <button key={r} type="button" className="choice" aria-pressed={role === r} onClick={() => setRole(r)}>
                <span>
                  <strong>{roleName(r)}</strong>
                  <small>{roleAbout(r)}</small>
                </span>
              </button>
            ))}
          </div>
          {error && <p className="form-error">{error}</p>}
          <div className="form-actions">
            <button className="ghost" onClick={onClose}>
              {t.common.cancel}
            </button>
            <button className="primary" onClick={create} disabled={busy}>
              {t.people.invite.create}
            </button>
          </div>
        </>
      )}
    </Dialog>
  )
}
