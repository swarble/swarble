import { useCallback, useEffect, useState, type ReactNode } from 'react'
import type { Agent } from '../../api'
import { ago } from '../../format'
import { PageHead, errorText } from '../../ui'
import { moduleURL, type AgentTabProps, type ModulePageProps } from '../contract'
import { projectsApi, statusName, statuses, type Task } from './api'
import { taskURL, working } from './parts'

// How often a list of tasks asks again, while it shows.
const LIST_POLL_MS = 8000

// How many of the tasks that are done a list shows: the latest.
const DONE_SHOWN = 5

/** My tasks: the tasks given to the person signed in, in every project. */
export function MyTasks({ agents, user }: ModulePageProps) {
  return (
    <div className="page page-narrow">
      <PageHead title="My tasks">
        The tasks given to you, in every project, by column. The tasks given to an agent are on its page, under Tasks.
      </PageHead>
      <TaskList
        query={{ user: user.id }}
        agents={agents}
        empty={
          <>
            Nothing is given to you yet. Tasks are given on a project’s board: <a href={moduleURL('projects')}>All projects</a>.
          </>
        }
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
      empty={
        <>
          Nothing is given to {agent.name} yet. Give it a task on a project’s board, then ask it to work on it there:{' '}
          <a href={moduleURL('projects')}>All projects</a>.
        </>
      }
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
        (t) => {
          setTasks(t)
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
        const all = tasks.filter((t) => t.status === s)
        if (all.length === 0) return null
        const shown = s === 'done' ? all.slice(0, DONE_SHOWN) : all
        return (
          <section key={s} className="projects-list">
            <h2 className="section-label">
              {statusName[s]} <span className="chip-count">{all.length}</span>
            </h2>
            <div className="rows">
              {shown.map((t) => (
                <a key={t.id} className="row projects-row" href={taskURL(t.id)}>
                  <div className="row-text">
                    <strong className="clamp-1">{t.title}</strong>
                    <p className="clamp-1">
                      {t.project} · #{t.id} · changed {ago(t.updated_at)}
                    </p>
                  </div>
                  {working(t, agents) && <span className="badge running">Working</span>}
                </a>
              ))}
            </div>
            {shown.length < all.length && <p className="muted small">And {all.length - shown.length} more done before.</p>}
          </section>
        )
      })}
    </div>
  )
}
