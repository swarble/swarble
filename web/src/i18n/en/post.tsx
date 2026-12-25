import type { ReactNode } from 'react'

// The words of Post.tsx: a post on a page of its own, with its replies as
// comments, the steps of its runs, and its details.
export const post = {
  home: 'Home',
  agentGone: 'The agent of this post is gone.',
  stopAllTitle: 'Stop every agent’s work on it',
  stopAll: 'Stop all',
  replies: (n: number) => (n === 0 ? 'No replies yet' : n === 1 ? '1 reply' : `${n} replies`),

  // The line that says whose answer the agent the work is with waits for.
  waitsForYou: (agent: string) => `${agent} waits for your answer, to go on.`,
  waitsFor: (agent: string, person: string) => `${agent} waits for ${person}’s answer, to go on.`,
  waitsForAnswer: (agent: string) => `${agent} waits for an answer, to go on.`,

  // The box to reply in.
  answerTo: (agent: string) => `Answer ${agent}…`,
  replyTo: (agent: string) => `Reply to ${agent}…`,
  answer: 'Answer',
  /** names are the agents the work is with, and n how many they are. */
  replyOnceDone: (names: string, n: number) => `You can reply once ${names} ${n > 1 ? 'are' : 'is'} done.`,

  // A run's status, and what goes under its answer.
  stop: 'Stop',
  took: (seconds: number) => `took ${seconds} s`,
  hideSteps: 'Hide steps',
  showSteps: 'Show steps',
  runAgain: 'Run again',
  noSteps: 'No steps but the answer.',

  // The post's details: its facts, and a table of its runs.
  details: {
    title: 'Details',
    agent: 'Agent',
    /** agent is the agent's link, and facts its runner and model. */
    agentOn: (agent: ReactNode, facts: string) => (
      <>
        {agent}, on {facts}
      </>
    ),
    scheduleBy: 'Schedule by',
    startedBy: 'Started by',
    someoneWhoLeft: 'someone who left',
    started: 'Started',
    runs: 'Runs',
    oneRun: 'One',
    /** n runs, of agents agents. */
    runsOfAgents: (n: number, agents: number) => `${n}, of ${agents} agents`,
    /** n runs: the task and its replies. */
    runsTaskAndReplies: (n: number) => `${n}: the task and ${n - 1} ${n === 2 ? 'reply' : 'replies'}`,
    cost: 'Cost',
    /** cost is in dollars: "$1.20". */
    costAbout: (cost: string) => `${cost}, as the runner counts it`,
    read: 'Read',
    /** tokens is how many, as the page writes it: "11.0K". */
    tokensRead: (tokens: string) => `${tokens} tokens in all, cached or not, as the runner counts them`,

    // What each run was, in the table's first column.
    scheduled: 'Scheduled',
    skill: 'Skill',
    task: 'Task',
    handedOverBy: (agent: string) => `Handed over by ${agent}`,
    askedBy: (agent: string) => `Asked by ${agent}`,
    givenBy: (agent: string) => `Given by ${agent}`,
    workBack: 'Work back',
    /** n counts the replies, from 1. */
    reply: (n: number) => `Reply ${n}`,

    // The table's other columns.
    run: 'Run',
    status: 'Status',
    by: 'By',
    took: 'Took',
    context: 'Context',
    contextTitle: "How full the model's context was at the end of the run, in tokens",
    seconds: (n: number) => `${n} s`,

    /** session is the ID of the session, as code. */
    agentSession: (agent: string, session: ReactNode) => (
      <>
        {agent}’s session: {session}
      </>
    ),
    runnerSession: (session: ReactNode) => <>The runner’s session: {session}</>,
  },
}
