import { useEffect, useState } from 'react'
import { api, type Agent, type Artifact, type ArtifactRef } from './api'
import { AgentFace } from './avatars'
import { ago } from './format'
import { ArtifactIcon } from './icons'
import { PageHead, errorText } from './ui'

// Artifacts are pages agents published for people to open again and again:
// reports, dashboards, a feed's news. The Artifacts page, in the main menu,
// lists them, the one published last first; a click opens one (see
// ArtifactPage). A post shows the artifacts its agent published in it
// (ArtifactChips).

export function ArtifactsPage({ agents }: { agents: Agent[] | null }) {
  const [list, setList] = useState<Artifact[] | null>(null)
  const [error, setError] = useState('')
  useEffect(() => {
    api.artifacts().then(setList, (e) => setError(errorText(e)))
  }, [])

  return (
    <div className="page">
      <PageHead title="Artifacts">
        Pages agents published for you to open again and again: reports, dashboards, a feed’s news. Each shows its data as it is
        when you open it: Swarble fetches it again by itself, without AI, once it is older than the page allows. Everyone signed in
        sees them.
      </PageHead>
      {error && <p className="form-error">{error}</p>}
      {list?.length === 0 && (
        <div className="memory-empty">
          <ArtifactIcon size={28} />
          <p>
            No artifacts yet. Ask an agent for a report or a page to keep, like “Make a page of the news in our industry’s RSS
            feed”, and it publishes one here.
          </p>
        </div>
      )}
      {list && list.length > 0 && (
        <div className="artifact-grid">
          {list.map((a) => (
            <ArtifactCard key={a.id} artifact={a} agents={agents} />
          ))}
        </div>
      )}
    </div>
  )
}

/** An artifact in the list: what it is, where its data comes from, who published it and when. */
function ArtifactCard({ artifact: a, agents }: { artifact: Artifact; agents: Agent[] | null }) {
  const agent = a.agent_id ? agents?.find((x) => x.id === a.agent_id) : undefined
  return (
    <a className="artifact-card" href={`#/artifacts/${a.id}`}>
      <span className="artifact-card-kind">
        <ArtifactIcon size={15} /> {sourcesText(a)}
      </span>
      <strong className="clamp-2">{a.title}</strong>
      {a.description && <span className="artifact-card-text">{a.description}</span>}
      <span className="artifact-card-foot">
        {agent && <AgentFace agent={agent} size={22} />}
        <small className="muted clamp-1">
          {agent?.name ?? (a.agent_id ? 'An agent that left' : 'Someone')} · version {a.version} · {ago(a.updated_at)}
        </small>
      </span>
    </a>
  )
}

/** Where an artifact's data comes from, in a few words: "2 sources · every 15 min". */
export function sourcesText(a: Pick<Artifact, 'sources' | 'refresh_minutes'>) {
  const n = a.sources.length
  if (n === 0) return 'A page as it is'
  return `${n === 1 ? '1 source' : `${n} sources`} · fresh every ${minutesText(a.refresh_minutes)}`
}

/** A number of minutes as people read it: "15 min", "2 h", "1 day". */
export function minutesText(m: number) {
  if (m < 60) return `${m} min`
  if (m < 24 * 60) return m % 60 === 0 ? `${m / 60} h` : `${Math.floor(m / 60)} h ${m % 60} min`
  const days = Math.round(m / (24 * 60))
  return days === 1 ? 'day' : `${days} days`
}

/** The artifacts runs published, as chips that open them: each once, with the latest version they made. */
export function ArtifactChips({ refs }: { refs?: ArtifactRef[] }) {
  const latest = new Map<number, ArtifactRef>()
  for (const r of refs ?? []) if ((latest.get(r.id)?.version ?? 0) < r.version) latest.set(r.id, r)
  if (latest.size === 0) return null
  return (
    <div className="chips">
      {[...latest.values()].map((r) => (
        <a key={`${r.id}-${r.version}`} className="chip artifact-chip" href={`#/artifacts/${r.id}`} title={`Open ${r.title}`}>
          <ArtifactIcon size={14} />
          <span className="clamp-1">{r.title}</span>
          {r.version > 1 && <span className="muted">v{r.version}</span>}
        </a>
      ))}
    </div>
  )
}
