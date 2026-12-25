// How the UI names the roles of people, and what each may do (see Role).
import { roleAtLeast, type Role, type User } from './api'
import { t } from './i18n'

// roleName is a role's name, as a badge says it: "Admin".
export const roleName = (r: Role) => t.roles.name[r] ?? r

// roleWithArticle says a role in a sentence: "an admin".
export const roleWithArticle = (r: Role) => t.roles.inSentence[r] ?? r

// roleAbout says what a role may do, beyond the roles after it.
export const roleAbout = (r: Role) => t.roles.about[r] ?? ''

// can says whether user may do what role may.
export const can = (user: User | null | undefined, role: Role) => roleAtLeast(user?.role, role)
