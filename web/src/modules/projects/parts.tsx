import { useState, type FormEvent } from 'react'
import type { Agent } from '../../api'
import { AgentFace, PersonFace } from '../../avatars'
import { isActive, rootOf } from '../../format'
import { Icon, type Size } from '../../icons'
import { Dialog, errorText } from '../../ui'
import { moduleURL } from '../contract'
import { projectsApi, statusName, statuses, type Person, type Project, type Status, type Task } from './api'
import { t } from './i18n'

// Pieces the Projects pages share.

export const BoardIcon = ({ size }: Size) => (
  <Icon size={size}>
    <rect x="3" y="4" width="18" height="16" rx="2" />
    <path d="M9 4v16M15 4v16" />
  </Icon>
)

export const TasksIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="m4 6 1.5 1.5L8 5M4 12l1.5 1.5L8 11M4 18l1.5 1.5L8 17M11 6.5h9M11 12.5h9M11 18.5h9" />
  </Icon>
)

export const projectURL = (id: number) => moduleURL('projects', String(id))
export const taskURL = (id: number) => moduleURL('projects', `tasks/${id}`)

/** Who has a task, with their face: its agent, its person, or nobody. */
export function Holder({ task, agents, small = false }: { task: Task; agents: Agent[] | null; small?: boolean }) {
  const size = small ? 20 : 24
  const agent = task.agent_id ? agents?.find((a) => a.id === task.agent_id) : undefined
  if (agent)
    return (
      <span className="projects-holder">
        <AgentFace agent={agent} size={size} />
        <span className="clamp-1">{agent.name}</span>
      </span>
    )
  if (task.agent_id) return <span className="projects-holder muted">{t.holder.agentLeft}</span>
  if (task.user_id)
    return (
      <span className="projects-holder">
        <PersonFace name={task.user_name} id={task.user_id} size={size} />
        <span className="clamp-1">{task.user_name || t.holder.personLeft}</span>
      </span>
    )
  return <span className="projects-holder muted">{t.holder.nobody}</span>
}

/** Whether the agent of task works on it now: its run going is in the task's conversation. */
export function working(task: Task, agents: Agent[] | null) {
  const run = task.agent_id ? agents?.find((a) => a.id === task.agent_id)?.last_run : undefined
  return !!run && task.run_id > 0 && isActive(run) && rootOf(run) === task.run_id
}

/** The value of a holder in HolderSelect: "agent:<id>", "user:<id>" or "". */
export const holderValue = (t: Pick<Task, 'agent_id' | 'user_id'>) => (t.agent_id ? `agent:${t.agent_id}` : t.user_id ? `user:${t.user_id}` : '')

/** What a holder's value gives a task. */
export function holderOf(value: string): { agent_id: string; user_id: number } {
  if (value.startsWith('agent:')) return { agent_id: value.slice(6), user_id: 0 }
  if (value.startsWith('user:')) return { agent_id: '', user_id: Number(value.slice(5)) }
  return { agent_id: '', user_id: 0 }
}

/** Picks who has a task: nobody, an agent, or a person. */
export function HolderSelect({
  value,
  onChange,
  agents,
  people,
  id,
  disabled,
}: {
  value: string
  onChange: (v: string) => void
  agents: Agent[] | null
  people: Person[]
  id?: string
  disabled?: boolean
}) {
  return (
    <select id={id} value={value} onChange={(e) => onChange(e.target.value)} disabled={disabled}>
      <option value="">{t.holderSelect.nobody}</option>
      {!!agents?.length && (
        <optgroup label={t.holderSelect.agents}>
          {agents.map((a) => (
            <option key={a.id} value={`agent:${a.id}`}>
              {a.name}
              {a.title ? ` · ${a.title}` : ''}
            </option>
          ))}
        </optgroup>
      )}
      {people.length > 0 && (
        <optgroup label={t.holderSelect.people}>
          {people.map((p) => (
            <option key={p.id} value={`user:${p.id}`}>
              {p.name}
            </option>
          ))}
        </optgroup>
      )}
    </select>
  )
}

/** Makes a project, or changes one: its name and what it is for. */
export function ProjectDialog({
  project,
  onClose,
  onSaved,
}: {
  project?: Project
  onClose: () => void
  onSaved: (p: Project) => void
}) {
  const [name, setName] = useState(project?.name ?? '')
  const [description, setDescription] = useState(project?.description ?? '')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function save(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      const p = project
        ? await projectsApi.updateProject(project.id, { name, description })
        : await projectsApi.createProject({ name, description })
      onSaved(p)
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }

  return (
    <Dialog title={project ? t.projectDialog.editTitle : t.projectDialog.newTitle} onClose={onClose}>
      <form className="form" onSubmit={save}>
        <label className="field">
          <span>{t.projectDialog.name}</span>
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder={t.projectDialog.nameExample}
            maxLength={200}
            data-autofocus
            required
          />
        </label>
        <label className="field">
          <span>{t.projectDialog.about}</span>
          <textarea value={description} onChange={(e) => setDescription(e.target.value)} rows={4} placeholder={t.projectDialog.aboutPlaceholder} />
        </label>
        {error && <p className="form-error">{error}</p>}
        <div className="form-actions">
          <button type="button" className="ghost" onClick={onClose}>
            {t.projectDialog.cancel}
          </button>
          <button className="primary" disabled={busy || !name.trim()}>
            {project ? t.projectDialog.save : t.projectDialog.make}
          </button>
        </div>
      </form>
    </Dialog>
  )
}

/** Adds a task to a project, in a column. */
export function TaskDialog({
  projectId,
  status = 'todo',
  agents,
  people,
  onClose,
  onSaved,
}: {
  projectId: number
  status?: Status
  agents: Agent[] | null
  people: Person[]
  onClose: () => void
  onSaved: (t: Task) => void
}) {
  const [title, setTitle] = useState('')
  const [description, setDescription] = useState('')
  const [column, setColumn] = useState<Status>(status)
  const [holder, setHolder] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function save(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      onSaved(await projectsApi.createTask(projectId, { title, description, status: column, ...holderOf(holder) }))
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }

  return (
    <Dialog title={t.taskDialog.title} onClose={onClose} wide>
      <form className="form" onSubmit={save}>
        <label className="field">
          <span>{t.taskDialog.what}</span>
          <input
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            placeholder={t.taskDialog.whatExample}
            maxLength={200}
            data-autofocus
            required
          />
        </label>
        <label className="field">
          <span>{t.taskDialog.all}</span>
          <textarea value={description} onChange={(e) => setDescription(e.target.value)} rows={6} placeholder={t.taskDialog.allPlaceholder} />
        </label>
        <div className="field-row">
          <label className="field">
            <span>{t.taskDialog.givenTo}</span>
            <HolderSelect value={holder} onChange={setHolder} agents={agents} people={people} />
          </label>
          <label className="field">
            <span>{t.taskDialog.column}</span>
            <select value={column} onChange={(e) => setColumn(e.target.value as Status)}>
              {statuses.map((s) => (
                <option key={s} value={s}>
                  {statusName[s]}
                </option>
              ))}
            </select>
          </label>
        </div>
        <span className="field-help">{t.taskDialog.help}</span>
        {error && <p className="form-error">{error}</p>}
        <div className="form-actions">
          <button type="button" className="ghost" onClick={onClose}>
            {t.taskDialog.cancel}
          </button>
          <button className="primary" disabled={busy || !title.trim()}>
            {t.taskDialog.add}
          </button>
        </div>
      </form>
    </Dialog>
  )
}
