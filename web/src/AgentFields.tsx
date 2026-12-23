import { useEffect, useState } from 'react'
import { api, windowOf, type Agent, type AgentInput, type Info, type Integrations, type Repository, type Template } from './api'
import { FaceButton, FacePicker, useFacePicker } from './FacePicker'
import { money, names } from './format'
import { AlertIcon, CheckIcon } from './icons'
import { IntegrationBadge, IntegrationLogo } from './IntegrationMarks'
import { Switch } from './ui'

// The parts of an agent people set, as fields: who it is, its
// instructions, what it thinks with, and what it may do. Making an agent
// shows them a step each; editing one shows them all.

/** A form's agent, and a way to change it. */
type Fields = { form: AgentInput; onChange: (f: AgentInput) => void }

// allowed reports whether agents may use tool on this computer.
export const allowed = (info: Info, tool: string) =>
  tool === 'run' ? info.access.commands : tool === 'web' ? info.access.web : tool === 'browser' ? info.access.browser && !info.browser_problem : true

// blankAgent is a new agent with nothing written yet.
export const blankAgent = (info: Info): AgentInput => ({
  name: '',
  title: '',
  avatar: '',
  color: '',
  runner: 'claude',
  provider: 'anthropic',
  model: 'sonnet',
  tools: info.default_tools.filter((t) => allowed(info, t)),
  repositories: [],
  integrations: [],
  instructions: '',
})

// fromTemplate is a new agent as template t has it, with every one of its
// skills, and the tools this computer allows of its.
export const fromTemplate = (info: Info, t: Template): AgentInput => ({
  name: t.name,
  title: t.title,
  avatar: '',
  color: '',
  runner: t.runner,
  provider: t.provider,
  model: t.model,
  tools: t.tools.filter((tool) => allowed(info, tool)),
  repositories: [],
  integrations: [],
  manager: t.manager ?? false,
  instructions: t.instructions,
  template: t.id,
  skills: t.skills.map((s) => s.name),
})

// IdentityFields are the agent's face and color, name and title. id is its
// ID, or the one it will get, which gives it a face until someone picks one
// (or newFace does, for a new agent); taken are the faces other agents wear.
export function IdentityFields({
  form,
  onChange,
  id,
  newFace = '',
  taken,
  autoFocus = false,
}: Fields & { id: string; newFace?: string; taken?: string[]; autoFocus?: boolean }) {
  const picker = useFacePicker()
  const looks = { id, avatar: form.avatar || newFace, color: form.color }
  return (
    <>
      <div className="identity">
        <FaceButton looks={looks} open={picker.open} onToggle={picker.toggle} />
        <div className="field-row">
          <label className="field">
            <span>Name</span>
            <input value={form.name} onChange={(e) => onChange({ ...form, name: e.target.value })} placeholder="Writer" required autoFocus={autoFocus} maxLength={100} />
            <span className="field-help">What people call it, in the office and on Home.</span>
          </label>
          <label className="field field-wide">
            <span>Title</span>
            <input value={form.title} onChange={(e) => onChange({ ...form, title: e.target.value })} placeholder="Writes blog posts" maxLength={100} />
            <span className="field-help">What it does, in a few words, under its name.</span>
          </label>
        </div>
      </div>
      {picker.open && <FacePicker looks={looks} taken={taken} onChange={(l) => onChange({ ...form, ...l })} onDone={picker.close} />}
    </>
  )
}

// InstructionsField is who the agent is and how it works.
export function InstructionsField({ form, onChange, autoFocus = false }: Fields & { autoFocus?: boolean }) {
  return (
    <label className="field">
      <span>Instructions</span>
      <textarea
        value={form.instructions}
        onChange={(e) => onChange({ ...form, instructions: e.target.value })}
        rows={12}
        autoFocus={autoFocus}
        placeholder="You write the way the company talks: short sentences, plain words, no hype. Check every fact before anything goes out."
      />
      <span className="field-help">
        Who it is and how it works, in Markdown. It reads these before every task, after the company’s rules, and with the
        company memory.
      </span>
    </label>
  )
}

/** The model aliases Claude Code knows, with what each is good at; '' leaves it to Claude Code. */
const claudeModels = [
  { value: '', label: 'Default' },
  { value: 'sonnet', label: 'Sonnet · balanced' },
  { value: 'opus', label: 'Opus · strongest' },
  { value: 'haiku', label: 'Haiku · fastest' },
]

/** The value of the model list's last choice, which asks for a model by its name. */
const ANOTHER = '\u0000another'

// ThinksWith is what the agent thinks with: the runner that does the work,
// the AI provider, and the model, picked from those the runner knows and
// those the provider lists with the company's key. A model that isn't
// listed can be named under "Another model…". Under them, whether the
// runner has something to think with for the provider.
export function ThinksWith({ info, form, onChange }: Fields & { info: Info }) {
  const runner = info.runners.find((r) => r.id === form.runner)
  const providers = info.providers.filter((p) => runner?.providers.includes(p.id))
  const provider = info.providers.find((p) => p.id === form.provider)
  // The provider's models, as it lists them, and why there are none if it couldn't.
  const [listed, setListed] = useState<{ models: string[]; error: string }>({ models: [], error: '' })
  // Naming a model that isn't listed.
  const [naming, setNaming] = useState(false)

  useEffect(() => {
    setListed({ models: [], error: '' })
    if (!provider?.ready) return
    let gone = false
    api.models(form.provider).then(
      (r) => !gone && setListed(r),
      () => {},
    )
    return () => {
      gone = true
    }
  }, [form.provider, provider?.ready])

  const known = form.runner === 'claude' ? claudeModels : []
  const more = listed.models.filter((m) => !known.some((k) => k.value === m))
  const unlisted = form.model !== '' && !known.some((k) => k.value === form.model) && !more.includes(form.model)

  // A new runner comes with its first provider that is ready, and its model.
  function setRunner(id: string) {
    const r = info.runners.find((r) => r.id === id)
    const ok = info.providers.filter((p) => r?.providers.includes(p.id))
    const p = ok.find((p) => r?.ready[p.id]) ?? ok[0]
    setNaming(false)
    onChange({ ...form, runner: id, provider: p?.id ?? '', model: id === 'claude' ? 'sonnet' : '' })
  }
  function setProvider(id: string) {
    setNaming(false)
    onChange({ ...form, provider: id, model: form.runner === 'claude' ? form.model : '' })
  }
  function setModel(value: string) {
    if (value === ANOTHER) {
      setNaming(true)
      onChange({ ...form, model: '' })
      return
    }
    setNaming(false)
    onChange({ ...form, model: value })
  }

  return (
    <>
      <div className="field-row thinks-with">
        <label className="field">
          <span>Runner</span>
          <select value={form.runner} onChange={(e) => setRunner(e.target.value)}>
            {info.runners.filter((r) => (r.path && r.enabled) || r.id === form.runner).map((r) => (
              <option key={r.id} value={r.id}>
                {r.name}
                {!r.path ? ' (not installed)' : !r.enabled ? ' (turned off)' : ''}
              </option>
            ))}
          </select>
        </label>
        <label className="field">
          <span>AI provider</span>
          <select value={form.provider} onChange={(e) => setProvider(e.target.value)}>
            {providers.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </select>
        </label>
        <label className="field">
          <span>Model</span>
          <select value={naming ? ANOTHER : form.model} onChange={(e) => setModel(e.target.value)} required={form.runner !== 'claude'}>
            {form.runner !== 'claude' && form.model === '' && !naming && (
              <option value="" disabled>
                {more.length ? 'Pick a model' : 'No models listed'}
              </option>
            )}
            {known.map((m) => (
              <option key={m.value} value={m.value}>
                {m.label}
              </option>
            ))}
            {more.length > 0 &&
              (known.length > 0 ? (
                <optgroup label={`${provider?.name ?? 'The provider'} lists`}>
                  {more.map((m) => (
                    <option key={m} value={m}>
                      {m}
                    </option>
                  ))}
                </optgroup>
              ) : (
                more.map((m) => (
                  <option key={m} value={m}>
                    {m}
                  </option>
                ))
              ))}
            {unlisted && !naming && <option value={form.model}>{form.model}</option>}
            <option value={ANOTHER}>Another model…</option>
          </select>
        </label>
      </div>
      {naming && (
        <label className="field">
          <span>The model’s name</span>
          <input value={form.model} onChange={(e) => onChange({ ...form, model: e.target.value.trim() })} placeholder="as the provider names it" autoFocus required />
          <span className="field-help">As {provider?.name ?? 'the provider'} names it{form.runner === 'opencode' ? ', from opencode’s catalog' : ''}.</span>
        </label>
      )}
      <ReadyLine info={info} form={form} error={listed.error} />
      <p className="field-help">
        The runner is the agent tool that does the work. Claude Code runs Anthropic’s models; opencode runs models from OpenAI,
        Google, Ollama and Anthropic.
      </p>
      <label className="field">
        <span>Context window</span>
        <input
          type="number"
          min={2000}
          max={10_000_000}
          step={1000}
          value={form.context_window || ''}
          onChange={(e) => onChange({ ...form, context_window: e.target.value === '' ? 0 : Math.max(0, Math.round(Number(e.target.value))) })}
          placeholder={`${windowOf({ ...form, context_window: 0 }).toLocaleString()}, as Swarble supposes`}
        />
        <span className="field-help">
          How many tokens the model takes at once. Swarble tells the agent less of the memory on a model with a small window, such as a
          local one: write its window if you know it.
        </span>
      </label>
    </>
  )
}

/** Whether the runner has something to think with for the provider: the company's key, its own sign-in, a local provider that answers, or nothing yet. */
function ReadyLine({ info, form, error }: { info: Info; form: AgentInput; error: string }) {
  const runner = info.runners.find((r) => r.id === form.runner)
  const provider = info.providers.find((p) => p.id === form.provider)
  if (!runner || !provider) return null
  const readyBy = runner.ready[provider.id] ?? ''
  let ok = true
  let text: string
  if (!runner.path) {
    ok = false
    text = `${runner.name} isn’t installed on this computer, so the agent can’t work until it is.`
  } else if (!runner.enabled) {
    ok = false
    text = `${runner.name} is turned off on this computer, so the agent can’t work until an admin turns it on in Settings → AI.`
  } else if (readyBy === 'key') {
    text = `${runner.name} thinks with the company’s ${provider.name} key.`
  } else if (readyBy === 'sign-in') {
    text = `${runner.name} thinks with its own sign-in on this computer${runner.account ? `: ${runner.account}` : ''}.`
  } else if (readyBy === 'local') {
    text = `${provider.name} answers on this computer.`
  } else {
    ok = false
    text = `${runner.name} has nothing to think with for ${provider.name} yet: an admin adds a key, or signs ${runner.name} in, in Settings → AI.`
  }
  return (
    <p className={`ready-line${ok ? ' is-ok' : ' is-warn'}`}>
      {ok ? <CheckIcon size={15} /> : <AlertIcon size={15} />}
      <span>
        {text}
        {error && ` Swarble couldn’t list ${provider.name}’s models: ${error}`}
      </span>
    </p>
  )
}

// AccessFields are what the agent may do on this computer, of what agents
// may, and the code repositories it works on.
export function AccessFields({ info, form, onChange }: Fields & { info: Info }) {
  const [repos, setRepos] = useState<Repository[] | null>(null)
  useEffect(() => {
    api.repositories().then(setRepos, () => setRepos([]))
  }, [])

  // toggle lets the agent do tool, or not, keeping the order Swarble lists them in.
  function toggle(tool: string) {
    const on = form.tools.includes(tool)
    onChange({ ...form, tools: info.tools.map((t) => t.name).filter((t) => (t === tool ? !on : form.tools.includes(t))) })
  }
  function toggleRepo(name: string) {
    const on = form.repositories.includes(name)
    onChange({ ...form, repositories: on ? form.repositories.filter((r) => r !== name) : [...form.repositories, name] })
  }

  return (
    <>
      <fieldset className="field">
        <legend>What it may do</legend>
        <div className="checks">
          {info.tools.map((t) => {
            const ok = allowed(info, t.name)
            return (
              <label key={t.name} className={`check${ok ? '' : ' check-off'}`} title={ok ? undefined : 'Not allowed on this computer'}>
                <input type="checkbox" checked={ok && form.tools.includes(t.name)} disabled={!ok} onChange={() => toggle(t.name)} />
                {t.description}
              </label>
            )
          })}
        </div>
        <span className="field-help">
          It does these without asking anyone, since nobody is there to answer while it works, within what agents may do on
          this computer: {info.access.files === 'anywhere' ? 'files anywhere on it' : 'files in its own workspace and the company’s files'}
          {info.access.commands ? (info.access.only.length ? `, commands of ${info.access.only.join(', ')} only` : ', commands') : ''}
          {info.access.web ? (info.access.sites.length ? `, the web on ${info.access.sites.join(', ')} only` : ', the web') : ''}
          {info.access.browser ? ', a browser' : ''}. An admin changes that in Settings → Computer access. The tools of the MCP
          servers in its folder’s <code>mcp.json</code> come on top.
        </span>
      </fieldset>

      <fieldset className="field">
        <legend>Code repositories it works on</legend>
        {repos?.length === 0 ? (
          <span className="field-help">None yet. An admin adds the company’s repositories in Settings → Code repositories.</span>
        ) : (
          <>
            <div className="checks">
              {repos?.map((r) => (
                <label key={r.name} className="check" title={r.url}>
                  <input type="checkbox" checked={form.repositories.includes(r.name)} onChange={() => toggleRepo(r.name)} />
                  {r.name}
                </label>
              ))}
            </div>
            <span className="field-help">
              It gets a copy of each in its workspace, in <code>code/</code>, brought up to date before each task while it has no
              work of its own in it.
            </span>
          </>
        )}
      </fieldset>
    </>
  )
}

// IntegrationsField is the company's integrations the agent uses: it gets
// tools for each, which sign in for it.
export function IntegrationsField({ form, onChange }: Fields) {
  const [data, setData] = useState<Integrations | null>(null)
  const [error, setError] = useState('')
  useEffect(() => {
    api.integrations().then(setData, (e: Error) => setError(e.message))
  }, [])

  function toggle(id: string) {
    const on = form.integrations.includes(id)
    onChange({ ...form, integrations: on ? form.integrations.filter((x) => x !== id) : [...form.integrations, id] })
  }

  const list = data?.integrations ?? []
  return (
    <fieldset className="field">
      <legend>Integrations it uses</legend>
      {error && <span className="form-error">{error}</span>}
      {data && list.length === 0 ? (
        <span className="field-help">
          None yet. An admin connects the company’s services, like Jira, GitHub, a calendar, a mailbox, Slack or Telegram, in{' '}
          <a href="#/settings/integrations">Settings → Integrations</a>.
        </span>
      ) : (
        <>
          <div className="checks integration-checks">
            {list.map((i) => {
              const kind = data?.types.find((k) => k.type === i.type)?.name ?? i.type
              return (
                <label key={i.id} className="check" title={i.problem || undefined}>
                  <input type="checkbox" checked={form.integrations.includes(i.id)} onChange={() => toggle(i.id)} />
                  <IntegrationLogo type={i.type} name={kind} />
                  <span>
                    <span className="integration-check-name">
                      {i.name}
                      {(!i.configured || i.problem) && <IntegrationBadge integration={i} />}
                    </span>
                    <small className="clamp-1">
                      {kind}
                      {i.summary && i.summary !== i.name && ` · ${i.summary}`}
                    </small>
                  </span>
                </label>
              )
            })}
          </div>
          <span className="field-help">
            It gets tools for each, which sign in for it: it never sees their tokens or passwords. The company’s integrations are in{' '}
            <a href="#/settings/integrations">Settings → Integrations</a>.
          </span>
        </>
      )}
    </fieldset>
  )
}

/** What a form's agent thinks with, in words: "Claude Code · Anthropic · Sonnet". */
export function thinksWithText(info: Info, form: AgentInput) {
  const runner = info.runners.find((r) => r.id === form.runner)?.name ?? form.runner
  const provider = info.providers.find((p) => p.id === form.provider)?.name ?? form.provider
  const model = claudeModels.find((m) => form.runner === 'claude' && m.value === form.model)?.label.split(' · ')[0] ?? form.model
  return [runner, provider, model || 'default model'].join(' · ')
}

/**
 * TeamFields set whether the agent of id is a manager, and whom it reports
 * to: a manager among others, never one that reports to it, however far
 * down. A manager is told its team: those that report to it.
 */
export function TeamFields({ form, onChange, id, others }: Fields & { id: string; others: Agent[] }) {
  const byId = new Map(others.map((a) => [a.id, a]))
  // Whether a reports to the agent being edited, however far down.
  const under = (a: Agent) => {
    for (let up = a.reports_to, n = 0; up && n <= others.length; up = byId.get(up)?.reports_to, n++) if (up === id) return true
    return false
  }
  const managers = others.filter((a) => a.id !== id && a.manager && !under(a))
  const team = others.filter((a) => a.id !== id && a.reports_to === id)
  const own = form.reports_to ? byId.get(form.reports_to) : undefined
  return (
    <>
      <div className="field">
        <Switch checked={!!form.manager} onChange={(on) => onChange({ ...form, manager: on })} label="It is a manager" />
        <span className="field-help">
          A manager runs the work of its team, those who report to it: it gives each step to whoever on the team does it, and decides what
          comes next when the work comes back. Say in its instructions how work goes through the team.
          {form.manager && (team.length > 0 ? ` Its team: ${names(team.map((a) => a.id), others)}.` : ' Nobody reports to it yet: pick it on their pages.')}
          {!form.manager && team.length > 0 && ` ${names(team.map((a) => a.id), others)} will report to ${own ? own.name : 'nobody'} instead.`}
        </span>
      </div>
      <label className="field">
        <span>Reports to</span>
        <select value={form.reports_to ?? ''} onChange={(e) => onChange({ ...form, reports_to: e.target.value })}>
          <option value="">Nobody</option>
          {managers.map((m) => (
            <option key={m.id} value={m.id}>
              {m.name}
              {m.title ? ` · ${m.title}` : ''}
            </option>
          ))}
        </select>
        <span className="field-help">
          {managers.length === 0
            ? 'No other agent is a manager yet.'
            : 'Its manager: what the manager gives it goes back to the manager once it is done. Any agent can still give it work, or ask it something.'}
        </span>
      </label>
    </>
  )
}

/**
 * BudgetField sets the most the agent's runs may cost in a month. Only an
 * admin changes it; spent is what its runs cost this month.
 */
export function BudgetField({ form, onChange, isAdmin, spent }: Fields & { isAdmin: boolean; spent: number }) {
  const budget = form.budget ?? 0
  return (
    <label className="field">
      <span>Monthly budget, in US dollars</span>
      <input
        type="number"
        min="0"
        step="any"
        inputMode="decimal"
        placeholder="No limit"
        value={budget || ''}
        disabled={!isAdmin}
        onChange={(e) => onChange({ ...form, budget: Math.max(0, Number(e.target.value) || 0) })}
      />
      <span className="field-help">
        Spent this month: {money(spent)}
        {budget > 0 && ` of ${money(budget)}`}. Once its runs cost this much in a calendar month, it starts no run until the next month or until
        the budget is raised, and a Claude Code run stops when it gets there. The company’s budget for all agents is in Settings → Company.
        {!isAdmin && ' Only an admin can change it.'}
      </span>
    </label>
  )
}

// ModulesField is the modules whose tools the agent gets: of those that are
// on. One it was given that is off since stays given, and shows again once
// it is on.
export function ModulesField({ info, form, onChange }: Fields & { info: Info }) {
  const chosen = form.modules ?? []
  const on = info.modules.filter((m) => m.on)
  function toggle(id: string) {
    onChange({ ...form, modules: chosen.includes(id) ? chosen.filter((x) => x !== id) : [...chosen, id] })
  }
  return (
    <fieldset className="field">
      <legend>Modules whose tools it gets</legend>
      {on.length === 0 ? (
        <span className="field-help">
          None is on. An admin turns modules on, like Projects, in <a href="#/settings/modules">Settings → Modules</a>.
        </span>
      ) : (
        <>
          <div className="checks">
            {on.map((m) => (
              <label key={m.id} className="check">
                <input type="checkbox" checked={chosen.includes(m.id)} onChange={() => toggle(m.id)} />
                <span>
                  {m.name}
                  <small>{m.description}</small>
                </span>
              </label>
            ))}
          </div>
          <span className="field-help">
            It gets the module’s tools, and is told of them before each task. Agents without them keep a smaller context; a module may
            still give them its tools for its own work, such as a task someone asked them to do.
          </span>
        </>
      )}
    </fieldset>
  )
}
