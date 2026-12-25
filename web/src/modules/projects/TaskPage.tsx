import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { AgentFace, PersonFace } from '../../avatars'
import { ago } from '../../format'
import { ChevronLeftIcon, Logo, PenIcon, PlayIcon } from '../../icons'
import { Markdown } from '../../Markdown'
import { errorText } from '../../ui'
import type { ModulePageProps } from '../contract'
import { projectsApi, statusName, statuses, type Note, type Person, type Status, type Task } from './api'
import { t } from './i18n'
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
    if (!data || !confirm(t.taskPage.confirmDelete(data.task.title))) return
    try {
      await projectsApi.deleteTask(id)
      location.hash = projectURL(data.task.project_id)
    } catch (err) {
      setError(errorText(err))
    }
  }

  const task = data?.task
  return (
    <div className="page projects-page">
      {task && (
        <a className="link-btn back-link" href={projectURL(task.project_id)}>
          <ChevronLeftIcon size={15} /> {task.project}
        </a>
      )}
      {error && <p className="form-error">{error}</p>}
      {task && data && (
        <div className="projects-task-page">
          <div className="projects-task-main">
            {editing ? (
              <EditTask
                task={task}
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
                    {task.title} <span className="muted">#{task.id}</span>
                  </h1>
                  <button className="ghost small-btn" onClick={() => setEditing(true)}>
                    <PenIcon size={14} /> {t.taskPage.edit}
                  </button>
                </header>
                {task.description ? <Markdown text={task.description} /> : <p className="muted">{t.taskPage.noDescription}</p>}
              </section>
            )}
            <Notes taskId={id} notes={data.notes} agents={agents} onAdded={load} />
          </div>
          <aside className="projects-task-side">
            <section className="card form">
              <label className="field">
                <span>{t.taskPage.column}</span>
                <select value={task.status} onChange={(e) => change({ status: e.target.value as Status })}>
                  {statuses.map((s) => (
                    <option key={s} value={s}>
                      {statusName[s]}
                    </option>
                  ))}
                </select>
              </label>
              <label className="field">
                <span>{t.taskPage.givenTo}</span>
                <HolderSelect value={holderValue(task)} onChange={(v) => change(holderOf(v))} agents={agents} people={people} />
              </label>
              <Work task={task} agents={agents} busy={busy} onStarted={() => (load(), onChanged())} />
              <p className="muted small">{addedText(task, agents)}</p>
              <button type="button" className="danger-link" onClick={remove}>
                {t.taskPage.deleteTask}
              </button>
            </section>
          </aside>
        </div>
      )}
    </div>
  )
}

/** When a task was added, and by whom, if it names them: a person or an agent. */
function addedText(task: Task, agents: ModulePageProps['agents']) {
  const when = ago(task.created_at)
  if (task.created_by) return t.taskPage.addedBy(when, task.created_by)
  if (task.created_by_agent) return t.taskPage.addedBy(when, agents?.find((a) => a.id === task.created_by_agent)?.name ?? t.taskPage.anAgent)
  return t.taskPage.added(when)
}

/** Asking the task's agent to work on it, and where its work is. */
function Work({ task, agents, busy, onStarted }: { task: Task; agents: ModulePageProps['agents']; busy: boolean; onStarted: () => void }) {
  const [more, setMore] = useState('')
  const [asking, setAsking] = useState(false)
  const [sending, setSending] = useState(false)
  const [error, setError] = useState('')
  const agent = task.agent_id ? agents?.find((a) => a.id === task.agent_id) : undefined

  async function start(e: FormEvent) {
    e.preventDefault()
    setSending(true)
    setError('')
    try {
      await projectsApi.start(task.id, more)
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
      {task.run_id > 0 && (
        <a className="chip chip-btn" href={`#/posts/${task.run_id}`}>
          {busy ? <span className="badge running">{t.work.working}</span> : null} {t.work.seeWork}
        </a>
      )}
      {agent &&
        (asking ? (
          <form className="form" onSubmit={start}>
            <label className="field">
              <span>{t.work.anythingToAdd(agent.name)}</span>
              <textarea value={more} onChange={(e) => setMore(e.target.value)} rows={3} placeholder={t.work.morePlaceholder} data-autofocus />
            </label>
            {error && <p className="form-error">{error}</p>}
            <div className="form-actions">
              <button type="button" className="ghost small-btn" onClick={() => setAsking(false)}>
                {t.work.cancel}
              </button>
              <button className="primary small-btn" disabled={sending}>
                {t.work.ask}
              </button>
            </div>
          </form>
        ) : (
          <button type="button" className="primary" onClick={() => setAsking(true)} disabled={busy}>
            <PlayIcon size={14} /> {task.run_id > 0 ? t.work.askAgain(agent.name) : t.work.askToWork(agent.name)}
          </button>
        ))}
      {!agent && !task.agent_id && <p className="field-help">{t.work.giveFirst}</p>}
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
        <span>{t.editTask.what}</span>
        <input value={title} onChange={(e) => setTitle(e.target.value)} maxLength={200} required data-autofocus />
      </label>
      <label className="field">
        <span>{t.editTask.all}</span>
        <textarea value={description} onChange={(e) => setDescription(e.target.value)} rows={10} />
      </label>
      {error && <p className="form-error">{error}</p>}
      <div className="form-actions">
        <button type="button" className="ghost" onClick={onClose}>
          {t.editTask.cancel}
        </button>
        <button className="primary" disabled={busy || !title.trim()}>
          {t.editTask.save}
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
      <h2>{t.notes.title}</h2>
      <ol className="projects-note-list">
        {notes.map((n) => {
          const agent = n.agent_id ? agents?.find((a) => a.id === n.agent_id) : undefined
          const name = agent?.name ?? (n.agent_id ? t.notes.agentLeft : n.user_id ? n.user_name || t.notes.personLeft : 'Swarble') // i18n-ignore
          return (
            <li key={n.id} className="projects-note">
              {agent ? <AgentFace agent={agent} size={28} /> : n.user_id ? <PersonFace name={n.user_name} id={n.user_id} size={28} /> : <Logo size={28} />}
              <div className="projects-note-body">
                <div className="projects-note-head">
                  <strong>{name}</strong>
                  <small className="muted">{ago(n.created_at)}</small>
                  {n.run_id > 0 && (
                    <a className="small" href={`#/posts/${n.run_id}`}>
                      {t.notes.post}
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
          <span className="visually-hidden">{t.notes.note}</span>
          <textarea value={text} onChange={(e) => setText(e.target.value)} rows={2} placeholder={t.notes.placeholder} />
        </label>
        {error && <p className="form-error">{error}</p>}
        <div className="form-actions">
          <button className="primary small-btn" disabled={busy || !text.trim()}>
            {t.notes.add}
          </button>
        </div>
      </form>
    </section>
  )
}
