import { useCallback, useEffect, useState, type ReactNode } from 'react'
import type { Agent } from '../../api'
import { ago } from '../../format'
import { PageHead, errorText } from '../../ui'
import { moduleURL, type AgentTabProps, type ModulePageProps } from '../contract'
import { projectsApi, statusName, statuses, type Task } from './api'
import { t } from './i18n'
import { taskURL, working } from './parts'

// How often a list of tasks asks again, while it shows.
const LIST_POLL_MS = 8000

// How many of the tasks that are done a list shows: the latest.
const DONE_SHOWN = 5

/** My tasks: the tasks given to the person signed in, in every project. */
export function MyTasks({ agents, user }: ModulePageProps) {
  return (
    <div className="page page-narrow">
      <PageHead title={t.myTasks.title}>{t.myTasks.about}</PageHead>
      <TaskList
        query={{ user: user.id }}
        agents={agents}
        empty={t.myTasks.empty(<a href={moduleURL('projects')}>{t.myTasks.allProjects}</a>)}
      />
    </div>
  )
}

/** The Tasks tab of an agent's page: the tasks given to it, in every project. */
export function AgentTasks({ agent, agents }: AgentTabProps) {
  return (
    <TaskList
      query={{ agent: agent.id }}
      agents={agents}
      empty={t.agentTasks.empty(agent.name, <a href={moduleURL('projects')}>{t.agentTasks.allProjects}</a>)}
    />
  )
}

/** Tasks by column, each a link to its page: those done last, the latest few of them. */
function TaskList({ query, agents, empty }: { query: { agent?: string; user?: number }; agents: Agent[] | null; empty: ReactNode }) {
  const [tasks, setTasks] = useState<Task[] | null>(null)
  const [error, setError] = useState('')
  const { agent, user } = query
  const load = useCallback(
    () =>
      projectsApi.tasks({ agent, user }).then(
        (list) => {
          setTasks(list)
          setError('')
        },
        (e) => setError(errorText(e)),
      ),
    [agent, user],
  )
  useEffect(() => {
    load()
    const timer = setInterval(() => document.visibilityState === 'visible' && load(), LIST_POLL_MS)
    return () => clearInterval(timer)
  }, [load])

  if (error) return <p className="form-error">{error}</p>
  if (!tasks) return null
  if (tasks.length === 0) return <p className="empty-note">{empty}</p>
  return (
    <div className="projects-lists">
      {statuses.map((s) => {
        const all = tasks.filter((task) => task.status === s)
        if (all.length === 0) return null
        const shown = s === 'done' ? all.slice(0, DONE_SHOWN) : all
        return (
          <section key={s} className="projects-list">
            <h2 className="section-label">
              {statusName[s]} <span className="chip-count">{all.length}</span>
            </h2>
            <div className="rows">
              {shown.map((task) => (
                <a key={task.id} className="row projects-row" href={taskURL(task.id)}>
                  <div className="row-text">
                    <strong className="clamp-1">{task.title}</strong>
                    <p className="clamp-1">
                      {task.project} · #{task.id} · {t.taskList.changed(ago(task.updated_at))}
                    </p>
                  </div>
                  {working(task, agents) && <span className="badge running">{t.taskList.working}</span>}
                </a>
              ))}
            </div>
            {shown.length < all.length && <p className="muted small">{t.taskList.more(all.length - shown.length)}</p>}
          </section>
        )
      })}
    </div>
  )
}
