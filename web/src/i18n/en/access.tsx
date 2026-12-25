import type { ReactNode } from 'react'

// The words of Access.tsx: Settings → Computer access, what agents may do on
// the computer Swarble runs on.
export const access = {
  title: 'Computer access',
  about:
    'What agents may do on this computer, the one Swarble runs on. Each agent gets only the tools picked for it, among these. Nobody is there to approve anything while an agent works: what isn’t allowed here, it doesn’t do.',
  saved: 'Saved. Runs from now on get it.',
  /** user is the user agents run as on a server set up by install.sh. */
  note: (user: ReactNode) => (
    <>
      On a server set up by install.sh, agents run as their own user, {user}, which can’t read Swarble’s data. On your own
      computer, agents run as you: allow them only what you would let a new colleague do on it.
    </>
  ),

  // Where agents read and write files.
  files: {
    title: 'Files',
    workspace: 'In their own workspace and the company’s files only',
    workspaceAbout:
      'Each agent reads and writes the files of its own folder, which only it sees, and the company’s files, which everyone shares: nothing else.',
    anywhere: 'Anywhere on this computer',
    anywhereAbout:
      'Agents read and change any file the user that runs them can, by its full path: your projects, say. Never Swarble’s own database and keys, or the other agents’ folders and workspaces; and they don’t change the agents’ folders or the company memory.',
  },

  // The programs agents run in a terminal.
  commands: {
    title: 'Commands',
    switch: 'Agents run commands',
    about: 'Agents run programs in a terminal: git, npm, python, a script of their own.',
    off: 'Off: they run none.',
    sandbox: 'In a sandbox',
    sandboxAbout:
      'Claude Code and Codex run them in their sandboxes: they change only the agent’s workspace and the company’s files. Claude Code’s also keeps them from reading Swarble’s database, its keys and the other agents’ folders.',
    noSandbox: 'Without a sandbox',
    noSandboxAbout: 'As you would in a terminal: they reach the network, and change what the user that runs agents may change.',
    only: 'Only these programs',
    onlyExample: 'any: or git, npm, gh',
    /** agentUser is the user of their own that agents run as, or '' if they run as whoever runs Swarble. */
    onlyHelp: (agentUser: string) =>
      agentUser
        ? `Leave it empty to allow any. opencode has no sandbox: it keeps to this list, and its commands can read what the user that runs agents can (${agentUser}, which can’t read Swarble’s database or keys). Codex can’t keep to a list: with one, its agents run commands only to read, in its sandbox, off the network.`
        : 'Leave it empty to allow any. opencode has no sandbox: it keeps to this list, and its commands can read what the user that runs agents can, Swarble’s database and keys too: on a server, install.sh runs agents as a user of their own, which can’t. Codex can’t keep to a list: with one, its agents run commands only to read, in its sandbox, off the network.',
  },

  // The web: searching it, and reading its pages.
  web: {
    title: 'The web',
    switch: 'Agents use the web',
    about: 'Agents search the web, and read pages as text.',
    off: 'Off: they don’t.',
    only: 'Only these sites',
    onlyExample: 'any: or github.com, *.acme.com',
    onlyHelp: 'Leave it empty for any. Searching isn’t limited, only the pages they read. Codex can’t keep to a list: with one, it searches without reading pages.',
  },

  // A browser of their own.
  browser: {
    title: 'A browser',
    switch: 'Agents use a browser',
    about:
      'Agents open pages in Google Chrome, click, type and take screenshots, which show in their replies. Each agent has a profile of its own, so what it signs in to stays signed in. It goes to any site.',
    off: 'Off: they have none.',
    showWindow: 'Show its window on this computer’s screen',
  },
}
