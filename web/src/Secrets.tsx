import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { api, type Secret } from './api'
import { ago } from './format'
import { t } from './i18n'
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
    if (!confirm(t.secrets.confirmDelete(s.name))) return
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
        title={t.secrets.title}
        actions={
          <button className="primary" onClick={() => setEditing(null)}>
            <PlusIcon /> {t.secrets.add}
          </button>
        }
      >
        {t.secrets.about(<code>SENTRY_AUTH_TOKEN</code>, <code>STRIPE_API_KEY</code>) /* i18n-ignore */}
      </PageHead>
      {error && <p className="form-error">{error}</p>}
      {secrets.length === 0 ? (
        <div className="empty-note">
          <p>{t.secrets.none}</p>
          <button className="primary" onClick={() => setEditing(null)}>
            <PlusIcon /> {t.secrets.add}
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
                {s.missing && <p className="form-error">{t.secrets.missing}</p>}
                <p className="clamp-1">
                  <code>{s.hint}</code> · {t.secrets.changed(s.updated_by, ago(s.updated_at))}
                </p>
              </div>
              <div className="row-actions">
                <button className="ghost small-btn" onClick={() => setEditing(s)}>
                  {s.missing ? t.secrets.enterValue : t.common.change}
                </button>
                <button className="ghost small-btn" onClick={() => remove(s)}>
                  {t.common.delete}
                </button>
              </div>
            </div>
          ))}
        </div>
      )}
      <p className="muted small">{t.secrets.note}</p>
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
    <Dialog title={secret ? t.secrets.dialog.change(secret.name) : t.secrets.dialog.title} onClose={onClose} wide>
      <form className="form" onSubmit={save}>
        <div className="field-row">
          <label className="field">
            <span>{t.common.name}</span>
            <input
              value={name}
              onChange={(e) => setName(e.target.value.toUpperCase().replace(/[^A-Z0-9_]+/g, '_'))}
              className="mono"
              placeholder="STRIPE_API_KEY" // i18n-ignore: an environment variable
              disabled={!!secret}
              required
              data-autofocus={!secret || undefined}
            />
            <span className="field-help">{t.secrets.dialog.nameHelp}</span>
          </label>
          <label className="field field-wide">
            <span>{t.secrets.dialog.description}</span>
            <input value={description} onChange={(e) => setDescription(e.target.value)} placeholder={t.secrets.dialog.descriptionExample} maxLength={500} />
            <span className="field-help">{t.secrets.dialog.descriptionHelp}</span>
          </label>
        </div>
        <label className="field">
          <span>{t.secrets.dialog.value}</span>
          <input
            type="password"
            value={value}
            onChange={(e) => setValue(e.target.value)}
            className="mono"
            placeholder={needsValue ? t.secrets.dialog.paste : t.secrets.dialog.keep(secret?.hint ?? '')}
            autoComplete="off"
            required={needsValue}
            data-autofocus={secret ? true : undefined}
          />
        </label>
        {error && <p className="form-error">{error}</p>}
        <div className="form-actions">
          <button type="button" className="ghost" onClick={onClose}>
            {t.common.cancel}
          </button>
          <button className="primary" disabled={busy || !name || (needsValue && !value)}>
            {secret ? t.common.save : t.secrets.dialog.add}
          </button>
        </div>
      </form>
    </Dialog>
  )
}
