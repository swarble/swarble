// How the UI writes times, sizes, statuses and the like.
import type { Agent, Handoff, HandoffKind, Info, Run, RunStatus } from './api'
import type { Presence } from './office/Office'

export const statusLabel: Record<RunStatus, string> = {
  queued: 'Queued',
  running: 'Working',
  done: 'Done',
  failed: 'Failed',
  stopped: 'Stopped',
}

export const isActive = (r: Run) => r.status === 'queued' || r.status === 'running'

// While a run is queued or running, pages ask for news this often.
export const POLL_MS = 1500

// rootOf is the first run of the conversation r is in: the post of it.
export const rootOf = (r: Run) => r.parent_id || r.id

// postURL is the page of the post of the conversation r is in.
export const postURL = (r: Run) => `#/posts/${rootOf(r)}`

// PostState is where the work of a post stands, from its first run and
// its replies, of one agent or more (when one gave a colleague work).
export type PostState = {
  runs: Run[] // its runs, oldest first
  active: Run[] // its runs going now, or waiting to start
  with: string[] // the agents it is with now: those working on it, else those waiting for an answer
  passed: boolean // an agent gave a colleague work in it
  going: boolean // a run goes on in it, or work given in it isn't over
  replyTo: Run | null // the run a reply goes to: the newest question, else the newest run; null while it goes on
  asks: boolean // replyTo asks something, and its agent waits for the answer
}

// postState says where the work of the post of first run root stands.
export function postState(root: Run): PostState {
  const runs = [root, ...(root.replies ?? [])]
  const active = runs.filter(isActive)
  // The runs whose questions wait for their answers, newest first.
  const questions = runs.filter((r) => r.asking && !isActive(r)).sort((a, b) => b.id - a.id)
  const holders = active.length > 0 ? active : questions
  let replyTo: Run | null = null
  if (active.length === 0) {
    const to = questions[0] ?? runs.at(-1)!
    // A reply continues its agent's session: it needs one.
    if (runs.some((r) => r.agent_id === to.agent_id && r.session_id)) replyTo = to
  }
  return {
    runs,
    active,
    with: [...new Set(holders.map((r) => r.agent_id))],
    passed: runs.some((r) => !!r.given_by),
    going: active.length > 0 || !!root.handoffs?.some((h) => h.status === 'open' || h.status === 'done'),
    replyTo,
    asks: !!replyTo?.asking,
  }
}

// names joins the names of agents ids, as a sentence says them.
export function names(ids: string[], agents: Agent[] | null | undefined) {
  const list = ids.map((id) => agents?.find((a) => a.id === id)?.name ?? id)
  return list.length <= 1 ? (list[0] ?? '') : `${list.slice(0, -1).join(', ')} and ${list.at(-1)}`
}

// money writes an amount of US dollars: "$3.20", "$25", "$1,250".
export const money = (usd: number) =>
  `$${usd.toLocaleString('en-US', usd >= 1000 || Number.isInteger(usd) ? { maximumFractionDigits: 0 } : { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`

// passedAs says what an agent passed colleague to, as kind ("" or
// undefined for a part of the task), the way a comment's foot says it.
export const passedAs = (kind: HandoffKind | undefined, to: string) =>
  kind === 'hand_over' ? `Handed ${to} the task` : kind === 'question' ? `Asked ${to} a question` : `Gave ${to} a part of the task`

// passedWord is the word beside "Writer → Analyst" for what was passed:
// none for a part of the task.
export const passedWord = (kind: HandoffKind | undefined) => (kind === 'hand_over' ? 'hands over' : kind === 'question' ? 'asks' : '')

// clip cuts text to at most n characters, with an ellipsis if it cut.
export const clip = (text: string, n: number) => (text.length > n ? `${text.slice(0, n - 1).trimEnd()}…` : text)

// plain is Markdown as text to glance at: without its marks, pictures and
// the addresses of its links, on one line.
export function plain(md: string) {
  return md
    .replace(/```[\s\S]*?```/g, ' ')
    .replace(/!\[[^\]]*\]\([^)]*\)/g, ' ')
    .replace(/\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/^\s{0,3}(#{1,6}|>|[-*+]|\d+\.)\s+/gm, '')
    .replace(/[*_`~]+/g, '')
    .replace(/\s+/g, ' ')
    .trim()
}

// agentIdFor is the ID an agent named name gets, as the server makes it
// from its name: "Content Writer" is content-writer, and the second Writer
// is writer-2. taken are the IDs agents have already.
export function agentIdFor(name: string, taken: string[]) {
  let base = ''
  let hyphen = false
  for (const ch of name
    .toLowerCase()
    .replace(/[ıßæøłđ]/g, (c) => ({ ı: 'i', ß: 'ss', æ: 'ae', ø: 'o', ł: 'l', đ: 'd' })[c] ?? c)
    .normalize('NFKD')) {
    if (/[a-z0-9]/.test(ch)) {
      if (hyphen && base) base += '-'
      hyphen = false
      base += ch
    } else if (!/\p{Mn}/u.test(ch)) {
      hyphen = true
    }
  }
  base = base.slice(0, 58).replace(/-+$/, '') || 'agent'
  let id = base
  for (let n = 2; taken.includes(id); n++) id = `${base}-${n}`
  return id
}

// ago says how long ago ms was: "just now", "5 min ago", "yesterday".
export function ago(ms: number) {
  if (!ms) return 'never'
  const s = Math.round((Date.now() - ms) / 1000)
  if (s < 60) return 'just now'
  if (s < 3600) return `${Math.floor(s / 60)} min ago`
  if (s < 86400) return `${Math.floor(s / 3600)} h ago`
  if (s < 2 * 86400) return 'yesterday'
  if (s < 7 * 86400) return `${Math.floor(s / 86400)} days ago`
  return new Date(ms).toLocaleDateString()
}

// size writes a number of bytes as people read it: "4 KB".
export function size(bytes: number) {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
}

// runFacts says who gave a run, when, how long it took and what it cost.
export function runFacts(run: Run) {
  const facts = [run.user_name || (run.user_id ? 'someone who left' : 'before sign-in'), ago(run.created_at)]
  if (run.started_at && run.finished_at) facts.push(`took ${Math.round((run.finished_at - run.started_at) / 1000)} s`)
  if (run.cost_usd > 0) facts.push(`$${run.cost_usd.toFixed(2)}`)
  return facts.join(' · ')
}

// agentFacts says what an agent runs on: "Claude Code · Anthropic · sonnet".
export function agentFacts(a: Agent, info: Info | null) {
  const runner = info?.runners.find((r) => r.id === a.runner)?.name ?? a.runner
  const provider = info?.providers.find((p) => p.id === a.provider)?.name ?? a.provider
  return [runner, provider, a.model || 'default model'].join(' · ')
}

// teamOf says where agent a stands in a team, among agents: "Manages Emma
// and Sam", "Manager", "Reports to Nora"; '' for none.
export function teamOf(a: Agent, agents: Agent[]) {
  const parts: string[] = []
  if (a.manager) {
    const team = agents.filter((o) => o.reports_to === a.id).map((o) => o.id)
    parts.push(team.length > 0 ? `Manages ${names(team, agents)}` : 'Manager')
  }
  if (a.reports_to) parts.push(`Reports to ${names([a.reports_to], agents)}`)
  return parts.join(' · ')
}

// spentText says what agent a spent this month, against its budget if it
// has one: "$3.20 of $25 this month"; '' if it has none and spent nothing.
export function spentText(a: Agent) {
  const spent = a.spent ?? 0
  if (a.budget) return `${money(spent)} of ${money(a.budget)} this month`
  return spent > 0 ? `${money(spent)} this month` : ''
}

// overBudget says whether agent a's runs cost its whole budget this month,
// as Swarble counts it: then it starts no run (see models.Budget).
export const overBudget = (a: Agent) => !!a.budget && (a.spent ?? 0) > a.budget - 0.01

// blockedBy says why agent a can't run, if it can't: its runner isn't
// installed on this computer, or an admin turned it off, or it has nothing
// to think with: no API key of the company's for its provider, and no
// sign-in of the runner's own.
export function blockedBy(a: Agent, info: Info | null) {
  return asleepWhy(a, info) || (issuesOf(a, info).find((i) => i.level === 'blocked')?.text ?? '')
}

// asleepWhy says why agent a dozes, if it does: an admin turned its runner
// off, so it waits on purpose, and nothing is broken; '' if it doesn't.
export function asleepWhy(a: Agent, info: Info | null) {
  const runner = info?.runners.find((r) => r.id === a.runner)
  return runner && runner.path && !runner.enabled ? `${runner.name} is turned off on this computer.` : ''
}

// Issue is something that keeps an agent from working: from working at all
// (blocked), or from using something it has (partial), while the rest of
// its work goes on. Each has a fix of its own, for an admin.
export type Issue = {
  level: 'blocked' | 'partial'
  label: string // what its plate in the office says, in a few words
  text: string // what is wrong, in full
  fix: string // the page that fixes it
  fixLabel: string // what fixing it is, as a link says it
}

// issuesOf says what keeps agent a from working, the worst first: its
// runner isn't installed, it has nothing to think with, its budget is used
// up; or a tool it has is off in Computer access, or can't run here.
export function issuesOf(a: Agent, info: Info | null): Issue[] {
  if (!info) return []
  const issues: Issue[] = []
  const blocked = (label: string, text: string, fix: string, fixLabel: string) => issues.push({ level: 'blocked', label, text, fix, fixLabel })
  const partial = (label: string, text: string) =>
    issues.push({ level: 'partial', label, text, fix: '#/settings/access', fixLabel: 'Turn it on in Computer access' })
  const runner = info.runners.find((r) => r.id === a.runner)
  const provider = info.providers.find((p) => p.id === a.provider)
  if (runner && !runner.path) {
    blocked('Needs setup', `${runner.name} isn't installed on this computer.`, '#/settings/ai', 'Set it up in Settings → AI')
  } else if (runner && provider && !runner.ready[provider.id]) {
    blocked(
      'Needs setup',
      provider.local
        ? `${provider.name} doesn't answer at its address.`
        : `${runner.name} has nothing to think with: no ${provider.name} API key, and it isn't signed in to ${provider.name} on this computer.`,
      '#/settings/ai',
      'Set it up in Settings → AI',
    )
  }
  if (overBudget(a)) {
    blocked(
      'Budget used up',
      'It has used its budget for this month: it starts no run until next month.',
      `#/agents/${a.id}/edit`,
      'Raise its budget',
    )
  }
  const access = info.access
  if (a.tools.includes('run') && !access.commands)
    partial('Commands are off', 'It may run commands, but Computer access turns them off for every agent.')
  if (a.tools.includes('web') && !access.web) partial('The web is off', 'It may use the web, but Computer access turns it off for every agent.')
  if (a.tools.includes('browser') && !access.browser)
    partial('Its browser is off', 'It may use a browser, but Computer access turns browsers off for every agent.')
  else if (a.tools.includes('browser') && info.browser_problem)
    partial('No browser here', `It may use a browser, but none can run here: ${info.browser_problem}`)
  return issues
}

// skillLabel is a skill's name as its button says it: "page-audit" is
// "Page audit".
export const skillLabel = (name: string) => {
  const words = name.replace(/-/g, ' ')
  return words.charAt(0).toUpperCase() + words.slice(1)
}

// fileKind says what a file is, by its name: a picture, or another file.
export const isImage = (name: string) => /\.(png|jpe?g|gif|webp|svg)$/i.test(name)

// justDoneFor is how long the office shows that an agent just finished a
// task, in milliseconds: a short task can start and end between two looks.
const justDoneFor = 8000

// presenceOf is how agent a is doing, as the office shows it.
export function presenceOf(a: Agent, info: Info | null): Presence {
  const last = a.last_run
  // The run it works on: lists of before had only its last run.
  const running = a.running !== undefined ? a.running : last?.status === 'running' ? last : null
  const queued = a.queued ?? (last?.status === 'queued' ? 1 : 0)
  const status = running ? 'working' : queued > 0 ? 'queued' : last?.status === 'failed' ? 'failed' : 'idle'
  const done = status === 'idle' && last?.status === 'done' && !last.asking && Date.now() - last.finished_at < justDoneFor
  const doing = running ?? (status === 'queued' ? last : null)
  const issues = issuesOf(a, info)
  return {
    status,
    blocked: issues.find((i) => i.level === 'blocked')?.text ?? '',
    issues,
    asleep: asleepWhy(a, info),
    line: doing ? (doing.skill ? `${skillLabel(doing.skill)}${doing.prompt ? `: ${doing.prompt}` : ''}` : doing.prompt) : '',
    done,
    asking: a.asking ?? [],
    waiting: a.waiting ?? [],
    queued,
    queuedSince: a.queued_since ?? 0,
    todos: queued + (running ? 1 : 0),
    unread: a.unread ?? null,
  }
}

// stuckAfter is how long a task waits its turn before the office says so in
// red, in milliseconds.
export const stuckAfter = 10 * 60 * 1000

// queueText says what waits an agent's turn, after what it works on: "2
// next"; in full, "2 tasks wait their turn…, the oldest for 12 min"; and
// whether one has waited long.
export function queueText(pr: Presence) {
  if (pr.queued === 0) return { short: '', long: '', stuck: false }
  const waited = Date.now() - pr.queuedSince
  const min = Math.max(1, Math.round(waited / 60000))
  const n = pr.queued
  return {
    short: `${n} next`,
    long: `${n === 1 ? 'A task waits its' : `${n} tasks wait their`} turn, after what it works on now; ${n === 1 ? 'it has' : 'the oldest has'} waited ${min} min.`,
    stuck: pr.queuedSince > 0 && waited > stuckAfter,
  }
}

// waitsFor says in words whom an agent waits for, of the work it gave
// colleagues: "Waits for Analyst".
export const waitsFor = (work: Handoff[], agents: Agent[] | null | undefined) =>
  `Waits for ${names([...new Set(work.map((h) => h.to_agent))], agents)}`

// waits says in words how many answers an agent waits for: "Waits for an answer".
export const waits = (n: number) => (n === 1 ? 'Waits for an answer' : `Waits for ${n} answers`)
