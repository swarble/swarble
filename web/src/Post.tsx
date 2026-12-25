import { useCallback, useEffect, useState } from 'react'
import { api, type Agent, type Handoff, type Info, type Run, type RunEvent, type User } from './api'
import { ArtifactChips } from './Artifacts'
import { AgentFace, PersonFace } from './avatars'
import { agentFacts, ago, isActive, names, passedAs, passedWord, POLL_MS, postState, postURL, skillLabel, statusLabel } from './format'
import { locale, t } from './i18n'
import { ChevronLeftIcon, PlayIcon } from './icons'
import { agentIn, Answer, AskChip, Asked, BackNote, FileChips, Made, PostHead, ScheduleMark, WithChip } from './PostCard'
import { PersonLink } from './PersonCard'
import { QuestionForm } from './Questions'
import { PromptForm } from './Runs'
import { WorkPath } from './WorkPath'

// Post is a post on a page of its own, as on social media: the task and the
// agent's answer, with the files it made and the steps it took; under it,
// each reply as a comment, with the agent's answer to it, and each part of
// the task the agent gave a colleague, with the colleague's answer; then a
// box to reply in, the only place to, which goes to the agent the work is
// with, and asks for the answer when it waits for one. Once agents passed
// the work between them, it shows how the work went (WorkPath), and a way
// to stop all of it while it goes on. Its details follow:
// who started each run, when, how long it took and what it cost. reply puts
// the cursor in the box.
export function Post({
  id,
  reply = false,
  agents,
  info,
  user,
  onChanged,
}: {
  id: number
  reply?: boolean
  agents: Agent[] | null
  info: Info | null
  user: User
  onChanged: () => void
}) {
  const [run, setRun] = useState<Run | null>(null)
  const [error, setError] = useState('')
  // The box to reply in gets the cursor once, if asked: not each time it comes back.
  const [focus, setFocus] = useState(reply)

  const load = useCallback(
    () =>
      api.feedPost(id).then(
        (r) => {
          setRun(r)
          setError('')
        },
        (e: Error) => setError(e.message),
      ),
    [id],
  )
  useEffect(() => {
    load()
  }, [load])

  // Opening a post reads what its agents said.
  const said = (run ? [run, ...(run.replies ?? [])] : []).map((r) => r.agent_id).filter((a, i, all) => all.indexOf(a) === i)
  useEffect(() => {
    const unread = said.filter((id) => agents?.find((a) => a.id === id)?.unread)
    if (unread.length > 0) Promise.all(unread.map((id) => api.markRead(id))).then(onChanged, () => {})
  }, [said.join(), !!agents]) // eslint-disable-line react-hooks/exhaustive-deps

  const replies = run?.replies ?? []
  const runs = run ? [run, ...replies] : []
  // Work goes on while a run does, or an agent waits for work it gave here
  // to come back, which starts a run of it.
  const active = runs.some(isActive) || !!agents?.some((a) => a.waiting?.some((h) => h.root_id === id))
  useEffect(() => {
    if (!active) return
    const timer = setInterval(load, POLL_MS)
    return () => clearInterval(timer)
  }, [active, load])

  const agent = run && agents?.find((a) => a.id === run.agent_id)
  const changed = () => {
    load()
    onChanged()
  }
  const state = run ? postState(run) : null
  // Shows the comment of run id, as a part of how the work went is clicked.
  const show = (runId: number) => {
    const el = document.getElementById(`run-${runId}`)
    if (!el) return
    el.scrollIntoView({ behavior: 'smooth', block: 'center' })
    el.classList.remove('is-shown')
    void el.getBoundingClientRect() // so that it flashes again
    el.classList.add('is-shown')
  }
  // The run a reply goes to, and its agent: the one the work is with.
  const to = state?.replyTo ?? null
  const target = to ? agentIn(agents ?? [], to.agent_id) : null
  const asks = !!state?.asks

  return (
    <div className="page page-narrow post-page">
      <a className="link-btn back-link" href="#/">
        <ChevronLeftIcon size={15} /> {t.post.home}
      </a>
      {error && <p className="form-error">{error}</p>}
      {run && !agent && agents && <p className="empty-note">{t.post.agentGone}</p>}
      {run && agent && (
        <>
          <article className={`card post post-full${asks ? ' is-asking' : ''}`}>
            <PostHead agent={agent} url={postURL(run)} time={run.created_at}>
              <RunStatus run={run} onChange={changed} />
              {state?.passed && state.with.length > 0 && <WithChip ids={state.with} agents={agents ?? []} />}
              {state?.passed && state.going && !isActive(run) && (
                <button className="ghost small-btn" title={t.post.stopAllTitle} onClick={() => api.stopPost(run.id).then(changed, changed)}>
                  {t.post.stopAll}
                </button>
              )}
              {asks && <AskChip />}
              {run.schedule_id > 0 && <ScheduleMark run={run} />}
            </PostHead>
            <Asked run={run} full />
            <Answer agent={agent} run={run} full />
            <Questions run={run} agent={agent} user={user} onDone={changed} />
            <Made run={run} />
            <ArtifactChips refs={run.artifacts} />
            <RunFoot agent={agent} run={run} retry={replies.length === 0} onChange={changed} />
            <WorkPath root={run} agents={agents ?? []} onShow={show} />

            <div className="post-stats">
              <span className="post-count">{t.post.replies(replies.length)}</span>
            </div>

            {replies.length > 0 && (
              <div className="post-thread">
                {replies.map((r) => (
                  <ReplyComments key={r.id} agents={agents ?? []} run={r} handoffs={run?.handoffs} user={user} onChange={changed} />
                ))}
              </div>
            )}

            {asks && to && target && (
              <p className="post-asks" role="status">
                <span className="ask-mark" aria-hidden="true">
                  ?
                </span>
                {to.user_id === user.id
                  ? t.post.waitsForYou(target.name)
                  : to.user_name
                    ? t.post.waitsFor(target.name, to.user_name)
                    : t.post.waitsForAnswer(target.name)}
              </p>
            )}
            {to && target ? (
              <PromptForm
                key={target.id}
                agent={target}
                reply
                face={<PersonFace person={user} size={32} />}
                placeholder={asks ? t.post.answerTo(target.name) : t.post.replyTo(target.name)}
                button={asks ? t.post.answer : t.common.reply}
                autoFocus={focus}
                onSend={(prompt, files) => {
                  setFocus(false)
                  return api.reply(to.id, prompt, files).then(changed)
                }}
              />
            ) : (
              state &&
              state.active.length > 0 && (
                <p className="muted small post-wait">{t.post.replyOnceDone(names(state.with, agents), state.with.length)}</p>
              )
            )}
          </article>

          <details className="card post-details">
            <summary>{t.post.details.title}</summary>
            <Details agent={agent} agents={agents ?? []} info={info} runs={runs} />
          </details>
        </>
      )}
    </div>
  )
}

// ReplyComments is a reply as comments: what the person wrote, what an
// agent passed a colleague (a part of the task, the whole task, or a
// question), or what came back of it; and under it, the answer of the
// run's agent, with the files it made and its steps. handoffs are what was
// passed in the post.
function ReplyComments({
  agents,
  run,
  handoffs,
  user,
  onChange,
}: {
  agents: Agent[]
  run: Run
  handoffs?: Handoff[]
  user: User
  onChange: () => void
}) {
  const agent = agentIn(agents, run.agent_id)
  const giver = run.given_by ? agentIn(agents, run.given_by) : null
  return (
    <div className={`comment-thread${giver ? ' comment-given' : ''}`} id={`run-${run.id}`}>
      {giver ? (
        <div className="comment">
          <AgentFace agent={giver} size={32} />
          <div className="comment-main">
            <div className="comment-bubble">
              <strong>
                {giver.name} → {agent.name}
                {passedWord(run.given_as) && <span className="comment-kind">{passedWord(run.given_as)}</span>}
              </strong>
              {run.skill && (
                <span className="chip skill-chip">
                  <PlayIcon size={11} /> {skillLabel(run.skill)}
                </span>
              )}
              <span className="comment-text">{run.prompt}</span>
            </div>
            <FileChips paths={run.files} />
            <div className="comment-meta">
              {passedAs(run.given_as, agent.name)} · {ago(run.created_at)}
            </div>
          </div>
        </div>
      ) : run.back_from?.length ? (
        <BackNote agents={agents} run={run} handoffs={handoffs} />
      ) : (
        <div className="comment">
          <PersonLink id={run.user_id}>
            <PersonFace name={run.user_name || '?'} id={run.user_id} size={32} />
          </PersonLink>
          <div className="comment-main">
            <div className="comment-bubble">
              <strong>{run.user_name || t.common.someone}</strong>
              <span className="comment-text">{run.prompt}</span>
            </div>
            <FileChips paths={run.files} />
            <div className="comment-meta">{ago(run.created_at)}</div>
          </div>
        </div>
      )}
      <div className="comment comment-answer">
        <AgentFace agent={agent} size={32} />
        <div className="comment-main">
          <div className="comment-bubble">
            <strong>{agent.name}</strong>
            <Answer agent={agent} run={run} full />
          </div>
          <Questions run={run} agent={agent} user={user} onDone={onChange} />
          <Made run={run} />
          <ArtifactChips refs={run.artifacts} />
          <RunFoot agent={agent} run={run} onChange={onChange} compact />
        </div>
      </div>
    </div>
  )
}

/** The questions run's answer asks, each a form to answer while it is open. */
function Questions({ run, agent, user, onDone }: { run: Run; agent: Agent; user: User; onDone: () => void }) {
  if (!run.questions?.length) return null
  return (
    <div className="post-questions">
      {run.questions.map((q) => (
        <QuestionForm key={q.id} q={q} agent={agent} user={user} onDone={onDone} />
      ))}
    </div>
  )
}

/** A run's status, while it isn't done, with a way to stop it while it goes. */
function RunStatus({ run, onChange }: { run: Run; onChange: () => void }) {
  if (run.status === 'done') return null
  return (
    <>
      <span className={`badge ${run.status}`}>{statusLabel[run.status]}</span>
      {isActive(run) && (
        <button className="ghost small-btn" onClick={() => api.stopRun(run.id).then(onChange, onChange)}>
          {t.post.stop}
        </button>
      )}
    </>
  )
}

// RunFoot is what goes under an answer: when, how long it took and what it
// cost; its steps, shown as they come while it runs, and on demand after;
// and, for a first run that failed, a way to run it again. compact is for
// an answer to a reply, which says its status there too.
function RunFoot({
  agent,
  run,
  retry = false,
  compact = false,
  onChange,
}: {
  agent: Agent
  run: Run
  retry?: boolean
  compact?: boolean
  onChange: () => void
}) {
  const [open, setOpen] = useState(false)
  const live = run.status === 'running'
  const facts = [
    compact && run.finished_at ? ago(run.finished_at) : '',
    run.started_at && run.finished_at ? t.post.took(Math.max(1, Math.round((run.finished_at - run.started_at) / 1000))) : '',
    run.cost_usd > 0 ? `$${run.cost_usd.toFixed(2)}` : '',
  ].filter(Boolean)
  return (
    <>
      <div className={compact ? 'comment-meta' : 'post-meta'}>
        {compact && <RunStatus run={run} onChange={onChange} />}
        {facts.length > 0 && <span>{facts.join(' · ')}</span>}
        {!live && run.started_at > 0 && (
          <button type="button" className="link-btn" onClick={() => setOpen(!open)} aria-expanded={open}>
            {open ? t.post.hideSteps : t.post.showSteps}
          </button>
        )}
        {retry && run.status === 'failed' && (
          <button
            className="ghost small-btn"
            onClick={() =>
              (run.skill ? api.runSkill(agent.id, run.skill, run.prompt) : api.startRun(agent.id, run.prompt, run.files)).then(onChange, onChange)
            }
          >
            {t.post.runAgain}
          </button>
        )}
      </div>
      {(live || open) && <Steps run={run} live={live} />}
    </>
  )
}

/** The steps a run took: what the agent said and the tools it used, but its answer, which shows above them. */
function Steps({ run, live }: { run: Run; live: boolean }) {
  const [events, setEvents] = useState<RunEvent[] | null>(null)
  useEffect(() => {
    let gone = false
    const load = () =>
      api.run(run.id).then(
        (r) => !gone && setEvents(r.events),
        () => {},
      )
    load()
    const timer = live ? setInterval(load, POLL_MS) : undefined
    return () => {
      gone = true
      clearInterval(timer)
    }
  }, [live, run.id])
  if (!events) return null
  const answer = run.result.trim()
  const steps = events.filter((e) => !(e.kind === 'text' && e.text.trim() === answer))
  if (steps.length === 0) return live ? null : <p className="muted small">{t.post.noSteps}</p>
  return (
    <ol className="steps-list">
      {steps.map((e) => (
        <li key={e.id} className={e.kind}>
          {e.kind === 'tool' ? <code>{e.text}</code> : e.text}
        </li>
      ))}
    </ol>
  )
}

/** Who started the post's runs, of which agent, when, what they cost, and the runner's session. */
function Details({ agent, agents, info, runs }: { agent: Agent; agents: Agent[]; info: Info | null; runs: Run[] }) {
  const run = runs[0]
  const cost = runs.reduce((n, r) => n + r.cost_usd, 0)
  const tokens = runs.reduce((n, r) => n + r.input_tokens, 0)
  // The session a reply to its agent continues: the latest of its runs'.
  const session = [...runs].reverse().find((r) => r.agent_id === agent.id && r.session_id)?.session_id
  const passed = runs.some((r) => r.agent_id !== agent.id)
  let replies = 0
  const kind = (r: Run, i: number) => {
    if (i === 0) return r.schedule_id ? t.post.details.scheduled : r.skill ? t.post.details.skill : t.post.details.task
    if (r.given_by) {
      const by = agentIn(agents, r.given_by).name
      return r.given_as === 'hand_over' ? t.post.details.handedOverBy(by) : r.given_as === 'question' ? t.post.details.askedBy(by) : t.post.details.givenBy(by)
    }
    if (r.back_from?.length) return t.post.details.workBack
    replies++
    return t.post.details.reply(replies)
  }
  return (
    <>
      <dl className="facts">
        <dt>{t.post.details.agent}</dt>
        <dd>{t.post.details.agentOn(<a href={`#/agents/${agent.id}`}>{agent.name}</a>, agentFacts(agent, info))}</dd>
        <dt>{run.schedule_id ? t.post.details.scheduleBy : t.post.details.startedBy}</dt>
        <dd>{run.user_name || (run.user_id ? t.post.details.someoneWhoLeft : '—')}</dd>
        <dt>{t.post.details.started}</dt>
        <dd>{new Date(run.created_at).toLocaleString(locale())}</dd>
        <dt>{t.post.details.runs}</dt>
        <dd>
          {runs.length === 1
            ? t.post.details.oneRun
            : passed
              ? t.post.details.runsOfAgents(runs.length, new Set(runs.map((r) => r.agent_id)).size)
              : t.post.details.runsTaskAndReplies(runs.length)}
        </dd>
        {cost > 0 && (
          <>
            <dt>{t.post.details.cost}</dt>
            <dd>{t.post.details.costAbout(`$${cost.toFixed(2)}`)}</dd>
          </>
        )}
        {tokens > 0 && (
          <>
            <dt>{t.post.details.read}</dt>
            <dd>{t.post.details.tokensRead(tokenText(tokens))}</dd>
          </>
        )}
      </dl>
      <table className="table runs-table">
        <thead>
          <tr>
            <th scope="col">{t.post.details.run}</th>
            {passed && <th scope="col">{t.post.details.agent}</th>}
            <th scope="col">{t.post.details.status}</th>
            <th scope="col">{t.post.details.by}</th>
            <th scope="col">{t.post.details.started}</th>
            <th scope="col">{t.post.details.took}</th>
            <th scope="col">{t.post.details.cost}</th>
            {tokens > 0 && (
              <th scope="col" title={t.post.details.contextTitle}>
                {t.post.details.context}
              </th>
            )}
          </tr>
        </thead>
        <tbody>
          {runs.map((r, i) => (
            <tr key={r.id}>
              <th scope="row">{kind(r, i)}</th>
              {passed && <td>{agentIn(agents, r.agent_id).name}</td>}
              <td>
                <span className={`badge ${r.status}`}>{statusLabel[r.status]}</span>
              </td>
              <td>{r.user_name || '—'}</td>
              <td>{r.started_at ? ago(r.started_at) : '—'}</td>
              <td>{r.started_at && r.finished_at ? t.post.details.seconds(Math.max(1, Math.round((r.finished_at - r.started_at) / 1000))) : '—'}</td>
              <td>{r.cost_usd > 0 ? `$${r.cost_usd.toFixed(3)}` : '—'}</td>
              {tokens > 0 && <td>{r.context_tokens > 0 ? tokenText(r.context_tokens) : '—'}</td>}
            </tr>
          ))}
        </tbody>
      </table>
      {session && (
        <p className="muted small">
          {passed ? t.post.details.agentSession(agent.name, <code>{session}</code>) : t.post.details.runnerSession(<code>{session}</code>)}
        </p>
      )}
    </>
  )
}

/** A number of tokens as people read it: "11.0K". */
function tokenText(n: number) {
  if (n < 1000) return String(n)
  if (n < 1_000_000) return `${(n / 1000).toFixed(1)}K`
  return `${(n / 1_000_000).toFixed(2)}M`
}
