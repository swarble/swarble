import { useEffect, useMemo, useState, type FormEvent, type ReactNode } from 'react'
import { api, type Agent, type AgentInput, type Info, type Template } from './api'
import { AccessFields, allowed, blankAgent, fromTemplate, IdentityFields, InstructionsField, thinksWithText, ThinksWith } from './AgentFields'
import { AgentFace, faceOf, freeFaceFor } from './avatars'
import { agentIdFor, skillLabel } from './format'
import { CheckIcon, ChevronLeftIcon, PlayIcon, PlusIcon, SearchIcon } from './icons'
import { Markdown } from './Markdown'
import { errorText, PageHead } from './ui'

/** The pages of making an agent, in order. Skills shows only for a template that has some. */
type Step = 'start' | 'identity' | 'instructions' | 'skills' | 'brain' | 'access' | 'review'

const allSteps: { id: Step; label: string }[] = [
  { id: 'start', label: 'Start' },
  { id: 'identity', label: 'Name' },
  { id: 'instructions', label: 'Instructions' },
  { id: 'skills', label: 'Skills' },
  { id: 'brain', label: 'Thinks with' },
  { id: 'access', label: 'Access' },
  { id: 'review', label: 'Review' },
]

/** The shelf of templates without a category. */
const OTHER = 'Other'

// NewAgent makes an agent, a step at a time. It starts with where to start
// from: a blank agent, or a template from the gallery, which can be
// searched and browsed by shelf, and whose page says all about it. Then a
// page each for its name, its instructions, which of its template's skills
// it starts with, what it thinks with and what it may do, each filled in
// from the template and all of them editable; and a last look, which makes
// it.
export function NewAgent({ info, agents, onSaved, onCancel }: { info: Info; agents: Agent[]; onSaved: (a: Agent) => void; onCancel: () => void }) {
  const [templates, setTemplates] = useState<Template[] | null>(null)
  const [template, setTemplate] = useState<Template | null>(null)
  const [form, setForm] = useState<AgentInput>(() => blankAgent(info))
  const [step, setStepState] = useState<Step>('start')
  // The furthest page reached: it and those before it can be gone back to.
  const [reached, setReached] = useState<Step>('start')
  // Something was typed or picked since choosing where to start.
  const [dirty, setDirty] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    api.templates().then(setTemplates, (e: Error) => setError(e.message))
  }, [])

  const steps = allSteps.filter((s) => s.id !== 'skills' || (template?.skills.length ?? 0) > 0)
  const at = steps.findIndex((s) => s.id === step)
  const setStep = (s: Step) => {
    setStepState(s)
    setError('')
    if (steps.findIndex((x) => x.id === s) > steps.findIndex((x) => x.id === reached)) setReached(s)
    window.scrollTo(0, 0)
  }
  const change = (f: AgentInput) => {
    setForm(f)
    setDirty(true)
  }

  /** Starts over from template t, or a blank agent (null). */
  function choose(t: Template | null) {
    const same = reached !== 'start' && (t?.id ?? '') === (template?.id ?? '')
    if (!same) {
      if (dirty && !confirm('Start over? What you changed is replaced.')) return
      setTemplate(t)
      setForm(t ? fromTemplate(info, t) : blankAgent(info))
      setDirty(false)
    }
    setStepState('identity')
    setReached((r) => (same ? r : 'identity'))
    window.scrollTo(0, 0)
  }

  // What each page needs before the next one.
  const runner = info.runners.find((r) => r.id === form.runner)
  const blocked: Partial<Record<Step, string>> = {
    identity: form.name.trim() ? undefined : 'Give it a name.',
    brain: form.runner !== 'claude' && !form.model.trim() ? `Pick a model for ${runner?.name ?? 'the runner'}.` : undefined,
  }
  const firstBlocked = steps.slice(1, at + 1).find((s) => blocked[s.id])

  async function create(e?: FormEvent) {
    e?.preventDefault()
    if (firstBlocked) {
      setStep(firstBlocked.id)
      return
    }
    setSaving(true)
    setError('')
    try {
      onSaved(await api.createAgent({ ...form, avatar: form.avatar || newFace, template: template?.id, skills: template ? form.skills : undefined }))
    } catch (err) {
      setError(errorText(err))
      setSaving(false)
    }
  }

  function next(e: FormEvent) {
    e.preventDefault()
    const why = blocked[step]
    if (why) {
      setError(why)
      return
    }
    if (step === 'review') create()
    else setStep(steps[at + 1].id)
  }

  const id = agentIdFor(form.name, agents.map((a) => a.id))
  // The faces other agents wear, and so the one this one gets, until someone picks one.
  const taken = agents.map((a) => faceOf(a).id)
  const newFace = freeFaceFor(id, taken)
  const name = form.name.trim() || 'the agent'

  if (step === 'start') {
    return (
      <div className="page">
        <PageHead title="New agent" actions={<button className="ghost" onClick={onCancel}>Cancel</button>}>
          Start from a template, which comes with its instructions and skills, or from a blank agent. You can change everything
          on the next pages.
        </PageHead>
        <StepBar steps={steps} at={at} reached={reached} onPick={setStep} />
        {error && <p className="form-error">{error}</p>}
        {templates && <Gallery templates={templates} current={reached === 'start' ? undefined : (template?.id ?? '')} onChoose={choose} info={info} />}
      </div>
    )
  }

  return (
    <div className="page page-narrow">
      <PageHead title={template ? `New agent from ${template.name}` : 'New agent'}>
        {template ? 'Everything the template set is yours to change.' : 'A blank agent: say who it is and how it works.'}
      </PageHead>
      <StepBar steps={steps} at={at} reached={reached} onPick={setStep} />
      <form className="card form wizard-page" onSubmit={next} key={step}>
        {step === 'identity' && (
          <>
            <WizardHead title="Who is it?">Its name, and its face in the office: click the face to pick another, and its color.</WizardHead>
            <IdentityFields form={form} onChange={change} id={id} newFace={newFace} taken={taken} autoFocus />
          </>
        )}
        {step === 'instructions' && (
          <>
            <WizardHead title={`How ${name} works`}>
              {template ? `The ${template.name} template’s instructions. Tune them to your company: its products, its customers, how you like things done.` : 'Say who it is, what it does, and how you like it done.'}
            </WizardHead>
            <InstructionsField form={form} onChange={change} autoFocus />
          </>
        )}
        {step === 'skills' && template && (
          <>
            <WizardHead title="Skills it starts with">
              Things {name} knows how to do, step by step. Each is a button on its card and its page, which runs it. Uncheck those it
              doesn’t need; you can add skills of your own, and change these, on its page later.
            </WizardHead>
            <div className="skill-picks">
              {template.skills.map((sk) => {
                const on = form.skills?.includes(sk.name) ?? true
                return (
                  <label key={sk.name} className={`skill-pick${on ? ' is-on' : ''}`}>
                    <input
                      type="checkbox"
                      checked={on}
                      onChange={() => change({ ...form, skills: on ? (form.skills ?? []).filter((n) => n !== sk.name) : [...(form.skills ?? []), sk.name] })}
                    />
                    <span>
                      <strong>{skillLabel(sk.name)}</strong>
                      <span className="muted small">{sk.description}</span>
                      <span className="muted small">{sk.input ? `When it runs, it asks for ${sk.input}.` : 'Runs in one click.'}</span>
                    </span>
                  </label>
                )
              })}
            </div>
          </>
        )}
        {step === 'brain' && (
          <>
            <WizardHead title={`What ${name} thinks with`}>The runner that does its work, and the AI model it thinks with.</WizardHead>
            <ThinksWith info={info} form={form} onChange={change} />
          </>
        )}
        {step === 'access' && (
          <>
            <WizardHead title={`What ${name} may do`}>On this computer, within what an admin allows every agent.</WizardHead>
            <AccessFields info={info} form={form} onChange={change} />
          </>
        )}
        {step === 'review' && (
          <>
            <div className="wizard-head">
              <AgentFace agent={{ id, avatar: form.avatar || newFace, color: form.color }} size={56} />
              <div>
                <h2>{form.name || 'No name yet'}</h2>
                <p className="muted small">{form.title || 'No title'}</p>
              </div>
            </div>
            <dl className="review">
              <ReviewRow label="Started from" onEdit={() => setStep('start')}>
                {template ? `The ${template.name} template` : 'A blank agent'}
              </ReviewRow>
              <ReviewRow label="Instructions" onEdit={() => setStep('instructions')}>
                {form.instructions.trim() ? <span className="clamp-3">{form.instructions}</span> : <span className="muted">None: it goes by the company’s rules and memory only.</span>}
              </ReviewRow>
              {template && template.skills.length > 0 && (
                <ReviewRow label="Skills" onEdit={() => setStep('skills')}>
                  {form.skills?.length ? form.skills.map(skillLabel).join(', ') : <span className="muted">None</span>}
                </ReviewRow>
              )}
              <ReviewRow label="Thinks with" onEdit={() => setStep('brain')}>
                {thinksWithText(info, form)}
              </ReviewRow>
              <ReviewRow label="May" onEdit={() => setStep('access')}>
                {info.tools
                  .filter((t) => form.tools.includes(t.name) && allowed(info, t.name))
                  .map((t) => t.description.toLowerCase())
                  .join(', ') || <span className="muted">Nothing but think</span>}
                {form.repositories.length > 0 && `; works on ${form.repositories.join(', ')}`}
              </ReviewRow>
            </dl>
            {!template && <p className="muted small">Give it skills on its page once it is made.</p>}
            {form.manager && (
              <p className="muted small">
                It is a manager: it runs the work of those who report to it. Pick who does on their edit pages, under Team.
              </p>
            )}
          </>
        )}

        {error && <p className="form-error">{error}</p>}
        <div className="form-actions">
          <button type="button" className="ghost push-left" onClick={onCancel}>
            Cancel
          </button>
          <button type="button" className="ghost" onClick={() => setStep(steps[at - 1].id)}>
            Back
          </button>
          <button className="primary" disabled={saving}>
            {step === 'review' ? (saving ? 'Making it…' : `Make ${form.name.trim() || 'the agent'}`) : 'Continue'}
          </button>
        </div>
      </form>
    </div>
  )
}

/** A page's heading in the wizard, with what it is for. */
function WizardHead({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div>
      <h2>{title}</h2>
      <p className="muted small">{children}</p>
    </div>
  )
}

/** A line of the last look, with the way to change it. */
function ReviewRow({ label, onEdit, children }: { label: string; onEdit: () => void; children: ReactNode }) {
  return (
    <div className="review-row">
      <dt>{label}</dt>
      <dd>{children}</dd>
      <button type="button" className="link-btn small" onClick={onEdit}>
        Change
      </button>
    </div>
  )
}

/** Where the wizard is: its pages in order, those done checked; one already reached can be picked to go back to it. */
function StepBar({ steps, at, reached, onPick }: { steps: { id: Step; label: string }[]; at: number; reached: Step; onPick: (s: Step) => void }) {
  const furthest = Math.max(at, steps.findIndex((s) => s.id === reached))
  return (
    <ol className="wizard-steps" aria-label="Steps">
      {steps.map((s, i) => {
        const state = i === at ? 'current' : i < at ? 'done' : 'todo'
        const open = i !== at && i <= furthest
        return (
          <li key={s.id} className={`wizard-step is-${state}`} aria-current={i === at ? 'step' : undefined}>
            <button type="button" disabled={!open} onClick={() => onPick(s.id)} tabIndex={open ? 0 : -1}>
              <span className="wizard-dot" aria-hidden="true">
                {state === 'done' ? <CheckIcon size={12} /> : i + 1}
              </span>
              <span className="wizard-label">{s.label}</span>
            </button>
          </li>
        )
      })}
    </ol>
  )
}

/** All a template says about itself, lowercased, for searching. */
const searchText = (t: Template) =>
  [t.name, t.title, t.description, t.category, ...t.skills.flatMap((s) => [s.name.replace(/-/g, ' '), s.description])].join(' ').toLowerCase()

/**
 * The gallery of templates, as the first page: a blank agent, then the
 * templates, to search and to browse by shelf (their categories). A
 * template's card opens its page, which says all about it and starts from
 * it. current is the start chosen before ('' a blank agent), if any.
 */
function Gallery({ templates, current, onChoose, info }: { templates: Template[]; current?: string; onChoose: (t: Template | null) => void; info: Info }) {
  const [query, setQuery] = useState('')
  const [shelf, setShelf] = useState('all')
  const [open, setOpen] = useState<string | null>(current || null)
  const shelfOf = (t: Template) => t.category || OTHER
  const shelves = [...new Set(templates.map(shelfOf))].sort((a, b) => (a === OTHER ? 1 : b === OTHER ? -1 : a.localeCompare(b)))
  const words = query.trim().toLowerCase().split(/\s+/).filter(Boolean)
  const shown = useMemo(
    () => templates.filter((t) => (shelf === 'all' || shelfOf(t) === shelf) && words.every((w) => searchText(t).includes(w))),
    [templates, shelf, words.join(' ')], // eslint-disable-line react-hooks/exhaustive-deps
  )
  const page = open ? templates.find((t) => t.id === open) : undefined
  if (page) return <TemplatePage t={page} info={info} onBack={() => setOpen(null)} onUse={() => onChoose(page)} />

  return (
    <div className="gallery">
      <div className="gallery-bar">
        <label className="gallery-search">
          <SearchIcon size={15} />
          <input
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search templates: SEO, pull requests, app store…"
            aria-label="Search the templates"
            autoFocus
          />
        </label>
        <div className="gallery-shelves" role="group" aria-label="Shelves">
          {['all', ...shelves].map((s) => (
            <button key={s} type="button" className="chip-toggle" aria-pressed={shelf === s} onClick={() => setShelf(s)}>
              {s === 'all' ? 'All' : s}
              <span className="chip-count">{s === 'all' ? templates.length : templates.filter((t) => shelfOf(t) === s).length}</span>
            </button>
          ))}
        </div>
      </div>
      <div className="gallery-grid">
        {shelf === 'all' && words.length === 0 && (
          <button type="button" className={`gallery-card gallery-blank${current === '' ? ' is-current' : ''}`} onClick={() => onChoose(null)}>
            <span className="gallery-plus" aria-hidden="true">
              <PlusIcon size={22} />
            </span>
            <span className="gallery-titles">
              <strong>Blank agent</strong>
              <span className="muted small">From scratch</span>
            </span>
            <span className="gallery-blurb">Give it a name, write how it works, and add its skills as you go.</span>
          </button>
        )}
        {shown.map((t) => (
          <button key={t.id} type="button" className={`gallery-card${current === t.id ? ' is-current' : ''}`} onClick={() => setOpen(t.id)}>
            <span className="gallery-card-head">
              <AgentFace agent={t} size={40} />
              <span className="gallery-titles">
                <strong className="clamp-1">{t.name}</strong>
                <span className="muted small clamp-1">{t.title}</span>
              </span>
            </span>
            <span className="gallery-blurb clamp-3">{t.description}</span>
            <span className="gallery-chips">
              <span className="chip">{shelfOf(t)}</span>
              {t.skills.length > 0 && (
                <span className="chip">
                  <PlayIcon size={11} /> {t.skills.length === 1 ? '1 skill' : `${t.skills.length} skills`}
                </span>
              )}
            </span>
          </button>
        ))}
      </div>
      {shown.length === 0 && (
        <p className="muted gallery-none">
          No template matches “{query.trim()}”.{' '}
          <button type="button" className="link-btn" onClick={() => onChoose(null)}>
            Start a blank agent
          </button>
        </p>
      )}
    </div>
  )
}

/** A template's page in the gallery: everything about it, to decide whether to start from it. */
function TemplatePage({ t, info, onBack, onUse }: { t: Template; info: Info; onBack: () => void; onUse: () => void }) {
  const form = fromTemplate(info, t)
  return (
    <div className="card template-page">
      <button type="button" className="link-btn back-link" onClick={onBack}>
        <ChevronLeftIcon size={15} /> All templates
      </button>
      <header className="template-head">
        <AgentFace agent={t} size={64} />
        <div>
          <h2>{t.name}</h2>
          <p className="muted small">{[t.title, t.category || OTHER].filter(Boolean).join(' · ')}</p>
          <p>{t.description}</p>
        </div>
      </header>

      {t.skills.length > 0 && (
        <section>
          <h3>Its skills</h3>
          <ul className="template-skills">
            {t.skills.map((sk) => (
              <li key={sk.name}>
                <PlayIcon size={13} />
                <span>
                  <strong>{skillLabel(sk.name)}</strong>
                  <span className="muted small">
                    {sk.description}
                    {sk.input ? ` Asks for ${sk.input}.` : ''}
                  </span>
                </span>
              </li>
            ))}
          </ul>
        </section>
      )}

      <section>
        <h3>It works with</h3>
        <p className="small">
          {thinksWithText(info, form)}; it may{' '}
          {info.tools
            .filter((tool) => t.tools.includes(tool.name))
            .map((tool) => tool.description.toLowerCase())
            .join(', ')}
          .
        </p>
      </section>

      {t.instructions && (
        <details className="template-instructions">
          <summary>How it is told to work</summary>
          <Markdown text={t.instructions} />
        </details>
      )}

      <div className="form-actions">
        <span className="muted small push-left">Everything stays yours to change on the next pages.</span>
        <button type="button" className="primary" onClick={onUse} autoFocus>
          Use this template
        </button>
      </div>
    </div>
  )
}
