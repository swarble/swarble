import { useCallback, useEffect, useRef, useState, type DragEvent, type FormEvent, type ReactNode } from 'react'
import { api, type Agent, type Info, type Run, type User } from './api'
import { IssueFix } from './AgentCard'
import { AgentFace, PersonFace } from './avatars'
import { blockedBy, blockingIssue, isActive, POLL_MS, size } from './format'
import { t } from './i18n'
import { AlertIcon, ChatIcon, ClipIcon, CloseIcon, FileIcon } from './icons'
import { agentIn, PostCard } from './PostCard'
import { can } from './roles'
import { errorText } from './ui'

// uploadsFolder is where the files given with a task go in the company's
// files, which every agent reads (models.UploadsFolder on the server).
const uploadsFolder = 'uploads'

// lastAgentKey keeps, in this browser, the agent Home's box last posted to.
const lastAgentKey = 'swarble.composer.agent'

// Runs is the Activities tab of an agent: a box to give it a task, with
// files if need be, and its posts, newest first, as Home shows them: those
// it started, and those of colleagues that gave it work. agents are every
// agent. reload, when it changes, reads them again: a skill was run.
export function Runs({ agent, agents, info, user, reload = 0 }: { agent: Agent; agents: Agent[]; info: Info; user: User; reload?: number }) {
  const [runs, setRuns] = useState<Run[] | null>(null)
  const [error, setError] = useState('')

  const load = useCallback(() => api.runs(agent.id).then(setRuns, (e: Error) => setError(e.message)), [agent.id])
  useEffect(() => {
    load()
  }, [load, reload])

  const active = !!runs?.some((r) => isActive(r) || r.replies?.some(isActive))
  useEffect(() => {
    if (!active) return
    const timer = setInterval(load, POLL_MS)
    return () => clearInterval(timer)
  }, [active, load])

  return (
    <div className="activities">
      <Composer agent={agent} info={info} user={user} onPosted={load} />
      {error && <p className="form-error">{error}</p>}
      {runs?.length === 0 && <p className="empty-note">{t.runs.empty(agent.name)}</p>}
      {runs && runs.length > 0 && (
        <div className="feed">
          {runs.map((run) => (
            <PostCard key={run.id} agent={agentIn(agents, run.agent_id)} agents={agents} run={run} />
          ))}
        </div>
      )}
    </div>
  )
}

// toPeople is what Home's box picks to say something to the people, which
// no agent answers.
const toPeople = 'people'

// Composer is the box that posts a new task: to agent, on its page, or on
// Home to one of agents, picked beside the box. On Home, people picks the
// people instead: a message to them, naming some with @, which no agent
// answers.
export function Composer({
  agent: fixed,
  agents = [],
  people,
  info,
  user,
  onPosted,
}: {
  agent?: Agent
  agents?: Agent[]
  /** The people of the office, who can be written to on Home. */
  people?: User[]
  info: Info | null
  user: User
  onPosted: () => void
}) {
  const [picked, setPicked] = useState(() => localStorage.getItem(lastAgentKey) ?? '')
  const pick = (id: string) => {
    setPicked(id)
    localStorage.setItem(lastAgentKey, id)
  }
  const others = (people ?? []).filter((p) => p.id !== user.id)
  const picker = (current: string, face: ReactNode) =>
    !fixed && (
      <label className="agent-picker" title={t.runs.composer.pickerTitle}>
        {face}
        <select value={current} onChange={(e) => pick(e.target.value)} aria-label={t.runs.composer.to}>
          {agents.map((a) => (
            <option key={a.id} value={a.id}>
              {a.name}
            </option>
          ))}
          {people && <option value={toPeople}>{t.runs.composer.people}</option>}
        </select>
      </label>
    )
  if (!fixed && people && (picked === toPeople || agents.length === 0)) {
    return (
      <PromptForm
        face={<PersonFace person={user} size={36} />}
        placeholder={others.length > 0 ? t.runs.composer.sayToPeopleNaming(others[0].name.split(' ')[0]) : t.runs.composer.sayToPeople}
        button={t.runs.composer.post}
        mentions={others}
        picker={agents.length > 0 && picker(toPeople, <ChatIcon size={20} />)}
        onSend={(text, files) => api.sendMessage(text, files).then(onPosted)}
      />
    )
  }
  const agent = fixed ?? agents.find((a) => a.id === picked) ?? agents[0]
  if (!agent) {
    return (
      <div className="card composer-empty">
        <p className="muted">{t.runs.composer.noAgent}</p>
        <a className="primary small-btn" href="#/new">
          {t.runs.composer.makeAgent}
        </a>
      </div>
    )
  }
  const blocked = blockedBy(agent, info)
  const issue = blockingIssue(agent, info)
  return (
    <PromptForm
      agent={agent}
      face={<PersonFace name={user.name} id={user.id} size={36} />}
      placeholder={t.runs.composer.giveTask(agent.name)}
      button={t.runs.composer.post}
      disabled={blocked !== ''}
      note={
        blocked && (
          <span className="composer-blocked">
            <AlertIcon size={14} />
            <span>
              {blocked} {issue && <IssueFix issue={issue} admin={can(user, 'admin')} />}
            </span>
          </span>
        )
      }
      picker={picker(agent.id, <AgentFace agent={agent} size={24} />)}
      onSend={(prompt, files) => api.startRun(agent.id, prompt, files).then(onPosted)}
    />
  )
}

// PromptForm is a box to write a task or a reply in, with files to attach:
// picked, or dropped on it. They are uploaded to the agent's workspace when
// it is sent. ⌘ or Ctrl and Enter sends it too. face goes beside the box,
// picker first in the bar under it, and note in the middle of that bar.
export function PromptForm({
  placeholder,
  note,
  button,
  reply = false,
  face,
  picker,
  disabled = false,
  autoFocus = false,
  onSend,
  mentions,
}: {
  /** The agent it is for, if any. */
  agent?: Agent
  placeholder: string
  note?: ReactNode
  button: string
  reply?: boolean
  face?: ReactNode
  picker?: ReactNode
  disabled?: boolean
  autoFocus?: boolean
  onSend: (prompt: string, files: string[]) => Promise<unknown>
  /** The people typing @ names, to pick from. */
  mentions?: User[]
}) {
  const [prompt, setPrompt] = useState('')
  const [files, setFiles] = useState<File[]>([])
  const [over, setOver] = useState(false)
  const [sending, setSending] = useState(false)
  const [error, setError] = useState('')
  const chooser = useRef<HTMLInputElement>(null)
  const box = useRef<HTMLTextAreaElement>(null)

  useEffect(() => {
    if (autoFocus) {
      box.current?.focus()
      box.current?.scrollIntoView({ block: 'center' })
    }
  }, [autoFocus])

  // The list is read now: the picker empties it once it has passed it on.
  const add = (list: FileList | null) => {
    const picked = Array.from(list ?? [])
    setFiles((f) => [...f, ...picked].slice(0, 20))
  }

  async function send(e?: FormEvent) {
    e?.preventDefault()
    if (!prompt.trim() || sending || disabled) return
    setSending(true)
    setError('')
    try {
      const uploaded = files.length ? await api.uploadFiles(uploadsFolder, files) : []
      await onSend(
        prompt,
        uploaded.map((f) => f.path),
      )
      setPrompt('')
      setFiles([])
    } catch (err) {
      setError(errorText(err))
    }
    setSending(false)
  }

  // The name being typed after an @ at the end of the box, and the people it may be.
  const typed = mentions ? /(?:^|\s)@([\p{L}\p{N}]*(?: [\p{L}\p{N}]*)?)$/u.exec(prompt) : null
  const named = typed
    ? (mentions ?? [])
        .filter((p) => p.name.toLowerCase().startsWith(typed[1].toLowerCase()) && p.name.toLowerCase() !== typed[1].toLowerCase())
        .slice(0, 5)
    : []
  const mention = (p: User) => {
    setPrompt(prompt.slice(0, prompt.length - typed![1].length) + p.name + ' ')
    box.current?.focus()
  }

  const drop = (e: DragEvent) => {
    e.preventDefault()
    setOver(false)
    add(e.dataTransfer.files)
  }

  return (
    <form
      className={`prompt-box${reply ? ' is-reply' : ''} drop-zone${over ? ' is-over' : ''}`} // i18n-ignore: class names
      onSubmit={send}
      onDragOver={(e) => {
        e.preventDefault()
        setOver(true)
      }}
      onDragLeave={() => setOver(false)}
      onDrop={drop}
    >
      <div className="prompt-row">
        {face}
        <textarea
          ref={box}
          value={prompt}
          onChange={(e) => setPrompt(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) send()
          }}
          placeholder={placeholder}
          aria-label={reply ? t.common.reply : t.runs.form.newTask}
          rows={reply ? 2 : 3}
        />
      </div>
      {named.length > 0 && (
        <div className="mention-picks" role="listbox" aria-label={t.runs.form.peopleToName}>
          {named.map((p) => (
            <button key={p.id} type="button" className="chip mention-pick" onClick={() => mention(p)}>
              <PersonFace person={p} size={18} /> {p.name}
            </button>
          ))}
        </div>
      )}
      {files.length > 0 && (
        <div className="chips">
          {files.map((f, i) => (
            <span key={i} className="chip">
              <FileIcon size={14} />
              <span className="clamp-1">{f.name}</span>
              <span className="muted">{size(f.size)}</span>
              <button type="button" aria-label={t.runs.form.removeFile(f.name)} onClick={() => setFiles(files.filter((_, j) => j !== i))}>
                <CloseIcon size={12} />
              </button>
            </span>
          ))}
        </div>
      )}
      <div className="prompt-bar">
        {picker}
        <input ref={chooser} type="file" multiple hidden onChange={(e) => (add(e.target.files), (e.target.value = ''))} />
        <button type="button" className="ghost small-btn" onClick={() => chooser.current?.click()}>
          <ClipIcon size={15} /> {t.runs.form.attachFiles}
        </button>
        <span className="muted">{note}</span>
        <button className="primary small-btn" disabled={!prompt.trim() || sending || disabled}>
          {sending && files.length ? t.common.uploading : sending ? t.common.sending : button}
        </button>
      </div>
      {error && <p className="form-error">{error}</p>}
    </form>
  )
}
