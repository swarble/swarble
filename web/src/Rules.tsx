import { useEffect, useState, type FormEvent } from 'react'
import { api, type Rules } from './api'
import { ago } from './format'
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
      setNotice({ ok: true, text: r.content ? 'Saved. Every agent follows them from its next task.' : 'Saved: there are no rules now.' })
    } catch (err) {
      setNotice({ ok: false, text: errorText(err) })
    }
    setSaving(false)
  }

  return (
    <form className="card form rules-card" onSubmit={save}>
      <div>
        <h2>Rules</h2>
        <p className="muted small">
          What every agent follows in everything it does, ahead of its own instructions: told to each before every task.
          {admin ? '' : ' Only an admin can change them.'}
        </p>
      </div>
      <label className="field">
        <span className="visually-hidden">The rules, in Markdown</span>
        <textarea
          value={content}
          onChange={(e) => {
            setContent(e.target.value)
            setNotice(null)
          }}
          readOnly={!admin}
          placeholder={'- Never promise a customer a date: ask Ada first.\n- Write to customers in our voice: short, plain and warm.\n- Keep secrets out of files, pull requests and replies.'}
        />
        <span className="field-help">
          In Markdown, at most 16 KB.
          {rules?.updated_at ? ` Changed ${ago(rules.updated_at)}${rules.updated_by ? ` by ${rules.updated_by}` : ''}.` : ''}
        </span>
      </label>
      {notice && <p className={notice.ok ? 'form-ok' : 'form-error'}>{notice.text}</p>}
      {admin && (
        <div className="form-actions">
          <button className="primary" disabled={saving || content === (rules?.content ?? '')}>
            Save rules
          </button>
        </div>
      )}
    </form>
  )
}
