// The words of Schedules.tsx: what agents do on their own, again and
// again, and when.

// The units of "every", by their value in the form.
const units = { minutes: 'minutes', hours: 'hours', days: 'days' }

export const schedules = {
  newSchedule: 'New schedule',

  // The main menu's page of every schedule.
  page: {
    title: 'Schedules',
    about:
      'What agents do on their own, again and again: run a skill or a prompt every few minutes, every morning or every Monday. Each run is a post on Home.',
    noAgents: 'No agents yet. Start one, then give it something to do on a schedule.',
    newAgent: 'New agent',
    none: 'Nothing runs on a schedule yet. Have an agent run a skill every morning, or check something every hour.',
    nothingOnSchedule: 'Nothing on a schedule',
    addFor: (agent: string) => `Add a schedule for ${agent}`,
  },

  // The Schedules tab of an agent's page.
  agent: {
    about: (agent: string) =>
      `What ${agent} does on its own, again and again: run one of its skills, or a prompt. Each run is a post in its activities and on Home.`,
    none: 'Nothing on a schedule yet.',
  },

  // An agent's schedules, a row each.
  rows: {
    onIt: (agent: string) => `${agent} is on it.`,
    /** prompt is what the skill runs for, after its chip. */
    forPrompt: (prompt: string) => `for ${prompt}`,
    /** when says when it runs next: "in 5 min". */
    next: (when: string) => `next ${when}`,
    paused: 'paused',
    setBy: (person: string) => `set by ${person}`,
    /** when says how long ago it ran: "5 min ago". */
    lastRun: (when: string) => `last run ${when}`,
    runNowTitle: 'Run it once now: when it runs next stays',
    runNow: 'Run now',
    pause: 'Pause',
    resume: 'Resume',
  },

  // The dialog that adds a schedule, or changes one.
  dialog: {
    /** The agent's name, when it isn't known. */
    theAgent: 'the agent',
    title: (agent: string) => `${agent}’s schedule`,
    deleteTitle: 'Delete this schedule?',
    deleteIt: 'Delete it',
    deleteAbout: (agent: string) => `${agent} stops doing this on its own. The posts of its runs stay in its activities and on Home.`,
    agent: 'Agent',
    whatItDoes: 'What it does',
    runSkill: 'Run a skill',
    writePrompt: 'Write a prompt',
    noSkills: (agent: string) => `${agent} has no skills yet: write a prompt of what to do each time.`,
    skill: 'Skill',
    inputHelp: 'What each run is for: the skill asks for it.',
    prompt: 'Prompt',
    promptExample: 'Check the support inbox, answer what you can, and list what needs a person.',

    // When it runs: the words between its fields read on with them, as
    // "every week on Monday at 09:00 in Europe/London".
    when: 'When',
    whenItRuns: 'When it runs',
    repeat: 'Repeat',
    kinds: {
      every: 'every',
      daily: 'every day',
      weekdays: 'on weekdays',
      weekly: 'every week',
      monthly: 'every month',
      custom: 'on a cron schedule',
    },
    everyHowMany: 'Every how many',
    unitLabel: 'Minutes, hours or days',
    units,
    onWord: 'on',
    onWeekday: 'On',
    onTheWord: 'on the',
    onDay: 'On day',
    atWord: 'at',
    atTime: 'At',
    cronExpression: 'Cron expression',
    inWord: 'in',
    timeZone: 'Time zone',
    /** max is the most "every" takes in unit. */
    wholeNumber: (max: number, unit: keyof typeof units) => `Write a whole number from 1 to ${max} ${units[unit]}.`,
    customHelp: 'Five fields: minute, hour, day of the month, month, day of the week.',
    everyHelp: 'Counted from when it is saved, then from each run.',
    /** when says when it runs: "Weekdays at 09:00". */
    whenHelp: (when: string) => `${when}.`,
    skipped: 'A time that comes while its last run still goes is skipped.',

    deleteSchedule: 'Delete schedule',
    addSchedule: 'Add schedule',
    runsAsYou: 'Its runs start as you. Pause it, or change it, any time.',
  },
}
