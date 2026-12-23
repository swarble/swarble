import { useEffect, useState, type FormEvent } from 'react'
import { api, type Agent, type AgentMemory as Memory, type MemoryFile } from './api'
import { ago, size } from './format'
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
      setNotice({ ok: true, text: text.trim() ? 'Saved.' : `${agent.name} forgot all of it.` })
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
          <h2>{agent.name}’s memory</h2>
          <p className="muted small">
            {memory?.updated_at ? `Changed ${ago(memory.updated_at)} · ${size(memory.size)}, of which it is told ${size(told)} before every task` : 'Nothing yet.'}
          </p>
        </div>
        <p className="muted small">
          What {agent.name} learned in its work that helps it later: what people prefer, decisions, where things are, mistakes not to make
          again. It saves each as it learns it, and is told this index before every task; the details go in its topic files, below, which
          it reads when a task needs them. Correct what is wrong; it goes by what you write. The company’s memory and rules, which every
          agent knows, are in Settings → Memory and Settings → Company.
        </p>
        {over && (
          <p className="banner">
            It is longer than the {size(told)} {agent.name} is told of it: the rest is cut. {agent.name} moves the details into topic files
            itself in its next task, if it can write files; or move them yourself.
          </p>
        )}
        <label className="field">
          <span>MEMORY.md, in Markdown</span>
          <textarea
            value={content}
            onChange={(e) => {
              setContent(e.target.value)
              setNotice(null)
            }}
            placeholder={'- Ada wants figures in a table.\n- memory-topics/customers.md: who our customers are'}
          />
        </label>
        {notice && <p className={notice.ok ? 'form-ok' : 'form-error'}>{notice.text}</p>}
        <div className="form-actions">
          {memory?.content && (
            <button
              type="button"
              className="danger-link push-left"
              onClick={() => confirm(`Clear ${agent.name}’s memory? It forgets all of MEMORY.md; its topic files stay.`) && save('')}
              disabled={saving}
            >
              Clear
            </button>
          )}
          <button className="primary" disabled={saving || content === (memory?.content ?? '')}>
            Save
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
      <h2>Topic files</h2>
      <p className="muted small">
        The details {agent.name} keeps, a file per subject, in <code>memory-topics/</code> of its workspace. What it learned is no longer
        true goes to <code>archive.md</code>, with the day it went.
      </p>
      {topics.length === 0 ? (
        <p className="empty-note">None yet.</p>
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
      const t = await api.saveAgentTopic(agent.id, name, content)
      setTopic(t)
      setNotice({ ok: true, text: 'Saved.' })
      onChanged()
    } catch (err) {
      setNotice({ ok: false, text: errorText(err) })
    }
  }

  async function remove() {
    if (!confirm(`Delete ${name}? ${agent.name} forgets what it says.`)) return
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
        <span>{name}, in Markdown</span>
        <textarea value={content} onChange={(e) => (setContent(e.target.value), setNotice(null))} />
      </label>
      {notice && <p className={notice.ok ? 'form-ok' : 'form-error'}>{notice.text}</p>}
      <div className="form-actions">
        <button type="button" className="danger-link push-left" onClick={remove}>
          <TrashIcon size={14} /> Delete
        </button>
        <button className="primary" disabled={!topic || content === (topic.content ?? '')}>
          Save
        </button>
      </div>
    </form>
  )
}
