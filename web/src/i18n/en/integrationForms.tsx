import type { ReactNode } from 'react'

/**
 * A link or a button in a sentence: given the words it shows, which the message says, it is the element (made by the
 * dialog, with where it goes).
 */
export type Link = (words: ReactNode) => ReactNode

// The words of IntegrationForms.tsx: the dialogs that connect each kind of
// integration, or change one, with how to set each up on the service's side.
export const integrationForms = {
  // What the dialogs share: their titles and buttons, the name and key
  // fields, and the lists to pick from.
  shared: {
    change: (name: string) => `Change ${name}`,
    add: (name: string) => `Add ${name}`,
    connecting: 'Connecting…',
    connectAgain: 'Connect again',
    savedPasteNew: 'Saved. Paste a new one to replace it',
    nameHelp: 'Agents’ settings show this name, so make it tell your connections apart.',
    keySaved: 'Saved. Paste a new one, or choose its file, to replace it',
    keyPaste: 'Paste it, or choose its file',
    chooseFile: 'Choose the file…',
    /** account is the email of the service account whose key it is, as code. */
    keyOf: (account: ReactNode) => <>The key of {account}</>,
    nothingMatches: 'Nothing matches.',
  },

  // The dialog of a kind without a form of its own: its settings as they are.
  generic: {
    title: (kind: string) => `Connect ${kind}`,
    none: 'None',
    savedTypeNew: 'Saved. Type a new one to replace it',
    /** field is the setting's label: "Projects". */
    pick: (field: string) => `Pick ${field.toLowerCase()}`,
    /** nonePicked says none of what was found is picked yet. */
    found: (nonePicked: boolean) => `Found when connecting: pick those agents work on${nonePicked ? ' (none picked is every one)' : ''}.`,
    namePlaceholder: (kind: string) => `Named after the account if empty, like “${kind}”`,
    testAgain: 'Test again',
  },

  // Jira: a site, an API token, and the projects.
  jira: {
    title: 'Connect Jira',
    about:
      'Agents work on Jira through an Atlassian account’s API token. They see what the account sees, and create, change, move and comment on issues as far as its Jira permissions allow. They can’t delete anything.',
    siteStep: 'Your Jira site',
    site: 'Jira site',
    siteHelp: 'The address you open Jira at. Pasting any Jira link (like an issue’s) works too.',
    tokenStep: 'An API token',
    /** link opens Atlassian's page of API tokens. */
    openTokens: (link: Link) => <>{link('Open Atlassian API tokens')} and sign in with the account agents should use. They’ll see what it sees.</>,
    createToken: (
      <>
        Click <strong>Create API token</strong>, name it <em>Swarble</em>, choose how long it lasts, and click <strong>Create</strong>.
      </>
    ),
    copyToken: (
      <>
        Click <strong>Copy</strong>, and paste the token here with the account’s email.
      </>
    ),
    email: 'Account email',
    token: 'API token',
    pasteToken: 'Paste the token',
    connectStep: 'Connect and pick projects',
    notReady: 'Fill in the site, email and token first.',
    hint: 'Check that the site is right, that the email is the account the token belongs to, and that the whole token was pasted. Tokens can expire: make a new one if it’s old.',
    pick: 'Pick the projects agents work on. Their Jira tools reach only these.',
    filter: 'Filter projects',
    projects: 'Projects to work on',
    /** listed says the projects were found by connecting, to pick above. */
    projectsHelp: (listed: boolean) =>
      `${listed ? 'Picked above, or type keys.' : 'Project keys, or connect to pick them from a list.'} Empty means every project the account sees.`,
    /** site is the first part of the site's address, capitalized: "Acme" of acme.atlassian.net. */
    named: (site: string) => `${site} Jira`,
    example: 'Acme Jira',
    whyToken: 'Why a token, not “Sign in with Atlassian”?',
    whyTokenAbout:
      'Signing in with Atlassian needs an app registered in Atlassian’s developer console for each Swarble server, with its own secrets and callback address. An API token works right away, belongs to one account you choose, and you can revoke it any time on the same Atlassian page.',
  },

  // GitHub: a fine-grained access token, and the repositories.
  github: {
    title: 'Connect GitHub',
    about:
      'Agents read and search repositories, issues and pull requests, open and change issues, open pull requests and comment, with an access token that stays in Swarble. They can’t merge or close pull requests. To push code, give an agent a code repository too (Settings → Code repositories).',
    tokenStep: 'An access token',
    /** link opens GitHub's page that makes a new token. */
    openTokenPage: (link: Link) => <>{link('Open GitHub’s new token page')} signed in as the account agents should work as.</>,
    nameToken: (
      <>
        Name it <em>Swarble</em> and pick when it expires. Under <strong>Repository access</strong>, choose <strong>Only select repositories</strong>{' '}
        and pick the ones agents may work on.
      </>
    ),
    permissions: (
      <>
        Under <strong>Permissions</strong>, set <strong>Contents</strong>, <strong>Issues</strong> and <strong>Pull requests</strong> to{' '}
        <strong>Read and write</strong>.
      </>
    ),
    generate: (
      <>
        Click <strong>Generate token</strong>, copy it, and paste it here.
      </>
    ),
    token: 'Access token',
    connectStep: 'Connect and pick repositories',
    notReady: 'Paste the token first.',
    /** account is the GitHub login the token connected as. */
    connectedBefore: (account: string) => `Connected before as @${account}.`,
    hint: 'Check that the whole token was pasted and that it hasn’t expired or been revoked. Organizations may need to approve fine-grained tokens before they work.',
    pick: 'Pick the repositories agents work on. Their GitHub tools reach only these.',
    filter: 'Filter repositories',
    private: 'private',
    public: 'public',
    repos: 'Repositories to work on',
    /** listed says the repositories were found by connecting, to pick above. */
    reposHelp: (listed: boolean) =>
      `${listed ? 'Picked above, or type owner/name.' : 'owner/name, or connect to pick them from a list.'} Empty means every repository the token reaches.`,
    /** owner is the account or organization of the repositories, capitalized: "Acme". */
    named: (owner: string) => `${owner} GitHub`,
    example: 'Acme GitHub',
    whyToken: 'Why a token, not “Sign in with GitHub”?',
    whyTokenAbout:
      'Signing in with GitHub needs an app registered on GitHub for each Swarble server, with its own secret and callback address. A fine-grained token works right away, reaches only the repositories and permissions you picked, and you can revoke it any time on GitHub’s token page.',
  },

  // A Google Cloud service account, which Google Calendar and Google
  // Analytics connect with: making one and its key, and the key's field.
  serviceAccount: {
    step: 'A service account',
    /** link opens the project's service accounts in Google Cloud. */
    open: (link: Link) => (
      <>
        {link('Open Service accounts')} in that project, click <strong>Create service account</strong>, name it <em>swarble</em>, and click{' '}
        <strong>Done</strong>. It needs no roles.
      </>
    ),
    makeKey: (
      <>
        Open it, then <strong>Keys</strong> → <strong>Add key</strong> → <strong>Create new key</strong> → <strong>JSON</strong>. A key file downloads:
        choose it here.
      </>
    ),
    email: "The service account's email",
    chooseAnother: 'Choose another',
    chooseFile: 'Choose the key file',
    /** account is the email of the service account whose key is saved, as code. */
    savedKeyOf: (account: ReactNode) => <>Saved: the key of {account}</>,
    pasteIt: 'Or paste it',
    wholeFile: 'the whole file',
    notAKey: 'This isn’t a service account’s JSON key. Choose the file, or paste all of it.',
  },

  // Google Calendar: a service account, the calendars shared with it.
  googleCalendar: {
    title: 'Connect Google Calendar',
    about:
      'Agents find, add and change events on the Google calendars you share with a service account: a Google Cloud account of their own, which sees only what you share with it. They can’t delete events or invite people.',
    /** link opens the Google Calendar API in Google Cloud. */
    turnOnApi: (link: Link) => (
      <>{link('Turn on the Google Calendar API')} in a Google Cloud project of yours. Make one there if you have none; this costs nothing.</>
    ),
    shareStep: 'Share your calendars with it',
    /** link opens Google Calendar's settings. */
    openSettings: (link: Link) => (
      <>
        In {link('Google Calendar ↗')}, open the calendar’s <strong>Settings and sharing</strong>.
      </>
    ),
    /** account is the service account's email, as code; nothing while there is no key. */
    shareWith: (account: ReactNode) => (
      <>
        Under <strong>Share with specific people or groups</strong>, add {account || 'the service account’s email'} with{' '}
        <strong>Make changes to events</strong>, and click <strong>Send</strong>.
      </>
    ),
    copyId: (
      <>
        Copy its <strong>Calendar ID</strong>, under <strong>Integrate calendar</strong>. Your main calendar’s is your Gmail address.
      </>
    ),
    calendars: 'Calendars',
    calendarsHelp: 'Calendar IDs, separated by commas. Agents reach only these, and add events to the first unless they name another.',
    connectStep: 'Connect',
    notReady: 'Choose the key and enter a calendar first.',
    hint: 'Check that each calendar is shared with the service account, and that the Google Calendar API is on in its project.',
    namePlaceholder: 'Google Calendar',
  },

  // Google Analytics: a service account, added to the properties.
  googleAnalytics: {
    title: 'Connect Google Analytics',
    about:
      'Agents read your Google Analytics 4 properties through a service account: a Google Cloud account of their own, which sees only the properties you add it to. They run reports and look up settings; they can’t change anything in Google Analytics.',
    /** dataApi and adminApi open the two APIs in Google Cloud. */
    turnOnApis: (dataApi: Link, adminApi: Link) => (
      <>
        In a Google Cloud project of yours, turn on the {dataApi('Google Analytics Data API')} and the {adminApi('Google Analytics Admin API')}. Make a
        project there if you have none; this costs nothing.
      </>
    ),
    addStep: 'Add it to your properties',
    /** link opens Google Analytics. */
    openAccess: (link: Link) => (
      <>
        In {link('Google Analytics ↗')}, open the property, then <strong>Admin</strong> → <strong>Property access management</strong>.
      </>
    ),
    /** account is the service account's email, as code; nothing while there is no key. */
    addUser: (account: ReactNode) => (
      <>
        Click <strong>+</strong> → <strong>Add users</strong>, enter {account || 'the service account’s email'}, pick the role <strong>Viewer</strong>,
        and click <strong>Add</strong>. Do so for each property agents should read, or once under <strong>Account access management</strong> for all
        of the account’s.
      </>
    ),
    connectStep: 'Connect and pick properties',
    notReady: 'Choose the key file first.',
    hint: 'Check that both APIs are on in the service account’s project, and that it was added to the property as a Viewer. Access can take a few minutes to reach it.',
    pick: 'Pick the properties agents work on. Their Google Analytics tools reach only these; none picked is every one.',
    filter: 'Filter properties',
    properties: 'Properties to work on',
    /** listed says the properties were found by connecting, to pick above. */
    propertiesHelp: (listed: boolean) =>
      `${listed ? 'Picked above, or type IDs.' : 'Property IDs, under Admin → Property details, or links to their reports; or connect to pick them from a list.'} Empty means every property the service account sees.`,
    namePlaceholder: 'Google Analytics',
  },

  // Apple Calendar, or another CalDAV server: the account, and the calendars.
  caldav: {
    title: 'Connect Apple Calendar',
    about:
      'Agents find, add and change events on your iCloud calendars, the ones Apple Calendar shows, with an app-specific password. They can’t delete events or invite people.',
    accountStep: 'The account',
    passwordStep: 'An app-specific password',
    server: 'Server',
    serverHelp: 'The CalDAV address the service’s help gives, like dav.fastmail.com.',
    /** link opens the Apple Account's page. */
    openAccount: (link: Link) => <>{link('Open your Apple Account')} and sign in.</>,
    makePassword: (
      <>
        Under <strong>Sign-In and Security</strong>, open <strong>App-Specific Passwords</strong>, click <strong>+</strong>, name it <em>Swarble</em>, and
        click <strong>Create</strong>.
      </>
    ),
    copyPassword: 'Copy the password and paste it here, with your Apple Account’s email. Your Apple Account’s own password doesn’t work here.',
    userName: 'User name',
    appleEmail: 'Apple Account email',
    password: 'Password',
    appPassword: 'App-specific password',
    otherPassword: 'An app password, if the service has them',
    useICloud: 'Use iCloud',
    otherServer: 'Another CalDAV server, such as Fastmail or Nextcloud',
    connectStep: 'Connect and pick calendars',
    notReadyOther: 'Enter the server, user name and password first.',
    notReady: 'Enter the email and password first.',
    hint: 'Check the email, and that the password is an app-specific one that hasn’t been revoked.',
    pick: 'Pick the calendars agents work on. They reach only these, and add events to the first unless they name another.',
    filter: 'Filter calendars',
    readOnly: 'read only',
    calendars: 'Calendars to work on',
    calendarsExample: 'Home, Work',
    /** listed says the calendars were found by connecting, to pick above. */
    calendarsHelp: (listed: boolean) =>
      `${listed ? 'Picked above, or type calendar names.' : 'Calendar names, or connect to pick them from a list.'} Empty means every calendar of the account.`,
    /** host is the server's host name: dav.fastmail.com. */
    namedAfter: (host: string) => `Named after ${host}`,
    workCalendar: 'Work calendar',
    iCloudCalendar: 'iCloud Calendar',
  },

  // Slack: an app made from a manifest, its bot token, and the channels.
  slack: {
    /** command is Slack's /invite, as code. */
    moreChannels: (command: ReactNode) => (
      <>
        To give it more channels, invite the app to them in Slack ({command} and its name), then connect again and pick them. Paste a new bot token
        only if the app was installed again.
      </>
    ),
    /** link opens Slack's page that makes the app from its manifest. */
    createApp: (link: Link) => (
      <>
        {link('Create Swarble’s app on Slack ↗')} Pick your workspace, look over what it may do, and click <strong>Create</strong>. You need to be
        allowed to add apps to the workspace.
      </>
    ),
    install: (
      <>
        On the app’s page, under <strong>Install App</strong>, click <strong>Install to</strong> your workspace, then <strong>Allow</strong>.
      </>
    ),
    /** prefix is what the token starts with, as code. */
    copyToken: (prefix: ReactNode) => (
      <>
        Copy the <strong>Bot User OAuth Token</strong> it shows (it starts with {prefix}) and paste it below.
      </>
    ),
    /** command is the command that invites the app, as code. */
    invite: (command: ReactNode) => <>In Slack, invite the app to the channels agents work in: {command}. Then connect, and pick them.</>,
    manifest: 'The app’s manifest',
    /** link opens Slack's apps page. */
    manifestAbout: (link: Link) => (
      <>
        If the link doesn’t fill it in: on {link('Slack’s apps page ↗')}, click <strong>Create New App</strong> → <strong>From a manifest</strong>, pick
        your workspace, and paste this. The app needs no address of Swarble’s: agents call Slack, and Slack never calls Swarble.
      </>
    ),
    copied: 'Copied',
    copyManifest: 'Copy the manifest',
  },

  // Telegram: a bot of Swarble's own, and the chats it is linked to.
  telegram: {
    title: 'Connect Telegram',
    add: 'Add Telegram',
    /** chat is the chat's name, or its ID. */
    linked: (chat: string) => `${chat} is linked: agents can send there now.`,
    /** chat is the chat's name, or its ID. */
    unlinkConfirm: (chat: string) => `Unlink ${chat}? Agents won’t send there any more, and the bot leaves it.`,
    botStep: 'A bot of Swarble’s own',
    /** botFather opens @BotFather in Telegram; command is /newbot, as code. */
    newBot: (botFather: Link, command: ReactNode) => (
      <>
        In Telegram, open {botFather('@BotFather')} and send {command}. Name the bot as people should see it, like <em>Acme office</em>, and give it a
        username that ends in <em>bot</em>.
      </>
    ),
    copyToken: 'Copy the token it gives you, and paste it here.',
    /** command is /setprivacy, as code. */
    privacy: (command: ReactNode) => (
      <>
        For agents to read every message of a group, not only replies to the bot: send {command} to @BotFather, pick the bot, and choose{' '}
        <strong>Disable</strong>. Or make the bot an admin of the group.
      </>
    ),
    token: 'Bot token',
    /** bot is the bot's username, or '' when Swarble doesn't know it yet. */
    tokenSaved: (bot: string) => `Saved${bot ? ` (${bot})` : ''}. Paste a new one to replace it`,
    tokenHelp: 'Telegram lets one program at a time hear a bot: give Swarble a bot of its own.',
    notReady: 'Paste the bot’s token first.',
    groupsStep: 'Add it to your groups',
    saveFirst: 'Save the integration first: then add the bot to the groups agents send to, with a link from here.',
    /** error is why, as the server says it. */
    cantReach: (error: string) => `Swarble can’t reach the bot to list its chats: ${error}`,
    loading: 'Loading the chats…',
    noChats: 'No chat is linked yet. Agents send only to the chats linked here.',
    privateChat: 'Private chat',
    channel: 'Channel',
    group: 'Group',
    unlink: 'Unlink',
    /** link opens Telegram to pick a group; bot is the bot's username, in bold. */
    openTelegram: (link: Link, bot: ReactNode) => <>{link('Open Telegram')} and pick the group: Telegram adds {bot} to it, and Swarble links it.</>,
    /** bot is the bot's username. */
    addYourself: (bot: string) => `It shows here once it is linked. If it doesn’t, add ${bot} to the group yourself and send this there:`,
    command: 'The command that links a group',
    privacyOn: 'The bot gets only commands, replies to it and mentions of it in groups, until its privacy mode is off.',
    /** privateChat opens a private chat with the bot. */
    waiting: (privateChat: Link) => (
      <>
        Waiting for the bot to be added. The link works once, for an hour. For a private chat with the bot instead, {privateChat('open this one')}.
      </>
    ),
    addAnother: 'Add it to another group',
    /** bot is the bot's username, or '' when Swarble doesn't know it yet. */
    addBot: (bot: string) => `Add ${bot || 'the bot'} to a group`,
    namePlaceholder: 'Telegram',
  },
}
