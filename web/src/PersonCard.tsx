import { createContext, useContext, useState, type FormEvent, type ReactNode } from 'react'
import { api, type Agent, type User } from './api'
import { cardAnchor, useCard } from './AgentCard'
import { PersonFace, toneOf } from './avatars'
import { usePeople } from './peopleContext'
import { QuestionLine } from './Questions'
import { roleName } from './roles'
import { CloseIcon } from './icons'
import { errorText } from './ui'

// A person's card, opened by clicking a person, wherever they show: their
// picture, name, title, role and what they say about themselves; the
// questions agents wait for their answer to; and, but for your own card, a
// box to say something to them, on Home, which no agent answers.

// PersonCardContext opens the card of person id, pointing at anchor (see
// Shell, in App.tsx, which shows it).
export const PersonCardContext = createContext<(id: number, anchor: DOMRect) => void>(() => {})

/**
 * PersonLink is a person, as id: what children show of them (their face,
 * their name), which opens their card when clicked.
 */
export function PersonLink({ id, children, className = '' }: { id: number; children: ReactNode; className?: string }) {
  const open = useContext(PersonCardContext)
  const person = usePeople().find((p) => p.id === id)
  if (!person) return <>{children}</>
  return (
    <button
      type="button"
      className={`person-link ${className}`}
      onClick={(e) => {
        e.stopPropagation()
        open(id, e.currentTarget.getBoundingClientRect())
      }}
      title={`${person.name}${person.title ? ` · ${person.title}` : ''}`}
      {...cardAnchor}
    >
      {children}
    </button>
  )
}

/** PersonCard is the card of person, for user, beside anchor. */
export function PersonCard({
  person,
  user,
  agents,
  anchor,
  onClose,
  onChanged,
}: {
  person: User
  user: User
  agents: Agent[]
  anchor: DOMRect
  onClose: () => void
  /** Something changed: a question answered, a message said. */
  onChanged: () => void
}) {
  const { ref, style, tail } = useCard(anchor, onClose)
  const [text, setText] = useState('')
  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null)
  const me = person.id === user.id
  const tone = toneOf({ id: `person-${person.id}` })
  // The questions agents wait for this person's answer to, the oldest first.
  const questions = agents
    .flatMap((a) => (a.questions ?? []).map((q) => ({ q, a })))
    .filter(({ q }) => q.to === person.id)
    .sort((x, y) => x.q.id - y.q.id)

  async function send(e?: FormEvent) {
    e?.preventDefault()
    if (!text.trim()) return
    setBusy(true)
    setNotice(null)
    try {
      await api.sendMessage(`@${person.name} ${text.trim()}`)
      setText('')
      setNotice({ ok: true, text: 'Said on Home.' })
      onChanged()
    } catch (err) {
      setNotice({ ok: false, text: errorText(err) })
    }
    setBusy(false)
  }

  return (
    <>
      <div ref={ref} className={`pcard person-card tone-${tone}`} style={style} role="dialog" aria-label={person.name}>
        <header className="pcard-head">
          <PersonFace person={person} size={52} />
          <div className="pcard-titles">
            <span className="pcard-name clamp-1">
              {person.name}
              {me && <span className="muted"> (you)</span>}
            </span>
            {person.title && <span className="muted small clamp-1">{person.title}</span>}
            <span className="badge">{roleName[person.role] ?? person.role}</span>
          </div>
          <button type="button" className="icon-btn pcard-close" onClick={onClose} aria-label="Close">
            <CloseIcon />
          </button>
        </header>
        {person.about && <p className="person-about">{person.about}</p>}
        {questions.length > 0 && (
          <div className="pcard-runs">
            <span className="pcard-section">{me ? 'Agents wait for your answer' : `Agents wait for ${person.name.split(' ')[0]}’s answer`}</span>
            {questions.map(({ q, a }) => (
              <QuestionLine key={q.id} q={q} run={a.asking?.find((r) => r.id === q.run_id)} agent={a} user={user} onDone={onChanged} />
            ))}
          </div>
        )}
        {!me && (
          <form className="pcard-task" onSubmit={send}>
            <textarea
              value={text}
              onChange={(e) => setText(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter' && !e.shiftKey) {
                  e.preventDefault()
                  send()
                }
              }}
              rows={1}
              placeholder={`Say something to ${person.name.split(' ')[0]}…`}
              aria-label={`A message to ${person.name}`}
            />
            <button className="primary small-btn" disabled={busy || !text.trim()}>
              {busy ? 'Sending…' : 'Send'}
            </button>
          </form>
        )}
        {notice && (
          <p className={`small pcard-notice ${notice.ok ? 'form-ok' : 'form-error'}`} role="status">
            {notice.text} {notice.ok && <a href="#/">Open Home</a>}
          </p>
        )}
        {!me && <p className="muted small person-card-foot">No agent answers what you say to people.</p>}
      </div>
      {tail && <span className={`pcard-tail is-${tail.side} tone-${tone}`} style={{ left: tail.x, top: tail.y }} aria-hidden="true" />}
    </>
  )
}
