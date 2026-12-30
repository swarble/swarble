import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { api, type Agent, type Skill } from './api'
import { skillLabel } from './format'
import { t } from './i18n'
import { PlayIcon, PlusIcon } from './icons'
import { useMe } from './peopleContext'
import { can } from './roles'
import { Dialog, errorText } from './ui'

// useSkillRun runs an agent's skills, for the buttons that do. start runs
// one; a skill that needs something (its input) asks for it first, in
// dialog, which the caller shows. busy is the skill being started, and note
// how the last start went. onRan tells the page a run started.
function useSkillRun(agent: Agent, onRan: () => void) {
  const [asking, setAsking] = useState<Skill | null>(null)
  const [busy, setBusy] = useState('')
  const [note, setNote] = useState<{ ok: boolean; text: string } | null>(null)

  async function run(sk: Skill, input = '') {
    setBusy(sk.name)
    setNote(null)
    try {
      await api.runSkill(agent.id, sk.name, input)
      setNote({ ok: true, text: t.skills.started(skillLabel(sk.name)) })
      setAsking(null)
      onRan()
    } catch (err) {
      setNote({ ok: false, text: errorText(err) })
    }
    setBusy('')
  }

  const dialog = asking && (
    <RunWith
      skill={asking}
      busy={busy === asking.name}
      error={note && !note.ok ? note.text : ''}
      onRun={(input) => run(asking, input)}
      onClose={() => setAsking(null)}
    />
  )
  return { start: (sk: Skill) => (sk.input ? setAsking(sk) : run(sk)), busy, note, dialog }
}

// SkillBar is a button for each of an agent's skills: a click runs it.
export function SkillBar({ agent, blocked, onRan }: { agent: Agent; blocked: boolean; onRan: () => void }) {
  const [skills, setSkills] = useState<Skill[]>([])
  const { start, busy, note, dialog } = useSkillRun(agent, onRan)

  useEffect(() => {
    api.skills(agent.id).then(setSkills, () => {})
  }, [agent.id, agent.skills.join(',')])

  // Only an editor or an admin runs a skill.
  const editor = can(useMe(), 'editor')
  if (skills.length === 0 || !editor) return null
  return (
    <div className="skill-bar" aria-label={t.skills.runASkill}>
      {skills.map((sk) => (
        <button
          key={sk.name}
          type="button"
          className="skill-btn"
          title={sk.description + (sk.input ? ` ${t.skills.itAsksFor(sk.input)}` : '')}
          disabled={blocked || busy !== ''}
          onClick={() => start(sk)}
        >
          <PlayIcon size={13} />
          {skillLabel(sk.name)}
          {sk.input && '…'}
        </button>
      ))}
      {note && <span className={note.ok ? 'form-ok small' : 'form-error small'}>{note.text}</span>}
      {dialog}
    </div>
  )
}

// RunWith asks what a run of a skill is for, as its input says.
function RunWith({
  skill,
  busy,
  error,
  onRun,
  onClose,
}: {
  skill: Skill
  busy: boolean
  error: string
  onRun: (input: string) => void
  onClose: () => void
}) {
  const [input, setInput] = useState('')
  return (
    <Dialog title={t.skills.runTitle(skillLabel(skill.name))} onClose={onClose}>
      <form
        className="form"
        onSubmit={(e) => {
          e.preventDefault()
          if (input.trim()) onRun(input)
        }}
      >
        <p className="muted">{skill.description}</p>
        <label className="field">
          <span>{skill.input.charAt(0).toUpperCase() + skill.input.slice(1)}</span>
          <textarea value={input} onChange={(e) => setInput(e.target.value)} rows={3} data-autofocus required />
        </label>
        {error && <p className="form-error">{error}</p>}
        <div className="form-actions">
          <button type="button" className="ghost" onClick={onClose}>
            {t.common.cancel}
          </button>
          <button className="primary" disabled={busy || !input.trim()}>
            <PlayIcon size={14} /> {t.common.run}
          </button>
        </div>
      </form>
    </Dialog>
  )
}

// Skills is the Skills tab of an agent: its skills, which people run, add,
// change and delete. blocked is whether the agent can't run. onChanged
// tells the page the agent changed, and onRan that a run started.
export function Skills({ agent, blocked, onChanged, onRan }: { agent: Agent; blocked: boolean; onChanged: () => void; onRan: () => void }) {
  const editor = can(useMe(), 'editor')
  const [skills, setSkills] = useState<Skill[]>([])
  // The skill being edited: its name, '' for a new one, or null for none.
  const [editing, setEditing] = useState<string | null>(null)
  const [error, setError] = useState('')
  const { start, busy, note, dialog } = useSkillRun(agent, onRan)

  const load = useCallback(() => api.skills(agent.id).then(setSkills, (e: Error) => setError(e.message)), [agent.id])
  useEffect(() => {
    load()
  }, [load])

  const done = () => {
    setEditing(null)
    load()
    onChanged()
  }

  return (
    <>
      <div className="files-bar">
        <p className="muted small" style={{ flex: 1 }}>
          {t.skills.about(agent.name)}
        </p>
        {editing === null && editor && (
          <button className="ghost small-btn" onClick={() => setEditing('')}>
            <PlusIcon size={15} /> {t.skills.newSkill}
          </button>
        )}
      </div>
      {skills.length === 0 && editing !== '' && <p className="empty-note">{t.skills.noSkills}</p>}
      {editing === '' && <SkillForm agentId={agent.id} onDone={done} onCancel={() => setEditing(null)} />}
      {skills.map((s) =>
        editing === s.name ? (
          <SkillForm key={s.name} agentId={agent.id} skill={s} onDone={done} onCancel={() => setEditing(null)} />
        ) : (
          <div key={s.name} className="card skill-row">
            <div>
              <code>{s.name}</code>
              <p className="muted small">{s.description}</p>
              <p className="muted small">{s.input ? t.skills.runAsksFor(s.input) : t.skills.oneClick}</p>
            </div>
            {editing === null && editor && (
              <div className="skill-row-actions">
                <button
                  className="ghost small-btn"
                  aria-label={t.skills.runTitle(skillLabel(s.name))}
                  disabled={blocked || busy !== ''}
                  onClick={() => start(s)}
                >
                  <PlayIcon size={13} /> {t.common.run}
                </button>
                <button className="ghost small-btn" onClick={() => setEditing(s.name)}>
                  {t.common.edit}
                </button>
              </div>
            )}
          </div>
        ),
      )}
      {note && !note.ok && !dialog && <p className="form-error">{note.text}</p>}
      {error && <p className="form-error">{error}</p>}
      {dialog}
    </>
  )
}

// SkillForm adds a skill to the agent, or edits skill if it is given.
function SkillForm({ agentId, skill, onDone, onCancel }: { agentId: string; skill?: Skill; onDone: () => void; onCancel: () => void }) {
  const [form, setForm] = useState<Skill>(skill ?? { name: '', description: '', input: '', instructions: '' })
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')

  async function submit(e: FormEvent) {
    e.preventDefault()
    setSaving(true)
    setError('')
    try {
      await (skill ? api.updateSkill(agentId, form) : api.createSkill(agentId, form))
      onDone()
    } catch (err) {
      setError(errorText(err))
      setSaving(false)
    }
  }

  async function remove() {
    if (!skill || !confirm(t.skills.confirmDelete(skill.name))) return
    try {
      await api.deleteSkill(agentId, skill.name)
      onDone()
    } catch (err) {
      setError(errorText(err))
    }
  }

  return (
    <form className="card form" onSubmit={submit}>
      <div className="field-row">
        <label className="field">
          <span>{t.common.name}</span>
          <input
            value={form.name}
            // A skill's name is its folder's: lowercase words joined by hyphens.
            onChange={(e) => setForm({ ...form, name: e.target.value.toLowerCase().replace(/[^a-z0-9-]+/g, '-') })}
            placeholder={t.skills.namePlaceholder}
            disabled={!!skill}
            required
            autoFocus={!skill}
          />
        </label>
        <label className="field field-wide">
          <span>{t.skills.description}</span>
          <input
            value={form.description}
            onChange={(e) => setForm({ ...form, description: e.target.value })}
            placeholder={t.skills.descriptionPlaceholder}
            required
          />
        </label>
      </div>
      <label className="field">
        <span>{t.skills.input}</span>
        <input value={form.input} onChange={(e) => setForm({ ...form, input: e.target.value })} placeholder={t.skills.inputPlaceholder} maxLength={200} />
        <span className="field-help">{t.skills.inputHelp}</span>
      </label>
      <label className="field">
        <span>{t.skills.instructions}</span>
        <textarea
          value={form.instructions}
          onChange={(e) => setForm({ ...form, instructions: e.target.value })}
          rows={8}
          placeholder={t.skills.instructionsPlaceholder}
          required
        />
        <span className="field-help">{t.skills.instructionsHelp}</span>
      </label>
      {error && <p className="form-error">{error}</p>}
      <div className="form-actions">
        {skill && (
          <button type="button" className="danger-link push-left" onClick={remove}>
            {t.skills.deleteSkill}
          </button>
        )}
        <button type="button" className="ghost" onClick={onCancel}>
          {t.common.cancel}
        </button>
        <button className="primary" disabled={saving}>
          {skill ? t.common.save : t.skills.addSkill}
        </button>
      </div>
    </form>
  )
}
