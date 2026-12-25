import type { ReactNode } from 'react'

// The words of NewAgent.tsx: making an agent, a step at a time, and the
// gallery of templates it can start from.
export const newAgent = {
  // The pages of making an agent, as the bar of steps names them.
  steps: 'Steps',
  step: {
    start: 'Start',
    identity: 'Name',
    instructions: 'Instructions',
    skills: 'Skills',
    brain: 'Thinks with',
    access: 'Access',
    review: 'Review',
  },

  // Starting, and what each page needs before the next one.
  confirmStartOver: 'Start over? What you changed is replaced.',
  giveName: 'Give it a name.',
  /** runner is the runner's name, or "the runner". */
  pickModelFor: (runner: string) => `Pick a model for ${runner}.`,
  theRunner: 'the runner',
  /** The agent, in a sentence, while it has no name yet. */
  theAgent: 'the agent',

  // The heads of the pages.
  title: 'New agent',
  startAbout:
    'Start from a template, which comes with its instructions and skills, or from a blank agent. You can change everything on the next pages.',
  /** template is the template's name. */
  titleFrom: (template: string) => `New agent from ${template}`,
  fromTemplateAbout: 'Everything the template set is yours to change.',
  blankAbout: 'A blank agent: say who it is and how it works.',
  whoIsIt: 'Who is it?',
  whoIsItAbout: 'Its name, and its face in the office: click the face to pick another, and its color.',
  /** name is the agent's name, or "the agent". */
  howItWorks: (name: string) => `How ${name} works`,
  /** template is the template's name. */
  templateInstructions: (template: string) =>
    `The ${template} template’s instructions. Tune them to your company: its products, its customers, how you like things done.`,
  blankInstructions: 'Say who it is, what it does, and how you like it done.',
  skillsTitle: 'Skills it starts with',
  /** name is the agent's name, or "the agent". */
  skillsAbout: (name: string) =>
    `Things ${name} knows how to do, step by step. Each is a button on its card and its page, which runs it. Uncheck those it doesn’t need; you can add skills of your own, and change these, on its page later.`,
  /** input is what a run of the skill needs, as its author wrote it: "the page’s address". */
  whenItRuns: (input: string) => `When it runs, it asks for ${input}.`,
  oneClick: 'Runs in one click.',
  /** name is the agent's name, or "the agent". */
  thinksWithTitle: (name: string) => `What ${name} thinks with`,
  thinksWithAbout: 'The runner that does its work, and the AI model it thinks with.',
  /** name is the agent's name, or "the agent". */
  mayDoTitle: (name: string) => `What ${name} may do`,
  mayDoAbout: 'On this computer, within what an admin allows every agent.',

  // The last look, which makes it.
  noName: 'No name yet',
  noTitle: 'No title',
  startedFrom: 'Started from',
  /** template is the template's name. */
  theTemplate: (template: string) => `The ${template} template`,
  aBlankAgent: 'A blank agent',
  instructions: 'Instructions',
  noInstructions: 'None: it goes by the company’s rules and memory only.',
  skills: 'Skills',
  none: 'None',
  thinksWith: 'Thinks with',
  may: 'May',
  nothingButThink: 'Nothing but think',
  /**
   * The line of what it may do: may is what it may do, a list of what Swarble
   * calls its tools ("read and write files, run commands"), or nothingButThink;
   * repositories are the code repositories it works on, if any.
   */
  mayLine: (may: ReactNode, repositories: string[]) =>
    repositories.length > 0 ? (
      <>
        {may}; works on {repositories.join(', ')}
      </>
    ) : (
      may
    ),
  skillsLater: 'Give it skills on its page once it is made.',
  isManager: 'It is a manager: it runs the work of those who report to it. Pick who does on their edit pages, under Team.',
  back: 'Back',
  making: 'Making it…',
  /** name is the agent's name, or "the agent". */
  make: (name: string) => `Make ${name}`,
  continue: 'Continue',

  // The gallery of templates.
  /** The shelf of templates without a category. */
  otherShelf: 'Other',
  searchPlaceholder: 'Search templates: SEO, pull requests, app store…',
  search: 'Search the templates',
  shelves: 'Shelves',
  all: 'All',
  blank: 'Blank agent',
  fromScratch: 'From scratch',
  blankBlurb: 'Give it a name, write how it works, and add its skills as you go.',
  skillCount: (n: number) => (n === 1 ? '1 skill' : `${n} skills`),
  noMatch: (query: string) => `No template matches “${query}”.`,
  startBlank: 'Start a blank agent',

  // A template's page in the gallery.
  allTemplates: 'All templates',
  itsSkills: 'Its skills',
  /** input is what a run of the skill needs, as its author wrote it: "the page’s address". */
  asksFor: (input: string) => `Asks for ${input}.`,
  worksWithTitle: 'It works with',
  /**
   * thinksWith is what it thinks with ("Claude Code · Anthropic · Sonnet"),
   * may what it may do, a list of what Swarble calls its tools.
   */
  worksWith: (thinksWith: string, may: string) => `${thinksWith}; it may ${may}.`,
  toldToWork: 'How it is told to work',
  yoursToChange: 'Everything stays yours to change on the next pages.',
  useTemplate: 'Use this template',
}
