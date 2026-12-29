import type { ReactNode } from 'react'

// The words of Access.tsx: Settings → Computer access, what agents may do on
// the computer Swarble runs on.
export const access = {
  title: 'Computer access',
  about: 'What agents may do on the computer Swarble runs on. Nobody approves an agent’s steps while it works: these are its limits.',
  saved: 'Saved. Runs from now on get it.',
  recommended: 'Recommended',

  // Where agents read and write files.
  files: {
    title: 'Files',
    workspace: 'Their own workspace and the company’s files',
    workspaceAbout: 'Each agent works in a folder of its own, and in the files everyone shares.',
    anywhere: 'Anywhere on this computer',
    anywhereAbout: 'Also any other folder, by its full path: your projects, say. Swarble’s data and the other agents’ folders stay out of reach.',
  },

  // The programs agents run in a terminal.
  commands: {
    title: 'Commands',
    switch: 'Agents run commands',
    about: 'Agents run programs, like git, npm or python.',
    off: 'Off: they run none.',
    sandbox: 'In a sandbox',
    sandboxAbout: 'A sandbox fences each command in: it can change files only in the agent’s workspace and the company’s files.',
    noSandbox: 'Without a sandbox',
    noSandboxAbout: 'Like typing in a terminal: a command can change anything the agents’ user can, and reach the network.',
    only: 'Only these programs',
    onlyExample: 'any: or git, npm, gh',
    onlyHelp: 'Leave it empty to allow any.',
  },

  // The web: searching it, and reading its pages.
  web: {
    title: 'The web',
    switch: 'Agents use the web',
    about: 'Agents search the web, and read pages as text.',
    off: 'Off: they don’t.',
    only: 'Only these sites',
    onlyExample: 'any: or github.com, *.acme.com',
    onlyHelp: 'Leave it empty to allow any. Searching isn’t limited, only the pages they read.',
  },

  // A browser of their own.
  browser: {
    title: 'A browser',
    switch: 'Agents use a browser',
    about: 'Agents open pages in Google Chrome, click, type and take screenshots, which show in their replies. Each agent keeps its own sign-ins. It goes to any site.',
    off: 'Off: they have none.',
    showWindow: 'Show its window on this computer’s screen',
  },

  // How each runner keeps to the page: a table, folded.
  runners: {
    title: 'How each runner keeps to this',
    rule: 'What it keeps to',
    sandbox: 'Runs commands in a sandbox',
    keys: 'Keeps commands from reading Swarble’s data',
    programs: 'Keeps to “Only these programs”',
    sites: 'Keeps to “Only these sites”',
    yes: 'Yes',
    onServer: 'Only on a server',
    opencodeSandbox: 'No: it keeps to the list of programs',
    codexPrograms: 'No: with a list, its commands only read, off the network',
    codexSites: 'No: with a list, it searches without reading pages',
    /** user is the user agents run as on a server set up by install.sh. */
    note: (user: ReactNode) => (
      <>
        On a server set up by install.sh, agents run as a user of their own, {user}, which can’t read Swarble’s data. On your own computer and in Docker,
        they run as the same user as Swarble: allow them only what you would let a new colleague do.
      </>
    ),
  },
}
