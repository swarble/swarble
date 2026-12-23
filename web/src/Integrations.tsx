import { useCallback, useEffect, useState } from 'react'
import { api, type Agent, type Integration, type Integrations as IntegrationList, type IntegrationType } from './api'
import { AgentFace } from './avatars'
import { ago } from './format'
import { PlusIcon } from './icons'
import {
  CalDAVConnect,
  GenericIntegrationDialog,
  GitHubConnect,
  GoogleAnalyticsConnect,
  GoogleCalendarConnect,
  JiraConnect,
  SlackConnect,
  TelegramConnect,
  type ConnectProps,
} from './IntegrationForms'
import { IntegrationBadge, IntegrationLogo } from './IntegrationMarks'
import { errorText, PageHead } from './ui'

// Integrations is the section of the integrations: the company's
// connections to outside services, which agents use. Everyone sees them,
// and picks them for agents on each agent's page; admins add, change and
// remove them. onChanged tells the office.
export function Integrations({ admin, agents, onChanged }: { admin: boolean; agents: Agent[]; onChanged: () => void }) {
  const { data, error, reload } = useIntegrations()
  // The dialog open: a kind to add one of, or an integration to change.
  const [dialog, setDialog] = useState<{ type: IntegrationType; integration?: Integration } | null>(null)
  const changed = () => {
    reload()
    onChanged()
  }
  const kinds = data?.types ?? []

  return (
    <section className="settings-section">
      <PageHead title="Integrations">
        The company’s connections to outside services, made once for everyone. Pick which agents use each one on the agent’s
        page: Edit, under Integrations. Agents get tools for them, which sign in for them: they never see the tokens and
        passwords, which are kept encrypted.
      </PageHead>
      {error && <p className="form-error">{error}</p>}
      {data && (
        <>
          <div className="settings-group">
            <h2 className="section-label">Connected</h2>
            {data.integrations.length === 0 ? (
              <p className="empty-note">{admin ? 'No integrations yet. Connect one below.' : 'No integrations yet: an admin connects them.'}</p>
            ) : (
              <div className="rows">
                {data.integrations.map((i) => {
                  const kind = kinds.find((k) => k.type === i.type)
                  return (
                    <IntegrationRow
                      key={i.id}
                      integration={i}
                      kindName={kind?.name ?? i.type}
                      users={agents.filter((a) => a.integrations?.includes(i.id))}
                      admin={admin}
                      onEdit={kind ? () => setDialog({ type: kind, integration: i }) : undefined}
                      onRemoved={changed}
                    />
                  )
                })}
              </div>
            )}
          </div>
          {admin && (
            <div className="settings-group">
              <h2 className="section-label">Add an integration</h2>
              <div className="rows">
                {kinds.map((k) => (
                  <div key={k.type} className="row integration-row">
                    <IntegrationLogo type={k.type} name={k.name} />
                    <div className="row-text">
                      <strong>{k.name}</strong>
                      <p>
                        {k.description} {howLong[k.type] ?? ''}
                      </p>
                    </div>
                    <div className="row-actions">
                      <button className="ghost small-btn" onClick={() => setDialog({ type: k })}>
                        <PlusIcon size={14} /> Connect
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          )}
        </>
      )}
      {dialog && data && (
        <IntegrationDialog
          type={dialog.type}
          integration={dialog.integration}
          slackManifest={data.slack_manifest}
          onClose={() => {
            setDialog(null)
            changed()
          }}
          onSaved={() => {
            setDialog(null)
            changed()
          }}
        />
      )}
    </section>
  )
}

// useIntegrations loads the integrations and the kinds there are.
export function useIntegrations() {
  const [data, setData] = useState<IntegrationList | null>(null)
  const [error, setError] = useState('')
  const reload = useCallback(
    () =>
      api.integrations().then(
        (d) => {
          setData(d)
          setError('')
        },
        (e: Error) => setError(e.message),
      ),
    [],
  )
  useEffect(() => {
    reload()
  }, [reload])
  return { data, error, reload }
}

/** How long connecting each kind takes, and what it asks for. */
const howLong: Record<string, string> = {
  jira: 'About two minutes: your Jira address and an API token, then you pick projects from a list.',
  github: 'About two minutes: a fine-grained access token, then you pick repositories from a list.',
  google_calendar: 'About five minutes: a Google Cloud service account’s key, then you share your calendars with it.',
  caldav: 'About two minutes: an app-specific password, then you pick calendars from a list.',
  google_analytics: 'About five minutes: a Google Cloud service account’s key, then you add it to your properties as a Viewer and pick them from a list.',
  email: 'About two minutes: your address and an app password, then you choose whether agents may send or only save drafts.',
  slack: 'About five minutes: you make a Slack app for Swarble from a ready manifest, install it, and paste its token.',
  telegram: 'About two minutes: you make a bot with @BotFather, paste its token, and add it to your groups with a link.',
}

/** A connected integration on a line: what it is, whether it works, who uses it, and changing or removing it. */
function IntegrationRow({
  integration: i,
  kindName,
  users,
  admin,
  onEdit,
  onRemoved,
}: {
  integration: Integration
  kindName: string
  users: Agent[]
  admin: boolean
  onEdit?: () => void
  onRemoved: () => void
}) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function remove() {
    const who = users.map((a) => a.name).join(', ')
    if (!confirm(`Remove ${i.name}?${who ? ` ${who} will stop having it.` : ''}`)) return
    setBusy(true)
    setError('')
    try {
      await api.deleteIntegration(i.id)
      onRemoved()
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }

  return (
    <div className="row integration-row">
      <IntegrationLogo type={i.type} name={kindName} />
      <div className="row-text">
        <strong className="clamp-1">
          {i.name} <IntegrationBadge integration={i} />
        </strong>
        <p className="clamp-1">
          {kindName}
          {i.summary && i.summary !== i.name && ` · ${i.summary}`} · changed {i.updated_by ? `by ${i.updated_by} ` : ''}
          {ago(i.updated_at)}
        </p>
        <p className="clamp-1">
          {users.length ? `${users.map((a) => a.name).join(', ')} use${users.length === 1 ? 's' : ''} it` : 'No agent uses it yet'}
        </p>
        {(i.problem || error) && <p className="form-error">{i.problem || error}</p>}
      </div>
      <div className="faces">
        {users.slice(0, 4).map((a) => (
          <a key={a.id} href={`#/agents/${a.id}/edit`} title={`${a.name}: edit`}>
            <AgentFace agent={a} />
          </a>
        ))}
      </div>
      {admin && (
        <div className="row-actions">
          {onEdit && (
            <button className="ghost small-btn" onClick={onEdit} disabled={busy}>
              Change
            </button>
          )}
          <button className="ghost small-btn" onClick={remove} disabled={busy}>
            Remove
          </button>
        </div>
      )}
    </div>
  )
}

/** Adds an integration of a kind, or changes one: each kind has a guided form of its own, but email, which takes its settings as they are. */
function IntegrationDialog(props: ConnectProps & { slackManifest: string }) {
  switch (props.type.type) {
    case 'jira':
      return <JiraConnect {...props} />
    case 'github':
      return <GitHubConnect {...props} />
    case 'google_calendar':
      return <GoogleCalendarConnect {...props} />
    case 'caldav':
      return <CalDAVConnect {...props} />
    case 'google_analytics':
      return <GoogleAnalyticsConnect {...props} />
    case 'slack':
      return <SlackConnect {...props} manifest={props.slackManifest} />
    case 'telegram':
      return <TelegramConnect {...props} />
  }
  return <GenericIntegrationDialog {...props} />
}

