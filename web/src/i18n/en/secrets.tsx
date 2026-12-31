import type { ReactNode } from 'react'

// The words of Secrets.tsx: Settings → Secrets, the passwords, tokens and
// keys that agents use in their commands, scripts and browser.
export const secrets = {
  title: 'Secrets',
  add: 'Add a secret',
  /** sentry and stripe are the names of two secrets, as examples. */
  about: (sentry: ReactNode, stripe: ReactNode) => (
    <>
      Passwords, tokens and keys for agents to use in their commands, scripts and browser: {sentry} for sentry-cli, or {stripe} for
      a report script. Pick the ones an agent can use on its edit page, then call them by name in its instructions and skills.
    </>
  ),
  none: 'No secrets yet.',
  confirmDelete: (name: string) => `Delete ${name}? Agents that use it won’t get it anymore.`,
  missing: 'No value: it came from a backup, which holds none. Agents don’t get it until you enter it again.',
  /** by is who changed it ('' if nobody knows); when, how long ago: "3 min ago". */
  changed: (by: string, when: string) => (by ? `changed by ${by} ${when}` : `changed ${when}`),
  enterValue: 'Enter its value',
  note: 'Values are kept encrypted on this server, and handed to a run only; a backup holds the secrets without them. Agents’ commands can read them: give each the least it needs, like a read-only key.',

  // Adding a secret, or changing one.
  dialog: {
    title: 'Add a secret',
    change: (name: string) => `Change ${name}`,
    nameHelp: 'What instructions and skills call it, and the environment variable it is in.',
    description: 'What it is for',
    descriptionExample: 'Stripe, read only: for the sales report',
    descriptionHelp: 'Agents are told this, never the value.',
    value: 'Value',
    paste: 'Paste it',
    /** hint is the end of the value it has now. */
    keep: (hint: string) => `Leave it empty to keep ${hint}`,
    add: 'Add the secret',
  },
}
