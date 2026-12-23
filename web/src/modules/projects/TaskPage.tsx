import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { AgentFace, PersonFace } from '../../avatars'
import { ago } from '../../format'
import { ChevronLeftIcon, Logo, PenIcon, PlayIcon } from '../../icons'
import { Markdown } from '../../Markdown'
import { errorText } from '../../ui'
import type { ModulePageProps } from '../contract'
import { projectsApi, statusName, statuses, type Note, type Person, type Status, type Task } from './api'
import { HolderSelect, holderOf, holderValue, projectURL, working } from './parts'

// How often the task's page asks again, while it shows; more often while
// its agent works on it.
const TASK_POLL_MS = 8000
const WORKING_POLL_MS = 3000

/**
 * A task: what is to be done, its column and who has it, asking its agent to
 * work on it, and its notes: what happened to it, and what people and
 * agents said of it.
 */
export function TaskPage({ id, agents, onChanged }: ModulePageProps & { id: number }) {
  const [data, setData] = useState<{ task: Task; notes: Note[] } | null>(null)
  const [people, setPeople] = useState<Person[]>([])
  const [error, setError] = useState('')
  const [editing, setEditing] = useState(false)

  const load = useCallback(
    () =>
      projectsApi.task(id).then(
        (d) => {
          setData(d)
          setError('')
        },
        (e) => setError(errorText(e)),
      ),
    [id],
  )
  const busy = !!data && working(data.task, agents)
  useEffect(() => {
    load()
    const timer = setInterval(() => document.visibilityState === 'visible' && load(), busy ? WORKING_POLL_MS : TASK_POLL_MS)
    return () => clearInterval(timer)
  }, [load, busy])
  useEffect(() => {
    projectsApi.people().then(setPeople, () => {})
  }, [])

  async function change(c: Parameters<typeof projectsApi.updateTask>[1]) {
    try {
      await projectsApi.updateTask(id, c)
      setError('')
    } catch (err) {
      setError(errorText(err))
    }
    load()
    onChanged()
  }

  async function remove() {
    if (!data || !confirm(`Delete the task “${data.task.title}”, with its notes? The posts of its work stay.`)) return
    try {
      await projectsApi.deleteTask(id)
      location.hash = projectURL(data.task.project_id)
    } catch (err) {
      setError(errorText(err))
    }
  }

  const t = data?.task
  return (
    <div className="page projects-page">
      {t && (
        <a className="link-btn back-link" href={projectURL(t.project_id)}>
          <ChevronLeftIcon size={15} /> {t.project}
        </a>
      )}
      {error && <p className="form-error">{error}</p>}
      {t && data && (
        <div className="projects-task-page">
          <div className="projects-task-main">
            {editing ? (
              <EditTask
                task={t}
                onClose={() => setEditing(false)}
                onSaved={() => {
                  setEditing(false)
                  load()
                }}
              />
            ) : (
              <section className="card">
                <header className="projects-task-head">
                  <h1>
                    {t.title} <span className="muted">#{t.id}</span>
                  </h1>
                  <button className="ghost small-btn" onClick={() => setEditing(true)}>
                    <PenIcon size={14} /> Edit
                  </button>
                </header>
                {t.description ? <Markdown text={t.description} /> : <p className="muted">No description yet.</p>}
              </section>
            )}
            <Notes taskId={id} notes={data.notes} agents={agents} onAdded={load} />
          </div>
          <aside className="projects-task-side">
            <section className="card form">
              <label className="field">
                <span>Column</span>
                <select value={t.status} onChange={(e) => change({ status: e.target.value as Status })}>
                  {statuses.map((s) => (
                    <option key={s} value={s}>
                      {statusName[s]}
                    </option>
                  ))}
                </select>
              </label>
              <label className="field">
                <span>Given to</span>
                <HolderSelect value={holderValue(t)} onChange={(v) => change(holderOf(v))} agents={agents} people={people} />
              </label>
              <Work task={t} agents={agents} busy={busy} onStarted={() => (load(), onChanged())} />
              <p className="muted small">
                Added {ago(t.created_at)}
                {t.created_by ? ` by ${t.created_by}` : t.created_by_agent ? ` by ${agents?.find((a) => a.id === t.created_by_agent)?.name ?? 'an agent'}` : ''}
              </p>
              <button type="button" className="danger-link" onClick={remove}>
                Delete this task
              </button>
            </section>
          </aside>
        </div>
      )}
    </div>
  )
}

/** Asking the task's agent to work on it, and where its work is. */
function Work({ task: t, agents, busy, onStarted }: { task: Task; agents: ModulePageProps['agents']; busy: boolean; onStarted: () => void }) {
  const [more, setMore] = useState('')
  const [asking, setAsking] = useState(false)
  const [sending, setSending] = useState(false)
  const [error, setError] = useState('')
  const agent = t.agent_id ? agents?.find((a) => a.id === t.agent_id) : undefined

  async function start(e: FormEvent) {
    e.preventDefault()
    setSending(true)
    setError('')
    try {
      await projectsApi.start(t.id, more)
      setMore('')
      setAsking(false)
      onStarted()
    } catch (err) {
      setError(errorText(err))
    }
    setSending(false)
  }

  return (
    <div className="projects-work">
      {t.run_id > 0 && (
        <a className="chip chip-btn" href={`#/posts/${t.run_id}`}>
          {busy ? <span className="badge running">Working</span> : null} See its work
        </a>
      )}
      {agent &&
        (asking ? (
          <form className="form" onSubmit={start}>
            <label className="field">
              <span>Anything to add for {agent.name}?</span>
              <textarea value={more} onChange={(e) => setMore(e.target.value)} rows={3} placeholder="Optional: it is told the task as it is written." data-autofocus />
            </label>
            {error && <p className="form-error">{error}</p>}
            <div className="form-actions">
              <button type="button" className="ghost small-btn" onClick={() => setAsking(false)}>
                Cancel
              </button>
              <button className="primary small-btn" disabled={sending}>
                Ask it
              </button>
            </div>
          </form>
        ) : (
          <button type="button" className="primary" onClick={() => setAsking(true)} disabled={busy}>
            <PlayIcon size={14} /> {t.run_id > 0 ? `Ask ${agent.name} again` : `Ask ${agent.name} to work on it`}
          </button>
        ))}
      {!agent && !t.agent_id && <p className="field-help">Give it to an agent to ask it to work on it.</p>}
    </div>
  )
}

/** Changes a task's title and description. */
function EditTask({ task, onClose, onSaved }: { task: Task; onClose: () => void; onSaved: () => void }) {
  const [title, setTitle] = useState(task.title)
  const [description, setDescription] = useState(task.description)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function save(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await projectsApi.updateTask(task.id, { title, description })
      onSaved()
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }

  return (
    <form className="card form" onSubmit={save}>
      <label className="field">
        <span>What is to be done</span>
        <input value={title} onChange={(e) => setTitle(e.target.value)} maxLength={200} required data-autofocus />
      </label>
      <label className="field">
        <span>All one needs to know to do it</span>
        <textarea value={description} onChange={(e) => setDescription(e.target.value)} rows={10} />
      </label>
      {error && <p className="form-error">{error}</p>}
      <div className="form-actions">
        <button type="button" className="ghost" onClick={onClose}>
          Cancel
        </button>
        <button className="primary" disabled={busy || !title.trim()}>
          Save
        </button>
      </div>
    </form>
  )
}

/** The task's notes, oldest first, and a box to add one. */
function Notes({ taskId, notes, agents, onAdded }: { taskId: number; notes: Note[]; agents: ModulePageProps['agents']; onAdded: () => void }) {
  const [text, setText] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function add(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await projectsApi.addNote(taskId, text)
      setText('')
      onAdded()
    } catch (err) {
      setError(errorText(err))
    }
    setBusy(false)
  }

  return (
    <section className="card projects-notes">
      <h2>Notes</h2>
      <ol className="projects-note-list">
        {notes.map((n) => {
          const agent = n.agent_id ? agents?.find((a) => a.id === n.agent_id) : undefined
          const name = agent?.name ?? (n.agent_id ? 'An agent that left' : n.user_id ? n.user_name || 'Someone who left' : 'Swarble')
          return (
            <li key={n.id} className="projects-note">
              {agent ? <AgentFace agent={agent} size={28} /> : n.user_id ? <PersonFace name={n.user_name} id={n.user_id} size={28} /> : <Logo size={28} />}
              <div className="projects-note-body">
                <div className="projects-note-head">
                  <strong>{name}</strong>
                  <small className="muted">{ago(n.created_at)}</small>
                  {n.run_id > 0 && (
                    <a className="small" href={`#/posts/${n.run_id}`}>
                      Post
                    </a>
                  )}
                </div>
                <p className="projects-note-text">{n.text}</p>
              </div>
            </li>
          )
        })}
      </ol>
      <form className="form projects-note-form" onSubmit={add}>
        <label className="field">
          <span className="visually-hidden">A note</span>
          <textarea value={text} onChange={(e) => setText(e.target.value)} rows={2} placeholder="Add a note: what you checked, what it still needs…" />
        </label>
        {error && <p className="form-error">{error}</p>}
        <div className="form-actions">
          <button className="primary small-btn" disabled={busy || !text.trim()}>
            Add note
          </button>
        </div>
      </form>
    </section>
  )
}
