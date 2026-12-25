// The words of PersonCard.tsx: a person's card, opened by clicking them.
export const personCard = {
  you: '(you)',
  waitForYou: 'Agents wait for your answer',
  /** first is the person's first name. */
  waitFor: (first: string) => `Agents wait for ${first}’s answer`,
  /** first is the person's first name. */
  sayTo: (first: string) => `Say something to ${first}…`,
  messageTo: (name: string) => `A message to ${name}`,
  said: 'Said on Home.',
  openHome: 'Open Home',
  noAgentAnswers: 'No agent answers what you say to people.',
}
