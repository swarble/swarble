import { useState } from 'react'
import { api, type Agent, type Info, type User } from './api'
import { AgentCard } from './AgentCard'
import { go } from './App'
import { names, presenceOf, type Issue } from './format'
import { t } from './i18n'
import { PlusIcon } from './icons'
import { Office } from './office/Office'
import { can } from './roles'

// OfficePage is the office: a room where the agents sit at their desks and
// walk around. Clicking one opens its card, with what people do with it
// most, and the way to its page; opening it reads what the agent said.
// While a runner is turned off, a bar over the office says whose agents
// doze, and where an admin turns it on.
export function OfficePage({
  agents,
  info,
  company,
  user,
  onChanged,
}: {
  agents: Agent[] | null
  info: Info | null
  company: string
  user: User
  /** Something an agent does changed: the agents are read again. */
  onChanged: () => void
}) {
  // The agent whose card is open, and where its head and name are.
  const [card, setCard] = useState<{ id: string; anchor: DOMRect } | null>(null)
  const presence = new Map((agents ?? []).map((a) => [a.id, presenceOf(a, info)]))
  const admin = can(user, 'admin')
  // What keeps an agent from working: an admin goes to its fix; anyone else sees its page, which says what it needs.
  const fix = (a: Agent, issue: Issue) => go(admin ? issue.fix : `#/agents/${a.id}`)
  const open = card && agents?.find((a) => a.id === card.id)
  const editor = can(user, 'editor')

  function openCard(a: Agent, anchor: DOMRect) {
    if (card?.id === a.id) {
      setCard(null)
      return
    }
    setCard({ id: a.id, anchor })
    // Opening its card reads what it said.
    if (a.unread) api.markRead(a.id).then(onChanged, () => {})
  }

  // The runners turned off, each with the agents that doze for it.
  const dozing = (info?.runners ?? []).flatMap((r) => {
    const sleepers = (agents ?? []).filter((a) => a.runner === r.id && presence.get(a.id)?.asleep)
    return sleepers.length > 0 ? [{ runner: r.name, agents: sleepers.map((a) => a.id) }] : []
  })
  const header =
    dozing.length > 0 ? (
      <div className="office-bars">
        {dozing.map((d) => (
          <p key={d.runner} className="banner office-bar">
            <span>
              {admin
                ? t.officePage.runnerOffForAdmin(d.runner, names(d.agents, agents), d.agents.length)
                : t.officePage.runnerOff(d.runner, names(d.agents, agents), d.agents.length)}
            </span>
            {admin && <a href="#/settings/ai">{t.officePage.turnOn}</a>}
          </p>
        ))}
      </div>
    ) : undefined

  return (
    <>
      <header className="office-head">
        <h1 className="clamp-1">{t.officePage.title}</h1>
        {editor && (
          <a className="primary" href="#/new">
            <PlusIcon /> {t.officePage.newAgent}
          </a>
        )}
      </header>
      {agents && (
        <Office
          agents={agents}
          presence={presence}
          company={company}
          header={header}
          selected={open ? open.id : undefined}
          onOpen={openCard}
          onFix={fix}
          onNew={editor ? () => go('#/new') : undefined}
          onSettings={() => go('#/settings')}
        />
      )}
      {open && card && (
        <AgentCard
          key={open.id}
          agent={open}
          agents={agents ?? []}
          presence={presence.get(open.id)!}
          user={user}
          anchor={card.anchor}
          onClose={() => setCard(null)}
          onChanged={onChanged}
        />
      )}
    </>
  )
}
