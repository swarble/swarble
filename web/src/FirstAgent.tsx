import { useEffect, useState, type FormEvent } from 'react'
import { api, type AgentInput, type Info } from './api'
import { blankAgent, IdentityFields, modelNeeded, ThinksWith, thinksWithText } from './AgentFields'
import { freeFaceFor } from './avatars'
import { agentIdFor } from './format'
import { t } from './i18n'
import type { Thinks } from './Providers'
import { errorText } from './ui'

// officeManager is the first agent a company hires: its office manager, on
// what setup's AI step set up (thinks), or else on what a new agent starts
// on, with a name picked at random. The owner can change it, and its face.
function officeManager(info: Info, company: string, thinks: Thinks | null): AgentInput {
  const agent = blankAgent(info)
  if (thinks) {
    agent.runner = thinks.runner
    agent.provider = thinks.provider
    agent.model = thinks.runner === 'claude' ? 'sonnet' : ''
  }
  const names = t.firstAgent.names
  const name = names[Math.floor(Math.random() * names.length)]
  return { ...agent, name, title: t.firstAgent.title, instructions: t.firstAgent.instructions(company) }
}

// FirstAgent is setup's last step: hiring the office manager, the first
// agent of company. Its name and face are the owner's to pick; what it
// thinks with comes from the AI step, with a model to pick where its runner
// needs one. onDone goes to the office, with it or, skipped, without.
export function FirstAgent({ info, company, thinks, onDone }: { info: Info | null; company: string; thinks: Thinks | null; onDone: () => void }) {
  const [form, setForm] = useState<AgentInput | null>(null)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  useEffect(() => {
    if (info && !form) setForm(officeManager(info, company, thinks))
  }, [info, form, company, thinks])
  if (!info || !form) return <p className="muted">{t.common.loading}</p>

  const id = agentIdFor(form.name, [])
  const newFace = freeFaceFor(id, [])
  const needsModel = modelNeeded(info, form)
  async function hire(e: FormEvent) {
    e.preventDefault()
    if (!form) return
    if (needsModel && !form.model.trim()) {
      setError(t.firstAgent.pickModel)
      return
    }
    setSaving(true)
    setError('')
    try {
      await api.createAgent({ ...form, avatar: form.avatar || newFace })
      onDone()
    } catch (err) {
      setError(errorText(err))
      setSaving(false)
    }
  }
  return (
    <form className="form" onSubmit={hire}>
      <header>
        <h1>{t.firstAgent.heading}</h1>
        <p className="muted">{t.firstAgent.about(company)}</p>
      </header>
      <IdentityFields form={form} onChange={setForm} id={id} newFace={newFace} autoFocus="select" />
      {needsModel ? (
        <ThinksWith info={info} form={form} onChange={setForm} />
      ) : (
        <p className="muted small">{t.firstAgent.thinksWith(thinksWithText(info, form))}</p>
      )}
      {error && <p className="form-error">{error}</p>}
      <div className="form-actions">
        <button type="button" className="ghost" onClick={onDone} disabled={saving}>
          {t.firstAgent.skip}
        </button>
        <button className="primary" disabled={saving || !form.name.trim()}>
          {form.name.trim() ? t.firstAgent.hire(form.name.trim()) : t.firstAgent.hireNameless}
        </button>
      </div>
    </form>
  )
}
