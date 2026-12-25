// The words of WorkPath.tsx: the way the work of a post went, once agents
// passed it between them.
export const workPath = {
  title: 'How the work went',
  showWhat: (agent: string) => `Show what ${agent} did`,
  // What a colleague was passed, beside its name: none for a part of the task.
  wasAsked: 'was asked',
  tookOver: 'took over',
  /** The task it was passed, in quotes. */
  quoted: (task: string) => `“${task}”`,

  // How a part of the work stands; names are said as a sentence says them.
  working: 'Working',
  waitingToStart: 'Waiting to start',
  asksPeople: 'Asks the people',
  handedTo: (names: string) => `Handed to ${names}`,
  waitsFor: (names: string) => `Waits for ${names}`,
  stopped: 'Stopped',
  couldntFinish: 'Couldn’t finish',
  done: 'Done',
  gone: 'Gone',
  doneWaitsForRest: 'Done, waits for the rest',
  answered: 'Answered',
}
