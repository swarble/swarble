import type { ReactNode } from 'react'

// The words of AgentMemory.tsx: the Memory tab of an agent, its MEMORY.md
// and its topic files.
export const agentMemory = {
  title: (agent: string) => `${agent}’s memory`,
  /** The facts of the memory: when it changed ("5 min ago"), its size, and how much of it the agent is told ("4 KB"). */
  facts: (ago: string, size: string, told: string) => `Changed ${ago} · ${size}, of which it is told ${told} before every task`,
  nothingYet: 'Nothing yet.',
  about: (agent: string) =>
    `What ${agent} learned in its work that helps it later: what people prefer, decisions, where things are, mistakes not to make again. It saves each as it learns it, and is told this index before every task; the details go in its topic files, below, which it reads when a task needs them. Correct what is wrong; it goes by what you write. The company’s memory and rules, which every agent knows, are in Settings → Memory and Settings → Company.`,
  /** told is how much of its memory the agent is told: "4 KB". */
  tooLong: (told: string, agent: string) =>
    `It is longer than the ${told} ${agent} is told of it: the rest is cut. ${agent} moves the details into topic files itself in its next task, if it can write files; or move them yourself.`,
  label: 'MEMORY.md, in Markdown',
  example: '- Ada wants figures in a table.\n- memory-topics/customers.md: who our customers are',
  forgotAll: (agent: string) => `${agent} forgot all of it.`,
  clear: 'Clear',
  clearConfirm: (agent: string) => `Clear ${agent}’s memory? It forgets all of MEMORY.md; its topic files stay.`,

  // The agent's topic files.
  topics: {
    title: 'Topic files',
    /** folder and archive are the topic files' folder and the archive's file, as code. */
    about: (agent: string, folder: ReactNode, archive: ReactNode) => (
      <>
        The details {agent} keeps, a file per subject, in {folder} of its workspace. What it learned that is no longer true goes to {archive},
        with the day it went.
      </>
    ),
    none: 'None yet.',
    /** name is the topic file's: customers.md. */
    inMarkdown: (name: string) => `${name}, in Markdown`,
    deleteConfirm: (name: string, agent: string) => `Delete ${name}? ${agent} forgets what it says.`,
  },
}
