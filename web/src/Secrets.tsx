import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { api, type Secret } from './api'
import { ago } from './format'
import { LockIcon, PlusIcon } from './icons'
import { Dialog, errorText, PageHead } from './ui'

// Secrets is the admins' section of the secrets: the passwords, tokens and
// keys that agents' commands and scripts use, each an environment variable
// of every agent's runs. A value is never shown again.
export function Secrets() {
  const [secrets, setSecrets] = useState<Secret[]>([])
  // The dialog open: a new secret (null), or one to change.
  const [editing, setEditing] = useState<Secret | null | undefined>(undefined)
  const [error, setError] = useState('')

  const load = useCallback(() => api.secrets().then(setSecrets, (e: Error) => setError(e.message)), [])
  useEffect(() => {
    load()
  }, [load])

  const changed = load

  async function remove(s: Secret) {
    if (!confirm(`Delete ${s.name}? Agents that use it won’t get it anymore.`)) return
    try {
      await api.deleteSecret(s.name)
      changed()
    } catch (err) {
      setError(errorText(err))
    }
  }

  return (
    <section className="settings-section">
      <PageHead
        title="Secrets"
        actions={
          <button className="primary" onClick={() => setEditing(null)}>
            <PlusIcon /> Add a secret
          </button>
        }
      >
        Passwords, tokens and keys for the commands and scripts of agents: <code>SENTRY_AUTH_TOKEN</code> for sentry-cli, or{' '}
        <code>STRIPE_API_KEY</code> for a report script. Every agent gets each as an environment variable, and is told what it
        is for.
      </PageHead>
      {error && <p className="form-error">{error}</p>}
      {secrets.length === 0 ? (
        <div className="empty-note">
          <p>No secrets yet.</p>
          <button className="primary" onClick={() => setEditing(null)}>
            <PlusIcon /> Add a secret
          </button>
        </div>
      ) : (
        <div className="rows">
          {secrets.map((s) => (
            <div key={s.name} className="row">
              <span className="tile tone-violet">
                <LockIcon size={18} />
              </span>
              <div className="row-text">
                <strong>
                  <code>{s.name}</code>
                </strong>
                {s.description && <p>{s.description}</p>}
                {s.missing && <p className="form-error">No value: it came from a backup, which holds none. Agents don’t get it until you enter it again.</p>}
                <p className="clamp-1">
                  <code>{s.hint}</code> · changed{s.updated_by ? ` by ${s.updated_by}` : ''} {ago(s.updated_at)}
                </p>
              </div>
              <div className="row-actions">
                <button className="ghost small-btn" onClick={() => setEditing(s)}>
                  {s.missing ? 'Enter its value' : 'Change'}
                </button>
                <button className="ghost small-btn" onClick={() => remove(s)}>
                  Delete
                </button>
              </div>
            </div>
          ))}
        </div>
      )}
      <p className="muted small">
        Values are kept encrypted on this server, and handed to a run only; a backup holds the secrets without them. Agents’
        commands can read them: give each the least it needs, like a read-only key.
      </p>
      {editing !== undefined && (
        <SecretDialog
          secret={editing}
          onClose={() => setEditing(undefined)}
          onSaved={() => {
            setEditing(undefined)
            changed()
          }}
        />
      )}
    </section>
  )
}

// SecretDialog adds a secret, or changes secret if it is given: what it is
// for, and its value, which an empty field keeps. A missing value must be
// entered.
function SecretDialog({ secret, onClose, onSaved }: { secret: Secret | null; onClose: () => void; onSaved: () => void }) {
  const [name, setName] = useState(secret?.name ?? '')
  const [description, setDescription] = useState(secret?.description ?? '')
  const [value, setValue] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const needsValue = !secret || !!secret.missing

  async function save(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await api.saveSecret(name, { description, value: value || undefined })
      onSaved()
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }

  return (
    <Dialog title={secret ? `Change ${secret.name}` : 'Add a secret'} onClose={onClose} wide>
      <form className="form" onSubmit={save}>
        <div className="field-row">
          <label className="field">
            <span>Name</span>
            <input
              value={name}
              onChange={(e) => setName(e.target.value.toUpperCase().replace(/[^A-Z0-9_]+/g, '_'))}
              className="mono"
              placeholder="STRIPE_API_KEY"
              disabled={!!secret}
              required
              data-autofocus={!secret || undefined}
            />
            <span className="field-help">The environment variable it is in.</span>
          </label>
          <label className="field field-wide">
            <span>What it is for</span>
            <input value={description} onChange={(e) => setDescription(e.target.value)} placeholder="Stripe, read only: for the sales report" maxLength={500} />
            <span className="field-help">Agents are told this, never the value.</span>
          </label>
        </div>
        <label className="field">
          <span>Value</span>
          <input
            type="password"
            value={value}
            onChange={(e) => setValue(e.target.value)}
            className="mono"
            placeholder={needsValue ? 'Paste it' : `Leave it empty to keep ${secret?.hint}`}
            autoComplete="off"
            required={needsValue}
            data-autofocus={secret ? true : undefined}
          />
        </label>
        {error && <p className="form-error">{error}</p>}
        <div className="form-actions">
          <button type="button" className="ghost" onClick={onClose}>
            Cancel
          </button>
          <button className="primary" disabled={busy || !name || (needsValue && !value)}>
            {secret ? 'Save' : 'Add the secret'}
          </button>
        </div>
      </form>
    </Dialog>
  )
}
