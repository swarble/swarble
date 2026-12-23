import { useCallback, useEffect, useRef, useState, type DragEvent } from 'react'
import { api, fileURL, type CompanyFile } from './api'
import { ago, size } from './format'
import { DownloadIcon, FileIcon, FolderIcon, TrashIcon, UploadIcon } from './icons'
import { Dialog, errorText } from './ui'
import { useMe } from './peopleContext'
import { can } from './roles'

// previewLimit is the largest file shown in the page; larger ones download.
const previewLimit = 1 << 20

const images = /\.(png|jpe?g|gif|webp)$/i

// Files shows the company's files, which every person and agent of the
// office shares, a folder at a time: what agents made, and what people gave
// them; files to upload, picked or dropped; and the file picked, shown as
// text or a picture.
export function Files() {
  const editor = can(useMe(), 'editor')
  const [dir, setDir] = useState('')
  const [files, setFiles] = useState<CompanyFile[] | null>(null)
  const [picked, setPicked] = useState<CompanyFile | null>(null)
  const [deleting, setDeleting] = useState<CompanyFile | null>(null)
  const [uploading, setUploading] = useState(false)
  const [over, setOver] = useState(false)
  const [error, setError] = useState('')
  const picker = useRef<HTMLInputElement>(null)

  const load = useCallback(() => {
    api.files(dir).then(setFiles, (e: Error) => setError(e.message))
  }, [dir])
  useEffect(() => {
    setFiles(null)
    load()
  }, [load])

  async function upload(list: FileList | null) {
    if (!list?.length) return
    setUploading(true)
    setError('')
    try {
      await api.uploadFiles(dir, Array.from(list))
      load()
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

  const parts = dir ? dir.split('/') : []

  return (
    <>
      <div className="files-bar">
        <nav className="crumbs" aria-label="Folder">
          <button onClick={() => setDir('')}>Files</button>
          {parts.map((p, i) => (
            <span key={i}>
              /<button onClick={() => setDir(parts.slice(0, i + 1).join('/'))}>{p}</button>
            </span>
          ))}
        </nav>
        <input ref={picker} type="file" multiple hidden onChange={(e) => (upload(e.target.files), (e.target.value = ''))} />
        <button className="ghost small-btn" onClick={() => picker.current?.click()} disabled={uploading}>
          <UploadIcon size={15} /> {uploading ? 'Uploading…' : dir ? 'Upload here' : 'Upload files'}
        </button>
      </div>
      {error && <p className="form-error">{error}</p>}
      <div className={`files${picked ? '' : ' single'}`}>
        <div
          className={`rows drop-zone${over ? ' is-over' : ''}`}
          onDragOver={(e) => {
            e.preventDefault()
            setOver(true)
          }}
          onDragLeave={() => setOver(false)}
          onDrop={drop}
        >
          {files?.length === 0 && (
            <p className="empty-note" style={{ border: 0 }}>
              {dir ? 'This folder is empty.' : 'Nothing here yet. Drop files here to upload them, or attach them to a task. What agents make shows here too.'}
            </p>
          )}
          {files?.map((f) => (
            <div key={f.path} className="file-row" aria-current={picked?.path === f.path ? 'true' : undefined}>
              <button className="file-name" onClick={() => (f.dir ? setDir(f.path) : setPicked(f))}>
                {f.dir ? <FolderIcon /> : <FileIcon />}
                <span className="clamp-1">{f.name}</span>
              </button>
              <span className="file-meta">{f.dir ? '' : `${size(f.size)} · `}{ago(f.modified_at)}</span>
              {editor && (
                <button className="icon-btn" aria-label={`Delete ${f.name}`} title="Delete" onClick={() => setDeleting(f)}>
                  <TrashIcon />
                </button>
              )}
            </div>
          ))}
        </div>
        {picked && (
          <FilePreview
            name={picked.name}
            facts={`${picked.path} · ${size(picked.size)} · changed ${ago(picked.modified_at)}`}
            size={picked.size}
            url={fileURL(picked.path)}
            download={fileURL(picked.path, true)}
          />
        )}
      </div>
      {deleting && (
        <ConfirmDelete
          name={deleting.name}
          what={deleting.dir ? 'This folder goes, with everything in it, for everyone in the office.' : 'It goes for everyone in the office, people and agents.'}
          onClose={() => setDeleting(null)}
          onDelete={async () => {
            await api.deleteFile(deleting.path)
            if (picked?.path.startsWith(deleting.path)) setPicked(null)
            setDeleting(null)
            load()
          }}
        />
      )}
    </>
  )
}

// FilePreview shows a file: as a picture, or as text; one too large or not
// text, only to download.
export function FilePreview({ name, facts, size: bytes, url, download }: { name: string; facts: string; size: number; url: string; download: string }) {
  const [text, setText] = useState<string | null>(null)
  const image = images.test(name)

  useEffect(() => {
    setText(null)
    if (image || bytes > previewLimit) return
    let gone = false
    fetch(url).then(async (res) => {
      const type = res.headers.get('Content-Type') ?? ''
      if (!gone) setText(res.ok && type.startsWith('text/') ? await res.text() : '')
    })
    return () => {
      gone = true
    }
  }, [url, image, bytes])

  return (
    <section className="card preview" aria-label="File preview">
      <header className="preview-head">
        <div>
          <strong className="clamp-1">{name}</strong>
          <span className="muted small">{facts}</span>
        </div>
        <a className="ghost small-btn" href={download}>
          <DownloadIcon size={15} /> Download
        </a>
      </header>
      {image ? (
        <img src={url} alt={name} />
      ) : bytes > previewLimit ? (
        <p className="muted">This file is too large to show here: download it.</p>
      ) : text === null ? (
        <p className="muted">Opening…</p>
      ) : text === '' ? (
        <p className="muted">This file isn’t text: download it.</p>
      ) : (
        <pre className="file-text">{text}</pre>
      )}
    </section>
  )
}

// ConfirmDelete asks before deleting a file, saying what it means.
export function ConfirmDelete({ name, what, onClose, onDelete }: { name: string; what: string; onClose: () => void; onDelete: () => Promise<void> }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function remove() {
    setBusy(true)
    try {
      await onDelete()
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }
  return (
    <Dialog
      title={`Delete ${name}?`}
      onClose={onClose}
      footer={
        <>
          <button className="ghost" onClick={onClose}>
            Cancel
          </button>
          <button className="danger-btn" onClick={remove} disabled={busy}>
            Delete
          </button>
        </>
      }
    >
      <p>{what} This can’t be undone.</p>
      {error && <p className="form-error">{error}</p>}
    </Dialog>
  )
}
