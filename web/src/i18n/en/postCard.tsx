import type { ReactNode } from 'react'

// The words of PostCard.tsx: a post as a list shows it, and the parts of a
// post that its page shows too.
export const postCard = {
  // The card's latest reply, and its counts.
  /** n is how many replies come before the one the card shows. */
  earlier: (n: number) => (n === 1 ? 'See 1 earlier reply' : `See ${n} earlier replies`),
  repliesTitle: 'Replies',
  replies: (n: number) => (n === 1 ? '1 reply' : `${n} replies`),
  filesTitle: 'Files given and made',
  files: (n: number) => (n === 1 ? '1 file' : `${n} files`),
  answer: 'Answer',

  // The marks and chips in a post's head.
  /** by is who set the schedule up, if known, and when says when it runs, if known. */
  scheduleMark: (by: string, when: string) => [`On a schedule${by ? ` ${by} set up` : ''}`, when].filter(Boolean).join(': '),
  /** who are the agents the work is with: "Ann and Bo". */
  withTitle: (who: string) => `The work is with ${who} now`,
  with: (who: string) => `With ${who}`,
  waits: 'Waits for an answer',

  // Who asked the agent what. person is who it was, as a link; prompt is
  // the task, or what the skill was run for, if anything.
  asked: (person: ReactNode, prompt: string) => (
    <>
      {person} asked “{prompt}”
    </>
  ),
  /** skill is the skill's chip. */
  ran: (person: ReactNode, skill: ReactNode, prompt: string) => (
    <>
      {person} ran {skill}
      {prompt && <> for “{prompt}”</>}
    </>
  ),
  filesAttached: (n: number) => (n === 1 ? '1 file attached' : `${n} files attached`),
  download: (file: string) => `Download ${file}`,

  // What the agent made of a run.
  willStart: (agent: string) => `${agent} will start on it soon`,
  working: (agent: string) => `${agent} is working on it`,
  /** error is why, as the server said it. */
  couldntFinish: (agent: string, error: string) => `${agent} couldn’t finish this. ${error}`,
  stopped: 'Stopped before it was done.',
  nothingToSay: 'Done, with nothing to say.',
  seeMore: 'See more',
  openFile: (file: string) => `Open ${file}`,

  // The latest reply, as a card shows it.
  willAnswer: 'Will answer soon',
  writing: 'Writing…',
  noAnswer: 'No answer.',

  // The line that says what colleagues were passed came back: from are
  // their names, and to the agent's that goes on with it.
  answerBack: (from: string, to: string) => `${from}’s answer went back to ${to}`,
  workBack: (from: string, to: string) => `${from}’s work went back to ${to}`,
}
