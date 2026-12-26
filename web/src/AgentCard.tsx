import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type FormEvent } from 'react'
import { api, type Agent, type Run, type Skill, type User } from './api'
import { AgentFace, toneOf } from './avatars'
import { ago, clip, isActive, plain, postURL, queueText, skillLabel, teamOf, waits, waitsFor, type Issue } from './format'
import { t } from './i18n'
import { AlertIcon, ChevronRightIcon, ClockIcon, CloseIcon, PlayIcon } from './icons'
import type { Presence } from './office/Office'
import { QuestionLine } from './Questions'
import { can } from './roles'
import { errorText } from './ui'

// The agent card: what an agent is up to, and what people do with it most,
// opened by clicking it in the office.

/** Which side of what it is about a card is on, which its tail points from. */
type Side = 'above' | 'below' | 'right' | 'left'

/** A card's tail: the side of what it is about the card is on, and where on the card's edge it is, in the window. */
interface Tail {
  side: Side
  x: number
  y: number
}

/** The space between a card and what it is about, which its tail spans. */
const gap = 12

/**
 * Marks what opens a card: a press on it doesn't close the card first, so
 * a second click on the same agent closes its card, and a click on another
 * opens that one's.
 */
export const cardAnchor = { 'data-card-anchor': '' }

/**
 * Where a card goes, like a speech bubble: beside what it is about, or over
 * or under it, whichever fits first; and its tail, pointing at its middle,
 * when that is along the card, clear of its rounded corners.
 */
function place(anchor: DOMRect, w: number, h: number): { style: CSSProperties; tail?: Tail } {
  const m = 10
  const vw = window.innerWidth
  const vh = window.innerHeight
  const clampTop = (t: number) => Math.min(Math.max(m, t), vh - h - m)
  const clampLeft = (l: number) => Math.min(Math.max(m, l), vw - w - m)
  const cx = anchor.left + anchor.width / 2
  const cy = anchor.bottom - Math.min(anchor.height / 2, 24)
  const clear = (at: number, from: number, size: number) => at >= from + 20 && at <= from + size - 20
  const over = (side: 'above' | 'below', top: number) => {
    const left = clampLeft(cx - w / 2)
    return { style: { left, top }, tail: clear(cx, left, w) ? { side, x: cx, y: side === 'above' ? top + h : top } : undefined }
  }
  const beside = (side: 'right' | 'left', left: number) => {
    const top = clampTop(cy - 60)
    return { style: { left, top }, tail: clear(cy, top, h) ? { side, x: side === 'right' ? left : left + w, y: cy } : undefined }
  }
  const fits: Record<Side, () => { style: CSSProperties; tail?: Tail } | null> = {
    right: () => (vw < 640 || anchor.right + gap + w > vw - m ? null : beside('right', anchor.right + gap)),
    left: () => (vw < 640 || anchor.left - gap - w < m ? null : beside('left', anchor.left - gap - w)),
    above: () => (anchor.top - gap - h < m ? null : over('above', anchor.top - gap - h)),
    below: () => (anchor.bottom + gap + h > vh - m ? null : over('below', anchor.bottom + gap)),
  }
  for (const side of ['right', 'left', 'above', 'below'] as Side[]) {
    const placed = fits[side]()
    if (placed) return placed
  }
  return { style: { left: clampLeft(cx - w / 2), top: clampTop(anchor.bottom + gap) } }
}

/**
 * Places a card next to anchor, again whenever its size changes, and closes
 * it (onClose) on a press outside it (but on what opens cards), Escape, a
 * turn of the wheel outside it (which zooms the office), or a resize of the
 * window. The card's element takes ref and style.
 */
export function useCard(anchor: DOMRect, onClose: () => void) {
  const ref = useRef<HTMLDivElement>(null)
  const [placed, setPlaced] = useState<{ style: CSSProperties; tail?: Tail }>({ style: { left: -9999, top: 0, visibility: 'hidden' } })
  const close = useRef(onClose)
  close.current = onClose

  useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    const fit = () => setPlaced(place(anchor, el.offsetWidth, el.offsetHeight))
    fit()
    const sized = new ResizeObserver(fit)
    sized.observe(el)
    return () => sized.disconnect()
  }, [anchor])

  useEffect(() => {
    const outside = (e: Event) => {
      const t = e.target as Element
      if (!ref.current?.contains(t) && !t.closest?.('[data-card-anchor]')) close.current()
    }
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && close.current()
    const onResize = () => close.current()
    document.addEventListener('pointerdown', outside)
    document.addEventListener('wheel', outside, { passive: true })
    document.addEventListener('keydown', onKey)
    window.addEventListener('resize', onResize)
    return () => {
      document.removeEventListener('pointerdown', outside)
      document.removeEventListener('wheel', outside)
      document.removeEventListener('keydown', onKey)
      window.removeEventListener('resize', onResize)
    }
  }, [])
  return { ref, style: placed.style, tail: placed.tail }
}

/** What the card's pill says of how an agent is doing. */
function statusOf(pr: Presence): { tone: string; label: string } | null {
  if (pr.blocked) return { tone: 'blocked', label: pr.issues[0]?.label ?? t.agentCard.status.needsSetup }
  if (pr.asleep) return { tone: 'idle', label: t.agentCard.status.dozing }
  if (pr.status === 'working') return { tone: 'working', label: t.agentCard.status.working }
  if (pr.status === 'queued') return { tone: 'queued', label: t.agentCard.status.queued }
  if (pr.status === 'failed') return { tone: 'failed', label: t.agentCard.status.failed }
  return null
}

/**
 * The card of an agent, opened by clicking it in the office: who it is and
 * how it is doing; the question it waits for an answer to, which opens its
 * post to answer it; the colleagues it gave work and waits for, which opens
 * the post; what it works on, with a way to stop it, or else its
 * last answer, which opens its post; a button for each of its skills
 * (one that needs something asks for it first, right there); a box to give
 * it a task; and the way to its page, where everything else is.
 */
export function AgentCard({
  agent: a,
  agents,
  presence: pr,
  user,
  anchor,
  onClose,
  onChanged,
}: {
  agent: Agent
  /** Every agent, to name the colleagues it waits for. */
  agents: Agent[]
  presence: Presence
  user: User
  /** Where the agent's head and name tag are, in the window, which the card points at. */
  anchor: DOMRect
  onClose: () => void
  /** A task started or stopped: the agents are read again. */
  onChanged: () => void
}) {
  const { ref, style, tail } = useCard(anchor, onClose)
  const [skills, setSkills] = useState<Skill[] | null>(null)
  // The skill whose "what for" box is open, and what is typed in it.
  const [asking, setAsking] = useState('')
  const [input, setInput] = useState('')
  const [task, setTask] = useState('')
  // What is being started or stopped: a skill's name, 'task' or 'stop'.
  const [busy, setBusy] = useState('')
  const [notice, setNotice] = useState<{ ok: boolean; text: string; post?: string } | null>(null)

  useEffect(() => {
    api.skills(a.id).then(setSkills, () => setSkills([]))
  }, [a.id, a.skills.join()])

  const last = pr.status === 'working' && a.running ? a.running : a.last_run
  const working = !!last && isActive(last)
  // What it works on, or waits to: the skill, and what for, or the task.
  const doing = last ? (last.skill ? `${skillLabel(last.skill)}${last.prompt ? `: ${last.prompt}` : ''}` : last.prompt) : ''
  const editor = can(user, 'editor')
  const admin = can(user, 'admin')
  const queue = queueText(pr)
  // The newest question it waits for an answer to; its last answer is that question, often.
  const question = pr.asking[0]
  const status = statusOf(pr)
  const blocked = pr.blocked !== '' || pr.asleep !== ''

  async function start(what: string, run: () => Promise<Run>, said: string) {
    setBusy(what)
    setNotice(null)
    try {
      const r = await run()
      setNotice({ ok: true, text: said, post: postURL(r) })
      setAsking('')
      setInput('')
      if (what === 'task') setTask('')
      onChanged()
    } catch (err) {
      setNotice({ ok: false, text: errorText(err) })
    }
    setBusy('')
  }

  function runSkill(sk: Skill, forWhat = '') {
    start(sk.name, () => api.runSkill(a.id, sk.name, forWhat), t.agentCard.skillStarted(skillLabel(sk.name)))
  }

  function sendTask(e?: FormEvent) {
    e?.preventDefault()
    if (task.trim()) start('task', () => api.startRun(a.id, task), t.agentCard.hasIt(a.name))
  }

  async function stop() {
    if (!last) return
    setBusy('stop')
    await api.stopRun(last.id).catch(() => {})
    setBusy('')
    onChanged()
  }

  return (
    <>
      <div ref={ref} className={`pcard tone-${toneOf(a)}`} style={style} role="dialog" aria-label={a.name}>
        <header className="pcard-head">
          <AgentFace
            agent={a}
            size={52}
            live
            mood={pr.asleep ? 'asleep' : pr.blocked || pr.status === 'failed' ? 'worried' : working ? 'focused' : undefined}
          />
          <div className="pcard-titles">
            <span className="pcard-name clamp-1">{a.name}</span>
            {a.title && <span className="muted small clamp-1">{a.title}</span>}
            {teamOf(a, agents) && <span className="muted small clamp-1">{teamOf(a, agents)}</span>}
            {status && (
              <span className={`status-pill status-${status.tone}`}>
                <i aria-hidden="true" />
                {status.label}
              </span>
            )}
          </div>
          <button type="button" className="icon-btn pcard-close" onClick={onClose} aria-label={t.common.close}>
            <CloseIcon />
          </button>
        </header>

        {pr.asleep && (
          <p className="pcard-alert is-asleep">
            <span>
              {pr.asleep}{' '}
              {admin
                ? t.agentCard.dozesUntilLink(a.name, <a href="#/settings/ai">{t.agentCard.turnedOnAgain}</a>)
                : t.agentCard.dozesUntilAdmin(a.name)}
            </span>
          </p>
        )}

        {pr.issues.map((issue) => (
          <p key={issue.label} className={`pcard-alert${issue.level === 'partial' ? ' is-partial' : ''}`}>
            <AlertIcon size={15} />
            <span>
              {issue.text} <IssueFix issue={issue} admin={admin} />
            </span>
          </p>
        ))}

        {(a.questions ?? []).length > 0 ? (
          <div className="pcard-questions">
            {(a.questions ?? []).map((q) => (
              <QuestionLine key={q.id} q={q} run={a.asking?.find((r) => r.id === q.run_id)} agent={a} user={user} onDone={onChanged} />
            ))}
          </div>
        ) : (
          question && (
            <a className="pcard-last pcard-question" href={`${postURL(question)}/reply`}>
              <span className="pcard-last-head">
                <span className="pcard-question-head">
                  <span className="ask-mark" aria-hidden="true">
                    ?
                  </span>
                  {waits(pr.asking.length)}
                </span>
                <time>{ago(question.finished_at || question.created_at)}</time>
              </span>
              <span className="pcard-last-text">{clip(plain(question.result), 240)}</span>
              <span className="pcard-last-more">
                {t.agentCard.answerIt} <ChevronRightIcon size={13} />
              </span>
            </a>
          )
        )}

        {pr.waiting.length > 0 && !question && (
          <a className="pcard-last pcard-waiting" href={`#/posts/${pr.waiting.at(-1)!.root_id}`}>
            <span className="pcard-last-head">
              <span className="pcard-question-head">
                <ClockIcon size={14} />
                {waitsFor(pr.waiting, agents)}
              </span>
              <time>{ago(pr.waiting.at(-1)!.created_at)}</time>
            </span>
            <span className="pcard-last-text">{clip(pr.waiting.at(-1)!.task, 240)}</span>
            <span className="pcard-last-more">
              {t.agentCard.openThePost} <ChevronRightIcon size={13} />
            </span>
          </a>
        )}

        {working && last ? (
          <div className="pcard-doing" role="status">
            <span className="typing" aria-hidden="true">
              <i />
              <i />
              <i />
            </span>
            <a className="pcard-doing-text clamp-2" href={postURL(last)} title={t.agentCard.openItsPost}>
              {last.status === 'queued' ? t.agentCard.waitingToStart(doing) : doing}
            </a>
            <button type="button" className="link-btn small" onClick={stop} disabled={busy === 'stop'}>
              {t.agentCard.stop}
            </button>
            {queue.long && <span className={`small pcard-queue${queue.stuck ? ' is-stuck' : ''}`}>{queue.long}</span>}
          </div>
        ) : (
          last &&
          last.id !== question?.id && (
            <a className="pcard-last" href={postURL(last)}>
              <span className="pcard-last-head">
                <span>{last.status === 'failed' ? t.agentCard.lastFailed : last.status === 'stopped' ? t.agentCard.lastStopped : t.agentCard.lastAnswer}</span>
                <time>{ago(last.finished_at || last.created_at)}</time>
              </span>
              <span className="pcard-last-text">{clip(plain(last.result || last.error || last.prompt), 240) || t.agentCard.noAnswer}</span>
              <span className="pcard-last-more">
                {t.agentCard.openThePost} <ChevronRightIcon size={13} />
              </span>
            </a>
          )
        )}

        {editor && skills && skills.length > 0 && (
          <div className="pcard-runs">
            <span className="pcard-section">{t.agentCard.skills}</span>
            {skills.map((sk) => (
              <div key={sk.name} className="pcard-action">
                <button
                  type="button"
                  className="pcard-run"
                  disabled={blocked || busy !== ''}
                  onClick={() => (sk.input ? setAsking(asking === sk.name ? '' : sk.name) : runSkill(sk))}
                  title={sk.description}
                  aria-expanded={sk.input ? asking === sk.name : undefined}
                >
                  <PlayIcon size={12} />
                  <span className="clamp-1">{skillLabel(sk.name)}</span>
                  <span className="pcard-run-go">{busy === sk.name ? t.agentCard.starting : sk.input ? t.agentCard.runFor : t.common.run}</span>
                </button>
                {asking === sk.name && (
                  <form
                    className="pcard-run-for"
                    onSubmit={(e) => {
                      e.preventDefault()
                      if (input.trim()) runSkill(sk, input.trim())
                    }}
                  >
                    <input
                      value={input}
                      onChange={(e) => setInput(e.target.value)}
                      placeholder={sk.input.charAt(0).toUpperCase() + sk.input.slice(1)}
                      aria-label={t.agentCard.whatFor(skillLabel(sk.name), sk.input)}
                      autoFocus
                      onKeyDown={(e) => {
                        if (e.key === 'Escape') {
                          e.stopPropagation()
                          setAsking('')
                        }
                      }}
                    />
                    <button className="primary small-btn" disabled={busy !== '' || !input.trim()}>
                      {t.common.run}
                    </button>
                  </form>
                )}
              </div>
            ))}
          </div>
        )}

        <form className="pcard-task" onSubmit={sendTask}>
          <textarea
            value={task}
            onChange={(e) => setTask(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !e.shiftKey) {
                e.preventDefault()
                sendTask()
              }
            }}
            rows={1}
            placeholder={blocked ? t.agentCard.cantWork(a.name) : t.agentCard.giveTask(a.name)}
            aria-label={t.agentCard.taskFor(a.name)}
            disabled={blocked}
            autoFocus={!blocked}
          />
          <button className="primary small-btn" disabled={blocked || busy !== '' || !task.trim()}>
            {busy === 'task' ? t.common.sending : t.common.send}
          </button>
        </form>

        {notice && (
          <p className={`small pcard-notice ${notice.ok ? 'form-ok' : 'form-error'}`} role="status">
            {notice.text} {notice.post && <a href={notice.post}>{t.agentCard.followPost}</a>}
          </p>
        )}

        <a className="pcard-open" href={`#/agents/${a.id}`}>
          <span>
            <strong>{t.agentCard.openPage(a.name)}</strong>
            <span className="muted small">{t.agentCard.pageAbout}</span>
          </span>
          <ChevronRightIcon size={16} />
        </a>
      </div>
      {/* i18n-ignore: class names */}
      {tail && <span className={`pcard-tail is-${tail.side} tone-${toneOf(a)}`} style={{ left: tail.x, top: tail.y }} aria-hidden="true" />}
    </>
  )
}

// IssueFix is how to fix issue, as links for an admin: its fix, and its
// other fix if it has one. Other people are told an admin can fix it.
export function IssueFix({ issue, admin }: { issue: Issue; admin: boolean }) {
  if (!admin) return <>{t.agentCard.adminCanFix}</>
  const fix = <a href={issue.fix}>{issue.fixLabel}</a>
  return issue.other ? t.agentCard.fixOr(fix, <a href={issue.other.href}>{issue.other.label}</a>) : fix
}
