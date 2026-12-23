import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { api, type Agent, type Info, type Schedule, type ScheduleInput, type Skill } from './api'
import { AgentFace } from './avatars'
import {
  browserTimezone,
  defaultFrequency,
  everyOk,
  fromCron,
  maxEvery,
  scheduleText,
  timezones,
  toCron,
  until,
  weekdays,
  type Frequency,
} from './cron'
import { ago, blockedBy, clip, postURL, skillLabel, statusLabel } from './format'
import { ClockIcon, PauseIcon, PlayIcon, PlusIcon } from './icons'
import { Dialog, errorText, PageHead } from './ui'
import { useMe } from './peopleContext'
import { can } from './roles'

// How often the schedules are read again while the page shows: their runs
// start by themselves.
const SCHEDULES_POLL_MS = 10000

// useSchedules loads schedules with load, again every little while.
function useSchedules(load: () => Promise<Schedule[]>) {
  const [list, setList] = useState<Schedule[] | null>(null)
  const [error, setError] = useState('')
  const reload = useCallback(
    () =>
      load().then(
        (l) => {
          setList(l)
          setError('')
        },
        (e: Error) => setError(e.message),
      ),
    [load],
  )
  useEffect(() => {
    reload()
    const timer = setInterval(() => document.visibilityState === 'visible' && reload(), SCHEDULES_POLL_MS)
    return () => clearInterval(timer)
  }, [reload])
  return { list, error, reload }
}

// SchedulesPage is the main menu's page of every schedule, by agent: what
// each agent does on its own, when, and how its last run went.
export function SchedulesPage({ agents, info, onChanged }: { agents: Agent[] | null; info: Info | null; onChanged: () => void }) {
  const editor = can(useMe(), 'editor')
  const { list, error, reload } = useSchedules(api.schedules)
  // The dialog open: a new schedule (for an agent, or any), or one to change.
  const [editing, setEditing] = useState<{ schedule?: Schedule; agentId?: string } | null>(null)
  const changed = () => {
    reload()
    onChanged()
  }
  const withSchedules = agents?.filter((a) => list?.some((s) => s.agent_id === a.id)) ?? []
  const without = agents?.filter((a) => !list?.some((s) => s.agent_id === a.id)) ?? []

  return (
    <div className="page">
      <PageHead
        title="Schedules"
        actions={
          agents?.length && editor ? (
            <button className="primary" onClick={() => setEditing({})}>
              <PlusIcon /> New schedule
            </button>
          ) : undefined
        }
      >
        What agents do on their own, again and again: run a skill or a prompt every few minutes, every morning or every Monday. Each run is a post on
        Home.
      </PageHead>
      {error && <p className="form-error">{error}</p>}
      {agents?.length === 0 && (
        <div className="empty-note">
          <p>No agents yet. Start one, then give it something to do on a schedule.</p>
          <a className="primary" href="#/new">
            <PlusIcon /> New agent
          </a>
        </div>
      )}
      {list && agents && agents.length > 0 && list.length === 0 && (
        <div className="empty-note">
          <p>Nothing runs on a schedule yet. Have an agent run a skill every morning, or check something every hour.</p>
          {editor && (
            <button className="primary" onClick={() => setEditing({})}>
              <PlusIcon /> New schedule
            </button>
          )}
        </div>
      )}
      {list &&
        withSchedules.map((a) => (
          <section key={a.id} className="schedule-group" aria-label={a.name}>
            <div className="section-head">
              <a className="schedule-agent" href={`#/agents/${a.id}/schedules`}>
                <AgentFace agent={a} size={32} />
                <span className="nav-text">
                  <strong className="clamp-1">{a.name}</strong>
                  {a.title && <small className="clamp-1">{a.title}</small>}
                </span>
              </a>
              <button className="ghost small-btn" onClick={() => setEditing({ agentId: a.id })}>
                <PlusIcon size={14} /> Add
              </button>
            </div>
            <ScheduleRows
              agent={a}
              blocked={blockedBy(a, info) !== ''}
              schedules={list.filter((s) => s.agent_id === a.id)}
              onEdit={(s) => setEditing({ schedule: s })}
              onChanged={changed}
            />
          </section>
        ))}
      {list && list.length > 0 && without.length > 0 && (
        <section className="schedule-group">
          <h2 className="section-label">Nothing on a schedule</h2>
          <div className="chips">
            {without.map((a) => (
              <button
                key={a.id}
                type="button"
                className="chip chip-btn"
                onClick={() => setEditing({ agentId: a.id })}
                title={`Add a schedule for ${a.name}`}
              >
                <AgentFace agent={a} size={20} /> {a.name} <PlusIcon size={12} />
              </button>
            ))}
          </div>
        </section>
      )}
      {editing && agents && (
        <ScheduleDialog
          agents={agents}
          agentId={editing.schedule?.agent_id ?? editing.agentId}
          schedule={editing.schedule}
          onClose={() => setEditing(null)}
          onSaved={() => {
            setEditing(null)
            changed()
          }}
        />
      )}
    </div>
  )
}

// AgentSchedules is the Schedules tab of an agent's page. onChanged tells
// the page its count changed.
export function AgentSchedules({ agent, blocked, onChanged }: { agent: Agent; blocked: boolean; onChanged: () => void }) {
  const editor = can(useMe(), 'editor')
  const load = useCallback(() => api.agentSchedules(agent.id), [agent.id])
  const { list, error, reload } = useSchedules(load)
  const [editing, setEditing] = useState<{ schedule?: Schedule } | null>(null)
  const changed = () => {
    reload()
    onChanged()
  }

  return (
    <>
      <div className="files-bar">
        <p className="muted small" style={{ flex: 1 }}>
          What {agent.name} does on its own, again and again: run one of its skills, or a prompt. Each run is a post in its activities and on Home.
        </p>
        {editor && (
          <button className="ghost small-btn" onClick={() => setEditing({})}>
            <PlusIcon size={15} /> New schedule
          </button>
        )}
      </div>
      {error && <p className="form-error">{error}</p>}
      {list?.length === 0 && <p className="empty-note">Nothing on a schedule yet.</p>}
      {list && list.length > 0 && (
        <ScheduleRows agent={agent} blocked={blocked} schedules={list} onEdit={(s) => setEditing({ schedule: s })} onChanged={changed} />
      )}
      {editing && (
        <ScheduleDialog
          agents={[agent]}
          agentId={agent.id}
          fixedAgent
          schedule={editing.schedule}
          onClose={() => setEditing(null)}
          onSaved={() => {
            setEditing(null)
            changed()
          }}
        />
      )}
    </>
  )
}

// inputOf is what saving s again takes.
const inputOf = (s: Schedule): ScheduleInput => ({ skill: s.skill, prompt: s.prompt, cron: s.cron, timezone: s.timezone, enabled: s.enabled })

// ScheduleRows lists an agent's schedules: what each does, when, how its
// last run went, and running it now, pausing it, changing it.
function ScheduleRows({
  agent,
  blocked,
  schedules,
  onEdit,
  onChanged,
}: {
  agent: Agent
  blocked: boolean
  schedules: Schedule[]
  onEdit: (s: Schedule) => void
  onChanged: () => void
}) {
  const editor = can(useMe(), 'editor')
  const [busy, setBusy] = useState(0)
  const [notice, setNotice] = useState<{ id: number; ok: boolean; text: string } | null>(null)

  async function act(s: Schedule, what: 'run' | 'pause' | 'resume') {
    setBusy(s.id)
    setNotice(null)
    try {
      if (what === 'run') {
        await api.runSchedule(s.id)
        setNotice({ id: s.id, ok: true, text: `${agent.name} is on it.` })
      } else {
        await api.updateSchedule(s.id, { ...inputOf(s), enabled: what === 'resume' })
      }
      onChanged()
    } catch (err) {
      setNotice({ id: s.id, ok: false, text: errorText(err) })
    }
    setBusy(0)
  }

  return (
    <div className="rows">
      {schedules.map((s) => (
        <div key={s.id} className={`row schedule-row${s.enabled ? '' : ' is-paused'}`}>
          <span className={`tile tone-${s.enabled ? 'blue' : 'slate'}`}>{s.enabled ? <ClockIcon size={18} /> : <PauseIcon size={18} />}</span>
          <div className="row-text">
            <strong className="schedule-what">
              {s.skill ? (
                <>
                  <span className="chip skill-chip">
                    <PlayIcon size={12} /> {skillLabel(s.skill)}
                  </span>
                  {s.prompt && <span className="clamp-1"> for {clip(s.prompt, 120)}</span>}
                </>
              ) : (
                <span className="clamp-2">{s.prompt}</span>
              )}
            </strong>
            <p>
              {scheduleText(s)}
              {s.enabled ? (s.next_run_at ? ` · next ${until(s.next_run_at)}` : '') : ' · paused'}
              {s.created_by_name && ` · set by ${s.created_by_name}`}
            </p>
            {s.last_run && (
              <p>
                <a href={postURL(s.last_run)} className="schedule-last">
                  <span className={`badge ${s.last_run.status}`}>{statusLabel[s.last_run.status]}</span> last run {ago(s.last_run.created_at)}
                </a>
              </p>
            )}
            {notice?.id === s.id && <p className={notice.ok ? 'form-ok' : 'form-error'}>{notice.text}</p>}
          </div>
          {editor && (
            <div className="row-actions">
              <button
                className="ghost small-btn"
                onClick={() => act(s, 'run')}
                disabled={busy === s.id || blocked}
                title="Run it once now: when it runs next stays"
              >
                <PlayIcon size={13} /> Run now
              </button>
              <button className="ghost small-btn" onClick={() => act(s, s.enabled ? 'pause' : 'resume')} disabled={busy === s.id}>
                {s.enabled ? 'Pause' : 'Resume'}
              </button>
              <button className="ghost small-btn" onClick={() => onEdit(s)}>
                Edit
              </button>
            </div>
          )}
        </div>
      ))}
    </div>
  )
}

// ScheduleDialog adds a schedule to one of agents, picked in it (agentId
// first, if given; only that one if fixedAgent), or changes schedule: which
// agent, what it does, run one of its skills or a prompt, and when, which
// reads as a sentence.
function ScheduleDialog({
  agents,
  agentId,
  fixedAgent = false,
  schedule,
  onClose,
  onSaved,
}: {
  agents: Agent[]
  agentId?: string
  fixedAgent?: boolean
  schedule?: Schedule
  onClose: () => void
  onSaved: () => void
}) {
  const [agent, setAgent] = useState(agentId ?? agents[0]?.id ?? '')
  const [skills, setSkills] = useState<Skill[]>([])
  const [kind, setKind] = useState<'skill' | 'task'>(schedule ? (schedule.skill ? 'skill' : 'task') : 'skill')
  const [skill, setSkill] = useState(schedule?.skill ?? '')
  const [prompt, setPrompt] = useState(schedule?.prompt ?? '')
  const [freq, setFreq] = useState<Frequency>(() => (schedule ? fromCron(schedule.cron) : defaultFrequency))
  const [timezone, setTimezone] = useState(schedule?.timezone || browserTimezone())
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [deleting, setDeleting] = useState(false)
  const setF = (change: Partial<Frequency>) => setFreq((f) => ({ ...f, ...change }))
  const chosen = agents.find((a) => a.id === agent)
  const name = chosen?.name ?? 'the agent'

  useEffect(() => {
    if (!agent) return
    api.skills(agent).then(
      (l) => {
        setSkills(l)
        // A skill to start with; a task if the agent has none.
        if (l.length === 0) setKind('task')
        setSkill((s) => (l.some((x) => x.name === s) ? s : (l[0]?.name ?? '')))
      },
      () => setSkills([]),
    )
  }, [agent])

  const picked = kind === 'skill' ? skills.find((s) => s.name === skill) : undefined
  const needsPrompt = kind === 'task' || !!picked?.input
  const ok = !!agent && (kind === 'task' || !!picked) && (!needsPrompt || prompt.trim() !== '') && everyOk(freq) && toCron(freq) !== ''

  async function save(e: FormEvent) {
    e.preventDefault()
    if (!ok) return
    setBusy(true)
    setError('')
    const input: ScheduleInput = {
      skill: kind === 'skill' ? skill : '',
      prompt: needsPrompt ? prompt.trim() : '',
      cron: toCron(freq),
      timezone: freq.kind === 'every' ? '' : timezone.trim(),
      enabled: schedule?.enabled ?? true,
    }
    try {
      await (schedule ? api.updateSchedule(schedule.id, input) : api.createSchedule(agent, input))
      onSaved()
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }

  async function remove() {
    if (!schedule) return
    setBusy(true)
    try {
      await api.deleteSchedule(schedule.id)
      onSaved()
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }

  if (deleting && schedule) {
    return (
      <Dialog
        title="Delete this schedule?"
        onClose={() => setDeleting(false)}
        footer={
          <>
            <button className="ghost" onClick={() => setDeleting(false)}>
              Cancel
            </button>
            <button className="danger-btn" onClick={remove} disabled={busy}>
              Delete it
            </button>
          </>
        }
      >
        <p>{name} stops doing this on its own. The posts of its runs stay in its activities and on Home.</p>
        {error && <p className="form-error">{error}</p>}
      </Dialog>
    )
  }

  return (
    <Dialog title={schedule ? `${name}’s schedule` : 'New schedule'} onClose={onClose} wide>
      <form className="form" onSubmit={save}>
        {schedule || fixedAgent ? (
          <div className="field">
            <span>Agent</span>
            {chosen && (
              <span className="schedule-agent-fixed">
                <AgentFace agent={chosen} size={28} />
                <strong className="clamp-1">{chosen.name}</strong>
                {chosen.title && <span className="muted clamp-1">{chosen.title}</span>}
              </span>
            )}
          </div>
        ) : (
          <label className="field">
            <span>Agent</span>
            <span className="schedule-agent-pick">
              {chosen && <AgentFace agent={chosen} size={28} />}
              <select value={agent} onChange={(e) => setAgent(e.target.value)} data-autofocus>
                {agents.map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.name}
                    {a.title ? ` · ${a.title}` : ''}
                  </option>
                ))}
              </select>
            </span>
          </label>
        )}

        <div className="field">
          <span>What it does</span>
          <div className="segmented" role="group" aria-label="What it does">
            <button type="button" aria-pressed={kind === 'skill'} onClick={() => setKind('skill')} disabled={skills.length === 0}>
              <PlayIcon size={13} /> Run a skill
            </button>
            <button type="button" aria-pressed={kind === 'task'} onClick={() => setKind('task')}>
              Write a prompt
            </button>
          </div>
          {skills.length === 0 && <span className="field-help">{name} has no skills yet: write a prompt of what to do each time.</span>}
        </div>

        {kind === 'skill' && skills.length > 0 && (
          <label className="field">
            <span>Skill</span>
            <select value={skill} onChange={(e) => setSkill(e.target.value)}>
              {skills.map((s) => (
                <option key={s.name} value={s.name}>
                  {skillLabel(s.name)}
                </option>
              ))}
            </select>
            {picked?.description && <span className="field-help">{picked.description}</span>}
          </label>
        )}
        {kind === 'skill' && picked?.input && (
          <label className="field">
            <span>{picked.input.charAt(0).toUpperCase() + picked.input.slice(1)}</span>
            <input value={prompt} onChange={(e) => setPrompt(e.target.value)} required />
            <span className="field-help">What each run is for: the skill asks for it.</span>
          </label>
        )}
        {kind === 'task' && (
          <label className="field">
            <span>Prompt</span>
            <textarea
              value={prompt}
              onChange={(e) => setPrompt(e.target.value)}
              rows={4}
              placeholder="Check the support inbox, answer what you can, and list what needs a person."
              required
              data-autofocus={schedule || fixedAgent ? true : undefined}
            />
          </label>
        )}

        <div className="field">
          <span>When</span>
          <div className="schedule-when" role="group" aria-label="When it runs">
            <ClockIcon size={15} />
            <select value={freq.kind} onChange={(e) => setF({ kind: e.target.value as Frequency['kind'] })} aria-label="Repeat">
              <option value="every">every</option>
              <option value="daily">every day</option>
              <option value="weekdays">on weekdays</option>
              <option value="weekly">every week</option>
              <option value="monthly">every month</option>
              <option value="custom">on a cron schedule</option>
            </select>
            {freq.kind === 'every' && (
              <>
                <input
                  type="number"
                  className="schedule-every"
                  min={1}
                  max={maxEvery[freq.unit]}
                  step={1}
                  value={Number.isNaN(freq.every) ? '' : freq.every}
                  onChange={(e) => setF({ every: e.target.valueAsNumber })}
                  aria-label="Every how many"
                  aria-invalid={!everyOk(freq)}
                />
                <select value={freq.unit} onChange={(e) => setF({ unit: e.target.value as Frequency['unit'] })} aria-label="Minutes, hours or days">
                  <option value="minutes">minutes</option>
                  <option value="hours">hours</option>
                  <option value="days">days</option>
                </select>
              </>
            )}
            {freq.kind === 'weekly' && (
              <>
                <span className="muted">on</span>
                <select value={freq.weekday} onChange={(e) => setF({ weekday: Number(e.target.value) })} aria-label="On">
                  {weekdays.map((w, i) => (
                    <option key={w} value={i}>
                      {w}
                    </option>
                  ))}
                </select>
              </>
            )}
            {freq.kind === 'monthly' && (
              <>
                <span className="muted">on the</span>
                <select value={freq.day} onChange={(e) => setF({ day: Number(e.target.value) })} aria-label="On day">
                  {Array.from({ length: 28 }, (_, i) => i + 1).map((d) => (
                    <option key={d} value={d}>
                      {d}
                    </option>
                  ))}
                </select>
              </>
            )}
            {['daily', 'weekdays', 'weekly', 'monthly'].includes(freq.kind) && (
              <>
                <span className="muted">at</span>
                <input type="time" value={freq.time} onChange={(e) => setF({ time: e.target.value })} required aria-label="At" />
              </>
            )}
            {freq.kind === 'custom' && (
              <input
                value={freq.custom}
                onChange={(e) => setF({ custom: e.target.value })}
                className="mono schedule-cron"
                placeholder="*/30 9-18 * * 1-5"
                aria-label="Cron expression"
              />
            )}
            {freq.kind !== 'every' && (
              <>
                <span className="muted">in</span>
                <input
                  className="schedule-tz"
                  value={timezone}
                  onChange={(e) => setTimezone(e.target.value)}
                  list="schedule-timezones"
                  aria-label="Time zone"
                  required
                />
                <datalist id="schedule-timezones">
                  {timezones.map((tz) => (
                    <option key={tz} value={tz} />
                  ))}
                </datalist>
              </>
            )}
          </div>
          {!everyOk(freq) ? (
            <p className="form-error small">
              Write a whole number from 1 to {maxEvery[freq.unit]} {freq.unit}.
            </p>
          ) : (
            <span className="field-help">
              {freq.kind === 'custom'
                ? 'Five fields: minute, hour, day of the month, month, day of the week.'
                : freq.kind === 'every' && toCron(freq).startsWith('@every')
                  ? 'Counted from when it is saved, then from each run.'
                  : `${scheduleText({ cron: toCron(freq), timezone: freq.kind === 'every' ? '' : timezone })}.`}{' '}
              A time that comes while its last run still goes is skipped.
            </span>
          )}
        </div>

        {error && <p className="form-error">{error}</p>}
        <div className="form-actions">
          {schedule && (
            <button type="button" className="danger-link push-left" onClick={() => setDeleting(true)}>
              Delete schedule
            </button>
          )}
          <button type="button" className="ghost" onClick={onClose}>
            Cancel
          </button>
          <button className="primary" disabled={busy || !ok}>
            {schedule ? 'Save' : 'Add schedule'}
          </button>
        </div>
        {!schedule && <p className="muted small">Its runs start as you. Pause it, or change it, any time.</p>}
      </form>
    </Dialog>
  )
}
