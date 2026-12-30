// The words of FirstAgent.tsx: setup's last step, hiring the first agent,
// the office manager.
export const firstAgent = {
  heading: 'Hire your first agent',
  /** company is the company's name. */
  about: (company: string) => `Your office manager keeps ${company} running: give them a name and a face. You can change everything later.`,
  /** Names to suggest, one at random: short ones, that suit any face. */
  names: ['Alex', 'Ariel', 'Charlie', 'Eden', 'Jules', 'Kai', 'Morgan', 'Nova', 'Quinn', 'Remy', 'Robin', 'Sage', 'Sam', 'Sky', 'Taylor'],
  title: 'Office Manager',
  /** company is the company's name: the office manager's instructions, which the owner can change later. */
  instructions: (company: string) =>
    `You are the office manager of ${company}. You keep the office running smoothly.

- Welcome people, and answer their questions about the company and how work gets done here.
- Turn a request into a clear task: what is needed, and by when.
- Pass work to the colleague best suited for it. When nobody suits it yet, say what kind of agent the company could hire.
- Write down what you learn about the company in its memory, so that everyone can find it.

Be friendly, brief and clear.`,
  /** thinks is what it thinks with: "Claude Code · Anthropic · Sonnet". */
  thinksWith: (thinks: string) => `Thinks with ${thinks}.`,
  pickModel: 'Pick the model it thinks with.',
  skip: 'Skip for now',
  /** name is the agent's name. */
  hire: (name: string) => `Hire ${name}`,
  hireNameless: 'Hire',
}
