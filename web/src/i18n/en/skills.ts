// The words of Skills.tsx: the buttons that run an agent's skills, and its
// Skills tab, where people add, change and delete them.
export const skills = {
  // The bar of buttons that run its skills.
  runASkill: 'Run a skill',
  /** skill is the skill's name, as its button says it: "Blog post". */
  started: (skill: string) => `${skill} started.`,
  /** input is what a run of the skill needs, as its author wrote it: "the page’s address". */
  itAsksFor: (input: string) => `It asks for ${input}.`,
  /** skill is the skill's name, as its button says it: "Blog post". */
  runTitle: (skill: string) => `Run ${skill}`,

  // The Skills tab.
  /** name is the agent's name. */
  about: (name: string) =>
    `A skill is something ${name} knows how to do. It sees every skill’s name and description, and reads the skill when a task calls for it. Run one here, or with its button at the top of ${name}’s page.`,
  newSkill: 'New skill',
  noSkills: 'No skills yet.',
  /** input is what a run of the skill needs, as its author wrote it: "the page’s address". */
  runAsksFor: (input: string) => `A run asks for ${input}.`,
  oneClick: 'Runs in one click.',

  // The form that adds or edits a skill.
  confirmDelete: (name: string) => `Delete the skill ${name}, with every file in its folder?`,
  /** An example of a skill's name: lowercase words joined by hyphens, of a to z and 0 to 9 only. */
  namePlaceholder: 'blog-post',
  description: 'Description',
  descriptionPlaceholder: 'Writes a blog post. Use when asked for a post or an article.',
  input: 'What a run needs',
  inputPlaceholder: 'the page’s address',
  inputHelp:
    'What its button asks for, like “the page’s address”. Leave it empty if the skill needs nothing: its button then runs it in one click.',
  instructions: 'Instructions',
  instructionsPlaceholder: "1. Ask what the post is for, if the task doesn't say. 2. Draft it. 3. Cut a third.",
  instructionsHelp:
    'Read when a task calls for it. The skill’s folder can hold more files for the instructions to point to, like scripts and templates.',
  deleteSkill: 'Delete skill',
  addSkill: 'Add skill',
}
