import type { ReactNode } from 'react'

// The words of AgentFields.tsx: the parts of an agent people set, as fields:
// who it is, its instructions, what it thinks with, what it may do, its
// integrations, modules, team and budget.
export const agentFields = {
  // Who it is: its name and title.
  namePlaceholder: 'Writer',
  nameHelp: 'What people call it, in the office and on Home.',
  title: 'Title',
  titlePlaceholder: 'Writes blog posts',
  titleHelp: 'What it does, in a few words, under its name.',

  // Its instructions.
  instructions: 'Instructions',
  instructionsPlaceholder:
    'You write the way the company talks: short sentences, plain words, no hype. Check every fact before anything goes out.',
  instructionsHelp:
    'Who it is and how it works, in Markdown. It reads these before every task, after the company’s rules, and with the company memory.',

  // What it thinks with: the runner, the AI provider and the model.
  runner: 'Runner',
  runnerNotInstalled: (runner: string) => `${runner} (not installed)`,
  runnerOff: (runner: string) => `${runner} (turned off)`,
  provider: 'AI provider',
  model: 'Model',
  /**
   * The model aliases Claude Code knows, with what each is good at: the
   * model's name, then " · " and what it is good at. Default leaves it to
   * Claude Code.
   */
  claudeModels: {
    default: 'Default',
    sonnet: 'Sonnet · balanced',
    opus: 'Opus · strongest',
    haiku: 'Haiku · fastest',
  },
  /** The model of a runner that picks its provider's default itself, as Codex does. */
  runnersDefault: 'Default',
  pickModel: 'Pick a model',
  noModels: 'No models listed',
  /** The models a provider lists with the company's key, as the heading of the model list's part. */
  providerLists: (provider: string) => `${provider} lists`,
  theProviderLists: 'The provider lists',
  anotherModel: 'Another model…',
  modelName: 'The model’s name',
  modelNamePlaceholder: 'as the provider names it',
  theProvider: 'the provider',
  /** provider is the provider's name, or "the provider"; opencode says the runner is opencode. */
  modelNameHelp: (provider: string, opencode: boolean) => `As ${provider} names it${opencode ? ', from opencode’s catalog' : ''}.`,
  runnerAbout:
    'The runner is the agent tool that does the work. Claude Code runs Anthropic’s models; Codex runs OpenAI’s and Ollama’s; opencode runs models from OpenAI, Google, Ollama and Anthropic.',
  contextWindow: 'Context window',
  /** tokens is the window Swarble supposes the model has, written: "200,000". */
  contextWindowPlaceholder: (tokens: string) => `${tokens}, as Swarble supposes`,
  contextWindowHelp:
    'How many tokens the model takes at once. Swarble tells the agent less of the memory on a model with a small window, such as a local one: write its window if you know it.',
  /** A model when none is named, in "Claude Code · Anthropic · default model". */
  defaultModel: 'default model',

  // Whether the runner has something to think with for the provider.
  /** another is whether a runner that is installed and on can be picked instead. */
  notInstalled: (runner: string, another: boolean) =>
    `${runner} isn’t installed on this computer, so the agent can’t work until an admin installs it in Settings → AI.${another ? ' Or pick a runner that is installed.' : ''}`,
  turnedOff: (runner: string) =>
    `${runner} is turned off on this computer, so the agent can’t work until an admin turns it on in Settings → AI.`,
  readyByKey: (runner: string, provider: string) => `${runner} thinks with the company’s ${provider} key.`,
  /** account is the account the runner is signed in with, or empty. */
  readyBySignIn: (runner: string, account: string) => `${runner} thinks with its own sign-in on this computer${account ? `: ${account}` : ''}.`,
  readyLocal: (provider: string) => `${provider} answers on this computer.`,
  notReady: (runner: string, provider: string) =>
    `${runner} has nothing to think with for ${provider} yet: an admin adds a key, or signs ${runner} in, in Settings → AI.`,
  /** error is what went wrong, as the server says it. */
  cantListModels: (provider: string, error: string) => `Swarble couldn’t list ${provider}’s models: ${error}`,

  // What it may do on this computer.
  mayDo: 'What it may do',
  notAllowed: 'Not allowed on this computer',
  /**
   * things are what agents may do on this computer, each as below
   * (filesAnywhere, commands...); mcpFile is the file of its MCP servers, as
   * code: mcp.json.
   */
  mayDoHelp: (things: string[], mcpFile: ReactNode) => (
    <>
      It does these without asking anyone, since nobody is there to answer while it works, within what agents may do on this computer:{' '}
      {things.join(', ')}. An admin changes that in Settings → Computer access. The tools of the MCP servers in its folder’s {mcpFile} come
      on top.
    </>
  ),
  filesAnywhere: 'files anywhere on it',
  filesOwn: 'files in its own workspace and the company’s files',
  commands: 'commands',
  commandsOnly: (commands: string[]) => `commands of ${commands.join(', ')} only`,
  web: 'the web',
  webOnly: (sites: string[]) => `the web on ${sites.join(', ')} only`,
  browser: 'a browser',

  // The code repositories it works on.
  repositories: 'Code repositories it works on',
  noRepositories: 'None yet. An admin adds the company’s repositories in Settings → Code repositories.',
  /** folder is the folder of its workspace they are in, as code: code/. */
  repositoriesHelp: (folder: ReactNode) => (
    <>
      It gets a copy of each in its workspace, in {folder}, brought up to date before each task while it has no work of its own in it.
    </>
  ),

  // The integrations it uses.
  integrations: 'Integrations it uses',
  integrationsLink: 'Settings → Integrations',
  /** link is a link to the integrations' settings, in the words of integrationsLink. */
  noIntegrations: (link: ReactNode) => (
    <>
      None yet. An admin connects the company’s services, like Jira, GitHub, a calendar, a mailbox, Slack or Telegram, in {link}.
    </>
  ),
  /** link is a link to the integrations' settings, in the words of integrationsLink. */
  integrationsHelp: (link: ReactNode) => (
    <>
      It gets tools for each, which sign in for it: it never sees their tokens or passwords. The company’s integrations are in {link}.
    </>
  ),

  // Its team: whether it is a manager, and whom it reports to.
  isManager: 'It is a manager',
  managerHelp:
    'A manager runs the work of its team, those who report to it: it gives each step to whoever on the team does it, and decides what comes next when the work comes back. Say in its instructions how work goes through the team.',
  /** team is the names of those who report to it: "Ann and Bo". */
  itsTeam: (team: string) => `Its team: ${team}.`,
  nobodyReports: 'Nobody reports to it yet: pick it on their pages.',
  /** team is the names of those who report to it, manager the name of the one they will report to. */
  willReportTo: (team: string, manager: string) => `${team} will report to ${manager} instead.`,
  willReportToNobody: (team: string) => `${team} will report to nobody instead.`,
  reportsTo: 'Reports to',
  nobody: 'Nobody',
  noManagers: 'No other agent is a manager yet.',
  managerAbout:
    'Its manager: what the manager gives it goes back to the manager once it is done. Any agent can still give it work, or ask it something.',

  // Its budget.
  budget: 'Monthly budget, in US dollars',
  noLimit: 'No limit',
  /** spent is what its runs cost this month, as money: "$4.20". */
  spent: (spent: string) => `Spent this month: ${spent}.`,
  /** spent is what its runs cost this month, budget its budget, as money: "$4.20". */
  spentOf: (spent: string, budget: string) => `Spent this month: ${spent} of ${budget}.`,
  budgetHelp:
    'Once its runs cost this much in a calendar month, it starts no run until the next month or until the budget is raised, and a Claude Code run stops when it gets there. The company’s budget for all agents is in Settings → Company.',
  budgetCodex: 'Codex doesn’t say what its runs cost, so they count nothing against the budgets.',
  onlyAdmin: 'Only an admin can change it.',

  // The modules whose tools it gets.
  modules: 'Modules whose tools it gets',
  modulesLink: 'Settings → Modules',
  /** link is a link to the modules' settings, in the words of modulesLink. */
  noModules: (link: ReactNode) => <>None is on. An admin turns modules on, like Projects, in {link}.</>,
  modulesHelp:
    'It gets the module’s tools, and is told of them before each task. Agents without them keep a smaller context; a module may still give them its tools for its own work, such as a task someone asked them to do.',
  /** What each tool lets an agent do, by its ID (the server's models.Tools), as its checkbox says it. */
  tools: { read: 'Read files', write: 'Write files', run: 'Run commands', web: 'Search and read the web', browser: 'Use a web browser' },
  /** The same, as a list in a sentence says them: "read files, write files". */
  toolsInSentence: { read: 'read files', write: 'write files', run: 'run commands', web: 'search and read the web', browser: 'use a web browser' },
}
