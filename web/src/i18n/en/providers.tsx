import type { ReactNode } from 'react'

// The words of Providers.tsx: Settings → AI, the company's API keys of AI
// providers, and the runners on this computer (Claude Code, opencode, Codex),
// their sign-ins and the commands that install them.
export const providers = {
  // What each AI provider is, and where an admin makes its key: the page of
  // its console.
  about: {
    anthropic: 'Claude models. Agents use them with Claude Code or opencode.',
    openai: 'GPT models. Agents use them with Codex or opencode.',
    google: 'Gemini models. Agents use them with opencode.',
    ollama: 'Open models on a computer of yours: no key, nothing to pay per run. Agents use them with opencode or Codex.',
  },
  keyWhere: {
    anthropic: 'Anthropic Console → API keys',
    openai: 'OpenAI Platform → API keys',
    google: 'Google AI Studio → API keys',
  },
  // What each runner is, and what its own sign-in is, as "To think with …"
  // says it.
  runnerAbout: {
    claude: 'Anthropic’s agent tool. It runs Claude models.',
    opencode: 'An open-source agent tool. It runs models from OpenAI, Google, Anthropic and Ollama.',
    codex: 'OpenAI’s agent tool. It runs OpenAI’s models, and open models on Ollama.',
  },
  signInWith: {
    claude: 'a Claude plan or an Anthropic Console account',
    opencode: 'a ChatGPT plan, or API keys of its own',
    codex: 'a ChatGPT plan',
  },
  /** or joins the names of runners as a sentence says them: "Claude Code or opencode". */
  or: (names: string[]) => names.join(' or '),

  // The page: the company's API keys, then the runners.
  page: {
    title: 'AI',
    about: 'Agents think with the company’s API key for a provider or, without one, with a runner’s own sign-in.',
    addKey: 'Add an API key',
    /** link is the link to start the first agent, with the words of firstAgentLink. */
    next: (link: ReactNode) => <>Next: {link}.</>,
    firstAgentLink: 'start your first agent from a template',
    keys: 'API keys',
    noKeys: 'No API keys yet. Add one to have the company pay as it goes, instead of a runner’s sign-in.',
    keysNote: 'Kept encrypted on this server. Set a spending limit for each key in the provider’s console.',
    runners: 'Runners',
    checkAgain: 'Check again',
    runnersNote:
      'Runners are the agent tools that do the work, on this computer. Turn one off to keep agents from using it: theirs wait until it is on again.',
  },

  // A runner on this computer: how it stands, what it is signed in to, and
  // what it thinks with for each provider.
  runner: {
    notInstalled: 'Not installed',
    turnedOff: 'Turned off',
    ready: 'Ready',
    needsSignIn: 'Needs a sign-in or a key',
    /** account is who the runner is signed in as, e.g. "Claude Max · ada@acme.com". */
    signedInAs: (account: ReactNode) => <>Signed in as {account}.</>,
    signedInTo: (providers: string[]) => `Signed in to ${providers.join(', ')}.`,
    /**
     * what is what the runner's own sign-in is (signInWith); command, the
     * command that signs it in; button, the words of the Check again button.
     */
    notSignedIn: (what: string, command: ReactNode, button: ReactNode) => (
      <>
        Not signed in. To think with {what}: {command}, then {button}.
      </>
    ),
    // What the runner thinks with for a provider.
    byKey: 'the company’s key',
    bySignIn: 'its own sign-in',
    byLocal: 'answering',
    byNothing: 'nothing yet',
    /** by is what the runner thinks with for provider: "Anthropic: the company’s key". */
    providerBy: (provider: string, by: string) => `${provider}: ${by}`,
    off: 'Turned off: its agents wait until it is on again.',
    /** runner is the runner's name: the button that installs it. */
    installButton: (runner: string) => `Install ${runner}`,
    installing: 'Installing…',
    installNote: 'Runs its own installer, as the user that runs agents.',
    installNoteDocker: 'Runs its own installer in Swarble’s container, which puts it in Swarble’s volume.',
    inImage: 'Comes with Swarble’s Docker image: building the image again updates it.',
    /** command builds Swarble's Docker image with the runner, in the folder of its compose.yaml. */
    orInImage: (command: ReactNode) => (
      <>
        Or build Swarble’s image with it, where its compose.yaml is: {command}.
      </>
    ),
    installingNote: 'This takes a minute or two. You can leave the page: it goes on.',
    anotherInstalls: 'Another runner is being installed: wait until it is done.',
    /** command is the command that installs the runner; button, the words of the Check again button. */
    orInTerminal: (command: ReactNode, button: ReactNode) => (
      <>
        Or, in a terminal: {command}, then {button}.
      </>
    ),
    notSignedInYet: 'Not signed in.',
    switchOn: (runner: string) => `${runner} on`,
    switchNotInstalled: (runner: string) => `${runner} isn’t installed`,
  },

  // Signing a runner in to a plan, from the page: the runner prints a page to
  // sign in on, and either a code to enter there or a prompt for the code
  // that page shows.
  signIn: {
    /** plan is what the runner signs in with: "Claude" or "ChatGPT". */
    button: (plan: string) => `Sign in with ${plan}`,
    /** plan, as in button. */
    note: (plan: string) => `You sign in on ${plan}’s page, in your browser. Without a company key, its agents then think with that plan.`,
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
      `Its agents then can’t think with ${providers.join(', ')} until it signs in again, or an admin adds a key for it.`,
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
    /** runners are the runners that use the provider: "Claude Code or opencode". */
    usedBy: (runners: string) => `Used by agents on ${runners}.`,
    check: 'Check',
    changeAddress: 'Change address',
    replaceKey: 'Replace key',
  },

  // Adding a provider, or changing one, in steps.
  add: {
    title: 'Add an AI provider',
    adding: (provider: string) => `Add ${provider}`,
    changing: (provider: string) => `Change ${provider}`,
    isAdded: (provider: string) => `${provider} is added`,
    steps: 'Steps',
    stepProvider: 'Provider',
    stepAddress: 'Address',
    apiKey: 'API key',
    // What a provider to choose is already: added, or found answering.
    isAddedMark: 'added',
    foundMark: 'found',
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
    back: 'Back',
    checkAndSave: 'Check and save',
    /** runners are the runners that use the provider: "Claude Code or opencode". */
    answered: (provider: string, models: number, runners: string) =>
      `${provider} answered, with ${models === 1 ? '1 model' : `${models} models`}. Agents on ${runners} can use it now.`,
    savedUnchecked: (runners: string) => `Saved. Swarble couldn’t check it now; agents on ${runners} use it as soon as it answers.`,
    models: 'Its models',
    pickModel: 'Pick one for each agent, in its settings.',
    addAnother: 'Add another',
    startFirstAgent: 'Start your first agent',
  },
}
