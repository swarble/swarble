// The words of Integrations.tsx: the section of the company's integrations,
// connected and to add.
export const integrations = {
  title: 'Integrations',
  about:
    'The company’s connections to outside services, made once for everyone. Pick which agents use each one on the agent’s page: Edit, under Integrations. Agents get tools for them, which sign in for them: they never see the tokens and passwords, which are kept encrypted.',
  connected: 'Connected',
  noneAdmin: 'No integrations yet. Connect one below.',
  none: 'No integrations yet: an admin connects them.',
  add: 'Add an integration',
  /** How long connecting each kind takes, and what it asks for, by kind. */
  howLong: {
    jira: 'About two minutes: your Jira address and an API token, then you pick projects from a list.',
    github: 'About two minutes: a fine-grained access token, then you pick repositories from a list.',
    google_calendar: 'About five minutes: a Google Cloud service account’s key, then you share your calendars with it.',
    caldav: 'About two minutes: an app-specific password, then you pick calendars from a list.',
    google_analytics:
      'About five minutes: a Google Cloud service account’s key, then you add it to your properties as a Viewer and pick them from a list.',
    email: 'About two minutes: your address and an app password, then you choose whether agents may send or only save drafts.',
    slack: 'About five minutes: you make a Slack app for Swarble from a ready manifest, install it, and paste its token.',
    telegram: 'About two minutes: you make a bot with @BotFather, paste its token, and add it to your groups with a link.',
  },
  /** users are the names of the agents that use the integration. */
  removeConfirm: (name: string, users: string[]) => {
    const who = users.join(', ')
    return `Remove ${name}?${who ? ` ${who} will stop having it.` : ''}`
  },
  /** by is who changed it last, or ''; ago is when, as in "3 minutes ago". */
  changed: (by: string, ago: string) => `changed ${by ? `by ${by} ` : ''}${ago}`,
  /** users are the names of the agents that use the integration. */
  usedBy: (users: string[]) => (users.length ? `${users.join(', ')} use${users.length === 1 ? 's' : ''} it` : 'No agent uses it yet'),
  /** The title of an agent's face, which opens its settings. */
  editAgent: (agent: string) => `${agent}: edit`,
}
