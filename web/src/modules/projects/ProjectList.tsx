import { useEffect, useState } from 'react'
import { ago } from '../../format'
import { PlusIcon } from '../../icons'
import { PageHead, errorText } from '../../ui'
import type { ModulePageProps } from '../contract'
import { projectsApi, statusName, statuses, type Project } from './api'
import { BoardIcon, ProjectDialog, projectURL } from './parts'

/** The projects, the one changed last first: a click opens one's board. */
export function ProjectList(_: ModulePageProps) {
  const [list, setList] = useState<Project[] | null>(null)
  const [error, setError] = useState('')
  const [creating, setCreating] = useState(false)
  useEffect(() => {
    projectsApi.projects().then(setList, (e) => setError(errorText(e)))
  }, [])

  return (
    <div className="page">
      <PageHead
        title="Projects"
        actions={
          <button className="primary" onClick={() => setCreating(true)}>
            <PlusIcon size={15} /> New project
          </button>
        }
      >
        The office’s work, in projects with tasks on a board. Give a task to an agent and ask it to work on it: it keeps the task up
        to date as it works, and you check it before it is done.
      </PageHead>
      {error && <p className="form-error">{error}</p>}
      {list?.length === 0 && (
        <div className="memory-empty">
          <BoardIcon size={28} />
          <p>No projects yet. Make one for work that belongs together, like a website launch or the next newsletter, and add its tasks.</p>
          <button className="primary" onClick={() => setCreating(true)}>
            <PlusIcon size={15} /> New project
          </button>
        </div>
      )}
      {list && list.length > 0 && (
        <div className="artifact-grid">
          {list.map((p) => (
            <ProjectCard key={p.id} project={p} />
          ))}
        </div>
      )}
      {creating && (
        <ProjectDialog
          onClose={() => setCreating(false)}
          onSaved={(p) => {
            location.hash = projectURL(p.id)
          }}
        />
      )}
    </div>
  )
}

/** A project in the list: its name, what it is for, and its tasks by column. */
function ProjectCard({ project: p }: { project: Project }) {
  const total = statuses.reduce((n, s) => n + (p.counts[s] ?? 0), 0)
  return (
    <a className="artifact-card projects-card" href={projectURL(p.id)}>
      <strong className="clamp-2">{p.name}</strong>
      {p.description && <span className="artifact-card-text clamp-2">{p.description}</span>}
      <span className="projects-counts">
        {total === 0 ? (
          <small className="muted">No tasks yet</small>
        ) : (
          statuses
            .filter((s) => p.counts[s])
            .map((s) => (
              <span key={s} className={`projects-count projects-${s}`}>
                {statusName[s]} {p.counts[s]}
              </span>
            ))
        )}
      </span>
      <small className="muted">Changed {ago(p.updated_at)}</small>
    </a>
  )
}
