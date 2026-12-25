// The words of Files.tsx: the company's files, a folder at a time, a file
// shown, and the question before deleting one.
export const files = {
  folder: 'Folder',
  root: 'Files',
  uploadHere: 'Upload here',
  uploadFiles: 'Upload files',
  emptyFolder: 'This folder is empty.',
  empty: 'Nothing here yet. Drop files here to upload them, or attach them to a task. What agents make shows here too.',
  delete: (name: string) => `Delete ${name}`,
  /** The facts of a file: its path, its size ("4 KB"), and when it changed ("5 min ago"). */
  facts: (path: string, size: string, ago: string) => `${path} · ${size} · changed ${ago}`,
  deleteFolder: 'This folder goes, with everything in it, for everyone in the office.',
  deleteFile: 'It goes for everyone in the office, people and agents.',

  // A file shown in the page.
  preview: {
    label: 'File preview',
    download: 'Download',
    tooLarge: 'This file is too large to show here: download it.',
    notText: 'This file isn’t text: download it.',
  },

  // The question before deleting a file.
  confirmDelete: {
    title: (name: string) => `Delete ${name}?`,
    cantUndo: 'This can’t be undone.',
  },
}
