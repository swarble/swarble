import type { ReactNode } from 'react'

// The words of Providers.tsx: Settings → AI. A card for each runner, the
// agent program on this computer that runs a provider's models: first
// Claude Code and Codex, Anthropic's and OpenAI's own, each in two steps
// (install it, then choose how it pays: a plan or the company's API key);
// then opencode, which runs Gemini and local models.
export const providers = {
  // What each AI provider is, and where an admin makes its key: the page of
  // its console.
  about: {
    anthropic: 'Claude models. Agents use them with Claude Code.',
    openai: 'GPT models. Agents use them with Codex.',
    google: 'Gemini models. Agents use them with opencode.',
    ollama: 'Open models on a computer of yours: no key, nothing to pay per run. Agents use them with opencode or Codex.',
  },
  keyWhere: {
    anthropic: 'Anthropic Console → API keys',
    openai: 'OpenAI Platform → API keys',
    google: 'Google AI Studio → API keys',
  },
  /** or joins the names of runners as a sentence says them: "Claude Code or opencode". */
  or: (names: string[]) => names.join(' or '),

  page: {
    title: 'AI',
    about:
      'Agents work through a runner, an agent program on this computer. Install the runner for the models you want, then choose how it pays: with a plan of yours, or with the company’s API key.',
    checkAgain: 'Check again',
    /** link is the link to start the first agent, with the words of firstAgentLink. */
    next: (link: ReactNode) => <>Next: {link}.</>,
    firstAgentLink: 'start your first agent',
    // The two groups of cards.
    own: 'Claude and GPT, with their own runners',
    every: 'Gemini and local models, with opencode',
    keysNote: 'API keys are kept encrypted on this server. Set a spending limit for each one in the provider’s console.',
    /** card is the card's title: the button that folds it, or opens it. */
    fold: (card: string) => `Fold ${card}`,
    unfold: (card: string) => `Open ${card}`,
  },

  // A folded card's line: the runner, and what it thinks with now.
  summary: {
    /** runner is the runner's name. */
    notInstalled: (runner: string) => `${runner} isn’t installed yet.`,
    /** runner is the runner's name and version, e.g. "Claude Code 2.1.358"; how, what follows. */
    line: (runner: string, how: string) => `${runner} · ${how}`,
    checking: 'checking it…',
    key: 'pays with the company’s API key',
    /** plan is what the runner signs in with: "Claude" or "ChatGPT". */
    plan: (plan: string) => `pays with your ${plan} plan`,
    local: 'runs open models on Ollama',
    nothing: 'no plan or key yet',
    /** providers are what opencode thinks with: "Gemini, Local models". */
    thinksWith: (providers: string[]) => (providers.length ? `thinks with ${providers.join(', ')}` : 'nothing to think with yet'),
  },

  // The cards of Claude Code and Codex.
  family: {
    claude: {
      title: 'Claude',
      about: 'Anthropic’s models, through Claude Code, Anthropic’s own runner.',
    },
    codex: {
      title: 'GPT',
      about: 'OpenAI’s models, through Codex, OpenAI’s own runner.',
    },
    // Under the two ways to pay.
    codexLocal: 'Codex also runs open models on Ollama: set it up under opencode, below.',
  },

  // A runner's steps.
  steps: {
    /** runner is the runner's name. */
    install: (runner: string) => `Install ${runner}`,
    pay: 'Choose how it pays',
    thinksWith: 'Choose what it thinks with',
  },

  // How a runner stands, as its card's badge says it.
  status: {
    notInstalled: 'Not installed',
    turnedOff: 'Turned off',
    ready: 'Ready',
    needsPay: 'Needs a key or a local model',
    needsSignIn: 'Needs a sign-in',
    needsKey: 'Needs a key',
    off: 'Turned off: its agents wait until it is on again.',
    /** runner is the runner's name: the switch's label. */
    switchOn: (runner: string) => `${runner} on`,
    switchSetUp: (runner: string) => `Set up ${runner}`,
  },

  // Installing a runner: the first step.
  install: {
    /** version is the version installed, '' if it said none. */
    installed: (version: string) => (version ? `Installed: ${version}.` : 'Installed.'),
    inImage: 'It comes with Swarble’s Docker image: updating Swarble updates it.',
    /** runner is the runner's name: the button that installs it. */
    button: (runner: string) => `Install ${runner}`,
    installing: 'Installing…',
    note: 'Runs its own installer, as the user that runs agents.',
    noteDocker: 'Runs its own installer in Swarble’s container, which puts it in Swarble’s volume.',
    installingNote: 'This takes a minute or two. You can leave the page: it goes on.',
    another: 'Another runner is being installed: wait until it is done.',
    /** command is the command that does the same in a terminal; button, the words of the Check again button. */
    orInTerminal: (command: ReactNode, button: ReactNode) => (
      <>
        Or, in a terminal: {command}, then {button}.
      </>
    ),
  },

  // Paying with a plan: a runner's own sign-in.
  plan: {
    /** plan is what the runner signs in with: "Claude" or "ChatGPT". */
    title: (plan: string) => `Your ${plan} plan`,
    about: 'A monthly price, with the plan’s usage limits, which every agent on it shares.',
    /** runner is the runner's name. */
    installFirst: (runner: string) => `Install ${runner} first, then sign it in here.`,
    /** account is who the runner is signed in as, e.g. "Claude Max · ada@acme.com". */
    signedInAs: (account: ReactNode) => <>Signed in as {account}.</>,
    signedInTo: (providers: string[]) => `Signed in to ${providers.join(', ')}.`,
    inUse: 'In use',
  },

  // Setup's AI step: a simpler Settings → AI.
  setup: {
    pick: 'What your agents think with',
    claude: { title: 'Claude', about: 'Anthropic’s models, through Claude Code.' },
    gpt: { title: 'GPT', about: 'OpenAI’s models, through Codex.' },
    gemini: { title: 'Gemini', about: 'Google’s models, through opencode.' },
    local: { title: 'Local models', about: 'Open models on a computer of yours, through Ollama.' },
    key: 'Add the company’s API key',
    address: 'Set the address of Ollama',
    skip: 'Skip for now',
    next: 'Next',
  },

  // Choosing how a runner pays: one of two.
  pays: {
    /** what is the way that isn't picked: what it has already. */
    signedIn: 'Signed in',
    keyAdded: 'Key added',
    notYet: 'Not set up yet',
  },

  // Paying with the company's API key.
  key: {
    title: 'The company’s API key',
    /** runners are the other runners that use the provider's key: "opencode". */
    about: (runners: string) => `Pay as you go, billed to the company.${runners ? ` ${runners} uses the same key.` : ''}`,
    add: 'Add an API key',
    setAddress: 'Set its address',
  },

  // opencode's card.
  opencode: {
    about: 'An open-source runner for Google’s Gemini, and for open models on a computer of yours. Claude and GPT have their own runners, above.',
    // What it thinks with, a row for each provider.
    rows: {
      google: {
        title: 'Gemini',
        text: 'With the company’s Google key.',
      },
      ollama: {
        title: 'Local models',
        text: 'Open models such as Llama, Qwen or gpt-oss, through Ollama on this computer or another of yours: no key, nothing to pay per run. Codex runs them too.',
      },
    },
    // What it thinks with for a provider, now.
    by: {
      key: 'The company’s key',
      'sign-in': 'Its own sign-in',
      local: 'Answering',
      '': 'Not set up',
    },
    /** link is a link to Ollama's site. */
    getOllama: (link: ReactNode) => <>No Ollama yet? Get it at {link}, then set its address.</>,
    /** providers are the providers opencode is signed in to by itself. */
    signedIn: (providers: string[]) => `opencode is signed in to ${providers.join(', ')} by itself.`,
  },

  // Signing a runner in to a plan, from the page: the runner prints a page to
  // sign in on, and either a code to enter there or a prompt for the code
  // that page shows.
  signIn: {
    /** plan is what the runner signs in with: "Claude" or "ChatGPT". */
    button: (plan: string) => `Sign in with ${plan}`,
    /** plan, as in button. */
    note: (plan: string) => `You sign in on ${plan}’s page, in your browser.`,
    another: 'Another runner is signing in: finish that one first.',
    starting: 'Starting its sign-in…',
    /** link is the link to the page to sign in on; plan, as in button. */
    open: (link: ReactNode, plan: string) => (
      <>
        Open {link} and sign in to {plan}.
      </>
    ),
    // The link, when the page's address is too long to show.
    page: 'the sign-in page',
    pasteStep: 'Paste the code it shows you:',
    codeLabel: 'Code from the sign-in page',
    send: 'Sign in',
    checking: 'Checking the code…',
    /** code is the code to enter on the sign-in page. */
    enterStep: (code: ReactNode) => <>Enter this code there: {code}</>,
    waiting: 'Waiting for the code to be entered. Swarble sees it at once.',
    chatgptNote: 'ChatGPT takes a code only once device code login is on: in your ChatGPT security settings or, in a workspace, in its permissions.',
    /** by is who started the sign-in. */
    startedBy: (by: string) => `Started by ${by}.`,
  },
  signOut: {
    button: 'Sign out',
    signingOut: 'Signing out…',
    // The question before signing a runner out, in parts.
    /** runner is the runner's name; account, who or what it is signed in to, e.g. "Claude Max · ada@acme.com". */
    confirm: (runner: string, account: string) => `Sign ${runner} out of ${account}?`,
    thenKeys: 'Its agents go on thinking with the company’s keys.',
    /** providers are the providers that its agents think with by its sign-in. */
    thenNothing: (providers: string[]) =>
      `Its agents then can’t think with ${providers.join(', ')} until it signs in again, or an admin has it pay with the company’s API key.`,
    /** runner, as in confirm. */
    sameUser: (runner: string) => `Swarble runs agents as you on this computer, so this signs ${runner} out in your terminal too.`,
  },

  // An API key, or an address, the company added.
  added: {
    works: (models: number) => (models === 1 ? 'Works: 1 model.' : `Works: ${models} models.`),
    confirmRemove: (provider: string) => `Remove ${provider}? Agents that use it stop working until it is added again.`,
    answering: 'Answering',
    notAnswering: 'Not answering',
    /** by is who added it ('' if nobody knows); when, how long ago: "3 min ago". */
    added: (by: string, when: string) => (by ? `added by ${by} ${when}` : `added ${when}`),
    check: 'Check',
    changeAddress: 'Change address',
    replaceKey: 'Replace key',
  },

  // Adding a provider's key or address, or changing it, in steps.
  add: {
    adding: (provider: string) => `Add ${provider}`,
    changing: (provider: string) => `Change ${provider}`,
    isAdded: (provider: string) => `${provider} is added`,
    steps: 'Steps',
    stepAddress: 'Address',
    apiKey: 'API key',
    ollamaAddress: 'Address of Ollama',
    /** address is Ollama's address on this server. */
    ollamaHelp: (address: ReactNode) => (
      <>
        Where Ollama answers. On this server, it is {address}; on another computer of yours, that computer’s address.
      </>
    ),
    pasteKey: (provider: string) => `Paste the ${provider} API key`,
    /** where is the page of the provider's console where keys are made (keyWhere); link, a link to it. */
    makeKey: (where: string, link: ReactNode) => (
      <>
        Make one in {where} {link}. Use a key for the company, not a personal one.
      </>
    ),
    /** hint is the end of the key the company has now. */
    replacesKey: (hint: string) => `It replaces the key ${hint}.`,
    saveAnyway: 'Save it anyway',
    checkAndSave: 'Check and save',
    /** runners are the runners that use the provider: "Claude Code or opencode". */
    answered: (provider: string, models: number, runners: string) =>
      `${provider} answered, with ${models === 1 ? '1 model' : `${models} models`}. Agents on ${runners} can use it now.`,
    savedUnchecked: (runners: string) => `Saved. Swarble couldn’t check it now; agents on ${runners} use it as soon as it answers.`,
    models: 'Its models',
    pickModel: 'Pick one for each agent, in its settings.',
    startFirstAgent: 'Start your first agent',
  },
}
