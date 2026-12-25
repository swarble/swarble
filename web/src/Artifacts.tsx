import { createContext, useContext, useEffect, useState } from 'react'
import { api, type Agent, type Artifact, type ArtifactRef } from './api'
import { AgentFace } from './avatars'
import { ago } from './format'
import { t } from './i18n'
import { ArtifactIcon } from './icons'
import { PageHead, errorText } from './ui'

// Artifacts are pages agents published for people to open again and again:
// reports, dashboards, a feed's news. The Artifacts page, in the main menu,
// lists them, the one published last first; a click opens one (see
// ArtifactPage). A post shows the artifacts its agent published in it
// (ArtifactChips).

// ArtifactsOn says whether Swarble runs with artifacts (Info.artifacts): if
// not, nothing of them shows, not even the chips of posts that made some.
export const ArtifactsOn = createContext(false)

export function ArtifactsPage({ agents }: { agents: Agent[] | null }) {
  const [list, setList] = useState<Artifact[] | null>(null)
  const [error, setError] = useState('')
  useEffect(() => {
    api.artifacts().then(setList, (e) => setError(errorText(e)))
  }, [])

  return (
    <div className="page">
      <PageHead title={t.artifacts.title}>{t.artifacts.about}</PageHead>
      {error && <p className="form-error">{error}</p>}
      {list?.length === 0 && (
        <div className="memory-empty">
          <ArtifactIcon size={28} />
          <p>{t.artifacts.empty}</p>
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
          {agent?.name ?? (a.agent_id ? t.common.agentWhoLeft : t.common.someone)} · {t.artifacts.version(a.version)} · {ago(a.updated_at)}
        </small>
      </span>
    </a>
  )
}

/** Where an artifact's data comes from, in a few words: "2 sources · every 15 min". */
export function sourcesText(a: Pick<Artifact, 'sources' | 'refresh_minutes'>) {
  const n = a.sources.length
  if (n === 0) return t.artifacts.noSources
  return t.artifacts.sources(n, minutesText(a.refresh_minutes))
}

/** A number of minutes as people read it: "15 min", "2 h", "1 day". */
export function minutesText(m: number) {
  if (m < 60) return t.artifacts.minutes(m)
  if (m < 24 * 60) return m % 60 === 0 ? t.artifacts.hours(m / 60) : t.artifacts.hoursMinutes(Math.floor(m / 60), m % 60)
  const days = Math.round(m / (24 * 60))
  return t.artifacts.days(days)
}

/** The artifacts runs published, as chips that open them: each once, with the latest version they made. */
export function ArtifactChips({ refs }: { refs?: ArtifactRef[] }) {
  const on = useContext(ArtifactsOn)
  const latest = new Map<number, ArtifactRef>()
  for (const r of refs ?? []) if ((latest.get(r.id)?.version ?? 0) < r.version) latest.set(r.id, r)
  if (!on || latest.size === 0) return null
  return (
    <div className="chips">
      {[...latest.values()].map((r) => (
        <a key={`${r.id}-${r.version}`} className="chip artifact-chip" href={`#/artifacts/${r.id}`} title={t.artifacts.open(r.title)}>
          <ArtifactIcon size={14} />
          <span className="clamp-1">{r.title}</span>
          {r.version > 1 && <span className="muted">{t.artifacts.versionShort(r.version)}</span>}
        </a>
      ))}
    </div>
  )
}
