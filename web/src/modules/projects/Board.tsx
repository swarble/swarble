import { useCallback, useEffect, useState, type DragEvent } from 'react'
import { ChevronLeftIcon, PlusIcon } from '../../icons'
import { roleAtLeast } from '../../api'
import { Markdown } from '../../Markdown'
import { PageHead, errorText } from '../../ui'
import { moduleURL, type ModulePageProps } from '../contract'
import { projectsApi, statusName, statuses, type Person, type Project, type Status, type Task } from './api'
import { t } from './i18n'
import { Holder, ProjectDialog, TaskDialog, taskURL, working } from './parts'

// How often the board asks again, while it shows: agents move tasks as
// they work.
const BOARD_POLL_MS = 5000

/** A project's board: its tasks in four columns. Drag a task to another column to move it. */
export function Board({ id, agents, user }: ModulePageProps & { id: number }) {
  const [data, setData] = useState<{ project: Project; tasks: Task[] } | null>(null)
  const [people, setPeople] = useState<Person[]>([])
  const [error, setError] = useState('')
  const [adding, setAdding] = useState<Status | null>(null)
  const [editing, setEditing] = useState(false)
  const [over, setOver] = useState<Status | null>(null)

  const load = useCallback(
    () =>
      projectsApi.project(id).then(
        (d) => {
          setData(d)
          setError('')
        },
        (e) => setError(errorText(e)),
      ),
    [id],
  )
  useEffect(() => {
    load()
    projectsApi.people().then(setPeople, () => {})
    const timer = setInterval(() => document.visibilityState === 'visible' && load(), BOARD_POLL_MS)
    return () => clearInterval(timer)
  }, [load])

  async function move(taskId: number, status: Status) {
    const task = data?.tasks.find((t) => t.id === taskId)
    if (!data || !task || task.status === status) return
    setData({ ...data, tasks: data.tasks.map((t) => (t.id === taskId ? { ...t, status } : t)) })
    try {
      await projectsApi.updateTask(taskId, { status })
    } catch (err) {
      setError(errorText(err))
    }
    load()
  }

  async function remove() {
    if (!data || !confirm(t.board.confirmDelete(data.project.name, data.tasks.length))) return
    try {
      await projectsApi.deleteProject(id)
      location.hash = moduleURL('projects')
    } catch (err) {
      setError(errorText(err))
    }
  }

  const drop = (status: Status) => (e: DragEvent) => {
    e.preventDefault()
    setOver(null)
    const taskId = Number(e.dataTransfer.getData('text/x-swarble-task'))
    if (taskId) move(taskId, status)
  }

  const project = data?.project
  return (
    <div className="page projects-page">
      <a className="link-btn back-link" href={moduleURL('projects')}>
        <ChevronLeftIcon size={15} /> {t.board.back}
      </a>
      {error && <p className="form-error">{error}</p>}
      {!data && !error && null}
      {project && data && (
        <>
          <PageHead
            title={project.name}
            actions={
              <>
                <button className="ghost" onClick={() => setEditing(true)}>
                  {t.board.edit}
                </button>
                <button className="primary" onClick={() => setAdding('todo')}>
                  <PlusIcon size={15} /> {t.board.newTask}
                </button>
              </>
            }
          />
          {project.description && (
            <div className="projects-description muted">
              <Markdown text={project.description} />
            </div>
          )}
          <div className="projects-board">
            {statuses.map((s) => {
              const tasks = data.tasks.filter((t) => t.status === s)
              return (
                <section
                  key={s}
                  className={`projects-column${over === s ? ' is-over' : ''}`}
                  aria-label={statusName[s]}
                  onDragOver={(e) => {
                    e.preventDefault()
                    setOver(s)
                  }}
                  onDragLeave={() => setOver((o) => (o === s ? null : o))}
                  onDrop={drop(s)}
                >
                  <header className="projects-column-head">
                    <h2>{statusName[s]}</h2>
                    <span className="chip-count">{tasks.length}</span>
                  </header>
                  <div className="projects-cards">
                    {tasks.map((t) => (
                      <TaskCard key={t.id} task={t} agents={agents} />
                    ))}
                  </div>
                  <button className="projects-add" onClick={() => setAdding(s)}>
                    <PlusIcon size={14} /> {t.board.addTask}
                  </button>
                </section>
              )
            })}
          </div>
          {adding && (
            <TaskDialog
              projectId={id}
              status={adding}
              agents={agents}
              people={people}
              onClose={() => setAdding(null)}
              onSaved={() => {
                setAdding(null)
                load()
              }}
            />
          )}
          {editing && (
            <ProjectDialog
              project={project}
              onClose={() => setEditing(false)}
              onSaved={() => {
                setEditing(false)
                load()
              }}
            />
          )}
          {roleAtLeast(user.role, 'admin') && (
            <button type="button" className="danger-link projects-delete" onClick={remove}>
              {t.board.deleteProject}
            </button>
          )}
        </>
      )}
    </div>
  )
}

/** A task on the board: a click opens it, and it can be dragged to another column. */
function TaskCard({ task, agents }: { task: Task; agents: ModulePageProps['agents'] }) {
  const busy = working(task, agents)
  return (
    <a
      className="projects-task"
      href={taskURL(task.id)}
      draggable
      onDragStart={(e) => {
        e.dataTransfer.setData('text/x-swarble-task', String(task.id))
        e.dataTransfer.effectAllowed = 'move'
      }}
    >
      <span className="clamp-3">{task.title}</span>
      <span className="projects-task-foot">
        <Holder task={task} agents={agents} small />
        {busy && <span className="badge running">{t.board.working}</span>}
        <small className="muted">#{task.id}</small>
      </span>
    </a>
  )
}
