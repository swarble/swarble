// How the UI names the roles of people, and what each may do (see Role).
import { roleAtLeast, type Role, type User } from './api'

export const roleName: Record<Role, string> = { owner: 'Owner', admin: 'Admin', editor: 'Editor', user: 'User' }

// roleWithArticle says a role in a sentence: "an admin".
export const roleWithArticle = (r: Role) => (r === 'owner' || r === 'admin' || r === 'editor' ? 'an ' : 'a ') + r

// roleAbout says what a role may do, beyond the roles after it.
export const roleAbout: Record<Role, string> = {
  owner: 'Everything an admin does, and also manages the owners and resets the server.',
  admin: 'Also manages people, AI, computer access, repositories, integrations, secrets and the server, and deletes agents.',
  editor: 'Also makes, changes and runs agents, their skills and schedules, and the company memory.',
  user: 'Works in the office: gives agents tasks, answers their questions, replies and talks with people.',
}

// can says whether user may do what role may.
export const can = (user: User | null | undefined, role: Role) => roleAtLeast(user?.role, role)
