import { useEffect, useMemo, useState, type FormEvent, type ReactNode } from 'react'
import { api, type Agent, type AgentInput, type Info, type Template } from './api'
import { AccessFields, allowed, blankAgent, fromTemplate, IdentityFields, InstructionsField, modelNeeded, thinksWithText, ThinksWith, toolInSentence } from './AgentFields'
import { AgentFace, faceOf, freeFaceFor } from './avatars'
import { agentIdFor, skillLabel } from './format'
import { t } from './i18n'
import { CheckIcon, ChevronLeftIcon, PlayIcon, PlusIcon, SearchIcon } from './icons'
import { Markdown } from './Markdown'
import { errorText, PageHead } from './ui'

/** The pages of making an agent, in order. Skills shows only for a template that has some. */
type Step = 'start' | 'identity' | 'instructions' | 'skills' | 'brain' | 'access' | 'review'

const allSteps = (): { id: Step; label: string }[] => [
  { id: 'start', label: t.newAgent.step.start },
  { id: 'identity', label: t.newAgent.step.identity },
  { id: 'instructions', label: t.newAgent.step.instructions },
  { id: 'skills', label: t.newAgent.step.skills },
  { id: 'brain', label: t.newAgent.step.brain },
  { id: 'access', label: t.newAgent.step.access },
  { id: 'review', label: t.newAgent.step.review },
]

/** The shelf of templates without a category. */
const otherShelf = () => t.newAgent.otherShelf

// NewAgent makes an agent, a step at a time. It starts with where to start
// from: a blank agent, or a template from the gallery, which can be
// searched and browsed by shelf, and whose page says all about it. With no
// templates (none ship today: templates/ is empty), there is nothing to
// pick, and it starts with a blank agent's name. Then a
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
    api.templates().then(
      (list) => {
        setTemplates(list)
        if (list.length === 0) {
          setStepState('identity')
          setReached('identity')
        }
      },
      (e: Error) => setError(e.message),
    )
  }, [])

  const steps = allSteps().filter(
    (s) => (s.id !== 'skills' || (template?.skills.length ?? 0) > 0) && (s.id !== 'start' || templates?.length !== 0),
  )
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

  /** Starts over from template chosen, or a blank agent (null). */
  function choose(chosen: Template | null) {
    const same = reached !== 'start' && (chosen?.id ?? '') === (template?.id ?? '')
    if (!same) {
      if (dirty && !confirm(t.newAgent.confirmStartOver)) return
      setTemplate(chosen)
      setForm(chosen ? fromTemplate(info, chosen) : blankAgent(info))
      setDirty(false)
    }
    setStepState('identity')
    setReached((r) => (same ? r : 'identity'))
    window.scrollTo(0, 0)
  }

  // What each page needs before the next one.
  const runner = info.runners.find((r) => r.id === form.runner)
  const blocked: Partial<Record<Step, string>> = {
    identity: form.name.trim() ? undefined : t.newAgent.giveName,
    brain: modelNeeded(info, form) && !form.model.trim() ? t.newAgent.pickModelFor(runner?.name ?? t.newAgent.theRunner) : undefined,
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
  const name = form.name.trim() || t.newAgent.theAgent

  // Whether there are templates is known once they are read.
  if (templates === null && !error) return <div className="page" />

  if (step === 'start') {
    return (
      <div className="page">
        <PageHead title={t.newAgent.title} actions={<button className="ghost" onClick={onCancel}>{t.common.cancel}</button>}>
          {t.newAgent.startAbout}
        </PageHead>
        <StepBar steps={steps} at={at} reached={reached} onPick={setStep} />
        {error && <p className="form-error">{error}</p>}
        {templates && <Gallery templates={templates} current={reached === 'start' ? undefined : (template?.id ?? '')} onChoose={choose} info={info} />}
      </div>
    )
  }

  return (
    <div className="page page-narrow">
      <PageHead title={template ? t.newAgent.titleFrom(template.name) : t.newAgent.title}>
        {template ? t.newAgent.fromTemplateAbout : t.newAgent.blankAbout}
      </PageHead>
      <StepBar steps={steps} at={at} reached={reached} onPick={setStep} />
      <form className="card form wizard-page" onSubmit={next} key={step}>
        {step === 'identity' && (
          <>
            <WizardHead title={t.newAgent.whoIsIt}>{t.newAgent.whoIsItAbout}</WizardHead>
            <IdentityFields form={form} onChange={change} id={id} newFace={newFace} taken={taken} autoFocus />
          </>
        )}
        {step === 'instructions' && (
          <>
            <WizardHead title={t.newAgent.howItWorks(name)}>
              {template ? t.newAgent.templateInstructions(template.name) : t.newAgent.blankInstructions}
            </WizardHead>
            <InstructionsField form={form} onChange={change} autoFocus />
          </>
        )}
        {step === 'skills' && template && (
          <>
            <WizardHead title={t.newAgent.skillsTitle}>{t.newAgent.skillsAbout(name)}</WizardHead>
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
                      <span className="muted small">{sk.input ? t.newAgent.whenItRuns(sk.input) : t.newAgent.oneClick}</span>
                    </span>
                  </label>
                )
              })}
            </div>
          </>
        )}
        {step === 'brain' && (
          <>
            <WizardHead title={t.newAgent.thinksWithTitle(name)}>{t.newAgent.thinksWithAbout}</WizardHead>
            <ThinksWith info={info} form={form} onChange={change} />
          </>
        )}
        {step === 'access' && (
          <>
            <WizardHead title={t.newAgent.mayDoTitle(name)}>{t.newAgent.mayDoAbout}</WizardHead>
            <AccessFields info={info} form={form} onChange={change} />
          </>
        )}
        {step === 'review' && (
          <>
            <div className="wizard-head">
              <AgentFace agent={{ id, avatar: form.avatar || newFace, color: form.color }} size={56} />
              <div>
                <h2>{form.name || t.newAgent.noName}</h2>
                <p className="muted small">{form.title || t.newAgent.noTitle}</p>
              </div>
            </div>
            <dl className="review">
              <ReviewRow label={t.newAgent.startedFrom} onEdit={() => setStep('start')}>
                {template ? t.newAgent.theTemplate(template.name) : t.newAgent.aBlankAgent}
              </ReviewRow>
              <ReviewRow label={t.newAgent.instructions} onEdit={() => setStep('instructions')}>
                {form.instructions.trim() ? <span className="clamp-3">{form.instructions}</span> : <span className="muted">{t.newAgent.noInstructions}</span>}
              </ReviewRow>
              {template && template.skills.length > 0 && (
                <ReviewRow label={t.newAgent.skills} onEdit={() => setStep('skills')}>
                  {form.skills?.length ? form.skills.map(skillLabel).join(', ') : <span className="muted">{t.newAgent.none}</span>}
                </ReviewRow>
              )}
              <ReviewRow label={t.newAgent.thinksWith} onEdit={() => setStep('brain')}>
                {thinksWithText(info, form)}
              </ReviewRow>
              <ReviewRow label={t.newAgent.may} onEdit={() => setStep('access')}>
                {t.newAgent.mayLine(
                  info.tools
                    .filter((tool) => form.tools.includes(tool.name) && allowed(info, tool.name))
                    .map(toolInSentence)
                    .join(', ') || <span className="muted">{t.newAgent.nothingButThink}</span>,
                  form.repositories,
                )}
              </ReviewRow>
            </dl>
            {!template && <p className="muted small">{t.newAgent.skillsLater}</p>}
            {form.manager && <p className="muted small">{t.newAgent.isManager}</p>}
          </>
        )}

        {error && <p className="form-error">{error}</p>}
        <div className="form-actions">
          <button type="button" className="ghost push-left" onClick={onCancel}>
            {t.common.cancel}
          </button>
          {at > 0 && (
            <button type="button" className="ghost" onClick={() => setStep(steps[at - 1].id)}>
              {t.newAgent.back}
            </button>
          )}
          <button className="primary" disabled={saving}>
            {step === 'review' ? (saving ? t.newAgent.making : t.newAgent.make(form.name.trim() || t.newAgent.theAgent)) : t.newAgent.continue}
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
        {t.common.change}
      </button>
    </div>
  )
}

/** Where the wizard is: its pages in order, those done checked; one already reached can be picked to go back to it. */
function StepBar({ steps, at, reached, onPick }: { steps: { id: Step; label: string }[]; at: number; reached: Step; onPick: (s: Step) => void }) {
  const furthest = Math.max(at, steps.findIndex((s) => s.id === reached))
  return (
    <ol className="wizard-steps" aria-label={t.newAgent.steps}>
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
  const other = otherShelf()
  const shelfOf = (tpl: Template) => tpl.category || other
  const shelves = [...new Set(templates.map(shelfOf))].sort((a, b) => (a === other ? 1 : b === other ? -1 : a.localeCompare(b)))
  const words = query.trim().toLowerCase().split(/\s+/).filter(Boolean)
  const shown = useMemo(
    () => templates.filter((t) => (shelf === 'all' || shelfOf(t) === shelf) && words.every((w) => searchText(t).includes(w))),
    [templates, shelf, words.join(' ')], // eslint-disable-line react-hooks/exhaustive-deps
  )
  const page = open ? templates.find((t) => t.id === open) : undefined
  if (page) return <TemplatePage template={page} info={info} onBack={() => setOpen(null)} onUse={() => onChoose(page)} />

  return (
    <div className="gallery">
      <div className="gallery-bar">
        <label className="gallery-search">
          <SearchIcon size={15} />
          <input
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={t.newAgent.searchPlaceholder}
            aria-label={t.newAgent.search}
            autoFocus
          />
        </label>
        <div className="gallery-shelves" role="group" aria-label={t.newAgent.shelves}>
          {['all', ...shelves].map((s) => (
            <button key={s} type="button" className="chip-toggle" aria-pressed={shelf === s} onClick={() => setShelf(s)}>
              {s === 'all' ? t.newAgent.all : s}
              <span className="chip-count">{s === 'all' ? templates.length : templates.filter((tpl) => shelfOf(tpl) === s).length}</span>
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
              <strong>{t.newAgent.blank}</strong>
              <span className="muted small">{t.newAgent.fromScratch}</span>
            </span>
            <span className="gallery-blurb">{t.newAgent.blankBlurb}</span>
          </button>
        )}
        {shown.map((tpl) => (
          <button key={tpl.id} type="button" className={`gallery-card${current === tpl.id ? ' is-current' : ''}`} onClick={() => setOpen(tpl.id)}>
            <span className="gallery-card-head">
              <AgentFace agent={tpl} size={40} />
              <span className="gallery-titles">
                <strong className="clamp-1">{tpl.name}</strong>
                <span className="muted small clamp-1">{tpl.title}</span>
              </span>
            </span>
            <span className="gallery-blurb clamp-3">{tpl.description}</span>
            <span className="gallery-chips">
              <span className="chip">{shelfOf(tpl)}</span>
              {tpl.skills.length > 0 && (
                <span className="chip">
                  <PlayIcon size={11} /> {t.newAgent.skillCount(tpl.skills.length)}
                </span>
              )}
            </span>
          </button>
        ))}
      </div>
      {shown.length === 0 && (
        <p className="muted gallery-none">
          {t.newAgent.noMatch(query.trim())}{' '}
          <button type="button" className="link-btn" onClick={() => onChoose(null)}>
            {t.newAgent.startBlank}
          </button>
        </p>
      )}
    </div>
  )
}

/** A template's page in the gallery: everything about it, to decide whether to start from it. */
function TemplatePage({ template, info, onBack, onUse }: { template: Template; info: Info; onBack: () => void; onUse: () => void }) {
  const form = fromTemplate(info, template)
  return (
    <div className="card template-page">
      <button type="button" className="link-btn back-link" onClick={onBack}>
        <ChevronLeftIcon size={15} /> {t.newAgent.allTemplates}
      </button>
      <header className="template-head">
        <AgentFace agent={template} size={64} />
        <div>
          <h2>{template.name}</h2>
          <p className="muted small">{[template.title, template.category || otherShelf()].filter(Boolean).join(' · ')}</p>
          <p>{template.description}</p>
        </div>
      </header>

      {template.skills.length > 0 && (
        <section>
          <h3>{t.newAgent.itsSkills}</h3>
          <ul className="template-skills">
            {template.skills.map((sk) => (
              <li key={sk.name}>
                <PlayIcon size={13} />
                <span>
                  <strong>{skillLabel(sk.name)}</strong>
                  <span className="muted small">
                    {sk.description}
                    {sk.input ? ` ${t.newAgent.asksFor(sk.input)}` : ''}
                  </span>
                </span>
              </li>
            ))}
          </ul>
        </section>
      )}

      <section>
        <h3>{t.newAgent.worksWithTitle}</h3>
        <p className="small">
          {t.newAgent.worksWith(
            thinksWithText(info, form),
            info.tools
              .filter((tool) => template.tools.includes(tool.name))
              .map(toolInSentence)
              .join(', '),
          )}
        </p>
      </section>

      {template.instructions && (
        <details className="template-instructions">
          <summary>{t.newAgent.toldToWork}</summary>
          <Markdown text={template.instructions} />
        </details>
      )}

      <div className="form-actions">
        <span className="muted small push-left">{t.newAgent.yoursToChange}</span>
        <button type="button" className="primary" onClick={onUse} autoFocus>
          {t.newAgent.useTemplate}
        </button>
      </div>
    </div>
  )
}
