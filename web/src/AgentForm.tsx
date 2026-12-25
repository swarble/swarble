import { useState, type FormEvent, type ReactNode } from 'react'
import { api, type Agent, type AgentInput, type Info } from './api'
import { AccessFields, BudgetField, IdentityFields, InstructionsField, IntegrationsField, ModulesField, TeamFields, ThinksWith } from './AgentFields'
import { faceOf } from './avatars'
import { t } from './i18n'
import { TrashIcon } from './icons'
import { errorText, PageHead } from './ui'

// AgentForm edits agent: its face, name, instructions, what it thinks with
// and what it may do, its integrations, its modules (while one is on), its
// team and its budget, each a
// part of the page, as making one has most of them a page each (see
// NewAgent). Its skills are on its own tab. others are the other agents,
// whose faces show as taken. Only an admin changes its budget. With
// onDelete, a button at the foot, on the left, deletes it.
export function AgentForm({
  info,
  agent,
  others = [],
  isAdmin,
  onSaved,
  onCancel,
  onDelete,
}: {
  info: Info
  agent: Agent
  others?: Agent[]
  isAdmin: boolean
  onSaved: (a: Agent) => void
  onCancel: () => void
  onDelete?: () => void
}) {
  const [form, setForm] = useState<AgentInput>({
    name: agent.name,
    title: agent.title,
    avatar: agent.avatar ?? '',
    color: agent.color ?? '',
    runner: agent.runner,
    provider: agent.provider,
    model: agent.model,
    tools: agent.tools,
    repositories: agent.repositories ?? [],
    integrations: agent.integrations ?? [],
    modules: agent.modules ?? [],
    manager: agent.manager ?? false,
    reports_to: agent.reports_to ?? '',
    budget: agent.budget ?? 0,
    context_window: agent.context_window ?? 0,
    instructions: agent.instructions,
  })
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')

  async function submit(e: FormEvent) {
    e.preventDefault()
    setSaving(true)
    setError('')
    try {
      onSaved(await api.updateAgent(agent.id, form))
    } catch (err) {
      setError(errorText(err))
      setSaving(false)
    }
  }

  return (
    <>
      <PageHead title={t.agentForm.title(agent.name)}>{t.agentForm.about}</PageHead>
      <form className="form agent-edit" onSubmit={submit}>
        <Part title={t.agentForm.parts.identity}>
          <IdentityFields form={form} onChange={setForm} id={agent.id} taken={others.filter((a) => a.id !== agent.id).map((a) => faceOf(a).id)} />
        </Part>
        <Part title={t.agentForm.parts.instructions}>
          <InstructionsField form={form} onChange={setForm} />
        </Part>
        <Part title={t.agentForm.parts.thinksWith}>
          <ThinksWith info={info} form={form} onChange={setForm} />
        </Part>
        <Part title={t.agentForm.parts.access}>
          <AccessFields info={info} form={form} onChange={setForm} />
        </Part>
        <Part title={t.agentForm.parts.integrations}>
          <IntegrationsField form={form} onChange={setForm} />
        </Part>
        {info.modules.length > 0 && (info.modules.some((m) => m.on) || !!agent.modules?.length) && (
          <Part title={t.agentForm.parts.modules}>
            <ModulesField info={info} form={form} onChange={setForm} />
          </Part>
        )}
        <Part title={t.agentForm.parts.team}>
          <TeamFields form={form} onChange={setForm} id={agent.id} others={others} />
        </Part>
        <Part title={t.agentForm.parts.budget}>
          <BudgetField form={form} onChange={setForm} isAdmin={isAdmin} spent={agent.spent ?? 0} />
        </Part>
        {error && <p className="form-error">{error}</p>}
        <div className="form-actions">
          {onDelete && (
            <button type="button" className="ghost danger-ghost push-left" onClick={onDelete}>
              <TrashIcon size={15} /> {t.agentForm.delete(agent.name)}
            </button>
          )}
          <button type="button" className="ghost" onClick={onCancel}>
            {t.common.cancel}
          </button>
          <button className="primary" disabled={saving}>
            {t.common.save}
          </button>
        </div>
      </form>
    </>
  )
}

/** A part of the form, in a card of its own. */
function Part({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="card form form-part">
      <h2>{title}</h2>
      {children}
    </section>
  )
}
