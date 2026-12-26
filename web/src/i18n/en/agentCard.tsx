import type { ReactNode } from 'react'

// The words of AgentCard.tsx: the card of an agent, opened in the office.
export const agentCard = {
  // How the agent is doing, as the card's pill says it.
  status: { needsSetup: 'Needs setup', dozing: 'Dozing', working: 'Working', queued: 'Queued', failed: 'Last task failed' },

  // Why it dozes, after what is turned off: until an admin turns its runner on again.
  /** link is the link to Settings → AI, whose words are turnedOnAgain. */
  dozesUntilLink: (agent: string, link: ReactNode) => (
    <>
      {agent} dozes until {link}.
    </>
  ),
  turnedOnAgain: 'it is turned on again',
  dozesUntilAdmin: (agent: string) => `${agent} dozes until an admin turns it on again in Settings → AI.`,
  adminCanFix: 'An admin can fix it.',
  /** fix and other are links: two ways to fix what keeps it from working. */
  fixOr: (fix: ReactNode, other: ReactNode) => (
    <>
      {fix}, or {other}
    </>
  ),

  // The question it waits for an answer to, the work it waits for, and what it does or did.
  answerIt: 'Answer it',
  openThePost: 'Open the post',
  openItsPost: 'Open its post',
  /** task is what it waits to start on. */
  waitingToStart: (task: string) => `Waiting to start: ${task}`,
  stop: 'Stop',
  lastFailed: 'Last task failed',
  lastStopped: 'Last task, stopped',
  lastAnswer: 'Last answer',
  noAnswer: 'No answer.',

  // Its skills.
  skills: 'Skills',
  starting: 'Starting…',
  runFor: 'Run…',
  /** input is what the skill asks for, in its own words. */
  whatFor: (skill: string, input: string) => `What to run ${skill} for: ${input}`,
  skillStarted: (skill: string) => `${skill} started.`,

  // Giving it a task.
  cantWork: (agent: string) => `${agent} can’t work yet`,
  giveTask: (agent: string) => `Give ${agent} a task…`,
  taskFor: (agent: string) => `A task for ${agent}`,
  hasIt: (agent: string) => `${agent} has it.`,
  followPost: 'Follow its post',

  // The way to its page.
  openPage: (agent: string) => `Open ${agent}’s page`,
  pageAbout: 'Its tasks, files, skills, memory and settings',
}
