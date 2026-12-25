import { useCallback, useEffect, useRef, useState } from 'react'
import { api, type Agent, type Artifact, type ArtifactData, type ArtifactVersion, type Source } from './api'
import { go } from './App'
import { minutesText } from './Artifacts'
import { AgentFace, PersonFace } from './avatars'
import { ConfirmDelete } from './Files'
import { ago } from './format'
import { t } from './i18n'
import { AlertIcon, ChevronLeftIcon, CommentIcon, HistoryIcon, RefreshIcon, TrashIcon } from './icons'
import { errorText } from './ui'
import { useMe } from './peopleContext'
import { can } from './roles'

// ArtifactPage shows an artifact: its page, filling the window, in a frame
// of its own, sandboxed (see the server's artifacts.go), with a bar above
// it. The page reaches nothing but its own files: this page gets its data,
// with the person's sign-in, and hands it to the page as a message, which
// Swarble's helper in the page (/artifact-lib/swarble.js) passes to its
// scripts. Opening it fetches the data again if it is old; Refresh fetches
// it now. Details shows where the data comes from, and the versions, to go
// back to one.

/** The sandbox of an artifact's frame: its scripts run, its links open tabs, it may save downloads; it has an origin of its own. */
const frameSandbox = 'allow-scripts allow-popups allow-popups-to-escape-sandbox allow-downloads'

export function ArtifactPage({ id, agents }: { id: number; agents: Agent[] | null }) {
  const editor = can(useMe(), 'editor')
  const [artifact, setArtifact] = useState<Artifact | null>(null)
  const [data, setData] = useState<ArtifactData | null>(null)
  const [fetching, setFetching] = useState(false)
  const [details, setDetails] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const [error, setError] = useState('')
  const frame = useRef<HTMLIFrameElement>(null)
  const ready = useRef(false) // the page in the frame said it is ready for its data

  useEffect(() => {
    api.artifact(id).then(setArtifact, (e) => setError(errorText(e)))
  }, [id])

  const fetchData = useCallback(
    (fresh: boolean) => {
      setFetching(true)
      return api
        .artifactData(id, fresh)
        .then(setData, (e) => setError(errorText(e)))
        .finally(() => setFetching(false))
    },
    [id],
  )

  // Its data, for the version shown: fetched again first if it is old.
  const version = artifact?.version
  useEffect(() => {
    if (version) fetchData(false)
  }, [version, fetchData])

  // Hands the page its data, once it is ready for it.
  const send = useCallback(() => {
    const win = frame.current?.contentWindow
    if (!win || !ready.current || !data) return
    const info = { refreshedAt: data.refreshed_at, fetchedAt: {} as Record<string, number>, errors: {} as Record<string, string> }
    const values: Record<string, unknown> = {}
    for (const [name, s] of Object.entries(data.sources)) {
      values[name] = s.data
      info.fetchedAt[name] = s.fetched_at
      if (s.error) info.errors[name] = s.error
    }
    // The page's origin is its own, which a message can't name.
    win.postMessage({ swarble: 'data', data: values, info }, '*')
  }, [data])
  useEffect(send, [send])

  useEffect(() => {
    const onMessage = (e: MessageEvent) => {
      if (!frame.current || e.source !== frame.current.contentWindow) return
      if (e.data?.swarble === 'ready') {
        ready.current = true
        send()
      } else if (e.data?.swarble === 'refresh') {
        fetchData(true)
      }
    }
    window.addEventListener('message', onMessage)
    return () => window.removeEventListener('message', onMessage)
  }, [send, fetchData])

  // A new version, or a new address for it: a new page, not ready yet.
  useEffect(() => {
    ready.current = false
  }, [artifact?.url])

  if (!artifact) {
    return (
      <div className="page">
        <p className={error ? 'form-error' : 'empty-note'}>{error || t.common.opening}</p>
      </div>
    )
  }
  const a = artifact
  const agent = a.agent_id ? agents?.find((x) => x.id === a.agent_id) : undefined
  const failed = data ? Object.entries(data.sources).filter(([, s]) => s.error) : []

  return (
    <div className="artifact-page">
      <header className="artifact-bar">
        <a className="icon-btn" href="#/artifacts" aria-label={t.artifactPage.allArtifacts} title={t.artifactPage.allArtifacts}>
          <ChevronLeftIcon size={18} />
        </a>
        <div className="artifact-bar-title">
          <h1 className="clamp-1" title={a.title}>
            {a.title}
          </h1>
          <small className="muted artifact-bar-facts">
            {agent && <AgentFace agent={agent} size={16} />}
            <span className="clamp-1">
              {agent ? `${agent.name} · ` : ''}{t.artifactPage.version(a.version)} · {dataText(a, data, fetching)}
            </span>
          </small>
        </div>
        <div className="artifact-bar-actions">
          {a.sources.length > 0 && (
            <button className="ghost" onClick={() => fetchData(true)} disabled={fetching} title={t.artifactPage.refreshTitle}>
              <RefreshIcon size={15} /> {fetching ? t.artifactPage.refreshing : t.artifactPage.refresh}
            </button>
          )}
          <button className="ghost" aria-pressed={details} onClick={() => setDetails(!details)} title={t.artifactPage.detailsTitle}>
            <HistoryIcon size={15} /> {t.artifactPage.details}
          </button>
          {a.post_id > 0 && (
            <a className="ghost" href={`#/posts/${a.post_id}`} title={t.artifactPage.postTitle}>
              <CommentIcon size={15} /> {t.artifactPage.post}
            </a>
          )}
          {editor && (
            <button className="icon-btn" onClick={() => setDeleting(true)} aria-label={t.artifactPage.deleteIt} title={t.common.delete}>
              <TrashIcon />
            </button>
          )}
        </div>
      </header>
      {error && <p className="banner err artifact-banner">{error}</p>}
      {failed.length > 0 && (
        <p className="banner info artifact-banner" role="status">
          <AlertIcon />
          <span>
            {failed.map(([name, s]) => (
              <span key={name} className="artifact-failed">
                {t.artifactPage.notFetched(<strong>{name}</strong>, s.error ?? '')}{' '}
                {s.fetched_at ? t.artifactPage.showsFrom(ago(s.fetched_at)) : t.artifactPage.hasNone}
              </span>
            ))}
          </span>
        </p>
      )}
      <div className="artifact-body">
        {a.url && <iframe key={a.url} ref={frame} className="artifact-frame" src={a.url} title={a.title} sandbox={frameSandbox} />}
        {details && (
          <ArtifactDetails
            artifact={a}
            agents={agents}
            onRestored={(next) => {
              setArtifact(next)
              setData(null)
            }}
          />
        )}
      </div>
      {deleting && (
        <ConfirmDelete
          name={t.artifactPage.deleteName(a.title)}
          what={t.artifactPage.deleteWhat}
          onClose={() => setDeleting(false)}
          onDelete={() => api.deleteArtifact(a.id).then(() => go('#/artifacts'))}
        />
      )}
    </div>
  )
}

/** How fresh the data shown is. */
function dataText(a: Artifact, data: ArtifactData | null, fetching: boolean) {
  if (a.sources.length === 0) return t.artifactPage.published(ago(a.updated_at))
  if (fetching && !data) return t.artifactPage.fetching
  if (!data?.refreshed_at) return t.artifactPage.noData
  return t.artifactPage.dataFrom(ago(data.refreshed_at), minutesText(a.refresh_minutes))
}

/** Where an artifact's data comes from, and its versions, the newest first, to go back to one. */
function ArtifactDetails({ artifact: a, agents, onRestored }: { artifact: Artifact; agents: Agent[] | null; onRestored: (a: Artifact) => void }) {
  const editor = can(useMe(), 'editor')
  const [busy, setBusy] = useState(0)
  const [error, setError] = useState('')
  const restore = (v: ArtifactVersion) => {
    setBusy(v.version)
    setError('')
    api.restoreArtifact(a.id, v.version).then(onRestored, (e) => setError(errorText(e))).finally(() => setBusy(0))
  }
  return (
    <aside className="artifact-details" aria-label={t.artifactPage.details}>
      {a.description && <p className="artifact-description">{a.description}</p>}
      <section>
        <h2 className="section-label">{t.artifactPage.itsData}</h2>
        {a.sources.length === 0 ? (
          <p className="muted small">{t.artifactPage.noSources}</p>
        ) : (
          <>
            <ul className="artifact-sources">
              {a.sources.map((s) => (
                <li key={s.name}>
                  <strong>{s.name}</strong>
                  <span className="muted small">{sourceText(s)}</span>
                </li>
              ))}
            </ul>
            <p className="muted small">{t.artifactPage.fetchedWhen(minutesText(a.refresh_minutes))}</p>
          </>
        )}
      </section>
      <section>
        <h2 className="section-label">{t.artifactPage.versions}</h2>
        {error && <p className="form-error">{error}</p>}
        <ol className="artifact-versions">
          {(a.versions ?? []).map((v) => {
            const by = v.agent_id ? agents?.find((x) => x.id === v.agent_id) : undefined
            return (
              <li key={v.version} className={v.version === a.version ? 'is-current' : ''}>
                <div className="artifact-version-head">
                  {by ? <AgentFace agent={by} size={22} /> : <PersonFace name={v.user_name || '?'} id={v.user_id} size={22} />}
                  <span>
                    <strong>{t.artifactPage.versionTitle(v.version)}</strong>
                    {v.version === a.version && <span className="muted"> · {t.artifactPage.shown}</span>}
                    <br />
                    <small className="muted">
                      {by ? by.name : v.agent_id ? t.common.agentWhoLeft : v.user_name || t.common.someone} · {ago(v.created_at)}
                    </small>
                  </span>
                </div>
                {v.note && <p className="small">{v.note}</p>}
                <div className="artifact-version-actions">
                  {v.post_id > 0 && (
                    <a className="link-btn small" href={`#/posts/${v.post_id}`}>
                      {t.artifactPage.itsPost}
                    </a>
                  )}
                  {v.version !== a.version && editor && (
                    <button className="link-btn small" onClick={() => restore(v)} disabled={busy > 0}>
                      {busy === v.version ? t.artifactPage.goingBack : t.artifactPage.goBack}
                    </button>
                  )}
                </div>
              </li>
            )
          })}
        </ol>
        <p className="muted small">{t.artifactPage.goBackAbout}</p>
      </section>
    </aside>
  )
}

/** Where a source's data comes from, in a line. */
function sourceText(s: Source) {
  switch (s.type) {
    case 'web':
      return s.url ?? t.artifactPage.webSource
    case 'tool':
      return t.artifactPage.toolSource(s.tool ?? '', s.integration ?? '')
    case 'file':
      return t.artifactPage.fileSource(s.path ?? '')
  }
}
