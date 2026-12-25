// The words of Questions.tsx: what agents ask the people, as forms, and
// their answers.
export const questions = {
  // Whom a question asks: to is everyone, you (the person signed in) or
  // someone else, whose name is name.
  /** Over a question on a card: "Writer asks for you"; agent is undefined when the agent is gone. */
  asks: (agent: string | undefined, to: 'everyone' | 'you' | 'someone', name: string) =>
    `${agent ?? 'An agent'} asks ${to === 'everyone' ? 'for everyone' : to === 'you' ? 'for you' : `for ${name}`}`,
  /** At the head of a question's form: "Question for you". */
  questionFor: (to: 'everyone' | 'you' | 'someone', name: string) =>
    `Question ${to === 'everyone' ? 'for everyone' : to === 'you' ? 'for you' : `for ${name}`}`,
  /** Whom a question asks, when that person's name is unknown. */
  someone: 'someone',
  aQuestion: 'A question',
  question: 'Question',

  // Answering, or cancelling; agent is undefined when the agent is gone.
  /** Asked before a question is cancelled. */
  confirmCancel: (agent: string | undefined) =>
    `Cancel this question? Nobody does what it is about: ${agent ?? 'the agent'} stops that part of the work.`,
  wouldPick: (agent: string | undefined) => `${agent ?? 'The agent'} would pick this`,
  suggested: 'Suggested',
  answer: 'Answer',
  yourAnswer: 'Your answer',
  somethingElse: 'Something else…',
  anotherAnswer: 'Another answer',
  aNote: 'A note',
  answerAgent: (agent: string | undefined) => `Answer ${agent ?? 'the agent'}…`,
  noteHelp: 'Anything else to say with your answer',
  addNote: 'Add a note',
  cancelTask: 'Cancel the task',
  sendAnswer: 'Send answer',

  // A question once it is over; when is how long ago, as "5 min ago".
  answered: (by: string, when: string) => `${by} answered ${when}.`,
  cancelled: (by: string, when: string) => `${by} cancelled it ${when}: nobody does what it was about.`,
}
