// The words of OfficePage.tsx: the office's page, and the bar over the
// office while a runner is turned off.
export const officePage = {
  title: 'Office',
  newAgent: 'New agent',
  // While a runner is turned off: whose agents doze (names said as a sentence
  // says them, n of them), and until when, as an admin is told it, who turns
  // it on, and as everyone else is.
  runnerOffForAdmin: (runner: string, agents: string, n: number) =>
    `${runner} is turned off: ${agents} ${n === 1 ? 'dozes' : 'doze'} until it is turned on again.`,
  runnerOff: (runner: string, agents: string, n: number) =>
    `${runner} is turned off: ${agents} ${n === 1 ? 'dozes' : 'doze'} until an admin turns it on again.`,
  turnOn: 'Turn it on in Settings → AI',
}
