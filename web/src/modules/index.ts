import type { WebModule } from './contract'
import { projects } from './projects'

// The web side of Swarble's modules: features that live in a folder of
// their own (modules/<id>/ in the repository, with their pages here, in
// web/src/modules/<id>/) and that a company turns on in Settings → Modules.
// contract.ts is what they keep to. A module that is on gets its pages at
// #/m/<id>/…, and if it has them, its links in the main menu, in a group
// named after it, and a tab of every agent's page.

// webModules are the modules' web sides, in the order their links show.
export const webModules: WebModule[] = [projects]

export { menuItemAt, moduleURL, type AgentTabProps, type ModuleMenuItem, type ModulePageProps, type WebModule } from './contract'
