import { useCallback, useEffect, useMemo, useState } from 'react'
import { api, fileURL, type CompanyFile } from './api'
import { ConfirmDelete, FilePreview, Files } from './Files'
import { ago, isImage, size } from './format'
import { FileIcon, TrashIcon } from './icons'
import { PageHead, useStored } from './ui'
import { useMe } from './peopleContext'
import { can } from './roles'

// maxRecent is the most files the server lists as recent.
const maxRecent = 2000

// CompanyFiles is the page of the company's files, in the main menu: the one folder
// that every person and agent of the office shares, where people upload and
// agents put what they make. It shows the folder a folder at a time, or
// every file, the newest first, found by name and by kind.
export function CompanyFiles({ folder }: { folder?: string }) {
  const [view, setView] = useStored('swarble.files.view', ['folders', 'recent'] as const, 'folders')
  return (
    <section className="settings-section">
      <PageHead
        title="Files"
        actions={
          <div className="segmented" role="group" aria-label="View">
            <button type="button" aria-pressed={view === 'folders'} onClick={() => setView('folders')}>
              Folders
            </button>
            <button type="button" aria-pressed={view === 'recent'} onClick={() => setView('recent')}>
              Recent
            </button>
          </div>
        }
      >
        The company’s files, in one folder that everyone in the office shares, people and agents: what you upload or attach to
        a task, and what agents make. Every agent reads and writes them.
        {folder && (
          <>
            {' '}
            On the server they are in <code>{folder}</code>.
          </>
        )}
      </PageHead>
      {view === 'folders' ? <Files /> : <RecentFiles />}
    </section>
  )
}

// RecentFiles lists the company's files, in every folder, the newest first,
// to find one by name and by kind, and shows the one picked.
function RecentFiles() {
  const editor = can(useMe(), 'editor')
  const [files, setFiles] = useState<CompanyFile[] | null>(null)
  const [query, setQuery] = useState('')
  const [kind, setKind] = useStored('swarble.files.kind', ['all', 'images', 'other'] as const, 'all')
  const [picked, setPicked] = useState<CompanyFile | null>(null)
  const [deleting, setDeleting] = useState<CompanyFile | null>(null)
  const [error, setError] = useState('')

  const load = useCallback(() => api.recentFiles().then(setFiles, (e: Error) => setError(e.message)), [])
  useEffect(() => {
    load()
  }, [load])

  const shown = useMemo(() => {
    const q = query.trim().toLowerCase()
    return (files ?? []).filter((f) => (kind === 'all' || (kind === 'images') === isImage(f.name)) && (!q || f.path.toLowerCase().includes(q)))
  }, [files, query, kind])

  return (
    <>
      <div className="files-filters">
        <input type="search" value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Find a file by name" aria-label="Find a file by name" />
        <div className="segmented" role="group" aria-label="Kind">
          {(['all', 'images', 'other'] as const).map((k) => (
            <button key={k} type="button" aria-pressed={kind === k} onClick={() => setKind(k)}>
              {k === 'all' ? 'All' : k === 'images' ? 'Images' : 'Other files'}
            </button>
          ))}
        </div>
      </div>
      {error && <p className="form-error">{error}</p>}
      <div className={`files${picked ? '' : ' single'}`}>
        <div className="rows">
          {files && shown.length === 0 && (
            <p className="empty-note" style={{ border: 0 }}>
              {files.length ? 'No file is like that.' : 'No files yet. What agents make, and what you give them, shows here.'}
            </p>
          )}
          {shown.map((f) => (
            <div key={f.path} className="file-row" aria-current={picked?.path === f.path ? 'true' : undefined}>
              <button className="file-name" onClick={() => setPicked(f)}>
                {isImage(f.name) ? <img className="thumb" src={fileURL(f.path)} alt="" loading="lazy" /> : <FileIcon />}
                <span className="nav-text">
                  <span className="clamp-1">{f.name}</span>
                  <small className="clamp-1">{f.path}</small>
                </span>
              </button>
              <span className="file-meta">
                {size(f.size)} · {ago(f.modified_at)}
              </span>
              {editor && (
                <button className="icon-btn" aria-label={`Delete ${f.name}`} title="Delete" onClick={() => setDeleting(f)}>
                  <TrashIcon />
                </button>
              )}
            </div>
          ))}
          {files && files.length >= maxRecent && <p className="muted small">The 2,000 newest files show.</p>}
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
          what="It goes for everyone in the office, people and agents."
          onClose={() => setDeleting(null)}
          onDelete={async () => {
            await api.deleteFile(deleting.path)
            if (picked?.path === deleting.path) setPicked(null)
            setDeleting(null)
            load()
          }}
        />
      )}
    </>
  )
}
