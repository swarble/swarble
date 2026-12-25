import { useCallback, useEffect, useRef, useState, type DragEvent, type FormEvent } from 'react'
import { api, memoryURL, type Agent, type Librarian, type MemoryFile, type MemoryPlan, type NoteVersion, type Suggestion } from './api'
import { go } from './App'
import { ConfirmDelete, FilePreview } from './Files'
import { ago, isImage, plain, size } from './format'
import { locale, t } from './i18n'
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
const extension = (name: string) => (name.includes('.') ? name.split('.').at(-1)!.toUpperCase().slice(0, 4) : t.memory.card.noExtension)

// toldAs says how agents are told of a note or file, as plan has it.
function toldAs(plan: MemoryPlan | null, name: string): { label: string; tone: string; title: string } | null {
  if (!plan) return null
  if (plan.full.includes(name)) return { label: t.memory.told.full, tone: 'done', title: t.memory.told.fullAbout }
  if (plan.index.includes(name)) return { label: t.memory.told.index, tone: '', title: t.memory.told.indexAbout }
  return { label: t.memory.told.searched, tone: 'queued', title: t.memory.told.searchedAbout }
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
          <ChevronLeftIcon size={14} /> {t.memory.title}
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
          <ChevronLeftIcon size={14} /> {t.memory.title}
        </a>
        {name && !picked ? (
          <p className="empty-note">{files ? t.memory.noSuch(name) : t.common.opening}</p>
        ) : picked && !picked.note ? (
          <>
            <FilePreview
              name={picked.name}
              facts={t.memory.uploaded(size(picked.size), ago(picked.updated_at))}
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
        title={t.memory.title}
        actions={
          <>
            <input ref={picker} type="file" multiple hidden onChange={(e) => (upload(e.target.files), (e.target.value = ''))} />
            <button className="ghost" onClick={() => picker.current?.click()} disabled={uploading}>
              <UploadIcon /> {uploading ? t.common.uploading : t.memory.uploadFiles}
            </button>
            {editor && (
              <a className="primary" href={`${base}/new`}>
                <PlusIcon /> {t.memory.newMemory}
              </a>
            )}
          </>
        }
      >
        {t.memory.about}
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
            <p>{t.memory.empty}</p>
            <a className="primary" href={`${base}/new`}>
              <PlusIcon /> {t.memory.newMemory}
            </a>
          </div>
        )}
        {files && files.length > 0 && (
          <a className="memory-card memory-new" href={`${base}/new`}>
            <PlusIcon size={22} />
            <strong>{t.memory.newMemory}</strong>
            <small className="muted">{t.memory.orDrop}</small>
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
                      <NoteIcon size={14} /> {t.memory.card.note}
                    </span>
                    {f.description && <span className="memory-card-about clamp-1">{f.description}</span>}
                    <span className="memory-card-preview">{plain((f.preview ?? '').replace(/^\s*#[^\n]*\n/, '')) || t.memory.card.empty}</span>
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
                <button className="icon-btn memory-card-delete" aria-label={t.memory.card.delete(f.name)} title={t.common.delete} onClick={() => setDeleting(f)}>
                  <TrashIcon />
                </button>
              )}
            </div>
          )
        })}
      </div>
      <p className="muted small">{t.memory.folderAbout(<code>memory/</code>) /* i18n-ignore */}</p>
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
        <strong>{t.memory.budget.told(size(plan.used), size(plan.budget.company))}</strong>
        <span className="muted small">
          {t.memory.budget.shares(plan.full.length, indexed, plan.more)} {t.memory.budget.smallerModels}
        </span>
      </div>
      <div className="memory-budget-bar" role="meter" aria-valuemin={0} aria-valuemax={100} aria-valuenow={share} aria-label={t.memory.budget.label}>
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
      setNotice({ ok: true, text: t.memory.librarian.onIt })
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
          <h2>{t.memory.librarian.title}</h2>
          <p className="muted small">{t.memory.librarian.about}</p>
        </div>
        {admin && <Switch checked={l.on} disabled={busy || (!l.on && !agentId)} onChange={(on) => save(on)} label={l.on ? t.common.on : t.common.off} />}
      </div>
      <div className="librarian-row">
        {admin ? (
          <label className="field librarian-agent">
            <span>{t.memory.librarian.agent}</span>
            <select value={agentId} onChange={(e) => (setAgentId(e.target.value), l.on && e.target.value && save(true, e.target.value))} disabled={busy}>
              <option value="">{t.memory.librarian.pickAgent}</option>
              {agents.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name}
                </option>
              ))}
            </select>
          </label>
        ) : (
          <span className="muted small">{l.on && agent ? t.memory.librarian.is(agent.name) : t.memory.librarian.adminTurnsOn}</span>
        )}
        <span className="muted small librarian-when">
          {l.on && l.next_at ? t.memory.librarian.nextReview(new Date(l.next_at).toLocaleDateString(locale())) : t.common.off}
          {l.last_run_id > 0 && (
            <>
              {' · '}
              <a href={`#/posts/${l.last_run_id}`}>{t.memory.librarian.lastReview}</a>
            </>
          )}
        </span>
        {admin && (
          <button type="button" className="ghost" onClick={review} disabled={busy || !agentId || agentId !== l.agent_id}>
            {t.memory.librarian.reviewNow}
          </button>
        )}
        <a className={open > 0 ? 'primary' : 'ghost'} href={`${base}/suggestions`}>
          {open > 0 ? t.memory.librarian.open(open) : t.memory.librarian.suggestions}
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
      <PageHead title={t.memory.suggestions.title}>{t.memory.suggestions.about}</PageHead>
      {error && <p className="form-error">{error}</p>}
      {list && open.length === 0 && <p className="empty-note">{t.memory.suggestions.none}</p>}
      {open.map((g) => (
        <article key={g.id} className="card suggestion">
          <header className="suggestion-head">
            <h2>{suggestionTitle(g)}</h2>
            <span className="muted small">
              {ago(g.created_at)}
              {g.run_id > 0 && (
                <>
                  {' · '}
                  <a href={`#/posts/${g.run_id}`}>{t.memory.suggestions.itsReview}</a>
                </>
              )}
            </span>
          </header>
          <p className="suggestion-reason">{g.reason}</p>
          {g.kind === 'note' && (
            <>
              {g.description && <p className="muted small">{t.memory.suggestions.description(g.description)}</p>}
              <Diff before={g.current} after={g.content ?? ''} />
            </>
          )}
          {g.kind === 'delete' && <Diff before={g.current} after="" />}
          {g.kind === 'describe' && <Diff before={g.current} after={g.description ?? ''} />}
          <div className="form-actions">
            <button type="button" className="ghost push-left" onClick={() => decide(g, false)} disabled={busy !== 0}>
              {t.memory.suggestions.decline}
            </button>
            <button type="button" className="primary" onClick={() => decide(g, true)} disabled={busy !== 0}>
              {t.memory.suggestions.accept}
            </button>
          </div>
        </article>
      ))}
      {decided.length > 0 && (
        <>
          <h3 className="section-label">{t.memory.suggestions.decidedLately}</h3>
          <ul className="suggestion-log">
            {decided.map((g) => (
              <li key={g.id} className="muted small">
                {t.memory.suggestions.decided(suggestionTitle(g), g.status === 'accepted', g.decided_by, ago(g.decided_at))}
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
      return t.memory.suggestions.remove(g.name)
    case 'describe':
      return t.memory.suggestions.describe(g.name)
  }
  return g.current ? t.memory.suggestions.change(g.name) : t.memory.suggestions.create(g.name)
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
      what={t.memory.deleteWhat}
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
      setNotice({ ok: true, text: t.common.saved })
      onSaved()
    } catch (err) {
      setNotice({ ok: false, text: errorText(err) })
    }
    setSaving(false)
  }

  return (
    <form className="card form" onSubmit={save}>
      <label className="field">
        <span>{t.memory.whatItIs}</span>
        <input
          value={text}
          maxLength={300}
          onChange={(e) => (setText(e.target.value), setNotice(null))}
          placeholder={t.memory.file.example}
        />
        <span className="field-help">
          {t.memory.file.help}
          {by === 'librarian' && ` ${t.memory.file.byLibrarian}`}
        </span>
      </label>
      {notice && <p className={notice.ok ? 'form-ok' : 'form-error'}>{notice.text}</p>}
      <div className="form-actions">
        <button className="primary" disabled={saving || text === (file.description ?? '')}>
          {t.common.save}
        </button>
      </div>
    </form>
  )
}

// alwaysChoices are how agents may be told of a note: its "always".
const alwaysChoices = () =>
  [
    { value: 'auto', label: t.memory.note.always.auto, help: t.memory.note.always.autoHelp },
    { value: 'yes', label: t.memory.note.always.yes, help: t.memory.note.always.yesHelp },
    { value: 'no', label: t.memory.note.always.no, help: t.memory.note.always.noHelp },
  ] as const
type AlwaysChoice = ReturnType<typeof alwaysChoices>[number]['value']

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
      setError(t.memory.note.nameMissing)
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
            {t.memory.note.history}
          </button>
        </div>
      ) : (
        <label className="field">
          <span>{t.memory.newMemory}</span>
          <input value={newName} onChange={(e) => setNewName(e.target.value)} placeholder={t.memory.note.nameExample} required autoFocus />
          <span className="field-help">{newName ? t.memory.note.savedAs(noteName(newName) || '…') : t.memory.note.nameHelp}</span>
        </label>
      )}
      <div className="note-editor-fields">
        <label className="field">
          <span>{t.memory.whatItIs}</span>
          <input
            value={description}
            maxLength={300}
            onChange={(e) => (setDescription(e.target.value), changed())}
            placeholder={t.memory.note.descriptionExample}
          />
          <span className="field-help">{t.memory.note.descriptionHelp}</span>
        </label>
        <label className="field">
          <span>{t.memory.note.told}</span>
          <select value={always} onChange={(e) => (setAlways(e.target.value as AlwaysChoice), changed())}>
            {alwaysChoices().map((c) => (
              <option key={c.value} value={c.value}>
                {c.label}
              </option>
            ))}
          </select>
          <span className="field-help">{alwaysChoices().find((c) => c.value === always)?.help}</span>
        </label>
      </div>
      <label className="field">
        <span>{t.memory.note.inMarkdown}</span>
        <textarea
          value={content}
          onChange={(e) => {
            setContent(e.target.value)
            changed()
          }}
          placeholder={t.memory.note.contentExample}
        />
      </label>
      {error && <p className="form-error">{error}</p>}
      <div className="form-actions">
        {onDelete && (
          <button type="button" className="danger-link" onClick={onDelete}>
            {t.memory.note.remove}
          </button>
        )}
        <span className="muted small push-left">{saved ? t.common.saved : note ? t.memory.note.changed(ago(note.updated_at)) : t.memory.note.toldAsBudget}</span>
        <button className="primary" disabled={saving}>
          {t.common.save}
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
    <Dialog title={t.memory.history.title(name)} onClose={onClose} wide>
      {error && <p className="form-error">{error}</p>}
      {versions && versions.length === 0 && <p className="empty-note">{t.memory.history.none}</p>}
      {shown ? (
        <>
          <p className="muted small">{t.memory.history.saved(new Date(shown.created_at).toLocaleString(locale()), shown.saved_by)}</p>
          <pre className="diff">{shown.content}</pre>
          <div className="form-actions">
            <button type="button" className="ghost push-left" onClick={() => setShown(null)}>
              {t.memory.history.back}
            </button>
            {versions?.[0]?.id !== shown.id && (
              <button type="button" className="primary" onClick={() => restore(shown)}>
                {t.memory.history.restore}
              </button>
            )}
          </div>
        </>
      ) : (
        <ul className="version-list">
          {versions?.map((v, i) => (
            <li key={v.id}>
              <button type="button" className="version-item" onClick={() => open(v)}>
                <strong>{i === 0 ? t.memory.history.now : new Date(v.created_at).toLocaleString(locale())}</strong>
                <span className="muted small">
                  {v.saved_by || t.memory.history.beforeVersions} · {size(v.size)}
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
