import { useState, type FormEvent } from 'react'
import { api, type Agent, type FieldAnswer, type Question, type Run, type User } from './api'
import { ago, clip, plain } from './format'
import { t } from './i18n'
import { Markdown } from './Markdown'
import { errorText } from './ui'

// What agents ask the people, as forms (see Question): on a post's page,
// the whole form to answer; on a card, Home's Needs you and an agent's card,
// one line, with the choices as buttons when the question is a short one.
// Cancelling one stops what it was about.

// isShort says whether q is answered with a click: one choice among a few,
// with nothing to write in.
export const isShort = (q: Question) =>
  q.fields.length === 1 && q.fields[0].kind === 'single' && !q.fields[0].other && !q.fields[0].optional && (q.fields[0].options?.length ?? 0) <= 4

// openQuestions are the questions of post root that wait for their
// answers, the oldest first.
export const openQuestions = (root: Run) => [root, ...(root.replies ?? [])].flatMap((r) => r.questions ?? []).filter((q) => q.status === 'open')

// questionFor says whom q asks, for user: everyone, you (user) or someone
// else, and that one's name, as t.questions.asks takes them.
export const questionFor = (q: Question, user: User) =>
  ({ to: q.to === 0 ? 'everyone' : q.to === user.id ? 'you' : 'someone', name: q.to_name || t.questions.someone }) as const

// questionTitle is what q asks, in a line: its title, or the reply that asks it.
export const questionTitle = (q: Question, run?: Run) => q.title || clip(plain(run?.result ?? ''), 140) || t.questions.aQuestion

/** RefChip is the issue a question is about: a link if it is one. */
export function RefChip({ value }: { value: string }) {
  if (!value) return null
  if (/^https?:\/\//.test(value)) {
    let label = value
    try {
      const u = new URL(value)
      label = (u.hostname + u.pathname).replace(/\/$/, '')
    } catch {
      // not an address after all
    }
    return (
      <a className="chip ref-chip" href={value} target="_blank" rel="noreferrer" title={value}>
        {clip(label, 40)} ↗
      </a>
    )
  }
  return <span className="chip ref-chip">{value}</span>
}

/** cancel asks whoever clicked whether to cancel q, and does. */
async function cancel(q: Question, agent: Agent | undefined, onDone: () => void, onError: (s: string) => void) {
  if (!confirm(t.questions.confirmCancel(agent?.name))) return
  try {
    await api.cancelQuestion(q.id)
    onDone()
  } catch (err) {
    onError(errorText(err))
  }
}

/**
 * QuickAnswer is a short question's choices as buttons, the one the agent
 * would pick marked, which answer it with a click; and Cancel.
 */
export function QuickAnswer({ q, agent, onDone }: { q: Question; agent?: Agent; onDone: () => void }) {
  const [busy, setBusy] = useState('')
  const [error, setError] = useState('')
  async function pick(label: string) {
    setBusy(label)
    setError('')
    try {
      await api.answerQuestion(q.id, [{ choices: [label], other: '', text: '' }])
      onDone()
    } catch (err) {
      setError(errorText(err))
    }
    setBusy('')
  }
  return (
    <div className="quick-answer">
      {q.fields[0].options?.map((o) => (
        <button
          key={o.label}
          type="button"
          className={o.recommended ? 'primary small-btn' : 'ghost small-btn'}
          disabled={busy !== ''}
          title={[o.detail, o.recommended ? t.questions.wouldPick(agent?.name) : ''].filter(Boolean).join('. ')}
          onClick={() => pick(o.label)}
        >
          {busy === o.label ? t.common.sending : o.label}
          {o.recommended && <span className="suggested">{t.questions.suggested}</span>}
        </button>
      ))}
      <button type="button" className="link-btn small" disabled={busy !== ''} onClick={() => cancel(q, agent, onDone, setError)}>
        {t.common.cancel}
      </button>
      {error && <span className="form-error small">{error}</span>}
    </div>
  )
}

/**
 * QuestionLine is a question in a line or two, as cards and Needs you show
 * it: whom it asks, what about, and the question; a short one is answered
 * right there, any other opens its post to answer.
 */
export function QuestionLine({ q, run, agent, user, onDone }: { q: Question; run?: Run; agent?: Agent; user: User; onDone: () => void }) {
  const whom = questionFor(q, user)
  return (
    <div className="question-line">
      <div className="question-line-head">
        <span className="ask-mark" aria-hidden="true">
          ?
        </span>
        <span className="question-line-who">
          {t.questions.asks(agent?.name, whom.to, whom.name)}
        </span>
        <RefChip value={q.ref} />
        <time className="muted small">{ago(q.created_at)}</time>
      </div>
      <a className="question-line-title" href={`#/posts/${q.root_id}/reply`}>
        {questionTitle(q, run)}
      </a>
      {isShort(q) ? (
        <QuickAnswer q={q} agent={agent} onDone={onDone} />
      ) : (
        <div className="quick-answer">
          <a className="primary small-btn" href={`#/posts/${q.root_id}/reply`}>
            {t.questions.answer}
          </a>
        </div>
      )}
    </div>
  )
}

/**
 * QuestionForm is a question on its post's page: whom it asks, what it is
 * about, and its fields to fill in, the choice the agent would pick marked
 * Suggested, with a note to add; Send answer gives it to the agent, and
 * Cancel the task stops what it was about. A question answered in words has
 * a box for them. Once answered or cancelled, it says so, and how.
 */
export function QuestionForm({ q, agent, user, onDone }: { q: Question; agent?: Agent; user: User; onDone: () => void }) {
  const [answers, setAnswers] = useState<FieldAnswer[]>(() => q.fields.map(() => ({ choices: [], other: '', text: '' })))
  const [note, setNote] = useState('')
  const [noting, setNoting] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  if (q.status !== 'open') {
    return (
      <div className={`question-form is-${q.status}`}>
        <div className="question-form-head">
          <span className="ask-mark" aria-hidden="true">
            ?
          </span>
          <strong>{q.title || t.questions.question}</strong>
          <RefChip value={q.ref} />
        </div>
        <p className="muted small">
          {q.status === 'answered'
            ? t.questions.answered(q.by_name || t.common.someone, ago(q.answered_at))
            : t.questions.cancelled(q.by_name || t.common.someone, ago(q.answered_at))}
        </p>
      </div>
    )
  }

  const set = (i: number, change: Partial<FieldAnswer>) => setAnswers((all) => all.map((a, j) => (j === i ? { ...a, ...change } : a)))
  async function send(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await api.answerQuestion(q.id, answers, note)
      onDone()
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }
  const words = q.fields.length === 0
  const whom = questionFor(q, user)

  return (
    <form className="question-form" onSubmit={send}>
      <div className="question-form-head">
        <span className="ask-mark" aria-hidden="true">
          ?
        </span>
        <span className="muted small">{t.questions.questionFor(whom.to, whom.name)}</span>
        <RefChip value={q.ref} />
      </div>
      {q.title && <h3 className="question-form-title">{q.title}</h3>}
      {q.about && (
        <div className="question-form-about">
          <Markdown text={q.about} />
        </div>
      )}
      {q.fields.map((f, i) => (
        <fieldset key={i} className="question-field">
          {f.label && (
            <legend>
              {f.label}
              {f.optional && <span className="muted small"> ({t.common.optional})</span>}
            </legend>
          )}
          {f.kind === 'text' ? (
            <textarea
              rows={2}
              value={answers[i].text}
              onChange={(e) => set(i, { text: e.target.value })}
              aria-label={f.label || q.title || t.questions.yourAnswer}
            />
          ) : (
            <>
              {f.options?.map((o) => {
                const picked = answers[i].choices.includes(o.label)
                return (
                  <label key={o.label} className={`question-option${picked ? ' is-picked' : ''}`}>
                    <input
                      type={f.kind === 'single' ? 'radio' : 'checkbox'}
                      name={`q${q.id}-${i}`}
                      checked={picked}
                      onChange={() =>
                        set(i, {
                          choices:
                            f.kind === 'single'
                              ? [o.label]
                              : picked
                                ? answers[i].choices.filter((c) => c !== o.label)
                                : [...answers[i].choices, o.label],
                          other: f.kind === 'single' ? '' : answers[i].other,
                        })
                      }
                    />
                    <span>
                      <strong>{o.label}</strong>
                      {o.recommended && <span className="suggested">{t.questions.suggested}</span>}
                      {o.detail && <small className="muted">{o.detail}</small>}
                    </span>
                  </label>
                )
              })}
              {f.other && (
                <input
                  className="question-other"
                  value={answers[i].other}
                  placeholder={t.questions.somethingElse}
                  aria-label={t.questions.anotherAnswer}
                  onChange={(e) => set(i, { other: e.target.value, choices: f.kind === 'single' && e.target.value ? [] : answers[i].choices })}
                />
              )}
            </>
          )}
        </fieldset>
      ))}
      {words || noting ? (
        <label className="field">
          <span className={words ? 'visually-hidden' : undefined}>{words ? t.questions.yourAnswer : t.questions.aNote}</span>
          <textarea
            rows={words ? 3 : 2}
            value={note}
            onChange={(e) => setNote(e.target.value)}
            placeholder={words ? t.questions.answerAgent(agent?.name) : t.questions.noteHelp}
            autoFocus={noting}
          />
        </label>
      ) : (
        <button type="button" className="link-btn small" onClick={() => setNoting(true)}>
          {t.questions.addNote}
        </button>
      )}
      {error && <p className="form-error">{error}</p>}
      <div className="form-actions">
        <button type="button" className="ghost" disabled={busy} onClick={() => cancel(q, agent, onDone, setError)}>
          {t.questions.cancelTask}
        </button>
        <button className="primary" disabled={busy || (words && !note.trim())}>
          {busy ? t.common.sending : t.questions.sendAnswer}
        </button>
      </div>
    </form>
  )
}
