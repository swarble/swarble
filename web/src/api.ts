// The Swarble API: the types it returns, and a function per call.
// Times are Unix milliseconds; 0 means "not yet".

// The roles of a person in an organization, from the most they may do to
// the least: each may do everything the ones after it may (see roleAtLeast).
// A user works in the office; an editor also makes and changes agents,
// their skills and schedules, and the memory; an admin also manages people,
// AI, access, repositories, integrations, secrets and the server; an owner
// also manages the owners, and resets the server.
export type Role = 'owner' | 'admin' | 'editor' | 'user'
export const roles: Role[] = ['owner', 'admin', 'editor', 'user']

// roleAtLeast says whether someone with role may do what min may.
export const roleAtLeast = (role: Role | undefined, min: Role) => !!role && roles.indexOf(role) <= roles.indexOf(min) && roles.includes(role)

// A person who can sign in, as a member of the organization: their role and
// profile are the organization's.
export type User = {
  id: number
  name: string
  email: string
  role: Role
  title: string // what they do, in a few words
  about: string // what they say about themselves, which agents are told
  gravatar: string // the hash of their email that Gravatar knows their picture by
  created_at: number
  last_active_at: number
}

// An organization: an office of its own. Swarble serves its home
// organization only.
export type Org = { id: string; name: string; role: Role; created_at: number }

// Something an agent asks the people, and waits for the answer to: a form,
// for everyone (to 0) or one person, about one issue at most (ref).
export type Question = {
  id: number
  run_id: number
  root_id: number // its post
  agent_id: string
  to: number // the person it asks; 0 for everyone
  to_name: string
  ref: string // the issue it is about: a key or a link; '' for none
  title: string // '' when the reply is the question, answered in words
  about: string
  fields: QuestionField[] // none when it is answered in words
  status: 'open' | 'answered' | 'cancelled'
  answer: string
  answered_by: number
  by_name: string
  answered_at: number
  created_at: number
}

export type QuestionField = {
  kind: 'single' | 'multiple' | 'text'
  label?: string
  options?: { label: string; detail?: string; recommended?: boolean }[]
  other?: boolean // another choice may be written in
  optional?: boolean
}

// The answer to a field: the choices picked, one written in, or words.
export type FieldAnswer = { choices: string[]; other: string; text: string }

// What a person says to the other people on Home, which no agent answers.
export type Message = {
  id: number
  user_id: number
  user_name: string
  text: string
  files: string[]
  mentions: number[] // the people it names with @, by ID
  created_at: number
}

// What an agent said that the person signed in hasn't read: how many of its
// replies, and the oldest.
export type Unread = { count: number; run_id: number; root_id: number; text: string }

// A language Swarble's screens can be in, and its agents write in.
export type Language = {
  code: string // its code, such as "en"
  name: string // its name in English, as agents are told it: "Turkish"
  native: string // its name in itself, as the picker shows it: "Türkçe"
}

// What the UI needs before anyone signs in.
export type State = {
  setup_needed: boolean
  setup_code?: boolean // setting it up from here takes the setup code: it isn't opened on the computer it runs on
  company: string
  language: string // the company's language, which the UI and the agents use: "en"
  languages: Language[] // the languages a company can pick
  user: User | null
  boot: number // when this run of Swarble started: another after a restart
}

// An agent is a folder: AGENT.md (its name, title, face, color, runner,
// provider, model, tools, code repositories, integrations and
// instructions), its skills, an optional mcp.json and its workspace, which
// only it sees. What it makes for people is in the company's files.
export type Agent = {
  id: string // its folder's name, e.g. "writer"
  name: string
  title: string
  avatar?: string // its face, e.g. "f07"; '' for the one its ID gives it (see faceOf)
  color?: string // its color, e.g. "teal"; '' for the one its ID gives it (see toneOf)
  runner: string // 'claude', 'opencode' or 'codex'
  provider: string // e.g. 'anthropic'
  model: string
  tools: string[] // of 'read', 'write', 'run', 'web', 'browser'
  repositories: string[] // the code repositories it works on, by name
  integrations: string[] // the integrations it uses, by ID
  modules?: string[] // the modules whose tools it gets, by ID (see Settings → Modules)
  manager?: boolean // it runs the work of a team: the agents that report to it
  reports_to?: string // its manager's ID; '' for none
  budget?: number // the most its runs may cost a calendar month, in US dollars; 0 for no limit
  context_window?: number // how many tokens its model takes at once; 0 for what Swarble supposes (see windowOf)
  instructions: string
  folder: string
  workspace: string // where it works, which only it sees
  skills: string[]
  mcp_servers: string[]
  last_run?: Run | null // in the list of agents
  running?: Run | null // in the list of agents: the run it works on now
  queued?: number // in the list of agents: how many of its runs wait their turn
  queued_since?: number // when the oldest of them was queued
  asking?: Run[] // in the list of agents: its runs whose answer asks something nobody has answered yet, newest first
  questions?: Question[] // in the list of agents: the questions it waits for answers to, oldest first
  unread?: Unread | null // in the list of agents: what it said that the person signed in hasn't read
  waiting?: Handoff[] // in the list of agents: the work it passed colleagues and waits for, oldest first
  schedules?: number // how many schedules it has, in the list of agents
  spent?: number // in the list of agents: what its runs that started this month cost, in US dollars
}

// What an agent passed a colleague in the middle of a task, in the same
// post: a part of the task, whose answer goes back to the agent that gave
// it, which goes on from there; the whole task, which the colleague takes
// from there (nothing goes back); or a question, whose answer goes back.
export type Handoff = {
  id: number
  root_id: number // the post: its first run
  kind: HandoffKind
  from_run: number
  from_agent: string
  to_agent: string
  to_run: number // the colleague's first run on it
  depth: number
  task: string
  status: 'open' | 'done' | 'back' | 'stopped' // the colleague is on it; it is done; its answer went back; someone stopped it, and nothing went back
  answer: string
  made: string[]
  back_run: number
  created_at: number
  finished_at: number
}

export type HandoffKind = 'part' | 'hand_over' | 'question'

export type AgentInput = Pick<
  Agent,
  | 'name'
  | 'title'
  | 'avatar'
  | 'color'
  | 'runner'
  | 'provider'
  | 'model'
  | 'tools'
  | 'repositories'
  | 'integrations'
  | 'modules'
  | 'manager'
  | 'reports_to'
  | 'budget'
  | 'context_window'
  | 'instructions'
> & {
  template?: string
  skills?: string[] // the template's skills it starts with; all of them if absent
}

// An agent to start from: a folder in the repository's templates/.
export type Template = Omit<AgentInput, 'template' | 'repositories' | 'integrations' | 'modules' | 'skills' | 'reports_to' | 'budget'> & {
  id: string
  description: string
  category: string // its shelf in the gallery, e.g. "Marketing"; '' for none
  skills: TemplateSkill[]
}

// A skill of a template, without its instructions.
export type TemplateSkill = Pick<Skill, 'name' | 'description' | 'input'>

// A skill is something an agent knows how to do: skills/<name>/SKILL.md in its
// folder. input says what a run of it needs, if anything ("" for nothing).
export type Skill = {
  name: string
  description: string
  input: string
  instructions: string
}

export type RunStatus = 'queued' | 'running' | 'done' | 'failed' | 'stopped'

// A task given to an agent. A reply is a run too, whose parent_id is the
// first run of its conversation.
export type Run = {
  id: number
  agent_id: string
  user_id: number // who gave it, or made its schedule
  user_name: string
  schedule_id: number // the schedule it started on, by itself; 0 if someone started it
  parent_id: number
  skill: string // the skill it runs, when someone ran one with a click
  prompt: string // the task; for a skill, what the run is for
  files: string[] // paths in the company's files, given with the task
  made: string[] // the company's files it made or changed, once it ended
  status: RunStatus
  result: string
  asking: boolean // its answer asks something nobody has answered yet, and the agent waits for the answer
  questions?: Question[] // what its answer asks the people, where its conversation is listed
  error: string
  session_id: string
  cost_usd: number
  input_tokens: number // the tokens its model read in all its calls, cached or not; 0 for a run from before Swarble kept them
  context_tokens: number // the tokens its model read in its last call: how full its context was
  purpose?: string // 'librarian' for the librarian's review of the memory
  created_at: number
  started_at: number
  finished_at: number
  schedule_cron?: string // when its schedule runs, if it started on one that is still there
  schedule_timezone?: string
  given_by?: string // the agent that passed it this task, when a colleague did
  given_as?: HandoffKind // and as what
  back_from?: string[] // the agents whose answers it took back, to go on with the task
  artifacts?: ArtifactRef[] // the artifacts it published, with the version it made
  replies?: Run[]
  handoffs?: Handoff[] // the work agents gave in a first run's conversation, oldest first, where its replies are listed
  last_id?: number // the newest run of its conversation, in the feed
}

// An artifact is a page an agent published for people to open again and
// again: a report, a dashboard, a feed's news. Swarble keeps its files, and
// fetches the data of its sources again itself, without AI, when someone
// opens it and that data is older than refresh_minutes. Publishing it again
// makes a new version; the earlier ones stay, to go back to.
export type Artifact = {
  id: number
  title: string
  description: string
  version: number // its current version, from 1
  agent_id: string // the agent that published its current version; '' if a person went back to an earlier one
  run_id: number
  post_id: number // the post it was published in; 0 if none
  sources: Source[]
  refresh_minutes: number
  refreshed_at: number // when its data was fetched last
  created_at: number
  updated_at: number // when its current version was published
  url?: string // where its page loads from, for a while: where it is opened
  versions?: ArtifactVersion[] // the newest first, where it is opened
}

// Where a piece of an artifact's data comes from, under the name its page
// gets it by: an address on the web, a tool of an integration that only
// reads, or one of the company's files.
export type Source = {
  name: string
  type: 'web' | 'tool' | 'file'
  url?: string // may name secrets as ${NAME}, never their values
  headers?: Record<string, string>
  integration?: string
  tool?: string
  arguments?: unknown
  path?: string
}

export type ArtifactVersion = {
  version: number
  agent_id: string // '' if a person went back to an earlier version
  run_id: number
  post_id: number
  user_id: number // who started the post, or went back to an earlier version
  user_name: string
  note: string
  sources: Source[]
  refresh_minutes: number
  created_at: number
}

// What an artifact's sources gave when they were fetched last, by name.
export type ArtifactData = {
  version: number
  refreshed_at: number
  sources: Record<string, { data: unknown; error?: string; fetched_at: number }>
}

// An artifact a run published, and the version it made.
export type ArtifactRef = { id: number; version: number; title: string }

export type RunEvent = {
  id: number
  run_id: number
  kind: 'text' | 'tool'
  text: string
  created_at: number
}

// Something an agent may be allowed to do.
export type Tool = { name: string; description: string }

// What a run of a runner thinks with, for a provider: the company's API key,
// the runner's own sign-in on this computer, a local provider that answers,
// or nothing yet ('').
export type ReadyBy = 'key' | 'sign-in' | 'local' | ''

// A runner, and how it stands on this computer.
export type RunnerInfo = {
  id: string
  name: string
  enabled: boolean // an admin hasn't turned it off
  providers: string[]
  path: string // '' if it isn't installed
  version: string
  signed_in: string[] // the providers it is signed in to by itself
  account: string // who it is signed in as, e.g. "Claude Max · ada@acme.com"
  ready: Record<string, ReadyBy>
  install_script: string // its own installer, piped to install_shell
  install_shell: string // bash or sh
  sign_in: RunnerSignInHow | null // how it signs in to a plan from Settings → AI; null if it can't
  in_image: boolean // it came with Swarble's Docker image, which updates it when it is built again
  checking: boolean // a check of it is under way, in the background: the rest is what the one before found, if any
  pays: '' | 'key' | 'plan' // how it pays for its own provider's models: the company's API key, or the plan its sign-in is to; '' if it has no plan
}

// How a runner signs in to a plan from Settings → AI.
export type RunnerSignInHow = {
  plan: string // what it signs in with: "Claude" or "ChatGPT"
  provider: string // the AI provider it signs in to
  paste: boolean // it asks for the code its sign-in page shows
}

// A sign-in of a runner from Settings → AI (GET /api/runners/sign-in): the
// one going on, or the last.
export type RunnerSignIn = {
  runner: string
  running: boolean // it waits for the person to sign in
  plan: string
  paste: boolean // it asks for the code the sign-in page shows; else code is the one to enter there
  url: string // the page to sign in on; '' until the runner printed it
  code: string // the code to enter there; '' if the runner prints none
  answer: string // what the runner said of the code pasted last, while it waits for another
  log: string[]
  error: string // why it failed, in the company's language; '' if it didn't
  by: string // who started it
  started_at: number
  ended_at: number // 0 while it runs
}

// An install of a runner from Settings → AI (GET /api/runners/install): the
// one going on, or the last.
export type RunnerInstall = {
  runner: string
  running: boolean
  error: string // why it failed, in the company's language; '' if it didn't
  log: string[] // the last lines its installer wrote
  by: string // who started it
  started_at: number
  ended_at: number // 0 while it runs
}

export type ProviderStatus = { id: string; name: string; local: boolean; has_key: boolean; ready: boolean }

// What agents may do on this computer, as an admin allows it.
export type Access = {
  files: 'workspace' | 'anywhere'
  commands: boolean
  sandbox: boolean
  only: string[] // the only programs they may run; none for any
  web: boolean
  sites: string[] // the only sites they may read; none for any
  browser: boolean
  browser_window: boolean
}

// What Swarble knows of its releases (GET /api/update), for admins.
export type UpdateStatus = {
  current: string // this Swarble's version: a release's tag, a build after one (v0.1.0-rc.3-2-g429c24e), or dev
  release: boolean // current is a release's
  base?: string // the release current is, or is built after
  ahead?: number // how many changes current is built after base
  latest?: string // the latest release's tag, once a check found it
  notes?: string // the latest release's page: what changed
  available: boolean // latest is newer than current
  no_release?: boolean // GitHub has no release for this computer yet
  checked_at?: string // when Swarble last asked
  error?: string // why the last check failed
  check: boolean // it checks every day; off, only on Check now
  can_install: boolean // Swarble can install it and restart, from here
  how_to?: string // how to update it where it runs, when it can't itself
  command?: string // the command for how_to
  app?: MacAppStatus // Swarble for Mac, where the app runs this Swarble
}

/** Swarble for Mac, the app that runs Swarble on a Mac, as Settings → Updates shows it. */
export type MacAppStatus = {
  version: string // as a release names it: v0.1.0
  release: boolean // false for an app built in Xcode, which has no update
  latest: string // the newest app: the one the latest release carries
  notes: string // latest's release page: what changed
  available: boolean // latest is newer than version
  can_install: boolean // Swarble can put latest in the app's place
  how_to?: string // why it can't, and to download it instead
  download?: string // latest's disk image, to install by hand
}

export type Info = {
  version: string // this Swarble's version: a release's tag, or dev
  agent_user: string // the user of this computer that runs agents; '' for Swarble's own
  docker: boolean // Swarble runs in its Docker image
  can_restart: boolean // an admin can restart Swarble from its settings
  runners: RunnerInfo[]
  providers: ProviderStatus[]
  tools: Tool[]
  default_tools: string[]
  access: Access
  browser_problem: string // why agents can't use a browser here; '' if they can
  files_folder: string // the folder of the company's files on the server
  modules: ModuleInfo[] // the modules Swarble has, on or off
  artifacts: boolean // artifacts are on: their page, their menu item and posts' chips of them show (see ArtifactsOn)
  organization: Org // the organization the page works in
  organizations: Org[] // those of the person signed in that Swarble serves
}

// A module: a feature a company turns on in Settings → Modules, such as
// Projects (see web/src/modules/).
export type ModuleInfo = { id: string; name: string; description: string; on: boolean }

// An AI provider as an admin set it up.
export type Provider = ProviderStatus & {
  added: boolean
  has_key: boolean
  key_hint: string
  address: string
  updated_by: string
  updated_at: number
}

export type Invite = {
  id: number
  role: Role
  invited_by: string
  created_at: number
  expires_at: number
}

// A file of the company memory: a note, which people write here, or a file
// someone uploaded. preview is how a note starts, where they are listed;
// description says what it is, for the index agents are told; always is a
// note's: true to tell agents it in every task, false only in the index,
// null (or none) as it fits.
export type MemoryFile = {
  name: string
  note: boolean
  content?: string
  preview?: string
  description?: string
  described_by?: string // 'librarian' if the librarian wrote an uploaded file's description
  always?: boolean | null
  size: number
  updated_at: number
}

// What of the company memory an agent is told before every task, in the
// memory budget of a model with a context window of budget.window tokens.
export type MemoryBudget = { window: number; total: number; company: number; agent: number; found: number }
export type MemoryPlan = { budget: MemoryBudget; used: number; full: string[]; index: string[]; more: number }

// A version of a note, as it was saved.
export type NoteVersion = { id: number; name: string; content?: string; size: number; saved_by: string; created_at: number }

// The librarian: an agent that reviews the company memory once a week, and
// suggests changes for people to accept or decline.
export type Librarian = { on: boolean; agent_id: string; next_at: number; last_run_id: number; updated_by: string }

export type Suggestion = {
  id: number
  run_id: number
  name: string
  kind: 'note' | 'delete' | 'describe'
  content?: string // the note as it would be
  description?: string // its description, or an uploaded file's
  reason: string
  current: string // the note, or the file's description, as it is now
  status: 'open' | 'accepted' | 'declined' | 'replaced'
  decided_by: string
  created_at: number
  decided_at: number
}

// A file or folder of the company's files, the folder every person and
// agent of the office shares.
export type CompanyFile = { path: string; name: string; dir: boolean; size: number; modified_at: number }

// What an agent remembers: MEMORY.md in its workspace, which it is told
// before every task, up to told bytes; and its topic files, which it reads
// when a task needs them.
export type AgentMemory = { agent_id: string; content: string; size: number; updated_at: number; told: number; topics: MemoryFile[] }

// windowOf is how many tokens an agent's model takes at once: its
// context_window, or what Swarble supposes of its provider and model.
export function windowOf(a: Pick<Agent, 'provider' | 'model' | 'context_window'>) {
  if (a.context_window) return a.context_window
  if (a.provider === 'anthropic') return a.model.endsWith('[1m]') ? 1_000_000 : 200_000
  if (a.provider === 'openai' || a.provider === 'google') return 128_000
  return 32_000
}

// How much agents' runs may cost in a calendar month, for all of them
// together (an agent may have a budget of its own too), and how much they
// cost so far this month.
export type Budget = {
  budget: number // in US dollars; 0 for no limit
  spent: number
  since: number // when this month started
}

// The company's rules, which every agent follows in everything it does.
export type Rules = { content: string; updated_by: string; updated_at: number }

// A secret every agent's commands get as an environment variable. Its value
// is never sent back.
// A Secret restored from a backup is missing its value, which a backup never
// holds, until an admin enters it again.
export type Secret = { name: string; description: string; hint: string; missing?: boolean; updated_by: string; updated_at: number }

// What an agent does on its own, again and again: one of its skills, or a
// task (prompt), on a cron schedule in a time zone.
export type Schedule = {
  id: number
  agent_id: string
  skill: string // the skill it runs; '' for a task
  prompt: string // the task; for a skill, what the run is for
  cron: string // e.g. "0 9 * * 1-5", "@every 30m"
  timezone: string // e.g. "Europe/Istanbul"; '' for the server's
  enabled: boolean // false while paused
  next_run_at: number // 0 while paused
  created_by: number
  created_by_name: string
  created_at: number
  updated_at: number
  last_run: Run | null
}

export type ScheduleInput = Pick<Schedule, 'skill' | 'prompt' | 'cron' | 'timezone' | 'enabled'>

// A code repository agents work on: on a git host, or a folder of this computer.
export type Repository = { name: string; url: string; branch: string; has_token: boolean; added_by: string; added_at: number }

// An integration connects agents to an outside service: a Jira site, a
// GitHub account, a calendar, a mailbox, Slack or Telegram. Its secret
// settings never come back: secrets_set says which have a value.
export type Integration = {
  id: string // made from its first name, e.g. "acme-jira"
  type: string // its kind, e.g. "jira"
  name: string
  values: Record<string, string>
  secrets_set: Record<string, boolean>
  configured: boolean
  summary: string
  problem?: string
  updated_by: string
  updated_at: number
}

// A kind of integration, and the settings it takes.
export type IntegrationType = {
  type: string
  name: string
  description: string
  fields: IntegrationField[]
}

export type IntegrationField = {
  key: string
  label: string
  kind?: '' | 'textarea' | 'select' | 'checkbox'
  options?: { value: string; label: string }[]
  default?: string
  placeholder?: string
  help?: string
  help_url?: string
  secret: boolean
  required: boolean
  list?: boolean
  by_connect?: boolean // Swarble fills it in by itself
}

export type Integrations = { integrations: Integration[]; types: IntegrationType[]; slack_manifest: string }

// What testing an integration's settings found: whether it connected, and
// what the account can see, to pick what agents work on.
export type IntegrationTest = {
  ok: boolean
  message: string
  projects?: { key: string; name: string }[] // Jira
  account?: { login: string; name?: string; noreply_email: string } // GitHub
  repositories?: { full_name: string; private: boolean; description?: string }[] // GitHub
  calendars?: { id: string; name: string; description?: string; time_zone?: string; read_only?: boolean }[]
  service_account?: string
  fill?: Record<string, string> // settings that follow from the connection
  field?: string // the list setting choices are for
  choices?: { id: string; name: string; detail?: string }[]
}

// A chat linked to a Telegram integration, and what adds its bot to one.
export type TelegramChat = { id: string; type?: string; name?: string; username?: string }
export type TelegramLink = { bot: string; group_link: string; chat_link: string; command: string; reads_groups: boolean; expires_at: string }

// The data folder: where it is, and the room each part takes.
// Where Swarble keeps everything, and the room each part takes. files are
// the company's files, which a reset deletes too, wherever their folder is.
export type DataUsage = {
  folder: string
  files: { folder: string; count: number; bytes: number }
  parts: { name: string; bytes: number }[]
}

// ApiError is an answer that isn't a success. status 401 means the person
// isn't signed in anymore.
export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
  ) {
    super(message)
  }
}

// signedOut is the event App listens for: a call found nobody signed in.
export const signedOut = 'swarble:signed-out'

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  const form = body instanceof FormData
  const res = await fetch('/api' + path, {
    method,
    headers: body === undefined || form ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : form ? body : JSON.stringify(body),
  })
  const data = res.status === 204 ? undefined : await res.json().catch(() => undefined)
  if (!res.ok) {
    if (res.status === 401 && !['/signin', '/setup'].some((p) => path.startsWith(p))) {
      window.dispatchEvent(new Event(signedOut))
    }
    throw new ApiError(data?.error ?? res.statusText, res.status)
  }
  return data as T
}

// moduleCall calls the API of module id, under /api/m/<id>: path starts
// with a slash.
export const moduleCall = <T>(id: string, method: string, path: string, body?: unknown) => call<T>(method, `/m/${id}${path}`, body)

// filesForm is the body that uploads files.
function filesForm(files: File[]) {
  const form = new FormData()
  for (const f of files) form.append('files', f)
  return form
}

const q = encodeURIComponent

// fileURL is where one of the company's files can be read, or downloaded.
export const fileURL = (path: string, download = false) => `/api/files/raw?path=${q(path)}${download ? '&download=1' : ''}`

// backupURL downloads the whole data folder, as a .tar.gz.
export const backupURL = '/api/backup'

// memoryURL is where a file of the company memory can be read, or downloaded.
export const memoryURL = (name: string, download = false) => `/api/memory/${q(name)}/raw${download ? '?download=1' : ''}`

export const api = {
  state: () => call<State>('GET', '/state'),
  setup: (s: { company: string; language: string; name: string; email: string; password: string; setup_code: string }) =>
    call<{ user: User }>('POST', '/setup', s),
  signIn: (email: string, password: string) => call<User>('POST', '/signin', { email, password }),
  signOut: () => call<void>('POST', '/signout'),
  invite: (token: string) => call<{ role: Role; invited_by: string; company: string }>('GET', `/join/${q(token)}`),
  join: (token: string, u: { name: string; email: string; password: string }) => call<User>('POST', `/join/${q(token)}`, u),

  info: (fresh = false) => call<Info>('GET', `/info${fresh ? '?fresh=1' : ''}`),
  templates: () => call<Template[]>('GET', '/templates'),
  models: (provider: string, fresh = false) =>
    call<{ models: string[]; error: string }>('GET', `/models?provider=${q(provider)}${fresh ? '&fresh=1' : ''}`),
  updateMe: (m: { name?: string; title?: string; about?: string; password?: string; current_password?: string }) => call<User>('PUT', '/me', m),

  agents: () => call<Agent[]>('GET', '/agents'),
  createAgent: (a: AgentInput) => call<Agent>('POST', '/agents', a),
  updateAgent: (id: string, a: AgentInput) => call<Agent>('PUT', `/agents/${id}`, a),
  deleteAgent: (id: string) => call<void>('DELETE', `/agents/${id}`),
  agentMemory: (id: string) => call<AgentMemory>('GET', `/agents/${id}/memory`),
  saveAgentMemory: (id: string, content: string) => call<AgentMemory>('PUT', `/agents/${id}/memory`, { content }),
  agentTopic: (id: string, name: string) => call<MemoryFile>('GET', `/agents/${id}/memory/topics/${q(name)}`),
  saveAgentTopic: (id: string, name: string, content: string) => call<MemoryFile>('PUT', `/agents/${id}/memory/topics/${q(name)}`, { content }),
  deleteAgentTopic: (id: string, name: string) => call<void>('DELETE', `/agents/${id}/memory/topics/${q(name)}`),

  skills: (agentId: string) => call<Skill[]>('GET', `/agents/${agentId}/skills`),
  createSkill: (agentId: string, s: Skill) => call<Skill>('POST', `/agents/${agentId}/skills`, s),
  updateSkill: (agentId: string, s: Skill) => call<Skill>('PUT', `/agents/${agentId}/skills/${s.name}`, s),
  deleteSkill: (agentId: string, name: string) => call<void>('DELETE', `/agents/${agentId}/skills/${name}`),

  files: (dir: string) => call<CompanyFile[]>('GET', `/files?path=${q(dir)}`),
  recentFiles: () => call<CompanyFile[]>('GET', '/files/recent'),
  uploadFiles: (dir: string, files: File[]) => call<CompanyFile[]>('POST', `/files?path=${q(dir)}`, filesForm(files)),
  deleteFile: (path: string) => call<void>('DELETE', `/files?path=${q(path)}`),

  schedules: () => call<Schedule[]>('GET', '/schedules'),
  agentSchedules: (agentId: string) => call<Schedule[]>('GET', `/agents/${agentId}/schedules`),
  createSchedule: (agentId: string, s: ScheduleInput) => call<Schedule>('POST', `/agents/${agentId}/schedules`, s),
  updateSchedule: (id: number, s: ScheduleInput) => call<Schedule>('PUT', `/schedules/${id}`, s),
  deleteSchedule: (id: number) => call<void>('DELETE', `/schedules/${id}`),
  runSchedule: (id: number) => call<Run>('POST', `/schedules/${id}/run`),

  runs: (agentId: string) => call<Run[]>('GET', `/agents/${agentId}/runs`),
  startRun: (agentId: string, prompt: string, files: string[] = []) => call<Run>('POST', `/agents/${agentId}/runs`, { prompt, files }),
  runSkill: (agentId: string, skill: string, prompt = '') => call<Run>('POST', `/agents/${agentId}/runs`, { skill, prompt }),
  feed: (before = 0) => call<Run[]>('GET', `/feed${before ? `?before=${before}` : ''}`),
  feedPost: (id: number) => call<Run>('GET', `/feed/${id}`),
  stopPost: (id: number) => call<void>('POST', `/feed/${id}/stop`),
  reply: (runId: number, prompt: string, files: string[] = []) => call<Run>('POST', `/runs/${runId}/replies`, { prompt, files }),
  run: (id: number) => call<Run & { events: RunEvent[] }>('GET', `/runs/${id}`),
  stopRun: (id: number) => call<void>('POST', `/runs/${id}/stop`),

  questions: () => call<Question[]>('GET', '/questions'),
  answerQuestion: (id: number, fields: FieldAnswer[], note = '') => call<Run>('POST', `/questions/${id}/answer`, { fields, note }),
  cancelQuestion: (id: number) => call<Question>('POST', `/questions/${id}/cancel`),

  messages: (before = 0) => call<Message[]>('GET', `/messages${before ? `?before=${before}` : ''}`),
  sendMessage: (text: string, files: string[] = []) => call<Message>('POST', '/messages', { text, files }),
  deleteMessage: (id: number) => call<void>('DELETE', `/messages/${id}`),
  // markRead says the person signed in read what agent agentId said, or every agent ('').
  markRead: (agentId = '') => call<void>('POST', '/reads', agentId ? { agent_id: agentId } : {}),

  artifacts: () => call<Artifact[]>('GET', '/artifacts'),
  artifact: (id: number) => call<Artifact>('GET', `/artifacts/${id}`),
  artifactData: (id: number, fresh = false) => call<ArtifactData>(fresh ? 'POST' : 'GET', `/artifacts/${id}/data`),
  restoreArtifact: (id: number, version: number) => call<Artifact>('POST', `/artifacts/${id}/restore`, { version }),
  deleteArtifact: (id: number) => call<void>('DELETE', `/artifacts/${id}`),

  memory: () => call<MemoryFile[]>('GET', '/memory'),
  note: (name: string) => call<MemoryFile>('GET', `/memory/${q(name)}`),
  saveNote: (name: string, n: { content?: string; description?: string; always?: boolean | null }) => call<MemoryFile>('PUT', `/memory/${q(name)}`, n),
  describeMemoryFile: (name: string, description: string) => call<MemoryFile>('PUT', `/memory/${q(name)}`, { description }),
  noteVersions: (name: string) => call<NoteVersion[]>('GET', `/memory/${q(name)}/versions`),
  noteVersion: (name: string, id: number) => call<NoteVersion>('GET', `/memory/${q(name)}/versions/${id}`),
  restoreNote: (name: string, id: number) => call<MemoryFile>('POST', `/memory/${q(name)}/versions/${id}/restore`),
  memoryBudget: (window?: number) => call<MemoryPlan>('GET', `/memory-budget${window ? `?window=${window}` : ''}`),
  librarian: () => call<Librarian>('GET', '/librarian'),
  saveLibrarian: (l: { on: boolean; agent_id: string }) => call<Librarian>('PUT', '/librarian', l),
  reviewMemory: () => call<Run>('POST', '/librarian/review'),
  suggestions: (status = '') => call<Suggestion[]>('GET', `/suggestions${status ? `?status=${status}` : ''}`),
  acceptSuggestion: (id: number) => call<Suggestion>('POST', `/suggestions/${id}/accept`),
  declineSuggestion: (id: number) => call<Suggestion>('POST', `/suggestions/${id}/decline`),
  uploadMemory: (files: File[]) => call<MemoryFile[]>('POST', '/memory', filesForm(files)),
  deleteMemoryFile: (name: string) => call<void>('DELETE', `/memory/${q(name)}`),

  rules: () => call<Rules>('GET', '/rules'),
  budget: () => call<Budget>('GET', '/budget'),
  saveBudget: (budget: number) => call<Budget>('PUT', '/budget', { budget }),
  saveRules: (content: string) => call<Rules>('PUT', '/rules', { content }),

  users: () => call<User[]>('GET', '/users'),
  setRole: (id: number, role: Role) => call<User>('PUT', `/users/${id}`, { role }),
  setProfile: (id: number, p: { title: string; about: string }) => call<User>('PUT', `/users/${id}`, p),
  deleteUser: (id: number) => call<void>('DELETE', `/users/${id}`),
  invites: () => call<Invite[]>('GET', '/invites'),
  createInvite: (role: Role) => call<{ invite: Invite; token: string }>('POST', '/invites', { role }),
  cancelInvite: (id: number) => call<void>('DELETE', `/invites/${id}`),

  providers: () => call<Provider[]>('GET', '/providers'),
  setProvider: (id: string, s: { key?: string; address?: string; force?: boolean }) =>
    call<{ provider: Provider; models: string[] }>('PUT', `/providers/${id}`, s),
  removeProvider: (id: string) => call<Provider>('DELETE', `/providers/${id}`),

  setModule: (id: string, on: boolean) => call<ModuleInfo>('PUT', `/modules/${q(id)}`, { on }),
  setRunner: (id: string, enabled: boolean) => call<{ id: string; enabled: boolean }>('PUT', `/runners/${id}`, { enabled }),
  setRunnerPays: (id: string, pays: string) => call<{ id: string; pays: string }>('PUT', `/runners/${id}`, { pays }),
  runnerInstall: () => call<RunnerInstall | null>('GET', '/runners/install'),
  installRunner: (id: string) => call<RunnerInstall>('POST', `/runners/${id}/install`),
  runnerSignIn: () => call<RunnerSignIn | null>('GET', '/runners/sign-in'),
  signInRunner: (id: string) => call<RunnerSignIn>('POST', `/runners/${id}/sign-in`),
  pasteSignInCode: (id: string, code: string) => call<RunnerSignIn>('POST', `/runners/${id}/sign-in/code`, { code }),
  cancelSignIn: (id: string) => call<void>('DELETE', `/runners/${id}/sign-in`),
  signOutRunner: (id: string) => call<void>('POST', `/runners/${id}/sign-out`),
  setAccess: (a: Access) => call<Access>('PUT', '/access', a),

  secrets: () => call<Secret[]>('GET', '/secrets'),
  saveSecret: (name: string, s: { description: string; value?: string }) => call<Secret>('PUT', `/secrets/${q(name)}`, s),
  deleteSecret: (name: string) => call<void>('DELETE', `/secrets/${q(name)}`),

  repositories: () => call<Repository[]>('GET', '/repositories'),
  addRepository: (r: { name: string; url: string; branch: string; token: string; force?: boolean }) => call<Repository>('POST', '/repositories', r),
  updateRepository: (name: string, r: { url: string; branch: string; token: string; clear_token?: boolean; force?: boolean }) =>
    call<Repository>('PUT', `/repositories/${q(name)}`, r),
  deleteRepository: (name: string) => call<void>('DELETE', `/repositories/${q(name)}`),

  integrations: () => call<Integrations>('GET', '/integrations'),
  addIntegration: (i: { type: string; name: string; values: Record<string, string> }) => call<Integration>('POST', '/integrations', i),
  updateIntegration: (id: string, i: { name?: string; values?: Record<string, string> }) => call<Integration>('PUT', `/integrations/${q(id)}`, i),
  deleteIntegration: (id: string) => call<void>('DELETE', `/integrations/${q(id)}`),
  testIntegration: (t: { id?: string; type?: string; values: Record<string, string> }) => call<IntegrationTest>('POST', '/integrations/test', t),
  telegramLink: (id: string) => call<TelegramLink>('POST', `/integrations/${q(id)}/telegram/link`),
  telegramChats: (id: string) => call<{ bot: string; chats: TelegramChat[] }>('GET', `/integrations/${q(id)}/telegram/chats`),
  unlinkTelegramChat: (id: string, chat: string) => call<void>('DELETE', `/integrations/${q(id)}/telegram/chats/${q(chat)}`),

  // setCompany changes the company's name, its language, or both.
  setCompany: (c: { name?: string; language?: string }) => call<{ company: string; language: string }>('PUT', '/company', c),
  data: () => call<DataUsage>('GET', '/data'),
  // deleteFiles accepts that every one of the company's files goes too.
  reset: (company: string, deleteFiles: boolean) => call<void>('POST', '/reset', { company, delete_files: deleteFiles }),
  restart: () => call<{ boot: number }>('POST', '/restart'),
  // check asks GitHub again, if the last answer is older than half a minute.
  update: (check = false) => call<UpdateStatus>('GET', check ? '/update?check=1' : '/update'),
  setUpdateCheck: (check: boolean) => call<UpdateStatus>('PUT', '/update', { check }),
  installUpdate: () => call<{ from: string; to: string; restart: boolean; boot: number }>('POST', '/update'),
  installAppUpdate: () => call<{ from: string; to: string; running: boolean }>('POST', '/update/app'),
}
