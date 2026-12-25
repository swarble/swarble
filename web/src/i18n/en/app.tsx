import type { ReactNode } from 'react'

// The words of App.tsx: the pages it shows when there is nothing else to,
// the sidebar with the main menu and the settings' sections, and the menu of
// the person signed in.
export const app = {
  /** error is why, as the browser says it. It shows before the company's language is known. */
  unreachable: (error: string) => `Swarble can’t be reached: ${error}`,

  // Pages that aren't there, or not for this person.
  noSuchPage: 'There is no such page.',
  editorsMakeAgents: 'Only an editor or an admin makes agents.',
  noSuchAgent: 'There is no such agent.',
  noSuchModule: 'Swarble has no such module.',
  moduleOff: (module: string) => `The ${module} module is off.`,
  /** link is the link to the modules' settings (modulesLink). */
  turnOnIn: (link: ReactNode) => <>Turn it on in {link}.</>,
  /** link is the link to the modules' settings (modulesLink). */
  adminTurnsOnIn: (link: ReactNode) => <>An admin turns it on in {link}.</>,
  modulesLink: 'Settings → Modules',

  // The main menu, in the sidebar.
  menu: {
    home: 'Home',
    office: 'Office',
    artifacts: 'Artifacts',
    schedules: 'Schedules',
    files: 'Files',
    agents: 'Agents',
    noAgents: 'No agents yet.',
    /** What an agent is doing, by the dot beside its name. */
    status: { working: 'working', queued: 'queued', idle: 'idle', failed: 'failed' },
    updateOut: (version: string) => `Swarble ${version} is out`,
    appUpdateOut: (version: string) => `Swarble for Mac ${version} is out`,
    update: 'Update',
  },

  // The sidebar in the settings: the way back, and the sections, in groups.
  settingsNav: {
    label: 'Settings',
    back: 'Back to Home',
    groups: { company: 'Company', agents: 'Agents', you: 'You' },
    sections: {
      company: 'Company',
      people: 'People',
      memory: 'Memory',
      modules: 'Modules',
      updates: 'Updates',
      ai: 'AI',
      access: 'Computer access',
      repositories: 'Code repositories',
      integrations: 'Integrations',
      secrets: 'Secrets',
      account: 'My account',
    },
  },

  // The person signed in, at the foot of the sidebar, and their menu.
  me: {
    settings: 'Settings',
    account: 'My account',
    signOut: 'Sign out',
  },
}
