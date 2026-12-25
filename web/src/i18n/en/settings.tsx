import type { ReactNode } from 'react'

// The words of Settings.tsx: the company's settings, with its budget, its
// data and resetting the server, and the person's own account.
export const settings = {
  adminOnly: 'Only an admin can see this.',

  // Settings → Company.
  company: {
    title: 'Company',
    about: (company: string) =>
      `${company}’s name, on the office wall, its language, its budget for what agents spend, and its rules, which every agent is told.`,
    onlyAdminChanges: 'Only an admin can change them.',
    advanced: 'Advanced',
    restart: 'Restart',
    /** command is the command that changes Swarble's settings. */
    restartAbout: (command: ReactNode) => (
      <>
        Stops Swarble and starts it again, as after changing its settings with {command}. Runs going now stop; it
        is back in a few seconds.
      </>
    ),
    restartButton: 'Restart Swarble…',
    resetTitle: 'Reset this server',
    resetAbout:
      'Deletes everything on it and starts again from setup, as on a new install: people, agents, runs, files, the memory, the AI providers’ keys, the secrets, the code repositories and the integrations. This can’t be undone.',
    resetButton: 'Reset the server…',
    onlyOwnerResets: 'Only an owner resets the server.',
  },
  languageHelp: 'Swarble’s screens are in it for everyone, and agents write in it: their replies, questions and notes.',

  // The company's budget, in Settings → Company.
  budget: {
    title: 'Budget',
    about:
      'What all agents’ runs may cost in a calendar month, together. Once they have, no run starts until the next month or until the budget is raised, and a Claude Code run stops when it gets there. Codex doesn’t say what its runs cost, so they count nothing. An agent can have a budget of its own too, on its edit page.',
    /** month is the month's name, "December"; spent the amount, in bold. */
    spent: (month: string, spent: ReactNode) => (
      <>
        Spent in {month}: {spent}
      </>
    ),
    /** month is the month's name, "December"; spent the amount, in bold; budget the budget, "$25". */
    spentOf: (month: string, spent: ReactNode, budget: string) => (
      <>
        Spent in {month}: {spent} of {budget}
      </>
    ),
    monthly: 'Monthly budget, in US dollars',
    noLimit: 'No limit',
    monthlyHelp:
      'A run costs what its runner reports. With a runner’s own sign-in, which a plan pays for, that is what the run would cost with an API key.',
  },

  // Where Swarble keeps everything, in Settings → Company → Advanced.
  data: {
    title: 'Data',
    /** The commands, and the folder install.sh uses, as code. */
    about: (setData: ReactNode, restart: ReactNode, folder: ReactNode, setFiles: ReactNode) => (
      <>
        Everything Swarble keeps is in one folder on this server, and nowhere else: this database, and these files. Copying the folder copies
        all of it. To keep it in another folder, run {setData} and that folder, then {restart} (install.sh keeps it in {folder}). The
        company’s files may have a folder of their own: {setFiles} and that folder.
      </>
    ),
    /** folder is the folder, as code. */
    filesIn: (folder: ReactNode) => <>The company’s files are in {folder}.</>,
    /** What each part of the data folder holds, by its name. */
    parts: {
      'swarble.db': 'People, runs, settings, keys, secrets, repositories and integrations (SQLite)',
      agents: 'The agents: their instructions and skills',
      workspaces: 'Where each agent works, which only it sees: its scratch files, memory, code and sessions',
      memory: 'The company memory',
      files: 'The company’s files, which every person and agent shares: what people upload and agents make',
      artifacts: 'The artifacts: the pages agents published, every version, and the data their sources gave last',
      'secret.key': 'The key that encrypts the API keys, secrets and tokens',
      certs: 'The HTTPS certificates',
    },
    /** size is the room all of it takes: "3.2 MB". */
    inAll: (size: string) => `${size} in all.`,
    download: 'Download a backup',
    /** setData is the command that picks the data folder; key the key's file name, as code. */
    backupAbout: (setData: ReactNode, key: ReactNode) => (
      <>
        The backup is the whole folder, as a .tar.gz: unpack it, and have Swarble use the folder in it with {setData}. It holds {key}, which
        decrypts the AI keys, tokens and integrations’ settings in it: keep it as safe as this server. Secrets go in it without their values:
        enter them again after a restore.
      </>
    ),
  },

  // The dialog that resets the server.
  reset: {
    title: 'Reset this server?',
    /** n files; written is n as the UI writes numbers: "1,250". */
    fileCount: (n: number, written: string) => (n === 1 ? '1 file' : `${written} files`),
    everyFile: 'every file',
    goesForGood: 'Everything on it goes for good:',
    accounts: 'everyone’s account and sign-in, yours too, and the invite links',
    agents: 'every agent, with its skills, workspace, memory and runs; a run going now stops',
    artifacts: 'the artifacts agents published, with every version',
    rest: 'the company memory, the AI providers’ keys, the secrets, the code repositories and the integrations',
    allFiles: 'all of the company’s files',
    /**
     * files is allFiles, in bold; count says how many (fileCount); folder is
     * where they are, as code; size the room they take, but if there are none.
     */
    allFilesIn: (files: ReactNode, count: string, folder: ReactNode, size?: string) => (
      <>
        {files}: {count}
        {size && `, ${size},`} in {folder}
      </>
    ),
    filesDeleted: 'The company’s files are deleted too.',
    filesDeletedAbout:
      'Every file people uploaded and agents made goes, in every folder, with no copy kept. To keep them, copy the folder elsewhere first, or download a backup.',
    deleteFiles: 'Delete all of the company’s files too',
    /** count says how many (fileCount), and folder where. */
    countIn: (count: string, folder: string) => `${count} in ${folder}`,
    everyFileIn: 'Every file in the company’s files folder',
    setupAgain: 'Then the next person to open Swarble sets it up again, as on a new install.',
    typeToConfirm: (company: string) => `Type ${company} to confirm`,
    resetting: 'Resetting…',
    resetButton: 'Reset the server',
  },

  // Settings → My account.
  account: {
    title: 'My account',
    /** role is said as in a sentence: "an admin". */
    signedInAs: (email: string, role: string) => `You sign in as ${email}, ${role}.`,
    yourName: 'Your name',
    yourNameHelp: 'On the runs you start.',
    passwordChanged: 'Your password is changed. You are signed out everywhere else.',
    changePassword: 'Change your password',
    currentPassword: 'Current password',
    newPassword: 'New password',
    passwordHelp: 'At least 8 characters.',
    changePasswordButton: 'Change password',
  },
}
