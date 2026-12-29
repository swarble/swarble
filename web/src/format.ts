// How the UI writes times, sizes, statuses and the like.
import type { Agent, Handoff, HandoffKind, Info, Run, RunStatus } from './api'
import { locale, t } from './i18n'
import type { Presence } from './office/Office'

export const statusLabel: Record<RunStatus, string> = {
  get queued() {
    return t.format.status.queued
  },
  get running() {
    return t.format.status.running
  },
  get done() {
    return t.format.status.done
  },
  get failed() {
    return t.format.status.failed
  },
  get stopped() {
    return t.format.status.stopped
  },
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
  return t.common.and(ids.map((id) => agents?.find((a) => a.id === id)?.name ?? id))
}

// money writes an amount of US dollars: "$3.20", "$25", "$1,250".
export const money = (usd: number) =>
  `$${usd.toLocaleString(locale(), usd >= 1000 || Number.isInteger(usd) ? { maximumFractionDigits: 0 } : { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`

// passedAs says what an agent passed colleague to, as kind ("" or
// undefined for a part of the task), the way a comment's foot says it.
export const passedAs = (kind: HandoffKind | undefined, to: string) =>
  kind === 'hand_over' ? t.format.handedTask(to) : kind === 'question' ? t.format.askedQuestion(to) : t.format.gavePart(to)

// passedWord is the word beside "Writer → Analyst" for what was passed:
// none for a part of the task.
export const passedWord = (kind: HandoffKind | undefined) => (kind === 'hand_over' ? t.format.handsOver : kind === 'question' ? t.format.asks : '')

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
  if (!ms) return t.format.never
  const s = Math.round((Date.now() - ms) / 1000)
  if (s < 60) return t.format.justNow
  if (s < 3600) return t.format.minAgo(Math.floor(s / 60))
  if (s < 86400) return t.format.hoursAgo(Math.floor(s / 3600))
  if (s < 2 * 86400) return t.format.yesterday
  if (s < 7 * 86400) return t.format.daysAgo(Math.floor(s / 86400))
  return new Date(ms).toLocaleDateString(locale())
}

// size writes a number of bytes as people read it: "4 KB".
export function size(bytes: number) {
  if (bytes < 1024) return t.format.bytes(`${bytes}`)
  if (bytes < 1024 * 1024) return t.format.kilobytes(`${Math.round(bytes / 1024)}`)
  return t.format.megabytes((bytes / 1024 / 1024).toFixed(1))
}

// runFacts says who gave a run, when, how long it took and what it cost.
export function runFacts(run: Run) {
  const facts = [run.user_name || (run.user_id ? t.format.someoneWhoLeft : t.format.beforeSignIn), ago(run.created_at)]
  if (run.started_at && run.finished_at) facts.push(t.format.took(Math.round((run.finished_at - run.started_at) / 1000)))
  if (run.cost_usd > 0) facts.push(`$${run.cost_usd.toFixed(2)}`)
  return facts.join(' · ')
}

// agentFacts says what an agent runs on: "Claude Code · Anthropic · sonnet".
export function agentFacts(a: Agent, info: Info | null) {
  const runner = info?.runners.find((r) => r.id === a.runner)?.name ?? a.runner
  const provider = info?.providers.find((p) => p.id === a.provider)?.name ?? a.provider
  return [runner, provider, a.model || t.format.defaultModel].join(' · ')
}

// teamOf says where agent a stands in a team, among agents: "Manages Emma
// and Sam", "Manager", "Reports to Nora"; '' for none.
export function teamOf(a: Agent, agents: Agent[]) {
  const parts: string[] = []
  if (a.manager) {
    const team = agents.filter((o) => o.reports_to === a.id).map((o) => o.id)
    parts.push(team.length > 0 ? t.format.manages(names(team, agents)) : t.format.manager)
  }
  if (a.reports_to) parts.push(t.format.reportsTo(names([a.reports_to], agents)))
  return parts.join(' · ')
}

// spentText says what agent a spent this month, against its budget if it
// has one: "$3.20 of $25 this month"; '' if it has none and spent nothing.
export function spentText(a: Agent) {
  const spent = a.spent ?? 0
  if (a.budget) return t.format.spentOf(money(spent), money(a.budget))
  return spent > 0 ? t.format.spent(money(spent)) : ''
}

// overBudget says whether agent a's runs cost its whole budget this month,
// as Swarble counts it: then it starts no run (see models.Budget).
export const overBudget = (a: Agent) => !!a.budget && (a.spent ?? 0) > a.budget - 0.01

// blockedBy says why agent a can't run, if it can't: its runner isn't
// installed on this computer, or an admin turned it off, or it has nothing
// to think with: no API key of the company's for its provider, and no
// sign-in of the runner's own.
export function blockedBy(a: Agent, info: Info | null) {
  return asleepWhy(a, info) || (blockingIssue(a, info)?.text ?? '')
}

// blockingIssue is the issue that keeps agent a from running, with its
// fix; undefined if nothing does, or if it only dozes (see asleepWhy).
export function blockingIssue(a: Agent, info: Info | null) {
  return asleepWhy(a, info) ? undefined : issuesOf(a, info).find((i) => i.level === 'blocked')
}

// asleepWhy says why agent a dozes, if it does: an admin turned its runner
// off, so it waits on purpose, and nothing is broken; '' if it doesn't.
export function asleepWhy(a: Agent, info: Info | null) {
  const runner = info?.runners.find((r) => r.id === a.runner)
  return runner && runner.path && !runner.enabled ? t.format.runnerOff(runner.name) : ''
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
  other?: { href: string; label: string } // another way to fix it, as a link says it after "or"
}

// issuesOf says what keeps agent a from working, the worst first: its
// runner isn't installed, it has nothing to think with, its budget is used
// up; or a tool it has is off in Computer access, or can't run here.
export function issuesOf(a: Agent, info: Info | null): Issue[] {
  if (!info) return []
  const issues: Issue[] = []
  const blocked = (label: string, text: string, fix: string, fixLabel: string, other?: Issue['other']) =>
    issues.push({ level: 'blocked', label, text, fix, fixLabel, other })
  const partial = (label: string, text: string) =>
    issues.push({ level: 'partial', label, text, fix: '#/settings/access', fixLabel: t.format.turnOnAccess })
  const runner = info.runners.find((r) => r.id === a.runner)
  const provider = info.providers.find((p) => p.id === a.provider)
  if (runner && !runner.path) {
    // Another runner can do its work, if one is installed and on.
    const another = info.runners.some((r) => r.id !== runner.id && r.path && r.enabled)
    blocked(
      t.format.needsSetup,
      t.format.notInstalled(runner.name),
      '#/settings/ai',
      t.format.installIt,
      another ? { href: `#/agents/${a.id}/edit`, label: t.format.thinkWithAnother(a.name) } : undefined,
    )
  } else if (runner && provider && !runner.providers.includes(provider.id)) {
    // Its AGENT.md pairs them anyway: only its settings fix it.
    blocked(t.format.needsSetup, t.format.notItsModels(runner.name, provider.name), `#/agents/${a.id}/edit`, t.format.changeThinksWith)
  } else if (runner && provider && !runner.ready[provider.id] && !(runner.checking && !runner.version)) {
    // What is missing: the way it pays, as an admin picked it, or both.
    const own = runner.sign_in?.provider === provider.id
    const text = provider.local
      ? t.format.noAnswer(provider.name)
      : own && runner.pays === 'plan'
        ? t.format.planNotSignedIn(runner.name, runner.sign_in?.plan ?? '')
        : own && runner.pays === 'key'
          ? t.format.keyMissing(runner.name, provider.name)
          : t.format.nothingToThinkWith(runner.name, provider.name)
    blocked(t.format.needsSetup, text, '#/settings/ai', t.format.setUpAI)
  }
  if (overBudget(a)) {
    blocked(t.format.budgetUsedUp, t.format.budgetUsedUpText, `#/agents/${a.id}/edit`, t.format.raiseBudget)
  }
  const access = info.access
  if (a.tools.includes('run') && !access.commands) partial(t.format.commandsOff, t.format.commandsOffText)
  if (a.tools.includes('web') && !access.web) partial(t.format.webOff, t.format.webOffText)
  if (a.tools.includes('browser') && !access.browser) partial(t.format.browserOff, t.format.browserOffText)
  else if (a.tools.includes('browser') && info.browser_problem) partial(t.format.noBrowser, t.format.noBrowserText(info.browser_problem))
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
    short: t.format.queueShort(n),
    long: t.format.queueLong(n, min),
    stuck: pr.queuedSince > 0 && waited > stuckAfter,
  }
}

// waitsFor says in words whom an agent waits for, of the work it gave
// colleagues: "Waits for Analyst".
export const waitsFor = (work: Handoff[], agents: Agent[] | null | undefined) => t.format.waitsFor(names([...new Set(work.map((h) => h.to_agent))], agents))

// waits says in words how many answers an agent waits for: "Waits for an answer".
export const waits = (n: number) => t.format.waits(n)
