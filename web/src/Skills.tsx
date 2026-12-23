import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { api, type Agent, type Skill } from './api'
import { skillLabel } from './format'
import { PlayIcon, PlusIcon } from './icons'
import { useMe } from './peopleContext'
import { can } from './roles'
import { Dialog, errorText } from './ui'

// SkillBar is a button for each of an agent's skills: a click runs it. A
// skill that needs something (its input) asks for it first. onRan tells the
// page a run started.
export function SkillBar({ agent, blocked, onRan }: { agent: Agent; blocked: boolean; onRan: () => void }) {
  const [skills, setSkills] = useState<Skill[]>([])
  const [asking, setAsking] = useState<Skill | null>(null)
  const [busy, setBusy] = useState('')
  const [note, setNote] = useState<{ ok: boolean; text: string } | null>(null)

  useEffect(() => {
    api.skills(agent.id).then(setSkills, () => {})
  }, [agent.id, agent.skills.join(',')])

  async function run(sk: Skill, input = '') {
    setBusy(sk.name)
    setNote(null)
    try {
      await api.runSkill(agent.id, sk.name, input)
      setNote({ ok: true, text: `${skillLabel(sk.name)} started.` })
      setAsking(null)
      onRan()
    } catch (err) {
      setNote({ ok: false, text: errorText(err) })
    }
    setBusy('')
  }

  // Only an editor or an admin runs a skill.
  const editor = can(useMe(), 'editor')
  if (skills.length === 0 || !editor) return null
  return (
    <div className="skill-bar" aria-label="Run a skill">
      {skills.map((sk) => (
        <button
          key={sk.name}
          type="button"
          className="skill-btn"
          title={sk.description + (sk.input ? ` It asks for ${sk.input}.` : '')}
          disabled={blocked || busy !== ''}
          onClick={() => (sk.input ? setAsking(sk) : run(sk))}
        >
          <PlayIcon size={13} />
          {skillLabel(sk.name)}
          {sk.input && '…'}
        </button>
      ))}
      {note && <span className={note.ok ? 'form-ok small' : 'form-error small'}>{note.text}</span>}
      {asking && (
        <RunWith
          skill={asking}
          busy={busy === asking.name}
          error={note && !note.ok ? note.text : ''}
          onRun={(input) => run(asking, input)}
          onClose={() => setAsking(null)}
        />
      )}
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
    <Dialog title={`Run ${skillLabel(skill.name)}`} onClose={onClose}>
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
            Cancel
          </button>
          <button className="primary" disabled={busy || !input.trim()}>
            <PlayIcon size={14} /> Run
          </button>
        </div>
      </form>
    </Dialog>
  )
}

// Skills is the Skills tab of an agent: its skills, which people add,
// change and delete. onChanged tells the page the agent changed.
export function Skills({ agent, onChanged }: { agent: Agent; onChanged: () => void }) {
  const editor = can(useMe(), 'editor')
  const [skills, setSkills] = useState<Skill[]>([])
  // The skill being edited: its name, '' for a new one, or null for none.
  const [editing, setEditing] = useState<string | null>(null)
  const [error, setError] = useState('')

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
          A skill is something {agent.name} knows how to do. It sees every skill’s name and description, and reads the skill when a task calls for it.
          Each skill is also a button on {agent.name}’s page, which runs it.
        </p>
        {editing === null && editor && (
          <button className="ghost small-btn" onClick={() => setEditing('')}>
            <PlusIcon size={15} /> New skill
          </button>
        )}
      </div>
      {skills.length === 0 && editing !== '' && <p className="empty-note">No skills yet.</p>}
      {editing === '' && <SkillForm agentId={agent.id} onDone={done} onCancel={() => setEditing(null)} />}
      {skills.map((s) =>
        editing === s.name ? (
          <SkillForm key={s.name} agentId={agent.id} skill={s} onDone={done} onCancel={() => setEditing(null)} />
        ) : (
          <div key={s.name} className="card skill-row">
            <div>
              <code>{s.name}</code>
              <p className="muted small">{s.description}</p>
              <p className="muted small">{s.input ? `A run asks for ${s.input}.` : 'Runs in one click.'}</p>
            </div>
            {editing === null && editor && (
              <button className="ghost small-btn" onClick={() => setEditing(s.name)}>
                Edit
              </button>
            )}
          </div>
        ),
      )}
      {error && <p className="form-error">{error}</p>}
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
    if (!skill || !confirm(`Delete the skill ${skill.name}, with every file in its folder?`)) return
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
          <span>Name</span>
          <input
            value={form.name}
            // A skill's name is its folder's: lowercase words joined by hyphens.
            onChange={(e) => setForm({ ...form, name: e.target.value.toLowerCase().replace(/[^a-z0-9-]+/g, '-') })}
            placeholder="blog-post"
            disabled={!!skill}
            required
            autoFocus={!skill}
          />
        </label>
        <label className="field field-wide">
          <span>Description</span>
          <input
            value={form.description}
            onChange={(e) => setForm({ ...form, description: e.target.value })}
            placeholder="Writes a blog post. Use when asked for a post or an article."
            required
          />
        </label>
      </div>
      <label className="field">
        <span>What a run needs</span>
        <input value={form.input} onChange={(e) => setForm({ ...form, input: e.target.value })} placeholder="the page’s address" maxLength={200} />
        <span className="field-help">
          What its button asks for, like “the page’s address”. Leave it empty if the skill needs nothing: its button then runs it in one click.
        </span>
      </label>
      <label className="field">
        <span>Instructions</span>
        <textarea
          value={form.instructions}
          onChange={(e) => setForm({ ...form, instructions: e.target.value })}
          rows={8}
          placeholder="1. Ask what the post is for, if the task doesn't say. 2. Draft it. 3. Cut a third."
          required
        />
        <span className="field-help">
          Read when a task calls for it. The skill’s folder can hold more files for the instructions to point to, like scripts and templates.
        </span>
      </label>
      {error && <p className="form-error">{error}</p>}
      <div className="form-actions">
        {skill && (
          <button type="button" className="danger-link push-left" onClick={remove}>
            Delete skill
          </button>
        )}
        <button type="button" className="ghost" onClick={onCancel}>
          Cancel
        </button>
        <button className="primary" disabled={saving}>
          {skill ? 'Save' : 'Add skill'}
        </button>
      </div>
    </form>
  )
}
