// The words of AgentPage.tsx: an agent's page, its tabs, and deleting it.
export const agentPage = {
  // Why it can't run, after what it lacks.
  cantRun: 'This agent can’t run until then.',
  setUp: 'Set it up in Settings → AI.',
  askAdmin: 'Ask an admin to set it up.',

  // Its tabs.
  sections: 'Agent sections',
  tabs: {
    activities: 'Activities',
    skills: 'Skills',
    schedules: 'Schedules',
    memory: 'Memory',
  },
  noModule: 'This module is off, or Swarble has no such module.',

  // Deleting it.
  deleteTitle: (name: string) => `Delete ${name}?`,
  delete: (name: string) => `Delete ${name}`,
  deleteWhat:
    'Its folder goes, with its instructions and skills; its workspace, with its memory and scratch files; and its runs. What it made for people stays in the company’s files. This can’t be undone.',
}
