import type { ReactNode } from 'react'

// The words of Repositories.tsx: Settings → Code repositories, the code
// agents work on, on GitHub or another git host or in a folder of this
// computer.
export const repositories = {
  title: 'Code repositories',
  add: 'Add a repository',
  /** folder is the folder of an agent's workspace the copies are in. */
  about: (folder: ReactNode) => (
    <>
      The code agents work on. Each agent picked for a repository, in its settings, has a copy of its own in its workspace
      ({folder}), brought up to date before each task while it holds no work of the agent’s. Agents change code on a branch of
      their own, and push it when they can.
    </>
  ),
  none: 'No repositories yet.',
  noneAdminAdds: 'No repositories yet: an admin adds them.',
  confirmRemove: (name: string) => `Remove ${name}? Agents stop getting it; their copies stay in their workspaces.`,
  fromBranch: (branch: string) => `from ${branch}`,
  withToken: 'with a token',
  /** names are the agents that work on the repository. */
  workOnIt: (names: string[]) =>
    names.length ? `${names.join(', ')} work${names.length === 1 ? 's' : ''} on it` : 'No agent works on it yet',
  /** by is who added it ('' if nobody knows); when, how long ago: "3 min ago". */
  added: (by: string, when: string) => (by ? `added by ${by} ${when}` : `added ${when}`),
  pickNote: 'Pick the repositories of an agent in its settings: Edit, on its page.',

  // Adding a repository, or changing one.
  dialog: {
    title: 'Add a code repository',
    change: (name: string) => `Change ${name}`,
    where: 'Where it is',
    onGit: 'On GitHub or another git host',
    inFolder: 'In a folder on this computer',
    address: 'Address',
    folder: 'Folder',
    /** ssh is an example of an SSH address. */
    addressHelp: (ssh: string) => `Its HTTPS address, or its SSH one (${ssh}), which uses the SSH keys of the user that runs agents.`,
    folderHelp: 'The full path of a git repository on this computer. Agents clone it, and push their branches back to it, for you to merge.',
    /** folder is the repository's folder in an agent's workspace: "code/website". */
    nameHelp: (folder: string) => `Its folder: ${folder}`,
    branch: 'Branch',
    branchExample: 'its own: main',
    branchHelp: 'Agents start from it.',
    token: 'Token, for a private repository',
    keepToken: 'Leave it empty to keep the one it has',
    noToken: 'None: a public repository, or SSH',
    tokenHelp:
      'A GitHub fine-grained token for this repository, with Contents read and write: agents clone with it, and push their branches. Kept encrypted; agents that work on the repository can read it.',
    removeToken: 'Remove its token',
    saveAnyway: 'Save it anyway',
    checkAndSave: 'Check and save',
    checkAndAdd: 'Check and add',
  },
}
