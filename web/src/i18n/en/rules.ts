// The words of Rules.tsx: the company's rules, in Settings → Company.
export const rules = {
  title: 'Rules',
  about: 'What every agent follows in everything it does, ahead of its own instructions: told to each before every task.',
  adminOnly: 'Only an admin can change them.',
  label: 'The rules, in Markdown',
  example:
    '- Never promise a customer a date: ask Ada first.\n- Write to customers in our voice: short, plain and warm.\n- Keep secrets out of files, pull requests and replies.',
  limit: 'In Markdown, at most 16 KB.',
  /** ago is when they changed: "5 min ago"; by who changed them, or empty. */
  changed: (ago: string, by: string) => `Changed ${ago}${by ? ` by ${by}` : ''}.`,
  save: 'Save rules',
  saved: 'Saved. Every agent follows them from its next task.',
  savedNone: 'Saved: there are no rules now.',
}
