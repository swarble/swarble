// The words of format.ts: times, sizes, statuses, what keeps an agent from
// working, its queue, and the work agents pass each other.
export const format = {
  // A run's status, as its badge says it.
  status: { queued: 'Queued', running: 'Working', done: 'Done', failed: 'Failed', stopped: 'Stopped' },

  // What an agent passed a colleague (to, by name), as a comment's foot says it.
  handedTask: (to: string) => `Handed ${to} the task`,
  askedQuestion: (to: string) => `Asked ${to} a question`,
  gavePart: (to: string) => `Gave ${to} a part of the task`,
  // The word beside "Writer → Analyst" for what was passed.
  handsOver: 'hands over',
  asks: 'asks',

  // How long ago something was; n is minutes, hours or days.
  never: 'never',
  justNow: 'just now',
  minAgo: (n: number) => `${n} min ago`,
  hoursAgo: (n: number) => `${n} h ago`,
  yesterday: 'yesterday',
  daysAgo: (n: number) => `${n} days ago`,

  // A number of bytes; n is the number, written already.
  bytes: (n: string) => `${n} B`,
  kilobytes: (n: string) => `${n} KB`,
  megabytes: (n: string) => `${n} MB`,

  // A run's facts: who gave it, if nobody named did, and how long it took.
  someoneWhoLeft: 'someone who left',
  beforeSignIn: 'before sign-in',
  /** s is seconds. */
  took: (s: number) => `took ${s} s`,
  // What an agent runs on, when it has no model of its own.
  defaultModel: 'default model',

  // Where an agent stands in a team; names are said as a sentence says them.
  manages: (names: string) => `Manages ${names}`,
  manager: 'Manager',
  reportsTo: (name: string) => `Reports to ${name}`,

  // What an agent spent this month; spent and budget are amounts of money, written already.
  spentOf: (spent: string, budget: string) => `${spent} of ${budget} this month`,
  spent: (spent: string) => `${spent} this month`,

  // Why an agent dozes: its runner is turned off.
  runnerOff: (runner: string) => `${runner} is turned off on this computer.`,

  // What keeps an agent from working: a few words for its plate, what is wrong, and its fix.
  needsSetup: 'Needs setup',
  setUpAI: 'Set it up in Settings → AI',
  notInstalled: (runner: string) => `${runner} isn't installed on this computer.`,
  installIt: 'Install it in Settings → AI',
  /** Said after "or", as a link to the agent's settings. */
  thinkWithAnother: (agent: string) => `have ${agent} think with another runner`,
  noAnswer: (provider: string) => `${provider} doesn't answer at its address.`,
  nothingToThinkWith: (runner: string, provider: string) =>
    `${runner} has nothing to think with: no ${provider} API key, and it isn't signed in to ${provider} on this computer.`,
  /** plan is what the runner signs in with: "Claude" or "ChatGPT". */
  planNotSignedIn: (runner: string, plan: string) => `${runner} pays with a ${plan} plan, and isn't signed in on this computer.`,
  keyMissing: (runner: string, provider: string) => `${runner} pays with the company's ${provider} API key, and there is none yet.`,
  notItsModels: (runner: string, provider: string) => `${runner} doesn't run ${provider}'s models.`,
  changeThinksWith: 'Change what it thinks with',
  budgetUsedUp: 'Budget used up',
  budgetUsedUpText: 'It has used its budget for this month: it starts no run until next month.',
  raiseBudget: 'Raise its budget',
  turnOnAccess: 'Turn it on in Computer access',
  commandsOff: 'Commands are off',
  commandsOffText: 'It may run commands, but Computer access turns them off for every agent.',
  webOff: 'The web is off',
  webOffText: 'It may use the web, but Computer access turns it off for every agent.',
  browserOff: 'Its browser is off',
  browserOffText: 'It may use a browser, but Computer access turns browsers off for every agent.',
  noBrowser: 'No browser here',
  /** problem is why no browser can run, as the server says it. */
  noBrowserText: (problem: string) => `It may use a browser, but none can run here: ${problem}`,

  // What waits an agent's turn: in short, and in full; min is how long the oldest has waited, in minutes.
  queueShort: (n: number) => `${n} next`,
  queueLong: (n: number, min: number) =>
    `${n === 1 ? 'A task waits its' : `${n} tasks wait their`} turn, after what it works on now; ${n === 1 ? 'it has' : 'the oldest has'} waited ${min} min.`,

  // Whom an agent waits for: colleagues it gave work (names said as a sentence says them), or answers.
  waitsFor: (names: string) => `Waits for ${names}`,
  waits: (n: number) => (n === 1 ? 'Waits for an answer' : `Waits for ${n} answers`),
}
