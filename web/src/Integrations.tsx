import { useCallback, useEffect, useState } from 'react'
import { api, type Agent, type Integration, type Integrations as IntegrationList, type IntegrationType } from './api'
import { AgentFace } from './avatars'
import { ago } from './format'
import { t } from './i18n'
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
      <PageHead title={t.integrations.title}>{t.integrations.about}</PageHead>
      {error && <p className="form-error">{error}</p>}
      {data && (
        <>
          <div className="settings-group">
            <h2 className="section-label">{t.integrations.connected}</h2>
            {data.integrations.length === 0 ? (
              <p className="empty-note">{admin ? t.integrations.noneAdmin : t.integrations.none}</p>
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
              <h2 className="section-label">{t.integrations.add}</h2>
              <div className="rows">
                {kinds.map((k) => (
                  <div key={k.type} className="row integration-row">
                    <IntegrationLogo type={k.type} name={k.name} />
                    <div className="row-text">
                      <strong>{k.name}</strong>
                      <p>
                        {k.description} {howLong(k.type)}
                      </p>
                    </div>
                    <div className="row-actions">
                      <button className="ghost small-btn" onClick={() => setDialog({ type: k })}>
                        <PlusIcon size={14} /> {t.common.connect}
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

/** How long connecting a kind takes, and what it asks for; '' for a kind not in the list. */
const howLong = (type: string) => (t.integrations.howLong as Record<string, string | undefined>)[type] ?? ''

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
    if (!confirm(t.integrations.removeConfirm(i.name, users.map((a) => a.name)))) return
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
          {i.summary && i.summary !== i.name && ` · ${i.summary}`} · {t.integrations.changed(i.updated_by, ago(i.updated_at))}
        </p>
        <p className="clamp-1">{t.integrations.usedBy(users.map((a) => a.name))}</p>
        {(i.problem || error) && <p className="form-error">{i.problem || error}</p>}
      </div>
      <div className="faces">
        {users.slice(0, 4).map((a) => (
          <a key={a.id} href={`#/agents/${a.id}/edit`} title={t.integrations.editAgent(a.name)}>
            <AgentFace agent={a} />
          </a>
        ))}
      </div>
      {admin && (
        <div className="row-actions">
          {onEdit && (
            <button className="ghost small-btn" onClick={onEdit} disabled={busy}>
              {t.common.change}
            </button>
          )}
          <button className="ghost small-btn" onClick={remove} disabled={busy}>
            {t.common.remove}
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

