// The words of ModuleSettings.tsx: Settings → Modules.
export const moduleSettings = {
  title: 'Modules',
  about:
    'Features to add to Swarble when your company needs them. A module that is off shows nowhere and costs agents nothing; turning one off hides it and keeps its data. Give an agent a module’s tools on the agent’s page: Edit, under Modules.',
  noModules: 'This Swarble has no modules.',

  // A module on a line.
  /** names are the agents given the module's tools, one or more. */
  haveTools: (names: string[]) => `${names.join(', ')} ${names.length === 1 ? 'has' : 'have'} its tools`,
  noneHaveTools: 'No agent has its tools yet',
  /** name is an agent's: its face links to its edit page. */
  editAgent: (name: string) => `${name}: edit`,
  turnOff: (module: string) => `Turn ${module} off`,
  turnOn: (module: string) => `Turn ${module} on`,
}
