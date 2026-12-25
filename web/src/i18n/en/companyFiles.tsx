import type { ReactNode } from 'react'

// The words of CompanyFiles.tsx: the page of the company's files, a folder
// at a time or the newest first.
export const companyFiles = {
  title: 'Files',
  view: 'View',
  folders: 'Folders',
  recent: 'Recent',
  about:
    'The company’s files, in one folder that everyone in the office shares, people and agents: what you upload or attach to a task, and what agents make. Every agent reads and writes them.',
  /** folder is the files' folder on the server, as code. */
  onServer: (folder: ReactNode) => <>On the server they are in {folder}.</>,

  // Every file, the newest first.
  find: 'Find a file by name',
  kind: 'Kind',
  kinds: { all: 'All', images: 'Images', other: 'Other files' },
  noMatch: 'No file is like that.',
  empty: 'No files yet. What agents make, and what you give them, shows here.',
  delete: (name: string) => `Delete ${name}`,
  /** n is the most files listed, written: "2,000". */
  newest: (n: string) => `The ${n} newest files show.`,
  /** The facts of a file: its path, its size ("4 KB"), and when it changed ("5 min ago"). */
  facts: (path: string, size: string, ago: string) => `${path} · ${size} · changed ${ago}`,
  deleteWhat: 'It goes for everyone in the office, people and agents.',
}
