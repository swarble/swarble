import type { ComponentType, ReactNode } from 'react'
import type { Agent, Info, User } from '../api'

// The contract between Swarble's web UI and the web side of its modules:
// what a module's pages are given, and what a module gives. index.ts lists
// the modules; modules/README.md in the repository says how to write one.
// A module calls its API with moduleCall (api.ts).

// ModulePageProps is what a module's page is given.
export type ModulePageProps = {
  sub: string // the rest of the page's address, after #/m/<id>/: "" for its first page, "3" or "tasks/12" for others
  agents: Agent[] | null
  info: Info
  user: User
  onChanged: () => void // tells the office something changed, such as a task given to an agent
}

// AgentTabProps is what a module's tab of an agent's page is given.
export type AgentTabProps = {
  agent: Agent // the agent whose page it is
  agents: Agent[]
  info: Info
  user: User
  onChanged: () => void
}

// ModuleMenuItem is a link of a module in the main menu, to #/m/<id>/<sub>.
export type ModuleMenuItem = {
  label: string
  icon: (size: number) => ReactNode
  sub?: string // "" or left out for the module's first page
}

// WebModule is a module's web side. What it adds shows only while the
// module is on.
export type WebModule = {
  id: string // as on its Go side: its folder's name
  icon: (size: number) => ReactNode // its mark, in Settings → Modules
  // menu are its links in the main menu, in a group of their own, named
  // after the module, above the agents.
  menu?: ModuleMenuItem[]
  // agentTab is a tab of every agent's page, after its own tabs, at
  // #/agents/<agent>/m/<id>.
  agentTab?: { label: string; Tab: ComponentType<AgentTabProps> }
  Page: ComponentType<ModulePageProps> // its pages, at #/m/<id>/…
}

// moduleURL is the address of a page of module id.
export const moduleURL = (id: string, sub = '') => `#/m/${id}${sub ? `/${sub}` : ''}`

// menuItemAt returns the link of menu that the page at sub is under: the
// one whose sub is sub, or starts it, or else the module's first page.
export function menuItemAt(menu: ModuleMenuItem[], sub: string) {
  let best: ModuleMenuItem | undefined
  for (const item of menu) {
    const s = item.sub ?? ''
    if (s === '' ? !best : sub === s || sub.startsWith(`${s}/`)) best = item
  }
  return best
}
