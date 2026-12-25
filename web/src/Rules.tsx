import { useEffect, useState, type FormEvent } from 'react'
import { api, type Rules } from './api'
import { ago } from './format'
import { t } from './i18n'
import { errorText } from './ui'

// RulesCard is the company's rules, in Settings → Company: what every agent
// follows in everything it does, ahead of its own instructions. Admins
// change them; everyone reads them.
export function RulesCard({ admin }: { admin: boolean }) {
  const [rules, setRules] = useState<Rules | null>(null)
  const [content, setContent] = useState('')
  const [saving, setSaving] = useState(false)
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null)

  useEffect(() => {
    api.rules().then(
      (r) => {
        setRules(r)
        setContent(r.content)
      },
      (e: Error) => setNotice({ ok: false, text: e.message }),
    )
  }, [])

  async function save(e: FormEvent) {
    e.preventDefault()
    setSaving(true)
    setNotice(null)
    try {
      const r = await api.saveRules(content)
      setRules(r)
      setContent(r.content)
      setNotice({ ok: true, text: r.content ? t.rules.saved : t.rules.savedNone })
    } catch (err) {
      setNotice({ ok: false, text: errorText(err) })
    }
    setSaving(false)
  }

  return (
    <form className="card form rules-card" onSubmit={save}>
      <div>
        <h2>{t.rules.title}</h2>
        <p className="muted small">
          {t.rules.about}
          {admin ? '' : ` ${t.rules.adminOnly}`}
        </p>
      </div>
      <label className="field">
        <span className="visually-hidden">{t.rules.label}</span>
        <textarea
          value={content}
          onChange={(e) => {
            setContent(e.target.value)
            setNotice(null)
          }}
          readOnly={!admin}
          placeholder={t.rules.example}
        />
        <span className="field-help">
          {t.rules.limit}
          {rules?.updated_at ? ` ${t.rules.changed(ago(rules.updated_at), rules.updated_by)}` : ''}
        </span>
      </label>
      {notice && <p className={notice.ok ? 'form-ok' : 'form-error'}>{notice.text}</p>}
      {admin && (
        <div className="form-actions">
          <button className="primary" disabled={saving || content === (rules?.content ?? '')}>
            {t.rules.save}
          </button>
        </div>
      )}
    </form>
  )
}
