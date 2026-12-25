// The words of Home.tsx: every agent's work and what people say, on one
// page.
export const home = {
  title: 'Home',
  needsYou: 'Needs you',
  showLess: 'Show less',
  /** n is how many more wait on the person than show. */
  andMore: (n: number) => `and ${n} more`,
  empty: 'Nothing yet. Give an agent a task above, or say something to the people: what happens shows here.',
  showOlder: 'Show older',

  // What someone said to the people.
  message: {
    /** names are the names of the people it names, as a list: "Ann, Bo". */
    to: (names: string) => `to ${names}`,
    deleteConfirm: 'Delete this message? Its files stay.',
  },
}
