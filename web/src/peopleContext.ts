// The people of the office, as the pages around them read them once: their
// names, roles, profiles and Gravatar pictures (see Shell, in App.tsx).
import { createContext, useContext } from 'react'
import type { User } from './api'

export const PeopleContext = createContext<User[]>([])

// usePeople returns the people of the office.
export const usePeople = () => useContext(PeopleContext)

// MeContext is the person signed in, for the pages that show only what
// their role may do (see roles.ts).
export const MeContext = createContext<User | null>(null)

// useMe returns the person signed in.
export const useMe = () => useContext(MeContext)
