import type { ReactNode } from 'react'

// The words of Memory.tsx: the company memory, in the settings: its
// memories and files, how much of it agents are told, the librarian and its
// suggestions, and the versions of a memory.
export const memory = {
  title: 'Memory',
  about:
    'What every agent knows about the company: memories you write, and files such as a price list or a brand guide. Before every task, agents are told the memories that fit and a line of the rest, and read or search the rest when a task needs it.',
  uploadFiles: 'Upload files',
  newMemory: 'New memory',
  orDrop: 'or drop files anywhere here',
  empty:
    'Nothing yet. Write down what a new teammate would need to know, such as what the company does and how it talks, or drop files here.',
  /** folder is the memory's folder on the server, as code: memory/. */
  folderAbout: (folder: ReactNode) => (
    <>
      It is the server’s {folder} folder. Agents read it but can’t change it. A memory marked “Every task” is told to every agent in
      full; the others by their description, or their first line, in an index. What each agent learned in its own work is on its page.
    </>
  ),
  noSuch: (name: string) => `There is no ${name} in the memory.`,
  /** The facts of an uploaded file: its size ("4 KB") and when ("5 min ago"). */
  uploaded: (size: string, ago: string) => `${size} · uploaded ${ago}`,
  whatItIs: 'What it is',
  deleteWhat: 'Agents won’t know it anymore.',

  // A card of the grid: a memory, or a file.
  card: {
    note: 'Memory',
    empty: 'Empty.',
    /** The kind of a file whose name has no extension, where a PDF says "PDF". */
    noExtension: 'FILE',
    delete: (name: string) => `Delete ${name}`,
  },

  // How agents are told of a memory or file, as its card's badge says it,
  // and what that means.
  told: {
    full: 'Every task',
    fullAbout: 'Agents are told all of it before every task.',
    index: 'Index',
    indexAbout: 'Agents are told a line of it before every task, and read or search it when a task needs it.',
    searched: 'Searched',
    searchedAbout: 'It doesn’t fit in the index: agents find it when they search the memory.',
  },

  // The bar of how much of the memory agents are told before every task.
  budget: {
    /** used is how much agents are told, of budget, the company memory's: "4 KB". */
    told: (used: string, budget: string) => `Before every task, agents are told ${used} of the ${budget} the company memory has`,
    /** full memories are told in full, indexed more by a line each, and more only when agents search. */
    shares: (full: number, indexed: number, more: number) =>
      `${full} ${full === 1 ? 'memory' : 'memories'} in full` +
      (indexed > 0 ? `, a line each of ${indexed} more` : '') +
      (more > 0 ? `; ${more} only when they search` : '') +
      '.',
    smallerModels: 'Agents on models with a smaller context window, such as local ones, are told less.',
    label: 'Memory budget used',
  },

  // The librarian: the agent that reviews the memory.
  librarian: {
    title: 'Librarian',
    about:
      'Once a week, an agent of yours reviews the memory: it describes the files nobody described, and suggests changes where memories disagree, are out of date, or miss what the agents learned in their work. It changes nothing itself: you accept or decline what it suggests.',
    agent: 'Agent',
    pickAgent: 'Pick an agent',
    is: (agent: string) => `${agent} is the librarian.`,
    adminTurnsOn: 'An admin turns the librarian on.',
    /** date is the day of the next review, written. */
    nextReview: (date: string) => `Next review ${date}`,
    lastReview: 'last review',
    reviewNow: 'Review now',
    onIt: 'The librarian is on it.',
    suggestions: 'Suggestions',
    /** n suggestions wait for someone to decide. */
    open: (n: number) => `${n} ${n === 1 ? 'suggestion' : 'suggestions'}`,
  },

  // The librarian's suggestions, to accept or decline.
  suggestions: {
    title: 'The librarian’s suggestions',
    about:
      'What the librarian suggests changing in the memory. Accepting one changes the memory as it says; every change to a memory is kept in its history, to go back to.',
    none: 'Nothing to decide. The librarian’s next review may suggest something.',
    itsReview: 'its review',
    description: (text: string) => `Description: ${text}`,
    decline: 'Decline',
    accept: 'Accept',
    decidedLately: 'Decided lately',
    /** What was decided of suggestion title, by whom (empty for someone who left), and ago when: "5 min ago". */
    decided: (title: string, accepted: boolean, by: string, ago: string) =>
      `${title}: ${accepted ? 'accepted' : 'declined'} by ${by || 'someone who left'}, ${ago}`,
    // What a suggestion changes, of the memory or file name.
    remove: (name: string) => `Delete ${name}`,
    describe: (name: string) => `Describe ${name}`,
    change: (name: string) => `Change ${name}`,
    create: (name: string) => `New memory ${name}`,
  },

  // What an uploaded file is, in a line.
  file: {
    example: 'Our prices, plan by plan: read it for any question about prices',
    help: 'A line for the index agents are told before every task, so that they know when to read it.',
    byLibrarian: 'The librarian wrote it.',
  },

  // The editor of a memory.
  note: {
    nameMissing: 'Give the memory a name, like about-us.',
    history: 'History',
    nameExample: 'about-us',
    /** name is the file the memory is saved as: about-us.md. */
    savedAs: (name: string) => `Saved as ${name}`,
    nameHelp: 'Its name, like about-us or tone-of-voice.',
    descriptionExample: 'Our prices, plan by plan',
    descriptionHelp: 'A line for the index agents are told; its first line if you leave it empty.',
    told: 'Agents are told it',
    // How agents may be told of a memory, and what each means.
    always: {
      auto: 'When it fits',
      autoHelp: 'In full while the memory budget has room, or else by its line in the index. Most memories are this.',
      yes: 'In every task',
      yesHelp: 'Always in full, before every task: for what every agent must know, such as who the company is. Keep these short.',
      no: 'When a task needs it',
      noHelp: 'Only its line in the index: agents read or search it when a task needs it. For long or rarely needed memories.',
    },
    inMarkdown: 'In Markdown',
    contentExample: '# About us\n\nWhat the company does, for whom, and how it talks.',
    remove: 'Delete memory',
    changed: (ago: string) => `Changed ${ago}`,
    toldAsBudget: 'Agents are told it as the memory budget allows.',
  },

  // The versions kept of a memory.
  history: {
    title: (name: string) => `History of ${name}`,
    none: 'No versions yet: Swarble keeps one each time it is saved.',
    /** when is the time it was saved, written; by who saved it, or empty. */
    saved: (when: string, by: string) => `Saved ${when}${by ? ` by ${by}` : ''}`,
    back: 'Back to the list',
    restore: 'Bring this back',
    now: 'Now',
    beforeVersions: 'from before versions were kept',
  },
}
