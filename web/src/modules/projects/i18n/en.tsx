import type { ReactNode } from 'react'

// The Projects module's words in English, and the catalog every other
// language of the module matches: a group each, after the file or the
// component that shows them.
export const en = {
  // Its links in the main menu, and its tab of an agent's page (index.tsx).
  menu: {
    allProjects: 'All projects',
    myTasks: 'My tasks',
    agentTab: 'Tasks',
  },

  // The board's columns (api.ts).
  status: { todo: 'To do', doing: 'Doing', review: 'Review', done: 'Done' },

  // Who has a task (parts.tsx: Holder).
  holder: {
    agentLeft: 'An agent that left',
    personLeft: 'Someone who left',
    nobody: 'Nobody yet',
  },

  // Picking who has a task (parts.tsx: HolderSelect).
  holderSelect: {
    nobody: 'Nobody yet',
    agents: 'Agents',
    people: 'People',
  },

  // Making a project, or changing one (parts.tsx: ProjectDialog).
  projectDialog: {
    editTitle: 'Edit the project',
    newTitle: 'New project',
    name: 'Name',
    nameExample: 'Website launch',
    about: 'What it is for',
    aboutPlaceholder: 'Optional',
    cancel: 'Cancel',
    save: 'Save',
    make: 'Make it',
  },

  // Adding a task (parts.tsx: TaskDialog).
  taskDialog: {
    title: 'New task',
    what: 'What is to be done',
    whatExample: 'Write the about page',
    all: 'All one needs to know to do it',
    allPlaceholder: 'What it is for, what to look at, where to put what it makes. An agent asked to work on it is told all this.',
    givenTo: 'Given to',
    column: 'Column',
    help: 'Giving it to an agent doesn’t start its work: you ask it to on the task’s page.',
    cancel: 'Cancel',
    add: 'Add it',
  },

  // The projects (ProjectList.tsx).
  projectList: {
    title: 'Projects',
    newProject: 'New project',
    about:
      'The office’s work, in projects with tasks on a board. Give a task to an agent and ask it to work on it: it keeps the task up to date as it works, and you check it before it is done.',
    empty: 'No projects yet. Make one for work that belongs together, like a website launch or the next newsletter, and add its tasks.',
    noTasks: 'No tasks yet',
    /** A column's name and how many tasks it has, on a project's card: "To do 3". */
    count: (status: string, n: number) => `${status} ${n}`,
    /** when is how long ago: "5 min ago". */
    changed: (when: string) => `Changed ${when}`,
  },

  // A project's board (Board.tsx).
  board: {
    /** n is how many tasks the project has. */
    confirmDelete: (project: string, n: number) =>
      n === 1 ? `Delete ${project}, with its task? Its post stays.` : `Delete ${project}, with its ${n} tasks? Their posts stay.`,
    back: 'Projects',
    edit: 'Edit',
    newTask: 'New task',
    addTask: 'Add a task',
    deleteProject: 'Delete this project',
    working: 'Working',
  },

  // The tasks given to the person signed in (TaskList.tsx: MyTasks).
  myTasks: {
    title: 'My tasks',
    about: 'The tasks given to you, in every project, by column. The tasks given to an agent are on its page, under Tasks.',
    /** link is a link to the projects, its words allProjects. */
    empty: (link: ReactNode) => <>Nothing is given to you yet. Tasks are given on a project’s board: {link}.</>,
    allProjects: 'All projects',
  },

  // The Tasks tab of an agent's page (TaskList.tsx: AgentTasks).
  agentTasks: {
    /** agent is the agent's name; link is a link to the projects, its words allProjects. */
    empty: (agent: string, link: ReactNode) => (
      <>
        Nothing is given to {agent} yet. Give it a task on a project’s board, then ask it to work on it there: {link}.
      </>
    ),
    allProjects: 'All projects',
  },

  // A list of tasks by column (TaskList.tsx: TaskList).
  taskList: {
    /** when is how long ago: "5 min ago". */
    changed: (when: string) => `changed ${when}`,
    working: 'Working',
    /** n is how many of the tasks done the list doesn't show. */
    more: (n: number) => `And ${n} more done before.`,
  },

  // A task's page (TaskPage.tsx).
  taskPage: {
    /** title is the task's title. */
    confirmDelete: (title: string) => `Delete the task “${title}”, with its notes? The posts of its work stay.`,
    edit: 'Edit',
    noDescription: 'No description yet.',
    column: 'Column',
    givenTo: 'Given to',
    /** when is how long ago: "5 min ago". */
    added: (when: string) => `Added ${when}`,
    /** when is how long ago; by is who added it: a person's or an agent's name, or anAgent. */
    addedBy: (when: string, by: string) => `Added ${when} by ${by}`,
    anAgent: 'an agent',
    deleteTask: 'Delete this task',
  },

  // Asking the task's agent to work on it (TaskPage.tsx: Work).
  work: {
    working: 'Working',
    seeWork: 'See its work',
    /** agent is the agent's name. */
    anythingToAdd: (agent: string) => `Anything to add for ${agent}?`,
    morePlaceholder: 'Optional: it is told the task as it is written.',
    cancel: 'Cancel',
    ask: 'Ask it',
    /** agent is the agent's name. */
    askAgain: (agent: string) => `Ask ${agent} again`,
    /** agent is the agent's name. */
    askToWork: (agent: string) => `Ask ${agent} to work on it`,
    giveFirst: 'Give it to an agent to ask it to work on it.',
  },

  // Changing a task's title and description (TaskPage.tsx: EditTask).
  editTask: {
    what: 'What is to be done',
    all: 'All one needs to know to do it',
    cancel: 'Cancel',
    save: 'Save',
  },

  // The task's notes (TaskPage.tsx: Notes).
  notes: {
    title: 'Notes',
    agentLeft: 'An agent that left',
    personLeft: 'Someone who left',
    post: 'Post',
    note: 'A note',
    placeholder: 'Add a note: what you checked, what it still needs…',
    add: 'Add note',
  },
}
