// The words of AgentForm.tsx: the page that edits an agent.
export const agentForm = {
  title: (name: string) => `Edit ${name}`,
  about: 'Its skills are on their own tab, and its memory on its own.',
  // The parts of the form, each in a card of its own.
  parts: {
    identity: 'Who it is',
    instructions: 'How it works',
    thinksWith: 'Thinks with',
    access: 'What it may do',
    integrations: 'Integrations',
    modules: 'Modules',
    team: 'Team',
    budget: 'Budget',
  },
  delete: (name: string) => `Delete ${name}`,
}
