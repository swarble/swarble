// The words of roles.ts: the roles of people.
export const roles = {
  name: { owner: 'Owner', admin: 'Admin', editor: 'Editor', user: 'User' },
  /** A role in a sentence, as in "invited you as an admin". */
  inSentence: { owner: 'an owner', admin: 'an admin', editor: 'an editor', user: 'a user' },
  /** A role in a sentence without an article, as in "Invited editor, not joined yet". */
  withoutArticle: { owner: 'owner', admin: 'admin', editor: 'editor', user: 'user' },
  /** What a role may do, beyond the roles after it. */
  about: {
    owner: 'Everything an admin does, and also manages the owners and resets the server.',
    admin: 'Also manages people, AI, computer access, repositories, integrations, secrets and the server, and deletes agents.',
    editor: 'Also makes, changes and runs agents, their skills and schedules, and the company memory.',
    user: 'Works in the office: gives agents tasks, answers their questions, replies and talks with people.',
  },
}
