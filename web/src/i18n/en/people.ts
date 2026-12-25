// The words of People.tsx: Settings → People, with the invite links, and a
// person's profile.
export const people = {
  title: 'People',
  inviteButton: 'Invite someone',
  about:
    'The people of the company who can sign in, and their roles. Each role does everything the ones under it do: a user works in the office; an editor also makes and changes agents, their skills and schedules, and the memory; an admin also manages people, AI and the server; an owner also manages the owners. Agents are told each person’s title and what they say about themselves.',

  // A person on a line.
  you: '(you)',
  activeNow: 'active now',
  /** ago is when, as "3 min ago". */
  lastActive: (ago: string) => `last active ${ago}`,
  roleOf: (name: string) => `Role of ${name}`,
  profile: 'Profile',
  removeConfirm: (name: string) => `Remove ${name}? They won't be able to sign in. Their runs stay.`,

  // An invite link not used yet.
  /** role is said as in this sentence, without an article: "editor". */
  invitedNotJoined: (role: string) => `Invited ${role}, not joined yet`,
  /** by is who made it; ago when, as "3 min ago"; until the day it stops working. */
  invitedBy: (by: string, ago: string, until: string) => `By ${by}, ${ago}. The link works until ${until}.`,
  anAdmin: 'an admin',
  cancelInvite: 'Cancel invite',

  // A person's profile: their title and what they say about themselves.
  profileOf: (name: string) => `${name}’s profile`,
  titleLabel: 'Title',
  titleExample: 'Head of marketing',
  titleHelp: 'What they do, in a few words. Agents and people see it beside their name.',
  aboutLabel: 'About',
  aboutExample: 'What I work on, and what to ask me about.',
  aboutHelp: 'Every agent is told it, so it knows whom to ask what. At most 500 characters.',

  // The dialog that makes an invite link.
  invite: {
    title: 'Invite someone',
    sendIt: 'Send this link to them yourself: Swarble doesn’t send email. They choose their name and password when they open it.',
    link: 'Invite link',
    worksOnce: 'It works once, for 7 days.',
    create: 'Create invite link',
  },
}
