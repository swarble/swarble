import { useLayoutEffect, useRef, useState, type MouseEvent, type ReactNode } from 'react'
import { fileURL, type Agent, type Handoff, type Run, type User } from './api'
import { go } from './App'
import { ArtifactChips } from './Artifacts'
import { AgentFace, PersonFace } from './avatars'
import { scheduleText } from './cron'
import { ago, clip, isActive, isImage, names, passedWord, plain, postState, postURL, skillLabel } from './format'
import { CalendarIcon, ClipIcon, CommentIcon, FileIcon, PlayIcon } from './icons'
import { Markdown } from './Markdown'
import { PersonLink } from './PersonCard'
import { openQuestions, QuestionLine } from './Questions'

// A post is a conversation with an agent: the task or skill run that started
// it, the agent's answer and the files it made, then the replies. When the
// agent gives a colleague a part of the task, the colleague's work goes on
// in the post too, as comments, and so does the agent's, once the work comes
// back. Home lists every agent's posts, and an agent's Activities tab those
// it took part in, with the same card: PostCard. A card only shows;
// replying, and all the rest, is on the post's page (see Post), which a
// click on the card opens.

/** Whether a click landed on something of its own to do: a link, a button, a field. */
const onControl = (e: MouseEvent) => !!(e.target as Element).closest('a, button, input, textarea, select, label, summary, img')

// PostCard is a post as a list shows it: the agent and when, who asked it
// what, its answer cut to a few lines, the files it made, its latest reply,
// and how many replies and files it has. A mark in its corner says it
// started on a schedule; one whose agent waits for an answer stands out,
// and says so; once agents passed its work between them, it says whom the
// work is with now. agents are every agent, of which agent started it. Its
// questions that wait for answers show in a line each, a short one to answer
// right there, for user (onChange reads the posts again).
export function PostCard({ agent, agents, run, user, onChange }: { agent: Agent; agents: Agent[]; run: Run; user?: User; onChange?: () => void }) {
  const replies = run.replies ?? []
  const last = replies.at(-1) ?? run
  const url = postURL(run)
  const files = [run, ...replies].reduce((n, r) => n + r.files.length + r.made.length, 0)
  const state = postState(run)
  const canReply = !!state.replyTo
  const asks = state.asks
  const open = (e: MouseEvent) => {
    if (!onControl(e) && !window.getSelection()?.toString()) go(url)
  }

  return (
    <article className={`card post post-card${asks ? ' is-asking' : ''}`} onClick={open}>
      <PostHead agent={agent} url={url} time={last.finished_at || last.started_at || last.created_at}>
        {state.passed && state.with.length > 0 && <WithChip ids={state.with} agents={agents} />}
        {asks && <AskChip />}
        {run.schedule_id > 0 && <ScheduleMark run={run} />}
      </PostHead>
      <Asked run={run} />
      <Answer agent={agent} run={run} />
      {user && openQuestions(run).length > 0 && (
        <div className="post-questions">
          {openQuestions(run).map((q) => (
            <QuestionLine key={q.id} q={q} agent={agentIn(agents, q.agent_id)} user={user} onDone={() => onChange?.()} />
          ))}
        </div>
      )}
      <Made run={run} />
      <ArtifactChips refs={[run, ...replies].flatMap((r) => r.artifacts ?? [])} />
      {replies.length > 0 && (
        <div className="post-comments">
          {replies.length > 1 && (
            <a className="post-earlier" href={url}>
              {replies.length === 2 ? 'See 1 earlier reply' : `See ${replies.length - 1} earlier replies`}
            </a>
          )}
          <ReplyPreview agents={agents} run={last} handoffs={run.handoffs} />
        </div>
      )}
      <footer className="post-stats">
        <span className="post-count" title="Replies">
          <CommentIcon size={15} /> {replies.length === 1 ? '1 reply' : `${replies.length} replies`}
        </span>
        {files > 0 && (
          <span className="post-count" title="Files given and made">
            <ClipIcon size={15} /> {files === 1 ? '1 file' : `${files} files`}
          </span>
        )}
        <a className={`post-action${asks ? ' post-answer' : ''}`} href={canReply ? `${url}/reply` : url}>
          {canReply ? (
            <>
              <CommentIcon size={15} /> {asks ? 'Answer' : 'Reply'}
            </>
          ) : (
            'Open'
          )}
        </a>
      </footer>
    </article>
  )
}

// PostHead is the top of a post: the agent, its title, and when, which
// links to the post's page. children go on its right.
export function PostHead({ agent, url, time, children }: { agent: Agent; url: string; time: number; children?: ReactNode }) {
  return (
    <header className="post-head">
      <a href={`#/agents/${agent.id}`} tabIndex={-1} aria-hidden="true">
        <AgentFace agent={agent} size={40} />
      </a>
      <span className="post-who">
        <a href={`#/agents/${agent.id}`} className="post-author">
          {agent.name}
        </a>
        <small className="muted">
          {agent.title ? `${agent.title} · ` : ''}
          <a href={url} className="post-time" title={new Date(time).toLocaleString()}>
            {ago(time)}
          </a>
        </small>
      </span>
      {children && <span className="post-head-end">{children}</span>}
    </header>
  )
}

/** The mark in a post's corner that says it started on its own, on a schedule; it says when that runs, and opens the agent's schedules. */
export function ScheduleMark({ run }: { run: Run }) {
  const when = run.schedule_cron ? scheduleText({ cron: run.schedule_cron, timezone: run.schedule_timezone ?? '' }) : ''
  const title = [`On a schedule${run.user_name ? ` ${run.user_name} set up` : ''}`, when].filter(Boolean).join(': ')
  return (
    <a className="schedule-mark" href={`#/agents/${run.agent_id}/schedules`} title={title} aria-label={title}>
      <CalendarIcon size={15} />
    </a>
  )
}

/** The chip that says whom a post's work is with now, once agents passed it between them: ids, of agents. */
export function WithChip({ ids, agents }: { ids: string[]; agents: Agent[] }) {
  const faces = ids.flatMap((id) => agents.filter((a) => a.id === id)).slice(0, 3)
  const who = names(ids, agents)
  return (
    <span className="with-chip" title={`The work is with ${who} now`}>
      <span className="with-faces" aria-hidden="true">
        {faces.map((a) => (
          <AgentFace key={a.id} agent={a} size={18} />
        ))}
      </span>
      With {who}
    </span>
  )
}

/** The chip that says a post's agent waits for an answer to what it asked. */
export function AskChip() {
  return (
    <span className="ask-chip">
      <span className="ask-mark" aria-hidden="true">
        ?
      </span>
      Waits for an answer
    </span>
  )
}

/**
 * Who asked the agent what: the task, or the skill they ran and what for;
 * on a schedule, who set it up (the mark in the post's corner says it ran
 * on one). full shows all of the task, and the files given with it; a card
 * cuts it, and counts them.
 */
export function Asked({ run, full = false }: { run: Run; full?: boolean }) {
  const cut = (text: string, n: number) => (full ? text : clip(text, n))
  const what = run.skill ? (
    <>
      ran{' '}
      <span className="chip skill-chip">
        <PlayIcon size={11} /> {skillLabel(run.skill)}
      </span>
      {run.prompt && <> for “{cut(run.prompt, 200)}”</>}
    </>
  ) : (
    <>“{cut(run.prompt, 280)}”</>
  )
  return (
    <div className="post-asked">
      <p>
        <PersonLink id={run.user_id}>
          <PersonFace name={run.user_name || '?'} id={run.user_id} size={20} />
          <strong>{run.user_name || 'Someone'}</strong>
        </PersonLink>{' '}
        {run.skill ? what : <>asked {what}</>}
        {!full && run.files.length > 0 && (
          <span className="muted"> · {run.files.length === 1 ? '1 file attached' : `${run.files.length} files attached`}</span>
        )}
      </p>
      {full && <FileChips paths={run.files} />}
    </div>
  )
}

/** Links to the company's files, as chips that download them. */
export function FileChips({ paths }: { paths: string[] }) {
  if (paths.length === 0) return null
  return (
    <div className="chips">
      {paths.map((f) => (
        <a key={f} className="chip" href={fileURL(f, true)} title={`Download ${f}`}>
          <FileIcon size={14} />
          <span className="clamp-1">{f.split('/').at(-1)}</span>
        </a>
      ))}
    </div>
  )
}

/**
 * What the agent made of a run: it is on it, its answer, or why it couldn't
 * finish. A card cuts the answer to a few lines, with See more; full shows
 * it all.
 */
export function Answer({ agent, run, full = false }: { agent: Agent; run: Run; full?: boolean }) {
  if (run.status === 'queued') return <Typing text={`${agent.name} will start on it soon`} />
  if (run.status === 'running') return <Typing text={`${agent.name} is working on it`} />
  if (run.status === 'failed')
    return (
      <p className="post-failed">
        {agent.name} couldn’t finish this. {full ? run.error : clip(run.error, 200)}
      </p>
    )
  if (run.status === 'stopped' && !run.result) return <p className="post-failed muted">Stopped before it was done.</p>
  const text = run.result || 'Done, with nothing to say.'
  if (full) {
    return (
      <div className="post-text">
        <Markdown text={text} files />
      </div>
    )
  }
  return <Clamped agent={agent} text={text} />
}

/** Shows an agent is on something, with dots that type. */
export function Typing({ text }: { text: string }) {
  return (
    <p className="post-typing" role="status">
      <span className="typing" aria-hidden="true">
        <i />
        <i />
        <i />
      </span>
      {text}
    </p>
  )
}

/** An answer, cut to a few lines with See more under it when it is longer; See more shows the rest, here. */
function Clamped({ agent, text }: { agent: Agent; text: string }) {
  const ref = useRef<HTMLDivElement>(null)
  const [long, setLong] = useState(false)
  const [all, setAll] = useState(false)
  useLayoutEffect(() => {
    const el = ref.current
    if (el && !all) setLong(el.scrollHeight > el.clientHeight + 4)
  }, [text, all])
  return (
    <>
      <div ref={ref} className={`post-text${all ? '' : ' is-clamped'}${long && !all ? ' is-cut' : ''}`}>
        <Markdown text={text} files />
      </div>
      {long && !all && (
        <button type="button" className="link-btn post-more" onClick={() => setAll(true)}>
          See more
        </button>
      )}
    </>
  )
}

// Made shows the files a run made: pictures as they are, the others as
// chips. Those its answer already shows or links to are left out.
export function Made({ run }: { run: Run }) {
  const made = (run.made ?? []).filter((p) => !linksTo(run.result, p))
  if (made.length === 0) return null
  const pictures = made.filter(isImage)
  const others = made.filter((p) => !isImage(p))
  return (
    <div className="post-made">
      {pictures.length > 0 && (
        <div className={`post-pictures n-${Math.min(pictures.length, 4)}`}>
          {pictures.slice(0, 4).map((p) => (
            <a key={p} href={fileURL(p)} target="_blank" rel="noreferrer" title={p}>
              <img src={fileURL(p)} alt={p.split('/').at(-1)} loading="lazy" />
            </a>
          ))}
        </div>
      )}
      {(others.length > 0 || pictures.length > 4) && (
        <div className="chips">
          {[...pictures.slice(4), ...others].map((p) => (
            <a key={p} className="chip" href={fileURL(p)} target="_blank" rel="noreferrer" title={`Open ${p}`}>
              <FileIcon size={14} />
              <span className="clamp-1">{p.split('/').at(-1)}</span>
            </a>
          ))}
        </div>
      )}
    </div>
  )
}

/** Whether Markdown text shows or links to file path, by its path in the company's files, or a path that ends with it. */
function linksTo(text: string, path: string) {
  const target = (p: string) => p.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  return new RegExp(`\\]\\(<?([^)\\s]*/)?(${target(path)}|${target(encodeURI(path))})>?(\\s[^)]*)?\\)`).test(text)
}

/**
 * The latest reply of a post, as a card shows it: what the person wrote,
 * or what an agent passed a colleague, or what came back of it; then the
 * agent's answer, a few lines of each. handoffs are what was passed in the
 * post.
 */
function ReplyPreview({ agents, run, handoffs }: { agents: Agent[]; run: Run; handoffs?: Handoff[] }) {
  const agent = agentIn(agents, run.agent_id)
  const giver = run.given_by ? agentIn(agents, run.given_by) : null
  return (
    <>
      {giver ? (
        <div className="comment">
          <AgentFace agent={giver} size={28} />
          <div className="comment-bubble">
            <strong>
              {giver.name} → {agent.name}
              {passedWord(run.given_as) && <span className="comment-kind">{passedWord(run.given_as)}</span>}
            </strong>
            <span className="clamp-3">{clip(run.prompt, 300)}</span>
          </div>
        </div>
      ) : run.back_from?.length ? (
        <BackNote agents={agents} run={run} handoffs={handoffs} />
      ) : (
        <div className="comment">
          <PersonLink id={run.user_id}>
            <PersonFace name={run.user_name || '?'} id={run.user_id} size={28} />
          </PersonLink>
          <div className="comment-bubble">
            <strong>{run.user_name || 'Someone'}</strong>
            <span className="clamp-3">{clip(run.prompt, 300)}</span>
          </div>
        </div>
      )}
      <div className="comment">
        <AgentFace agent={agent} size={28} />
        <div className="comment-bubble">
          <strong>{agent.name}</strong>
          {isActive(run) ? (
            <span className="post-typing">
              <span className="typing" aria-hidden="true">
                <i />
                <i />
                <i />
              </span>
              {run.status === 'queued' ? 'Will answer soon' : 'Writing…'}
            </span>
          ) : (
            <span className="clamp-3">{clip(plain(run.result || run.error || 'No answer.'), 400)}</span>
          )}
        </div>
      </div>
    </>
  )
}

/** The agent of id among agents, or one that stands in for it once it is gone. */
export function agentIn(agents: Agent[], id: string): Agent {
  return (
    agents.find((a) => a.id === id) ?? {
      id,
      name: id,
      title: '',
      runner: '',
      provider: '',
      model: '',
      tools: [],
      repositories: [],
      integrations: [],
      instructions: '',
      folder: '',
      workspace: '',
      skills: [],
      mcp_servers: [],
    }
  )
}

/**
 * The line that says what colleagues were passed came back to the agent of
 * run, which goes on with it: their work, or their answers to its
 * questions. handoffs are what was passed in the post.
 */
export function BackNote({ agents, run, handoffs }: { agents: Agent[]; run: Run; handoffs?: Handoff[] }) {
  const back = (handoffs ?? []).filter((h) => h.back_run === run.id)
  const answers = back.length > 0 && back.every((h) => h.kind === 'question')
  return (
    <p className="comment-back muted small">
      <span aria-hidden="true">↩</span> {names(run.back_from ?? [], agents)}’s {answers ? 'answer' : 'work'} went back to{' '}
      {agentIn(agents, run.agent_id).name}
    </p>
  )
}
