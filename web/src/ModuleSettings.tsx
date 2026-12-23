import { useState } from 'react'
import { api, type Agent, type Info, type ModuleInfo } from './api'
import { AgentFace } from './avatars'
import { PuzzleIcon } from './icons'
import { moduleURL, webModules } from './modules'
import { errorText, PageHead, Switch } from './ui'

// Modules is the section of the modules: features Swarble has that a
// company turns on when it needs them, such as Projects. Everyone sees
// them; admins turn them on and off. onChanged reads the info again, so
// that the main menu shows the modules that are on.
export function Modules({ info, admin, agents, onChanged }: { info: Info; admin: boolean; agents: Agent[]; onChanged: () => void }) {
  return (
    <section className="settings-section">
      <PageHead title="Modules">
        Features to add to Swarble when your company needs them. A module that is off shows nowhere and costs agents nothing; turning
        one off hides it and keeps its data. Give an agent a module’s tools on the agent’s page: Edit, under Modules.
      </PageHead>
      {info.modules.length === 0 ? (
        <p className="empty-note">This Swarble has no modules.</p>
      ) : (
        <div className="rows">
          {info.modules.map((m) => (
            <ModuleRow key={m.id} module={m} admin={admin} users={agents.filter((a) => a.modules?.includes(m.id))} onChanged={onChanged} />
          ))}
        </div>
      )}
    </section>
  )
}

/** A module on a line: what it does, the agents given it, and turning it on or off. */
function ModuleRow({ module: m, admin, users, onChanged }: { module: ModuleInfo; admin: boolean; users: Agent[]; onChanged: () => void }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const web = webModules.find((w) => w.id === m.id)

  async function turn(on: boolean) {
    setBusy(true)
    setError('')
    try {
      await api.setModule(m.id, on)
      onChanged()
    } catch (err) {
      setError(errorText(err))
    }
    setBusy(false)
  }

  return (
    <div className="row module-row">
      <span className="module-mark" aria-hidden="true">
        {web ? web.icon(20) : <PuzzleIcon size={20} />}
      </span>
      <div className="row-text">
        <strong>
          {m.name}
          {m.on && !!web?.menu?.length && (
            <>
              {' '}
              <a className="small" href={moduleURL(m.id)}>
                Open
              </a>
            </>
          )}
        </strong>
        <p>{m.description}</p>
        <p className="clamp-1">
          {users.length ? `${users.map((a) => a.name).join(', ')} ${users.length === 1 ? 'has' : 'have'} its tools` : 'No agent has its tools yet'}
        </p>
        {error && <p className="form-error">{error}</p>}
      </div>
      <div className="faces">
        {users.slice(0, 4).map((a) => (
          <a key={a.id} href={`#/agents/${a.id}/edit`} title={`${a.name}: edit`}>
            <AgentFace agent={a} />
          </a>
        ))}
      </div>
      <div className="row-actions">
        {admin ? (
          <Switch checked={m.on} onChange={turn} label={m.on ? `Turn ${m.name} off` : `Turn ${m.name} on`} hideLabel disabled={busy} />
        ) : (
          <span className={`badge${m.on ? ' done' : ''}`}>{m.on ? 'On' : 'Off'}</span>
        )}
      </div>
    </div>
  )
}
