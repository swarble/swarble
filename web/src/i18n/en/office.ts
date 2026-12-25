// The words of office/Office.tsx: the office, its desks and the agents at them.
export const office = {
  // How an agent is doing, as the pill on the floor in front of its desk says it.
  status: { working: 'Working', queued: 'Queued', failed: 'Last run failed' },
  startsInAMoment: 'starts in a moment',

  // The floor, and what is on it.
  floor: 'Office floor',
  desks: 'Desks',
  /** The company's name on the office wall, which shows it in capitals. */
  wallName: (company: string) => `${company} office`,
  settings: 'Settings',
  settingsAbout: 'Settings: the company, its people, memory and files, and what agents run on',

  // The office's sounds.
  mute: 'Mute the office',
  muted: 'The office is muted. Turn its sounds on',

  // The free desk, until there is an agent.
  freeDesk: 'A free desk for the first agent',
  freeDeskStart: 'A free desk. Start your first agent',
  startFirst: 'Start your first agent',

  // Zooming the floor.
  zoom: 'Zoom',
  zoomIn: 'Zoom in',
  zoomInHelp: 'Zoom in (or pinch, or ⌘ and scroll)',
  zoomOut: 'Zoom out',
  fit: 'Fit the office',
  fitHelp: 'Fit the whole office',

  // An agent at its desk.
  /** Shown once an agent has 3 tasks or more. */
  tasks: (n: number) => `${n} tasks: the one it works on, and those that wait their turn`,
  /** What an agent said that hasn't been read: how much, its name, and the oldest, as text. */
  unreadFrom: (n: number, agent: string, text: string) => `${n} unread from ${agent}: ${text}`,
  unread: (n: number) => (n > 1 ? `${n} unread, the oldest first` : 'Unread'),
  openQuestion: 'Open the question, to answer it',
  openWaitedPost: 'Open the post it waits on',
  /**
   * What the click on an agent at its desk is, for those who hear the page:
   * its name and title (title '' for none); how it is doing (status '' for
   * idle); whether it dozes; the answers it waits for and the colleagues it
   * waits for, as waits and waitsFor say them ('' for none); how many tasks it
   * has (0 for too few to say); and whether it is out for a stroll.
   */
  seatLabel: (p: {
    name: string
    title: string
    status: string
    asleep: boolean
    waits: string
    waitsFor: string
    tasks: number
    away: boolean
  }) =>
    `${p.name}${p.title ? `, ${p.title}` : ''}${p.status ? `: ${p.status}` : ''}${p.asleep ? ': dozing, its runner is off' : ''}${p.waits ? `: ${p.waits.toLowerCase()}` : ''}${p.waitsFor ? `: ${p.waitsFor.toLowerCase()}` : ''}${p.tasks ? `, ${p.tasks} tasks` : ''}${p.away ? ', out for a stroll' : ''}. Show what it is doing`,
}
