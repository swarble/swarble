import { Fragment, useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import { api, signedOut, type Agent, type Info, type State, type User } from './api'
import { MeContext, PeopleContext } from './peopleContext'
import { PersonCard, PersonCardContext } from './PersonCard'
import { can, roleName } from './roles'
import { AgentPage, agentTabs, type AgentTab } from './AgentPage'
import { ArtifactPage } from './ArtifactPage'
import { ArtifactsPage } from './Artifacts'
import { Join, Setup, SignIn } from './Auth'
import { AgentFace, PersonFace } from './avatars'
import { CompanyFiles } from './CompanyFiles'
import { isActive, POLL_MS, presenceOf, waits, waitsFor } from './format'
import { Home } from './Home'
import { menuItemAt, moduleURL, webModules } from './modules'
import { NewAgent } from './NewAgent'
import { OfficePage } from './OfficePage'
import { Post } from './Post'
import { SchedulesPage } from './Schedules'
import {
  ArtifactIcon,
  BranchIcon,
  BuildingIcon,
  CalendarIcon,
  ChevronLeftIcon,
  ChipIcon,
  ClockIcon,
  FolderIcon,
  GearIcon,
  HomeIcon,
  LockIcon,
  Logo,
  MemoryIcon,
  OfficeIcon,
  PlugIcon,
  PuzzleIcon,
  ShieldIcon,
  SignOutIcon,
  UserIcon,
  UsersIcon,
} from './icons'
import { Settings, settingsSections, type SettingsSection } from './Settings'

// The page shown, from the URL's hash: #/ (Home), #/office, #/posts/12,
// #/posts/12/reply, #/schedules, #/files, #/artifacts, #/artifacts/3, #/new, #/agents/writer/memory,
// #/settings/people, #/settings/memory/about-us.md, #/join/<token>, a
// module's pages, #/m/projects, #/m/projects/tasks/12, and a module's tab
// of an agent's page, #/agents/writer/m/projects…
export type Route =
  | { page: 'home' }
  | { page: 'office' }
  | { page: 'post'; id: number; reply: boolean }
  | { page: 'schedules' }
  | { page: 'files' }
  | { page: 'artifacts' }
  | { page: 'artifact'; id: number }
  | { page: 'new' }
  | { page: 'agent'; id: string; tab: AgentTab }
  | { page: 'settings'; section: SettingsSection; sub: string }
  | { page: 'join'; token: string }
  | { page: 'module'; id: string; sub: string }

function parseRoute(hash: string): Route {
  const parts = hash.replace(/^#\/?/, '').split('/').map(decodeURIComponent)
  switch (parts[0]) {
    case 'office':
      return { page: 'office' }
    case 'posts':
    case 'feed': // where Home and its posts were before Home took the feed's place
      if (Number(parts[1]) > 0) return { page: 'post', id: Number(parts[1]), reply: parts[2] === 'reply' }
      return { page: 'home' }
    case 'schedules':
      return { page: 'schedules' }
    case 'files':
      return { page: 'files' }
    case 'artifacts':
      if (Number(parts[1]) > 0) return { page: 'artifact', id: Number(parts[1]) }
      return { page: 'artifacts' }
    case 'new':
      return { page: 'new' }
    case 'agents':
      // An agent's files were a tab of its page: they are the company's now.
      if (parts[2] === 'files') return { page: 'files' }
      if (parts[1] && parts[2] === 'm' && parts[3]) return { page: 'agent', id: parts[1], tab: `m:${parts[3]}` }
      if (parts[1]) {
        const tab = [...agentTabs, 'edit' as const].find((t) => t === parts[2]) ?? 'activities'
        return { page: 'agent', id: parts[1], tab }
      }
      break
    case 'memory': // where the company memory was before it moved into the settings
      return { page: 'settings', section: 'memory', sub: parts.slice(1).join('/') }
    case 'settings':
      // The company's files were in the settings: they have a page of their own now.
      if (parts[1] === 'files') return { page: 'files' }
      // An agent's memory was in the settings: it is on the agent's page now.
      if (parts[1] === 'memory' && parts[2] === 'agent' && parts[3]) return { page: 'agent', id: parts[3], tab: 'memory' }
      return {
        page: 'settings',
        section: settingsSections.find((s) => s === (parts[1] === 'providers' ? 'ai' : parts[1])) ?? 'company',
        sub: parts.slice(2).join('/'),
      }
    case 'join':
      if (parts[1]) return { page: 'join', token: parts[1] }
      break
    case 'm':
      if (parts[1]) return { page: 'module', id: parts[1], sub: parts.slice(2).join('/') }
      break
  }
  return { page: 'home' }
}

export function go(hash: string) {
  location.hash = hash
}

// How often the office asks how its agents are doing: more often while one
// of them has a task going, as a short one can be over in a few seconds.
const AGENTS_POLL_MS = 4000

export default function App() {
  const [state, setState] = useState<State | null>(null)
  const [error, setError] = useState('')
  const [route, setRoute] = useState(() => parseRoute(location.hash))

  const loadState = useCallback(() => api.state().then(setState, (e: Error) => setError(e.message)), [])
  useEffect(() => {
    const onHash = () => setRoute(parseRoute(location.hash))
    const onSignedOut = () => setState((s) => s && { ...s, user: null })
    window.addEventListener('hashchange', onHash)
    window.addEventListener(signedOut, onSignedOut)
    loadState()
    return () => {
      window.removeEventListener('hashchange', onHash)
      window.removeEventListener(signedOut, onSignedOut)
    }
  }, [loadState])

  if (error) return <p className="banner err">Swarble can’t be reached: {error}</p>
  if (!state) return null

  // signedIn reads the state again, with the company's name that setup may
  // just have saved, and opens next if given.
  const signedIn = (user: User, next?: string) => {
    setState({ ...state, setup_needed: false, user })
    loadState()
    if (next !== undefined) go(next)
  }
  if (state.setup_needed) return <Setup onDone={(user) => signedIn(user, '#/settings/ai')} />
  if (!state.user) {
    if (route.page === 'join') return <Join token={route.token} onDone={(user) => signedIn(user, '#/')} />
    return <SignIn company={state.company} onDone={(user) => signedIn(user)} />
  }
  return (
    <Shell
      user={state.user}
      company={state.company}
      route={route}
      onUser={(user) => setState({ ...state, user })}
      onCompany={(company) => setState({ ...state, company })}
      onSignOut={() => setState({ ...state, user: null })}
      onReset={() => {
        go('#/')
        loadState()
      }}
    />
  )
}

// Shell is Swarble for someone signed in: the sidebar, with the person at
// its foot, and the page beside it. In the settings, the sidebar lists the
// settings' sections.
function Shell({
  user,
  company,
  route,
  onUser,
  onCompany,
  onSignOut,
  onReset,
}: {
  user: User
  company: string
  route: Route
  onUser: (u: User) => void
  onCompany: (name: string) => void
  onSignOut: () => void
  onReset: () => void
}) {
  const [agents, setAgents] = useState<Agent[] | null>(null)
  const [info, setInfo] = useState<Info | null>(null)
  const [people, setPeople] = useState<User[]>([])
  // The person whose card is open, and where it points.
  const [personCard, setPersonCard] = useState<{ id: number; anchor: DOMRect } | null>(null)
  // A person's card closes as the page changes.
  useEffect(() => setPersonCard(null), [route])
  const openPerson = useCallback((id: number, anchor: DOMRect) => setPersonCard((c) => (c?.id === id ? null : { id, anchor })), [])
  const [error, setError] = useState('')
  const isAdmin = can(user, 'admin')

  const reload = useCallback(
    () =>
      api.agents().then(
        (a) => {
          setAgents(a)
          setError('')
        },
        (e: Error) => setError(e.message),
      ),
    [],
  )
  const reloadInfo = useCallback((fresh = false) => api.info(fresh).then(setInfo, () => {}), [])
  // The people of the office, for their faces and names: read again when someone's profile changes.
  const reloadPeople = useCallback(() => api.users().then(setPeople, () => {}), [])
  useEffect(() => {
    reload()
    reloadInfo()
    reloadPeople()
  }, [reload, reloadInfo, reloadPeople, user.title, user.about, user.name])
  // How the agents are doing, while the page shows.
  const busy = !!agents?.some((a) => a.last_run && isActive(a.last_run))
  useEffect(() => {
    const timer = setInterval(() => document.visibilityState === 'visible' && reload(), busy ? POLL_MS : AGENTS_POLL_MS)
    return () => clearInterval(timer)
  }, [busy, reload])

  async function signOut() {
    await api.signOut().catch(() => {})
    onSignOut()
    go('#/')
  }

  const agent = route.page === 'agent' ? agents?.find((a) => a.id === route.id) : undefined
  const inSettings = route.page === 'settings'

  let page: ReactNode
  switch (route.page) {
    case 'home':
    case 'join':
      page = <Home agents={agents} info={info} user={user} onChanged={reload} />
      break
    case 'office':
      page = <OfficePage agents={agents} info={info} company={company} user={user} onChanged={reload} />
      break
    case 'post':
      page = <Post key={route.id} id={route.id} reply={route.reply} agents={agents} info={info} user={user} onChanged={reload} />
      break
    case 'schedules':
      page = <SchedulesPage agents={agents} info={info} onChanged={reload} />
      break
    case 'files':
      page = (
        <div className="page">
          <CompanyFiles folder={info?.files_folder} />
        </div>
      )
      break
    case 'artifacts':
      page = <ArtifactsPage agents={agents} />
      break
    case 'artifact':
      page = <ArtifactPage key={route.id} id={route.id} agents={agents} />
      break
    case 'new':
      page = !can(user, 'editor') ? (
        <div className="page">
          <p className="empty-note">Only an editor or an admin makes agents.</p>
        </div>
      ) : (
        info &&
        agents && (
          <NewAgent info={info} agents={agents} onSaved={(a) => reload().then(() => go(`#/agents/${a.id}`))} onCancel={() => go('#/office')} />
        )
      )
      break
    case 'agent':
      page = agent
        ? info && (
            <AgentPage
              key={agent.id}
              agent={agent}
              agents={agents ?? []}
              info={info}
              tab={route.tab}
              user={user}
              onChanged={reload}
              onDeleted={() => reload().then(() => go('#/office'))}
            />
          )
        : agents && (
            <div className="page">
              <p className="empty-note">There is no such agent.</p>
            </div>
          )
      break
    case 'module': {
      const web = webModules.find((m) => m.id === route.id)
      const mod = info?.modules.find((m) => m.id === route.id)
      page = !info ? null : !web || !mod ? (
        <div className="page">
          <p className="empty-note">Swarble has no such module.</p>
        </div>
      ) : !mod.on ? (
        <div className="page">
          <p className="empty-note">
            The {mod.name} module is off. {isAdmin ? 'Turn it on' : 'An admin turns it on'} in <a href="#/settings/modules">Settings → Modules</a>.
          </p>
        </div>
      ) : (
        <web.Page sub={route.sub} agents={agents} info={info} user={user} onChanged={reload} />
      )
      break
    }
    case 'settings':
      page = (
        <Settings
          section={route.section}
          sub={route.sub}
          user={user}
          company={company}
          info={info}
          agents={agents ?? []}
          onAgents={reload}
          onInfo={reloadInfo}
          onUser={(u) => {
            onUser(u)
            reloadPeople()
          }}
          onPeople={reloadPeople}
          onCompany={onCompany}
          onReset={onReset}
        />
      )
  }

  return (
    <MeContext.Provider value={user}>
      <PeopleContext.Provider value={people}>
        <PersonCardContext.Provider value={openPerson}>
          <div className="app">
            <aside className="sidebar">
              <a className="sidebar-head" href="#/">
                <Logo />
                <strong className="clamp-1">{company || 'Swarble'}</strong>
              </a>
              {inSettings ? (
                <SettingsNav section={route.section} isAdmin={isAdmin} hasModules={!!info?.modules.length} />
              ) : (
                <nav className="sidebar-nav" aria-label="Swarble">
                  <NavLink href="#/" current={route.page === 'home' || route.page === 'post'} icon={<HomeIcon size={18} />} label="Home" />
                  <NavLink href="#/office" current={route.page === 'office'} icon={<OfficeIcon size={18} />} label="Office" />
                  <NavLink
                    href="#/artifacts"
                    current={route.page === 'artifacts' || route.page === 'artifact'}
                    icon={<ArtifactIcon size={18} />}
                    label="Artifacts"
                  />
                  <NavLink href="#/schedules" current={route.page === 'schedules'} icon={<CalendarIcon size={18} />} label="Schedules" />
                  <NavLink href="#/files" current={route.page === 'files'} icon={<FolderIcon size={18} />} label="Files" />
                  {webModules.map((m) => {
                    const mod = info?.modules.find((x) => x.id === m.id)
                    if (!m.menu?.length || !mod?.on) return null
                    const here = route.page === 'module' && route.id === m.id ? menuItemAt(m.menu, route.sub) : undefined
                    return (
                      <Fragment key={m.id}>
                        <div className="nav-label">{mod.name}</div>
                        {m.menu.map((item) => (
                          <NavLink
                            key={item.sub ?? ''}
                            href={moduleURL(m.id, item.sub)}
                            current={item === here}
                            icon={item.icon(18)}
                            label={item.label}
                          />
                        ))}
                      </Fragment>
                    )
                  })}
                  <div className="nav-label nav-agents">Agents</div>
                  {agents?.length === 0 && <p className="nav-empty">No agents yet.</p>}
                  {agents?.map((a) => {
                    const pr = presenceOf(a, info)
                    const dot = pr.blocked ? 'blocked' : pr.asleep ? 'asleep' : pr.status
                    const asking = pr.asking.length
                    const waiting = pr.waiting.length > 0 && asking === 0
                    return (
                      <NavLink
                        key={a.id}
                        className="nav-agents"
                        href={`#/agents/${a.id}`}
                        current={a.id === agent?.id}
                        icon={<AgentFace agent={a} />}
                        label={a.name}
                        sub={a.title}
                        end={
                          <>
                            {asking > 0 && (
                              <span className="ask-mark" title={waits(asking)} aria-label={waits(asking)}>
                                ?
                              </span>
                            )}
                            {waiting && (
                              <span className="wait-mark" title={waitsFor(pr.waiting, agents)} aria-label={waitsFor(pr.waiting, agents)}>
                                <ClockIcon size={13} />
                              </span>
                            )}
                            {dot !== 'idle' && <span className={`nav-dot ${dot}`} title={pr.blocked || pr.asleep || pr.status} />}
                          </>
                        }
                      />
                    )
                  })}
                </nav>
              )}
              <MeArea user={user} onSignOut={signOut} />
            </aside>
            <main className={`main${route.page === 'office' ? ' main-office' : route.page === 'artifact' ? ' main-fill' : ''}`}>
              {error && <p className="banner err">{error}</p>}
              {page}
            </main>
            {personCard && people.find((p) => p.id === personCard.id) && (
              <PersonCard
                key={personCard.id}
                person={people.find((p) => p.id === personCard.id)!}
                user={user}
                agents={agents ?? []}
                anchor={personCard.anchor}
                onClose={() => setPersonCard(null)}
                onChanged={reload}
              />
            )}
          </div>
        </PersonCardContext.Provider>
      </PeopleContext.Provider>
    </MeContext.Provider>
  )
}

function NavLink({
  href,
  current,
  icon,
  label,
  sub,
  end,
  className = '',
}: {
  href: string
  current: boolean
  icon: ReactNode
  label: string
  sub?: string
  end?: ReactNode
  className?: string
}) {
  return (
    <a href={href} className={`nav-link ${className}`} aria-current={current ? 'page' : undefined}>
      {icon}
      <span className="nav-text">
        <span className="clamp-1">{label}</span>
        {sub && <small className="clamp-1">{sub}</small>}
      </span>
      {end}
    </a>
  )
}

// SettingsNav is the sidebar in the settings: the way back, and the
// sections, the admins' only for admins, and Modules only if Swarble runs
// with modules (they are hidden unless SWARBLE_MODULES=1).
function SettingsNav({ section, isAdmin, hasModules }: { section: SettingsSection; isAdmin: boolean; hasModules: boolean }) {
  const link = (s: SettingsSection, icon: ReactNode, label: string) => (
    <NavLink href={`#/settings/${s}`} current={section === s} icon={icon} label={label} />
  )
  return (
    <nav className="sidebar-nav" aria-label="Settings">
      <NavLink href="#/" current={false} icon={<ChevronLeftIcon size={18} />} label="Back to Home" />
      <div className="nav-label">Company</div>
      {link('company', <BuildingIcon size={18} />, 'Company')}
      {isAdmin && link('people', <UsersIcon size={18} />, 'People')}
      {link('memory', <MemoryIcon size={18} />, 'Memory')}
      {hasModules && link('modules', <PuzzleIcon size={18} />, 'Modules')}
      <div className="nav-label">Agents</div>
      {isAdmin && link('ai', <ChipIcon size={18} />, 'AI')}
      {isAdmin && link('access', <ShieldIcon size={18} />, 'Computer access')}
      {link('repositories', <BranchIcon size={18} />, 'Code repositories')}
      {link('integrations', <PlugIcon size={18} />, 'Integrations')}
      {isAdmin && link('secrets', <LockIcon size={18} />, 'Secrets')}
      <div className="nav-label">You</div>
      {link('account', <UserIcon size={18} />, 'My account')}
    </nav>
  )
}

// MeArea is the person signed in, at the foot of the sidebar: a menu with
// the settings and signing out, and a button straight to the settings.
function MeArea({ user, onSignOut }: { user: User; onSignOut: () => void }) {
  const [open, setOpen] = useState(false)
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!open) return
    const close = (e: MouseEvent | KeyboardEvent) => {
      if (e instanceof KeyboardEvent ? e.key === 'Escape' : !ref.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', close)
    document.addEventListener('keydown', close)
    return () => {
      document.removeEventListener('mousedown', close)
      document.removeEventListener('keydown', close)
    }
  }, [open])
  const choose = (f: () => void) => () => {
    setOpen(false)
    f()
  }
  return (
    <div className="sidebar-foot" ref={ref}>
      <button type="button" className="me-btn" onClick={() => setOpen(!open)} aria-haspopup="menu" aria-expanded={open}>
        <PersonFace person={user} />
        <span className="nav-text">
          <strong className="clamp-1">{user.name}</strong>
          <small>{user.title || roleName[user.role] || user.role}</small>
        </span>
      </button>
      <a className="icon-btn" href="#/settings" aria-label="Settings" title="Settings">
        <GearIcon size={18} />
      </a>
      {open && (
        <div className="menu" role="menu">
          <div className="menu-head">
            <strong className="clamp-1">{user.name}</strong>
            <div className="muted small clamp-1">{user.email}</div>
          </div>
          <button type="button" role="menuitem" className="menu-item" onClick={choose(() => go('#/settings/account'))}>
            <UserIcon /> My account
          </button>
          <button type="button" role="menuitem" className="menu-item" onClick={choose(() => go('#/settings'))}>
            <GearIcon /> Settings
          </button>
          <button type="button" role="menuitem" className="menu-item" onClick={choose(onSignOut)}>
            <SignOutIcon /> Sign out
          </button>
        </div>
      )}
    </div>
  )
}
