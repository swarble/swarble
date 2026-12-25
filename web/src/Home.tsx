import { useCallback, useEffect, useState } from 'react'
import { api, roleAtLeast, type Agent, type Info, type Message, type Run, type User } from './api'
import { PersonFace } from './avatars'
import { ago, isActive, POLL_MS } from './format'
import { locale, t } from './i18n'
import { Markdown } from './Markdown'
import { usePeople } from './peopleContext'
import { PersonLink } from './PersonCard'
import { FileChips, PostCard } from './PostCard'
import { QuestionLine } from './Questions'
import { Composer } from './Runs'
import { PageHead } from './ui'

// How often Home asks for news while nothing runs.
const HOME_POLL_MS = 5000

// How many of what waits on the person Needs you shows before "and N more".
const NEEDS_SHOWN = 3

// activity is when something happened last in post r: its newest run.
const activity = (r: Run) => Math.max(r.created_at, ...(r.replies ?? []).map((x) => x.created_at))

// Home is every agent's work on one page, as posts, and what people say to
// each other, the one where something happened last first; on top, what
// waits on the person (Needs you: the questions agents ask them, or
// everyone), and a box to post a new task to an agent, or a message to the
// people. A post opens on its page, where people reply. Older posts load on
// demand. While Home shows, what agents said is read: their speech bubbles
// in the office go.
export function Home({ agents, info, user, onChanged }: { agents: Agent[] | null; info: Info | null; user: User; onChanged: () => void }) {
  const people = usePeople()
  const [items, setItems] = useState<Run[] | null>(null)
  const [messages, setMessages] = useState<Message[]>([])
  const [more, setMore] = useState(true)
  const [moreMessages, setMoreMessages] = useState(true)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [allNeeds, setAllNeeds] = useState(false)

  // refresh reads the newest page again, keeping the older pages loaded.
  const refresh = useCallback(async () => {
    try {
      const [fresh, said] = await Promise.all([api.feed(), api.messages()])
      setError('')
      setItems((prev) => {
        if (!prev) {
          setMore(fresh.length >= 20)
          return fresh
        }
        const ids = new Set(fresh.map((r) => r.id))
        const oldest = fresh.at(-1)?.last_id ?? 0
        return [...fresh, ...prev.filter((r) => !ids.has(r.id) && (r.last_id ?? r.id) < oldest)]
      })
      setMessages((prev) => {
        if (prev.length === 0) {
          setMoreMessages(said.length >= 20)
          return said
        }
        const ids = new Set(said.map((m) => m.id))
        const oldest = said.at(-1)?.created_at ?? 0
        return [...said, ...prev.filter((m) => !ids.has(m.id) && m.created_at < oldest)]
      })
    } catch (e) {
      setError((e as Error).message)
    }
  }, [])

  useEffect(() => {
    refresh()
  }, [refresh])

  const active = !!items?.some((r) => isActive(r) || r.replies?.some(isActive))
  useEffect(() => {
    const timer = setInterval(() => document.visibilityState === 'visible' && refresh(), active ? POLL_MS : HOME_POLL_MS)
    return () => clearInterval(timer)
  }, [active, refresh])

  // What agents said is read while Home shows: what is new, as it comes.
  const unread = !!agents?.some((a) => a.unread)
  useEffect(() => {
    if (unread && document.visibilityState === 'visible') api.markRead().then(onChanged, () => {})
  }, [unread, onChanged])

  // Older posts and messages: of whichever reaches less far back, or both.
  const oldestRun = items?.length ? activity(items.at(-1)!) : Infinity
  const oldestMessage = messages.length ? messages.at(-1)!.created_at : Infinity
  async function loadMore() {
    setLoading(true)
    try {
      const last = items?.at(-1)
      if (more && last && (!moreMessages || oldestRun >= oldestMessage)) {
        const older = await api.feed(last.last_id ?? last.id)
        setItems((prev) => [...(prev ?? []), ...older.filter((r) => !prev?.some((p) => p.id === r.id))])
        setMore(older.length >= 20)
      }
      if (moreMessages && messages.length && (!more || oldestMessage >= oldestRun)) {
        const older = await api.messages(oldestMessage)
        setMessages((prev) => [...prev, ...older.filter((m) => !prev.some((p) => p.id === m.id))])
        setMoreMessages(older.length >= 20)
      }
    } catch (e) {
      setError((e as Error).message)
    }
    setLoading(false)
  }

  const agentOf = (id: string) => agents?.find((a) => a.id === id)
  // Posts and messages, the newest first, as far back as both are loaded.
  const cutoff = Math.max(more ? oldestRun : -Infinity, moreMessages ? oldestMessage : -Infinity)
  const entries = [
    ...(items ?? []).map((run) => ({ key: `r${run.id}`, at: activity(run), run, message: undefined })),
    ...messages.map((m) => ({ key: `m${m.id}`, at: m.created_at, run: undefined, message: m })),
  ]
    .filter((e) => e.at >= cutoff || !Number.isFinite(cutoff))
    .sort((a, b) => b.at - a.at)

  // What waits on this person: the questions for them, or for everyone, the oldest first.
  const needs = (agents ?? [])
    .flatMap((a) => (a.questions ?? []).map((q) => ({ q, a })))
    .filter(({ q }) => q.to === 0 || q.to === user.id)
    .sort((x, y) => x.q.id - y.q.id)
  const shownNeeds = allNeeds ? needs : needs.slice(0, NEEDS_SHOWN)
  const changed = () => {
    refresh()
    onChanged()
  }

  return (
    <div className="page feed-page">
      <PageHead title={t.home.title} />
      {needs.length > 0 && (
        <section className="needs-you" aria-labelledby="needs-you">
          <h2 className="needs-you-head" id="needs-you">
            {t.home.needsYou}
            {needs.length > NEEDS_SHOWN && (
              <button type="button" className="link-btn small" onClick={() => setAllNeeds(!allNeeds)}>
                {allNeeds ? t.home.showLess : t.home.andMore(needs.length - NEEDS_SHOWN)}
              </button>
            )}
          </h2>
          {shownNeeds.map(({ q, a }) => (
            <QuestionLine key={q.id} q={q} run={a.asking?.find((r) => r.id === q.run_id)} agent={a} user={user} onDone={changed} />
          ))}
        </section>
      )}
      {agents && <Composer agents={agents} people={people} info={info} user={user} onPosted={refresh} />}
      {error && <p className="form-error">{error}</p>}
      {items?.length === 0 && messages.length === 0 && agents && agents.length > 0 && (
        <p className="empty-note">{t.home.empty}</p>
      )}
      <div className="feed">
        {entries.map((e) => {
          if (e.message) return <MessageCard key={e.key} message={e.message} user={user} onDeleted={refresh} />
          const agent = agentOf(e.run!.agent_id)
          return agent ? <PostCard key={e.key} agent={agent} agents={agents ?? []} run={e.run!} user={user} onChange={changed} /> : null
        })}
      </div>
      {entries.length > 0 && (more || moreMessages) && (
        <div className="feed-more">
          <button className="ghost" onClick={loadMore} disabled={loading}>
            {loading ? t.common.loading : t.home.showOlder}
          </button>
        </div>
      )}
    </div>
  )
}

// MessageCard is what someone said to the people: their face and name,
// which open their card, whom it names, what they said and its files; its
// writer, or an admin, deletes it.
function MessageCard({ message: m, user, onDeleted }: { message: Message; user: User; onDeleted: () => void }) {
  const people = usePeople()
  const writer = people.find((p) => p.id === m.user_id)
  const to = m.mentions.map((id) => people.find((p) => p.id === id)?.name).filter(Boolean)
  const mine = m.user_id === user.id
  return (
    <article className="card post message-card">
      <PersonLink id={m.user_id}>
        <PersonFace name={m.user_name || '?'} id={m.user_id} size={40} />
      </PersonLink>
      <div className="message-main">
        <header className="message-head">
          <PersonLink id={m.user_id}>
            <strong>{m.user_name || t.common.someoneWhoLeft}</strong>
          </PersonLink>
          {writer?.title && <small className="muted">{writer.title}</small>}
          <small className="muted" title={new Date(m.created_at).toLocaleString(locale())}>
            {ago(m.created_at)}
          </small>
          {to.length > 0 && <span className="chip message-to">{t.home.message.to(to.join(', '))}</span>}
          {(mine || roleAtLeast(user.role, 'admin')) && (
            <button
              type="button"
              className="link-btn small"
              onClick={() => confirm(t.home.message.deleteConfirm) && api.deleteMessage(m.id).then(onDeleted, () => {})}
            >
              {t.common.delete}
            </button>
          )}
        </header>
        <div className="message-text">
          <Markdown text={m.text} files />
        </div>
        <FileChips paths={m.files} />
      </div>
    </article>
  )
}
