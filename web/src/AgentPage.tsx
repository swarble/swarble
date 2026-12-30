import { Fragment, useState } from 'react'
import { api, type Agent, type Info, type User } from './api'
import { go } from './App'
import { AgentForm } from './AgentForm'
import { AgentMemory } from './AgentMemory'
import { AgentFace } from './avatars'
import { IssueFix } from './AgentCard'
import { agentFacts, blockedBy, blockingIssue, overBudget, spentText, teamOf } from './format'
import { t } from './i18n'
import { AlertIcon } from './icons'
import { webModules } from './modules'
import { Runs } from './Runs'
import { AgentSchedules } from './Schedules'
import { SkillBar, Skills } from './Skills'
import { Dialog, errorText } from './ui'
import { can } from './roles'

// A module's tab is m:<module>, at #/agents/<agent>/m/<module>.
export type AgentTab = 'activities' | 'skills' | 'schedules' | 'memory' | 'edit' | `m:${string}`

// agentTabs are the tabs of an agent's page, in order: its activities (its
// runs), its skills, its schedules and its memory. Its files are the
// company's, which every agent shares (the Files page).
export const agentTabs: AgentTab[] = ['activities', 'skills', 'schedules', 'memory']

// AgentPage shows an agent: what it runs on, and a tab of its activities,
// skills, schedules or memory, or of a module that is on and has one, or
// the form that edits it, at whose foot an admin deletes it.
export function AgentPage({
  agent,
  agents,
  info,
  tab,
  user,
  onChanged,
  onDeleted,
}: {
  agent: Agent
  agents: Agent[]
  info: Info
  tab: AgentTab
  user: User
  onChanged: () => void
  onDeleted: () => void
}) {
  const [deleting, setDeleting] = useState(false)
  // Bumped when a skill runs, so that the Activities tab shows it.
  const [ran, setRan] = useState(0)
  const base = `#/agents/${agent.id}`
  // Shows a run a skill's button started: it is among the activities.
  const showRun = () => {
    setRan((n) => n + 1)
    if (tab !== 'activities') go(base)
  }

  if (tab === 'edit' && can(user, 'editor')) {
    return (
      <div className="page page-narrow">
        <AgentForm
          info={info}
          agent={agent}
          others={agents}
          isAdmin={can(user, 'admin')}
          onSaved={() => {
            onChanged()
            go(base)
          }}
          onCancel={() => go(base)}
          onDelete={can(user, 'admin') ? () => setDeleting(true) : undefined}
        />
        {deleting && <DeleteAgent agent={agent} onClose={() => setDeleting(false)} onDeleted={onDeleted} />}
      </div>
    )
  }

  const blocked = blockedBy(agent, info)
  const issue = blockingIssue(agent, info)
  const fixable = can(user, 'admin') && blocked !== ''
  // The tabs of the modules that are on and have one.
  const moduleTabs = webModules.filter((m) => m.agentTab && info.modules.some((x) => x.id === m.id && x.on))
  const moduleTab = moduleTabs.find((m) => tab === `m:${m.id}`)?.agentTab
  const tabLink = (to: AgentTab, label: string, count?: number) => (
    <a
      href={to === 'activities' ? base : to.startsWith('m:') ? `${base}/m/${to.slice(2)}` : `${base}/${to}`}
      aria-current={tab === to ? 'page' : undefined}
    >
      {label}
      {count !== undefined && <span className="tab-count">{count}</span>}
    </a>
  )

  // As wide as its posts, from its name to its activities.
  return (
    <div className="page page-narrow">
      <header className="page-head">
        <div className="agent-head">
          <AgentFace agent={agent} />
          <div className="page-head-text">
            <h1 className="clamp-1">{agent.name}</h1>
            <p className="muted clamp-1">{[agent.title, agentFacts(agent, info)].filter(Boolean).join(' · ')}</p>
            {(teamOf(agent, agents) || spentText(agent)) && (
              <p className="muted small clamp-1">{[teamOf(agent, agents), spentText(agent)].filter(Boolean).join(' · ')}</p>
            )}
          </div>
        </div>
        <div className="page-head-actions">
          {can(user, 'editor') && (
            <a className="ghost" href={`${base}/edit`}>
              {t.common.edit}
            </a>
          )}
        </div>
      </header>
      {blocked && (
        <p className="banner">
          <AlertIcon />
          <span>
            {blocked} {t.agentPage.cantRun}{' '}
            {issue ? <IssueFix issue={issue} admin={can(user, 'admin')} /> : fixable ? <a href="#/settings/ai">{t.agentPage.setUp}</a> : t.agentPage.askAdmin}
          </span>
        </p>
      )}

      {overBudget(agent) && (
        <p className="banner">
          <AlertIcon />
          <span>
            {can(user, 'admin')
              ? t.agentPage.overBudget(agent.name, <a href={`${base}/edit`}>{t.agentPage.budgetRaised}</a>)
              : t.agentPage.overBudgetAskAdmin(agent.name)}
          </span>
        </p>
      )}

      <SkillBar
        agent={agent}
        blocked={blocked !== ''}
        onRan={showRun}
      />

      <nav className="segmented agent-tabs" aria-label={t.agentPage.sections}>
        {tabLink('activities', t.agentPage.tabs.activities)}
        {tabLink('skills', t.agentPage.tabs.skills, agent.skills.length)}
        {tabLink('schedules', t.agentPage.tabs.schedules, agent.schedules ?? 0)}
        {tabLink('memory', t.agentPage.tabs.memory)}
        {moduleTabs.map((m) => (
          <Fragment key={m.id}>{tabLink(`m:${m.id}`, m.agentTab!.label)}</Fragment>
        ))}
      </nav>

      {tab === 'activities' && <Runs agent={agent} agents={agents} info={info} user={user} reload={ran} />}
      {tab === 'skills' && <Skills agent={agent} blocked={blocked !== ''} onChanged={onChanged} onRan={showRun} />}
      {tab === 'schedules' && <AgentSchedules agent={agent} blocked={blocked !== ''} onChanged={onChanged} />}
      {tab === 'memory' && <AgentMemory agent={agent} />}
      {tab.startsWith('m:') &&
        (moduleTab ? (
          <moduleTab.Tab agent={agent} agents={agents} info={info} user={user} onChanged={onChanged} />
        ) : (
          <p className="empty-note">{t.agentPage.noModule}</p>
        ))}
    </div>
  )
}

// DeleteAgent asks before deleting an agent, with what goes with it.
function DeleteAgent({ agent, onClose, onDeleted }: { agent: Agent; onClose: () => void; onDeleted: () => void }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function remove() {
    setBusy(true)
    try {
      await api.deleteAgent(agent.id)
      onDeleted()
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }
  return (
    <Dialog
      title={t.agentPage.deleteTitle(agent.name)}
      onClose={onClose}
      footer={
        <>
          <button className="ghost" onClick={onClose}>
            {t.common.cancel}
          </button>
          <button className="danger-btn" onClick={remove} disabled={busy}>
            {t.agentPage.delete(agent.name)}
          </button>
        </>
      }
    >
      <p>{t.agentPage.deleteWhat}</p>
      {error && <p className="form-error">{error}</p>}
    </Dialog>
  )
}
