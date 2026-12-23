import { useCallback, useEffect, useRef, useState, type DragEvent, type FormEvent } from 'react'
import { api, memoryURL, type Agent, type Librarian, type MemoryFile, type MemoryPlan, type NoteVersion, type Suggestion } from './api'
import { go } from './App'
import { ConfirmDelete, FilePreview } from './Files'
import { ago, isImage, plain, size } from './format'
import { ChevronLeftIcon, FileIcon, NoteIcon, PlusIcon, TrashIcon, UploadIcon } from './icons'
import { Dialog, errorText, PageHead, Switch } from './ui'
import { useMe } from './peopleContext'
import { can } from './roles'

// base is where the memory is, in the settings.
const base = '#/settings/memory'

// noteName turns what someone types into a note's name: "About us" into
// about-us.md.
function noteName(typed: string) {
  const base = typed
    .toLowerCase()
    .replace(/\.md$/, '')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
  return base ? base + '.md' : ''
}

// extension is a file's kind, as its name ends: "PDF".
const extension = (name: string) => (name.includes('.') ? name.split('.').at(-1)!.toUpperCase().slice(0, 4) : 'FILE')

// toldAs says how agents are told of a note or file, as plan has it.
function toldAs(plan: MemoryPlan | null, name: string): { label: string; tone: string; title: string } | null {
  if (!plan) return null
  if (plan.full.includes(name)) return { label: 'Every task', tone: 'done', title: 'Agents are told all of it before every task.' }
  if (plan.index.includes(name))
    return { label: 'Index', tone: '', title: 'Agents are told a line of it before every task, and read or search it when a task needs it.' }
  return { label: 'Searched', tone: 'queued', title: 'It doesn’t fit in the index: agents find it when they search the memory.' }
}

// Memory is the settings' page of the company memory: what every agent
// knows about the company. Its memories (Markdown notes people write) and
// files are cards in a grid, on which files can be dropped, with how much
// of it agents are told in every task, and the librarian; sub, from the
// URL, opens one: "new" for a new memory, "suggestions" for the
// librarian's, or a memory in its editor or a file to see and download, by
// name. Each agent's own memory is on its page; the rules, in Company.
export function Memory({ sub, admin, agents }: { sub: string; admin: boolean; agents: Agent[] }) {
  const editor = can(useMe(), 'editor')
  const name = sub && sub !== 'new' && sub !== 'suggestions' ? sub : undefined
  const [files, setFiles] = useState<MemoryFile[] | null>(null)
  const [plan, setPlan] = useState<MemoryPlan | null>(null)
  const [open, setOpen] = useState(0) // the librarian's suggestions nobody decided yet
  const [uploading, setUploading] = useState(false)
  const [over, setOver] = useState(false)
  const [deleting, setDeleting] = useState<MemoryFile | null>(null)
  const [error, setError] = useState('')
  const picker = useRef<HTMLInputElement>(null)

  const load = useCallback(() => {
    api.memory().then(setFiles, (e: Error) => setError(e.message))
    api.memoryBudget().then(setPlan, () => setPlan(null))
    api.suggestions('open').then((s) => setOpen(s.length), () => setOpen(0))
  }, [])
  useEffect(() => {
    load()
  }, [load])

  async function upload(list: FileList | null) {
    if (!list?.length) return
    setUploading(true)
    setError('')
    try {
      await api.uploadMemory(Array.from(list))
      load()
      if (sub) go(base)
    } catch (err) {
      setError(errorText(err))
    }
    setUploading(false)
  }

  const drop = (e: DragEvent) => {
    e.preventDefault()
    setOver(false)
    upload(e.dataTransfer.files)
  }

  const picked = files?.find((f) => f.name === name)

  if (sub === 'suggestions') {
    return (
      <section className="settings-section">
        <a className="back-link muted small" href={base}>
          <ChevronLeftIcon size={14} /> Memory
        </a>
        <Suggestions onDecided={load} />
      </section>
    )
  }

  // One note or file, open on its own.
  if (sub) {
    return (
      <section className="settings-section">
        <a className="back-link muted small" href={base}>
          <ChevronLeftIcon size={14} /> Memory
        </a>
        {name && !picked ? (
          <p className="empty-note">{files ? `There is no ${name} in the memory.` : 'Opening…'}</p>
        ) : picked && !picked.note ? (
          <>
            <FilePreview
              name={picked.name}
              facts={`${size(picked.size)} · uploaded ${ago(picked.updated_at)}`}
              size={picked.size}
              url={memoryURL(picked.name)}
              download={memoryURL(picked.name, true)}
            />
            <FileDescription key={picked.name} file={picked} onSaved={load} />
          </>
        ) : (
          <NoteEditor key={name ?? 'new'} name={picked?.name} onSaved={load} onDelete={picked && (() => setDeleting(picked))} />
        )}
        {deleting && <DeleteMemoryFile file={deleting} onClose={() => setDeleting(null)} onDeleted={() => (load(), go(base))} />}
      </section>
    )
  }

  return (
    <section className="settings-section">
      <PageHead
        title="Memory"
        actions={
          <>
            <input ref={picker} type="file" multiple hidden onChange={(e) => (upload(e.target.files), (e.target.value = ''))} />
            <button className="ghost" onClick={() => picker.current?.click()} disabled={uploading}>
              <UploadIcon /> {uploading ? 'Uploading…' : 'Upload files'}
            </button>
            {editor && (
              <a className="primary" href={`${base}/new`}>
                <PlusIcon /> New memory
              </a>
            )}
          </>
        }
      >
        What every agent knows about the company: memories you write, and files such as a price list or a brand guide. Before every task,
        agents are told the memories that fit and a line of the rest, and read or search the rest when a task needs it.
      </PageHead>
      {error && <p className="form-error">{error}</p>}
      {plan && files && files.length > 0 && <BudgetBar plan={plan} />}
      <LibrarianCard admin={admin} agents={agents} open={open} />

      <div
        className={`memory-grid drop-zone${over ? ' is-over' : ''}${files?.length === 0 ? ' is-empty' : ''}`}
        onDragOver={(e) => {
          e.preventDefault()
          setOver(true)
        }}
        onDragLeave={(e) => !e.currentTarget.contains(e.relatedTarget as Node) && setOver(false)}
        onDrop={drop}
      >
        {files?.length === 0 && (
          <div className="memory-empty">
            <NoteIcon size={28} />
            <p>Nothing yet. Write down what a new teammate would need to know, such as what the company does and how it talks, or drop files here.</p>
            <a className="primary" href={`${base}/new`}>
              <PlusIcon /> New memory
            </a>
          </div>
        )}
        {files && files.length > 0 && (
          <a className="memory-card memory-new" href={`${base}/new`}>
            <PlusIcon size={22} />
            <strong>New memory</strong>
            <small className="muted">or drop files anywhere here</small>
          </a>
        )}
        {files?.map((f) => {
          const told = toldAs(plan, f.name)
          return (
            <div key={f.name} className={`memory-card${f.note ? ' is-note' : ' is-file'}`}>
              <a className="memory-card-link" href={`${base}/${encodeURIComponent(f.name)}`}>
                {f.note ? (
                  <span className="memory-card-text">
                    <span className="memory-card-kind">
                      <NoteIcon size={14} /> Memory
                    </span>
                    {f.description && <span className="memory-card-about clamp-1">{f.description}</span>}
                    <span className="memory-card-preview">{plain((f.preview ?? '').replace(/^\s*#[^\n]*\n/, '')) || 'Empty.'}</span>
                  </span>
                ) : isImage(f.name) ? (
                  <img className="memory-card-thumb" src={memoryURL(f.name)} alt="" loading="lazy" />
                ) : (
                  <span className="memory-card-file">
                    <FileIcon size={30} />
                    <span>{extension(f.name)}</span>
                  </span>
                )}
                <span className="memory-card-foot">
                  <strong className="clamp-1">{f.note ? f.name.replace(/\.md$/, '') : f.name}</strong>
                  {!f.note && f.description && <small className="muted clamp-1">{f.description}</small>}
                  <small className="muted memory-card-facts">
                    <span>
                      {size(f.size)} · {ago(f.updated_at)}
                    </span>
                    {told && (
                      <span className={`badge ${told.tone}`} title={told.title}>
                        {told.label}
                      </span>
                    )}
                  </small>
                </span>
              </a>
              {editor && (
                <button className="icon-btn memory-card-delete" aria-label={`Delete ${f.name}`} title="Delete" onClick={() => setDeleting(f)}>
                  <TrashIcon />
                </button>
              )}
            </div>
          )
        })}
      </div>
      <p className="muted small">
        It is the server’s <code>memory/</code> folder. Agents read it but can’t change it. A memory marked “Every task” is told to
        every agent in full; the others by their description, or their first line, in an index. What each agent learned in its own
        work is on its page.
      </p>
      {deleting && <DeleteMemoryFile file={deleting} onClose={() => setDeleting(null)} onDeleted={load} />}
    </section>
  )
}

// BudgetBar says how much of the company memory agents are told before
// every task, of its budget.
function BudgetBar({ plan }: { plan: MemoryPlan }) {
  const share = Math.min(100, Math.round((plan.used / Math.max(1, plan.budget.company)) * 100))
  const indexed = plan.index.length
  return (
    <div className="memory-budget card">
      <div className="memory-budget-text">
        <strong>
          Before every task, agents are told {size(plan.used)} of the {size(plan.budget.company)} the company memory has
        </strong>
        <span className="muted small">
          {plan.full.length} {plan.full.length === 1 ? 'memory' : 'memories'} in full
          {indexed > 0 && `, a line each of ${indexed} more`}
          {plan.more > 0 && `; ${plan.more} only when they search`}. Agents on models with a smaller context window, such as local ones,
          are told less.
        </span>
      </div>
      <div className="memory-budget-bar" role="meter" aria-valuemin={0} aria-valuemax={100} aria-valuenow={share} aria-label="Memory budget used">
        <span style={{ width: `${share}%` }} />
      </div>
    </div>
  )
}

// LibrarianCard is the librarian: off, or on with the agent that does its
// work, when it reviews the memory next, and its suggestions. Admins turn
// it on and off, and start a review.
function LibrarianCard({ admin, agents, open }: { admin: boolean; agents: Agent[]; open: number }) {
  const [l, setL] = useState<Librarian | null>(null)
  const [agentId, setAgentId] = useState('')
  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null)

  useEffect(() => {
    api.librarian().then(
      (l) => {
        setL(l)
        setAgentId(l.agent_id)
      },
      () => setL(null),
    )
  }, [])

  async function save(on: boolean, id = agentId) {
    setBusy(true)
    setNotice(null)
    try {
      const saved = await api.saveLibrarian({ on, agent_id: id })
      setL(saved)
      setAgentId(saved.agent_id)
    } catch (err) {
      setNotice({ ok: false, text: errorText(err) })
    }
    setBusy(false)
  }

  async function review() {
    setBusy(true)
    setNotice(null)
    try {
      const run = await api.reviewMemory()
      setNotice({ ok: true, text: 'The librarian is on it.' })
      setL((l) => l && { ...l, last_run_id: run.id })
    } catch (err) {
      setNotice({ ok: false, text: errorText(err) })
    }
    setBusy(false)
  }

  if (!l) return null
  const agent = agents.find((a) => a.id === l.agent_id)
  return (
    <div className="card librarian-card">
      <div className="librarian-head">
        <div>
          <h2>Librarian</h2>
          <p className="muted small">
            Once a week, an agent of yours reviews the memory: it describes the files nobody described, and suggests changes where memories
            disagree, are out of date, or miss what the agents learned in their work. It changes nothing itself: you accept or decline what
            it suggests.
          </p>
        </div>
        {admin && <Switch checked={l.on} disabled={busy || (!l.on && !agentId)} onChange={(on) => save(on)} label={l.on ? 'On' : 'Off'} />}
      </div>
      <div className="librarian-row">
        {admin ? (
          <label className="field librarian-agent">
            <span>Agent</span>
            <select value={agentId} onChange={(e) => (setAgentId(e.target.value), l.on && e.target.value && save(true, e.target.value))} disabled={busy}>
              <option value="">Pick an agent</option>
              {agents.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name}
                </option>
              ))}
            </select>
          </label>
        ) : (
          <span className="muted small">{l.on && agent ? `${agent.name} is the librarian.` : 'An admin turns the librarian on.'}</span>
        )}
        <span className="muted small librarian-when">
          {l.on && l.next_at ? `Next review ${new Date(l.next_at).toLocaleDateString()}` : 'Off'}
          {l.last_run_id > 0 && (
            <>
              {' · '}
              <a href={`#/posts/${l.last_run_id}`}>last review</a>
            </>
          )}
        </span>
        {admin && (
          <button type="button" className="ghost" onClick={review} disabled={busy || !agentId || agentId !== l.agent_id}>
            Review now
          </button>
        )}
        <a className={open > 0 ? 'primary' : 'ghost'} href={`${base}/suggestions`}>
          {open > 0 ? `${open} ${open === 1 ? 'suggestion' : 'suggestions'}` : 'Suggestions'}
        </a>
      </div>
      {notice && <p className={notice.ok ? 'form-ok' : 'form-error'}>{notice.text}</p>}
    </div>
  )
}

// Suggestions is what the librarian suggests changing in the memory, each
// with what would change, for people to accept or decline; and what was
// decided lately.
function Suggestions({ onDecided }: { onDecided: () => void }) {
  const [list, setList] = useState<Suggestion[] | null>(null)
  const [busy, setBusy] = useState(0)
  const [error, setError] = useState('')

  const load = useCallback(() => api.suggestions().then(setList, (e: Error) => setError(e.message)), [])
  useEffect(() => {
    load()
  }, [load])

  async function decide(g: Suggestion, accept: boolean) {
    setBusy(g.id)
    setError('')
    try {
      await (accept ? api.acceptSuggestion(g.id) : api.declineSuggestion(g.id))
      await load()
      onDecided()
    } catch (err) {
      setError(errorText(err))
    }
    setBusy(0)
  }

  const open = list?.filter((g) => g.status === 'open') ?? []
  const decided = list?.filter((g) => g.status === 'accepted' || g.status === 'declined').slice(0, 20) ?? []
  return (
    <>
      <PageHead title="The librarian’s suggestions">
        What the librarian suggests changing in the memory. Accepting one changes the memory as it says; every change to a memory is kept in
        its history, to go back to.
      </PageHead>
      {error && <p className="form-error">{error}</p>}
      {list && open.length === 0 && <p className="empty-note">Nothing to decide. The librarian’s next review may suggest something.</p>}
      {open.map((g) => (
        <article key={g.id} className="card suggestion">
          <header className="suggestion-head">
            <h2>{suggestionTitle(g)}</h2>
            <span className="muted small">
              {ago(g.created_at)}
              {g.run_id > 0 && (
                <>
                  {' · '}
                  <a href={`#/posts/${g.run_id}`}>its review</a>
                </>
              )}
            </span>
          </header>
          <p className="suggestion-reason">{g.reason}</p>
          {g.kind === 'note' && (
            <>
              {g.description && <p className="muted small">Description: {g.description}</p>}
              <Diff before={g.current} after={g.content ?? ''} />
            </>
          )}
          {g.kind === 'delete' && <Diff before={g.current} after="" />}
          {g.kind === 'describe' && <Diff before={g.current} after={g.description ?? ''} />}
          <div className="form-actions">
            <button type="button" className="ghost push-left" onClick={() => decide(g, false)} disabled={busy !== 0}>
              Decline
            </button>
            <button type="button" className="primary" onClick={() => decide(g, true)} disabled={busy !== 0}>
              Accept
            </button>
          </div>
        </article>
      ))}
      {decided.length > 0 && (
        <>
          <h3 className="section-label">Decided lately</h3>
          <ul className="suggestion-log">
            {decided.map((g) => (
              <li key={g.id} className="muted small">
                {suggestionTitle(g)}: {g.status === 'accepted' ? 'accepted' : 'declined'} by {g.decided_by || 'someone who left'}, {ago(g.decided_at)}
              </li>
            ))}
          </ul>
        </>
      )}
    </>
  )
}

// suggestionTitle says what suggestion g changes.
function suggestionTitle(g: Suggestion) {
  switch (g.kind) {
    case 'delete':
      return `Delete ${g.name}`
    case 'describe':
      return `Describe ${g.name}`
  }
  return g.current ? `Change ${g.name}` : `New memory ${g.name}`
}

// Diff shows what changes from before to after, line by line.
function Diff({ before, after }: { before: string; after: string }) {
  const lines = lineDiff(before, after)
  return (
    <pre className="diff">
      {lines.map((l, i) => (
        <span key={i} className={l.op === '+' ? 'diff-add' : l.op === '-' ? 'diff-del' : 'diff-same'}>
          {l.op} {l.text}
          {'\n'}
        </span>
      ))}
    </pre>
  )
}

// lineDiff returns the lines of a and b, each kept (' '), taken out ('-')
// or added ('+'), by their longest common run of lines.
export function lineDiff(a: string, b: string): { op: ' ' | '-' | '+'; text: string }[] {
  const x = a ? a.replace(/\n$/, '').split('\n') : []
  const y = b ? b.replace(/\n$/, '').split('\n') : []
  // common[i][j]: the longest common run of x[i:] and y[j:].
  const common = Array.from({ length: x.length + 1 }, () => new Array<number>(y.length + 1).fill(0))
  for (let i = x.length - 1; i >= 0; i--) {
    for (let j = y.length - 1; j >= 0; j--) {
      common[i][j] = x[i] === y[j] ? common[i + 1][j + 1] + 1 : Math.max(common[i + 1][j], common[i][j + 1])
    }
  }
  const out: { op: ' ' | '-' | '+'; text: string }[] = []
  let i = 0
  let j = 0
  while (i < x.length || j < y.length) {
    if (i < x.length && j < y.length && x[i] === y[j]) {
      out.push({ op: ' ', text: x[i++] })
      j++
    } else if (j < y.length && (i === x.length || common[i][j + 1] >= common[i + 1][j])) {
      out.push({ op: '+', text: y[j++] })
    } else {
      out.push({ op: '-', text: x[i++] })
    }
  }
  return out
}

// DeleteMemoryFile asks before deleting a note or file of the memory.
function DeleteMemoryFile({ file, onClose, onDeleted }: { file: MemoryFile; onClose: () => void; onDeleted: () => void }) {
  return (
    <ConfirmDelete
      name={file.name}
      what="Agents won’t know it anymore."
      onClose={onClose}
      onDelete={async () => {
        await api.deleteMemoryFile(file.name)
        onClose()
        onDeleted()
      }}
    />
  )
}

// FileDescription is what an uploaded file is, in a line, for the index
// agents are told: people write it, or the librarian does.
function FileDescription({ file, onSaved }: { file: MemoryFile; onSaved: () => void }) {
  const [text, setText] = useState(file.description ?? '')
  const [by, setBy] = useState(file.described_by ?? '')
  const [saving, setSaving] = useState(false)
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null)

  async function save(e: FormEvent) {
    e.preventDefault()
    setSaving(true)
    setNotice(null)
    try {
      const f = await api.describeMemoryFile(file.name, text)
      setBy(f.described_by ?? '')
      setNotice({ ok: true, text: 'Saved.' })
      onSaved()
    } catch (err) {
      setNotice({ ok: false, text: errorText(err) })
    }
    setSaving(false)
  }

  return (
    <form className="card form" onSubmit={save}>
      <label className="field">
        <span>What it is</span>
        <input
          value={text}
          maxLength={300}
          onChange={(e) => (setText(e.target.value), setNotice(null))}
          placeholder="Our prices, plan by plan: read it for any question about prices"
        />
        <span className="field-help">
          A line for the index agents are told before every task, so that they know when to read it.
          {by === 'librarian' && ' The librarian wrote it.'}
        </span>
      </label>
      {notice && <p className={notice.ok ? 'form-ok' : 'form-error'}>{notice.text}</p>}
      <div className="form-actions">
        <button className="primary" disabled={saving || text === (file.description ?? '')}>
          Save
        </button>
      </div>
    </form>
  )
}

// alwaysChoices are how agents may be told of a note: its "always".
const alwaysChoices = [
  { value: 'auto', label: 'When it fits', help: 'In full while the memory budget has room, or else by its line in the index. Most memories are this.' },
  { value: 'yes', label: 'In every task', help: 'Always in full, before every task: for what every agent must know, such as who the company is. Keep these short.' },
  { value: 'no', label: 'When a task needs it', help: 'Only its line in the index: agents read or search it when a task needs it. For long or rarely needed memories.' },
] as const
type AlwaysChoice = (typeof alwaysChoices)[number]['value']

const choiceOf = (always: boolean | null | undefined): AlwaysChoice => (always === true ? 'yes' : always === false ? 'no' : 'auto')
const alwaysOf = (c: AlwaysChoice) => (c === 'yes' ? true : c === 'no' ? false : null)

// NoteEditor edits note name, or writes a new one if name is undefined:
// its text, what it is in a line, and how agents are told of it.
function NoteEditor({ name, onSaved, onDelete }: { name?: string; onSaved: () => void; onDelete?: () => void }) {
  const [newName, setNewName] = useState('')
  const [content, setContent] = useState('')
  const [description, setDescription] = useState('')
  const [always, setAlways] = useState<AlwaysChoice>('auto')
  const [note, setNote] = useState<MemoryFile | null>(null)
  const [saving, setSaving] = useState(false)
  const [saved, setSaved] = useState(false)
  const [history, setHistory] = useState(false)
  const [error, setError] = useState('')

  const show = (n: MemoryFile) => {
    setNote(n)
    setContent(n.content ?? '')
    setDescription(n.description ?? '')
    setAlways(choiceOf(n.always))
  }
  useEffect(() => {
    if (!name) return
    api.note(name).then(show, (e: Error) => setError(e.message))
  }, [name])

  async function save(e: FormEvent) {
    e.preventDefault()
    const target = name ?? noteName(newName)
    if (!target) {
      setError('Give the memory a name, like about-us.')
      return
    }
    setSaving(true)
    setError('')
    try {
      const n = await api.saveNote(target, { content, description, always: alwaysOf(always) })
      show(n)
      setSaved(true)
      onSaved()
      if (!name) go(`${base}/${encodeURIComponent(n.name)}`)
    } catch (err) {
      setError(errorText(err))
    }
    setSaving(false)
  }

  const changed = () => setSaved(false)
  return (
    <form className="card form note-editor" onSubmit={save}>
      {name ? (
        <div className="note-editor-head">
          <NoteIcon size={18} />
          <h2>{name}</h2>
          <button type="button" className="ghost note-history" onClick={() => setHistory(true)}>
            History
          </button>
        </div>
      ) : (
        <label className="field">
          <span>New memory</span>
          <input value={newName} onChange={(e) => setNewName(e.target.value)} placeholder="about-us" required autoFocus />
          <span className="field-help">{newName ? `Saved as ${noteName(newName) || '…'}` : 'Its name, like about-us or tone-of-voice.'}</span>
        </label>
      )}
      <div className="note-editor-fields">
        <label className="field">
          <span>What it is</span>
          <input
            value={description}
            maxLength={300}
            onChange={(e) => (setDescription(e.target.value), changed())}
            placeholder="Our prices, plan by plan"
          />
          <span className="field-help">A line for the index agents are told; its first line if you leave it empty.</span>
        </label>
        <label className="field">
          <span>Agents are told it</span>
          <select value={always} onChange={(e) => (setAlways(e.target.value as AlwaysChoice), changed())}>
            {alwaysChoices.map((c) => (
              <option key={c.value} value={c.value}>
                {c.label}
              </option>
            ))}
          </select>
          <span className="field-help">{alwaysChoices.find((c) => c.value === always)?.help}</span>
        </label>
      </div>
      <label className="field">
        <span>In Markdown</span>
        <textarea
          value={content}
          onChange={(e) => {
            setContent(e.target.value)
            changed()
          }}
          placeholder={'# About us\n\nWhat the company does, for whom, and how it talks.'}
        />
      </label>
      {error && <p className="form-error">{error}</p>}
      <div className="form-actions">
        {onDelete && (
          <button type="button" className="danger-link" onClick={onDelete}>
            Delete memory
          </button>
        )}
        <span className="muted small push-left">{saved ? 'Saved.' : note ? `Changed ${ago(note.updated_at)}` : 'Agents are told it as the memory budget allows.'}</span>
        <button className="primary" disabled={saving}>
          Save
        </button>
      </div>
      {history && name && (
        <NoteHistory
          name={name}
          onClose={() => setHistory(false)}
          onRestored={(n) => {
            show(n)
            setSaved(true)
            setHistory(false)
            onSaved()
          }}
        />
      )}
    </form>
  )
}

// NoteHistory lists the versions kept of note name, newest first: one shows
// as it was, and can be brought back.
function NoteHistory({ name, onClose, onRestored }: { name: string; onClose: () => void; onRestored: (n: MemoryFile) => void }) {
  const [versions, setVersions] = useState<NoteVersion[] | null>(null)
  const [shown, setShown] = useState<NoteVersion | null>(null)
  const [error, setError] = useState('')

  useEffect(() => {
    api.noteVersions(name).then(setVersions, (e: Error) => setError(e.message))
  }, [name])

  async function open(v: NoteVersion) {
    setError('')
    try {
      setShown(await api.noteVersion(name, v.id))
    } catch (err) {
      setError(errorText(err))
    }
  }

  async function restore(v: NoteVersion) {
    setError('')
    try {
      onRestored(await api.restoreNote(name, v.id))
    } catch (err) {
      setError(errorText(err))
    }
  }

  return (
    <Dialog title={`History of ${name}`} onClose={onClose} wide>
      {error && <p className="form-error">{error}</p>}
      {versions && versions.length === 0 && <p className="empty-note">No versions yet: Swarble keeps one each time it is saved.</p>}
      {shown ? (
        <>
          <p className="muted small">
            Saved {new Date(shown.created_at).toLocaleString()}
            {shown.saved_by && ` by ${shown.saved_by}`}
          </p>
          <pre className="diff">{shown.content}</pre>
          <div className="form-actions">
            <button type="button" className="ghost push-left" onClick={() => setShown(null)}>
              Back to the list
            </button>
            {versions?.[0]?.id !== shown.id && (
              <button type="button" className="primary" onClick={() => restore(shown)}>
                Bring this back
              </button>
            )}
          </div>
        </>
      ) : (
        <ul className="version-list">
          {versions?.map((v, i) => (
            <li key={v.id}>
              <button type="button" className="version-item" onClick={() => open(v)}>
                <strong>{i === 0 ? 'Now' : new Date(v.created_at).toLocaleString()}</strong>
                <span className="muted small">
                  {v.saved_by || 'from before versions were kept'} · {size(v.size)}
                  {i === 0 && ` · ${ago(v.created_at)}`}
                </span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </Dialog>
  )
}
