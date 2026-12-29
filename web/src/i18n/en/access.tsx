import type { ReactNode } from 'react'

// The words of Access.tsx: Settings → Computer access, what agents may do on
// the computer Swarble runs on.
export const access = {
  title: 'Computer access',
  about: 'What your agents may do on the computer Swarble runs on. Nobody approves their steps as they work, so they keep to what you allow here.',
  saved: 'Saved. Agents keep to it from their next task.',
  recommended: 'Recommended',
  // Beside each switch.
  allowed: 'Allowed',
  notAllowed: 'Not allowed',

  // Where agents read and write files.
  files: {
    title: 'Files they can use',
    workspace: 'Their own folder and the company’s files',
    workspaceAbout: 'Each agent works in a folder of its own, and in the files everyone shares.',
    anywhere: 'Anywhere on this computer',
    anywhereAbout: 'They can also open any other folder, like your projects. Swarble’s own data and the other agents’ folders stay private.',
  },

  // The programs agents run in a terminal.
  commands: {
    title: 'Running programs',
    about: 'Agents can run programs, like git, npm or python, to get their work done.',
    off: 'They run none.',
    sandbox: 'Safe mode',
    sandboxAbout: 'Programs run in a sandbox, a closed-off space: they can change only the agent’s own folder and the company’s files.',
    noSandbox: 'Full access',
    noSandboxAbout: 'Programs run as if you typed them yourself: they can change anything the agents’ user can, and reach the internet.',
    only: 'Only these programs (optional)',
    onlyExample: 'any program, or git, npm, gh',
    onlyHelp: 'Leave it empty to allow any program.',
  },

  // The web: searching it, and reading its pages.
  web: {
    title: 'Searching the web',
    about: 'Agents can search the web and read pages.',
    off: 'They don’t go online.',
    only: 'Only these websites (optional)',
    onlyExample: 'any website, or github.com, *.acme.com',
    onlyHelp: 'Leave it empty to allow any website. Searching is always open; the list limits the pages they read.',
  },

  // A browser of their own.
  browser: {
    title: 'Using a browser',
    about: 'Agents can open websites in Google Chrome, click, type and take screenshots, which show in their replies. Each agent stays signed in to what it signs in to, and goes to any website.',
    off: 'They have no browser.',
    showWindow: 'Show the browser window on this computer’s screen',
  },

  // How each runner keeps to the page: a table, folded.
  runners: {
    title: 'How each AI runner keeps to these rules',
    rule: 'Rule',
    sandbox: 'Runs programs in safe mode',
    keys: 'Keeps programs away from Swarble’s data',
    programs: 'Keeps to “Only these programs”',
    sites: 'Keeps to “Only these websites”',
    yes: 'Yes',
    onServer: 'Only on a server',
    opencodeSandbox: 'No: it keeps to the list of programs instead',
    codexPrograms: 'No: with a list, its programs can only read, offline',
    codexSites: 'No: with a list, it searches without opening pages',
    /** user is the user agents run as on a server set up by install.sh. */
    note: (user: ReactNode) => (
      <>
        On a server set up by install.sh, agents run as a user of their own, {user}, which can’t read Swarble’s data. On your own computer and in Docker,
        they run as the same user as Swarble: allow them only what you would let a new colleague do.
      </>
    ),
  },
}
