// The words of Runs.tsx: an agent's Activities tab, and the box that posts
// a task, or a message to the people.
export const runs = {
  empty: (agent: string) => `Nothing yet. Give ${agent} its first task above, or run one of its skills.`,

  // The box that posts a new task, or on Home a message to the people.
  composer: {
    pickerTitle: 'Whom it is for: an agent, or the people',
    to: 'To',
    people: 'People: no agent answers',
    /** name is the first name of one of the people, as an example of naming someone. */
    sayToPeopleNaming: (name: string) => `Say something to the people: @${name} names someone…`,
    sayToPeople: 'Say something to the people…',
    post: 'Post',
    noAgent: 'There is no agent to give a task to yet.',
    makeAgent: 'Make an agent',
    giveTask: (agent: string) => `Give ${agent} a task…`,
  },

  // A box to write a task or a reply in.
  form: {
    newTask: 'New task',
    peopleToName: 'People to name',
    removeFile: (file: string) => `Remove ${file}`,
    attachFiles: 'Attach files',
  },
}
