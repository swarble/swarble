import { useEffect, useState, type FormEvent } from 'react'
import { api, type Agent, type AgentMemory as Memory, type MemoryFile } from './api'
import { ago, size } from './format'
import { t } from './i18n'
import { NoteIcon, TrashIcon } from './icons'
import { errorText } from './ui'

// AgentMemory is the Memory tab of an agent: what it remembers, which it
// writes itself, for people to correct, or clear. MEMORY.md is its index,
// which it is told before every task; its topic files hold the details,
// which it reads when a task needs them.
export function AgentMemory({ agent }: { agent: Agent }) {
  const [memory, setMemory] = useState<Memory | null>(null)
  const [content, setContent] = useState('')
  const [saving, setSaving] = useState(false)
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null)

  const load = () =>
    api.agentMemory(agent.id).then(
      (m) => {
        setMemory(m)
        setContent(m.content)
      },
      (e: Error) => setNotice({ ok: false, text: e.message }),
    )
  useEffect(() => {
    load()
  }, [agent.id])

  async function save(text: string) {
    setSaving(true)
    setNotice(null)
    try {
      const m = await api.saveAgentMemory(agent.id, text)
      setMemory(m)
      setContent(m.content)
      setNotice({ ok: true, text: text.trim() ? t.common.saved : t.agentMemory.forgotAll(agent.name) })
    } catch (err) {
      setNotice({ ok: false, text: errorText(err) })
    }
    setSaving(false)
  }

  const told = memory?.told ?? 0
  const over = memory && told > 0 && memory.size > told
  return (
    <>
      <form
        className="card form note-editor"
        onSubmit={(e: FormEvent) => {
          e.preventDefault()
          save(content)
        }}
      >
        <div>
          <h2>{t.agentMemory.title(agent.name)}</h2>
          <p className="muted small">
            {memory?.updated_at ? t.agentMemory.facts(ago(memory.updated_at), size(memory.size), size(told)) : t.agentMemory.nothingYet}
          </p>
        </div>
        <p className="muted small">{t.agentMemory.about(agent.name)}</p>
        {over && <p className="banner">{t.agentMemory.tooLong(size(told), agent.name)}</p>}
        <label className="field">
          <span>{t.agentMemory.label}</span>
          <textarea
            value={content}
            onChange={(e) => {
              setContent(e.target.value)
              setNotice(null)
            }}
            placeholder={t.agentMemory.example}
          />
        </label>
        {notice && <p className={notice.ok ? 'form-ok' : 'form-error'}>{notice.text}</p>}
        <div className="form-actions">
          {memory?.content && (
            <button
              type="button"
              className="danger-link push-left"
              onClick={() => confirm(t.agentMemory.clearConfirm(agent.name)) && save('')}
              disabled={saving}
            >
              {t.agentMemory.clear}
            </button>
          )}
          <button className="primary" disabled={saving || content === (memory?.content ?? '')}>
            {t.common.save}
          </button>
        </div>
      </form>
      {memory && <Topics agent={agent} topics={memory.topics} onChanged={load} />}
    </>
  )
}

// Topics are the agent's topic files: each opens to read and correct.
function Topics({ agent, topics, onChanged }: { agent: Agent; topics: MemoryFile[]; onChanged: () => void }) {
  const [open, setOpen] = useState('')
  return (
    <section className="card topics">
      <h2>{t.agentMemory.topics.title}</h2>
      <p className="muted small">{t.agentMemory.topics.about(agent.name, <code>memory-topics/</code>, <code>archive.md</code>) /* i18n-ignore */}</p>
      {topics.length === 0 ? (
        <p className="empty-note">{t.agentMemory.topics.none}</p>
      ) : (
        <ul className="topic-list">
          {topics.map((t) => (
            <li key={t.name}>
              <button type="button" className="version-item" onClick={() => setOpen(open === t.name ? '' : t.name)} aria-expanded={open === t.name}>
                <span className="topic-name">
                  <NoteIcon size={14} /> {t.name}
                </span>
                <span className="muted small">
                  {size(t.size)} · {ago(t.updated_at)}
                </span>
              </button>
              {open === t.name && (
                <TopicEditor
                  agent={agent}
                  name={t.name}
                  onChanged={onChanged}
                  onDeleted={() => {
                    setOpen('')
                    onChanged()
                  }}
                />
              )}
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

// TopicEditor edits topic file name of agent's memory.
function TopicEditor({ agent, name, onChanged, onDeleted }: { agent: Agent; name: string; onChanged: () => void; onDeleted: () => void }) {
  const [topic, setTopic] = useState<MemoryFile | null>(null)
  const [content, setContent] = useState('')
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null)

  useEffect(() => {
    api.agentTopic(agent.id, name).then(
      (t) => {
        setTopic(t)
        setContent(t.content ?? '')
      },
      (e: Error) => setNotice({ ok: false, text: e.message }),
    )
  }, [agent.id, name])

  async function save(e: FormEvent) {
    e.preventDefault()
    setNotice(null)
    try {
      const saved = await api.saveAgentTopic(agent.id, name, content)
      setTopic(saved)
      setNotice({ ok: true, text: t.common.saved })
      onChanged()
    } catch (err) {
      setNotice({ ok: false, text: errorText(err) })
    }
  }

  async function remove() {
    if (!confirm(t.agentMemory.topics.deleteConfirm(name, agent.name))) return
    try {
      await api.deleteAgentTopic(agent.id, name)
      onDeleted()
    } catch (err) {
      setNotice({ ok: false, text: errorText(err) })
    }
  }

  return (
    <form className="form topic-editor" onSubmit={save}>
      <label className="field">
        <span>{t.agentMemory.topics.inMarkdown(name)}</span>
        <textarea value={content} onChange={(e) => (setContent(e.target.value), setNotice(null))} />
      </label>
      {notice && <p className={notice.ok ? 'form-ok' : 'form-error'}>{notice.text}</p>}
      <div className="form-actions">
        <button type="button" className="danger-link push-left" onClick={remove}>
          <TrashIcon size={14} /> {t.common.delete}
        </button>
        <button className="primary" disabled={!topic || content === (topic.content ?? '')}>
          {t.common.save}
        </button>
      </div>
    </form>
  )
}
