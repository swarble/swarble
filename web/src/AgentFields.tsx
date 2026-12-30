import { useEffect, useRef, useState } from 'react'
import { api, windowOf, type Agent, type AgentInput, type Info, type Integrations, type Repository, type RunnerInfo, type Template } from './api'
import { FaceButton, FacePicker, useFacePicker } from './FacePicker'
import { money, names } from './format'
import { locale, t } from './i18n'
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

// thinksBy says how runner r has something to think with: by the
// company's key or its own sign-in (2), by a provider that answers on this
// computer (1), or not at all (0).
const thinksBy = (r: RunnerInfo, provider: string) => (r.ready[provider] === 'key' || r.ready[provider] === 'sign-in' ? 2 : r.ready[provider] ? 1 : 0)

// startOn is what an agent on runner id thinks with at first: the provider
// it has a key or a sign-in for, else one that answers on this computer,
// else its first; and Claude Code's Sonnet, or the runner's own choice.
function startOn(info: Info, id: string) {
  const r = info.runners.find((r) => r.id === id)
  const ok = info.providers.filter((p) => r?.providers.includes(p.id))
  const p = r ? [...ok].sort((a, b) => thinksBy(r, b.id) - thinksBy(r, a.id))[0] : ok[0]
  return { runner: id, provider: p?.id ?? '', model: id === 'claude' ? 'sonnet' : '' }
}

// firstRunner is the runner a new agent starts on: the first, in Swarble's
// order, that is installed, turned on and has something to think with, as
// startOn would pick it; else the first installed and on; else the first,
// whose warning says how to install it.
function firstRunner(info: Info) {
  const usable = info.runners.filter((r) => r.path && r.enabled)
  const best = (r: RunnerInfo) => Math.max(0, ...r.providers.map((p) => thinksBy(r, p)))
  const ranked = [...usable].sort((a, b) => best(b) - best(a))
  return (ranked[0] ?? info.runners[0])?.id ?? 'claude'
}

// blankAgent is a new agent with nothing written yet, on the runner
// firstRunner picks.
export const blankAgent = (info: Info): AgentInput => ({
  name: '',
  title: '',
  avatar: '',
  color: '',
  ...startOn(info, firstRunner(info)),
  tools: info.default_tools.filter((t) => allowed(info, t)),
  repositories: [],
  integrations: [],
  instructions: '',
})

// toolLabel says what tool lets an agent do, as its checkbox says it, in
// the UI's language; toolInSentence, as a list in a sentence says it. A
// tool the UI has no words for is said as the server describes it.
type ToolInfo = { name: string; description: string }
export const toolLabel = (tool: ToolInfo) => (t.agentFields.tools as Record<string, string>)[tool.name] ?? tool.description
export const toolInSentence = (tool: ToolInfo) =>
  (t.agentFields.toolsInSentence as Record<string, string>)[tool.name] ?? tool.description.toLocaleLowerCase(locale())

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
// autoFocus 'select' starts with the name selected, so that typing replaces it.
export function IdentityFields({
  form,
  onChange,
  id,
  newFace = '',
  taken,
  autoFocus = false,
}: Fields & { id: string; newFace?: string; taken?: string[]; autoFocus?: boolean | 'select' }) {
  const picker = useFacePicker()
  const nameInput = useRef<HTMLInputElement>(null)
  useEffect(() => {
    if (autoFocus === 'select') nameInput.current?.select()
  }, [autoFocus])
  const looks = { id, avatar: form.avatar || newFace, color: form.color }
  return (
    <>
      <div className="identity">
        <FaceButton looks={looks} open={picker.open} onToggle={picker.toggle} />
        <div className="field-row">
          <label className="field">
            <span>{t.common.name}</span>
            <input ref={nameInput} value={form.name} onChange={(e) => onChange({ ...form, name: e.target.value })} placeholder={t.agentFields.namePlaceholder} required autoFocus={!!autoFocus} maxLength={100} />
            <span className="field-help">{t.agentFields.nameHelp}</span>
          </label>
          <label className="field field-wide">
            <span>{t.agentFields.title}</span>
            <input value={form.title} onChange={(e) => onChange({ ...form, title: e.target.value })} placeholder={t.agentFields.titlePlaceholder} maxLength={100} />
            <span className="field-help">{t.agentFields.titleHelp}</span>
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
      <span>{t.agentFields.instructions}</span>
      <textarea
        value={form.instructions}
        onChange={(e) => onChange({ ...form, instructions: e.target.value })}
        rows={12}
        autoFocus={autoFocus}
        placeholder={t.agentFields.instructionsPlaceholder}
      />
      <span className="field-help">{t.agentFields.instructionsHelp}</span>
    </label>
  )
}

/** The model aliases Claude Code knows, with what each is good at; '' leaves it to Claude Code. */
const claudeModels = () => [
  { value: '', label: t.agentFields.claudeModels.default },
  { value: 'sonnet', label: t.agentFields.claudeModels.sonnet },
  { value: 'opus', label: t.agentFields.claudeModels.opus },
  { value: 'haiku', label: t.agentFields.claudeModels.haiku },
]

/**
 * modelNeeded reports whether the agent's runner needs a model named for its
 * provider: opencode always, and any runner of a local provider. Claude Code
 * and Codex pick their provider's default themselves.
 */
export function modelNeeded(info: Info, form: { runner: string; provider: string }) {
  return form.runner === 'opencode' || !!info.providers.find((p) => p.id === form.provider)?.local
}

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

  // Claude Code knows its models by their aliases; Codex picks OpenAI's
  // default itself.
  const needsModel = modelNeeded(info, form)
  const known = form.runner === 'claude' ? claudeModels() : needsModel ? [] : [{ value: '', label: t.agentFields.runnersDefault }]
  const more = listed.models.filter((m) => !known.some((k) => k.value === m))
  const unlisted = form.model !== '' && !known.some((k) => k.value === form.model) && !more.includes(form.model)

  // A new runner comes with the provider it is readiest for, and its model.
  function setRunner(id: string) {
    setNaming(false)
    onChange({ ...form, ...startOn(info, id) })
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
          <span>{t.agentFields.runner}</span>
          <select value={form.runner} onChange={(e) => setRunner(e.target.value)}>
            {info.runners.filter((r) => (r.path && r.enabled) || r.id === form.runner).map((r) => (
              <option key={r.id} value={r.id}>
                {!r.path ? t.agentFields.runnerNotInstalled(r.name) : !r.enabled ? t.agentFields.runnerOff(r.name) : r.name}
              </option>
            ))}
          </select>
        </label>
        <label className="field">
          <span>{t.agentFields.provider}</span>
          <select value={form.provider} onChange={(e) => setProvider(e.target.value)}>
            {providers.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </select>
        </label>
        <label className="field">
          <span>{t.agentFields.model}</span>
          <select value={naming ? ANOTHER : form.model} onChange={(e) => setModel(e.target.value)} required={needsModel}>
            {needsModel && form.model === '' && !naming && (
              <option value="" disabled>
                {more.length ? t.agentFields.pickModel : t.agentFields.noModels}
              </option>
            )}
            {known.map((m) => (
              <option key={m.value} value={m.value}>
                {m.label}
              </option>
            ))}
            {more.length > 0 &&
              (known.length > 0 ? (
                <optgroup label={provider ? t.agentFields.providerLists(provider.name) : t.agentFields.theProviderLists}>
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
            <option value={ANOTHER}>{t.agentFields.anotherModel}</option>
          </select>
        </label>
      </div>
      {naming && (
        <label className="field">
          <span>{t.agentFields.modelName}</span>
          <input value={form.model} onChange={(e) => onChange({ ...form, model: e.target.value.trim() })} placeholder={t.agentFields.modelNamePlaceholder} autoFocus required />
          <span className="field-help">{t.agentFields.modelNameHelp(provider?.name ?? t.agentFields.theProvider, form.runner === 'opencode')}</span>
        </label>
      )}
      <ReadyLine info={info} form={form} error={listed.error} />
      <p className="field-help">{t.agentFields.runnerAbout}</p>
      <label className="field">
        <span>{t.agentFields.contextWindow}</span>
        <input
          type="number"
          min={2000}
          max={10_000_000}
          step={1000}
          value={form.context_window || ''}
          onChange={(e) => onChange({ ...form, context_window: e.target.value === '' ? 0 : Math.max(0, Math.round(Number(e.target.value))) })}
          placeholder={t.agentFields.contextWindowPlaceholder(windowOf({ ...form, context_window: 0 }).toLocaleString(locale()))}
        />
        <span className="field-help">{t.agentFields.contextWindowHelp}</span>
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
    text = t.agentFields.notInstalled(runner.name, info.runners.some((r) => r.id !== runner.id && r.path && r.enabled))
  } else if (!runner.enabled) {
    ok = false
    text = t.agentFields.turnedOff(runner.name)
  } else if (readyBy === 'key') {
    text = t.agentFields.readyByKey(runner.name, provider.name)
  } else if (readyBy === 'sign-in') {
    text = t.agentFields.readyBySignIn(runner.name, runner.account)
  } else if (readyBy === 'local') {
    text = t.agentFields.readyLocal(provider.name)
  } else {
    ok = false
    text = t.agentFields.notReady(runner.name, provider.name)
  }
  return (
    <p className={`ready-line${ok ? ' is-ok' : ' is-warn'}`}>
      {ok ? <CheckIcon size={15} /> : <AlertIcon size={15} />}
      <span>
        {text}
        {error && ` ${t.agentFields.cantListModels(provider.name, error)}`}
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
        <legend>{t.agentFields.mayDo}</legend>
        <div className="checks">
          {info.tools.map((tool) => {
            const ok = allowed(info, tool.name)
            return (
              <label key={tool.name} className={`check${ok ? '' : ' check-off'}`} title={ok ? undefined : t.agentFields.notAllowed}>
                <input type="checkbox" checked={ok && form.tools.includes(tool.name)} disabled={!ok} onChange={() => toggle(tool.name)} />
                {toolLabel(tool)}
              </label>
            )
          })}
        </div>
        <span className="field-help">
          {t.agentFields.mayDoHelp(
            [
              info.access.files === 'anywhere' ? t.agentFields.filesAnywhere : t.agentFields.filesOwn,
              ...(info.access.commands ? [info.access.only.length ? t.agentFields.commandsOnly(info.access.only) : t.agentFields.commands] : []),
              ...(info.access.web ? [info.access.sites.length ? t.agentFields.webOnly(info.access.sites) : t.agentFields.web] : []),
              ...(info.access.browser ? [t.agentFields.browser] : []),
            ],
            <code>mcp.json</code>, // i18n-ignore
          )}
        </span>
      </fieldset>

      <fieldset className="field">
        <legend>{t.agentFields.repositories}</legend>
        {repos?.length === 0 ? (
          <span className="field-help">{t.agentFields.noRepositories}</span>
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
            <span className="field-help">{t.agentFields.repositoriesHelp(<code>code/</code>) /* i18n-ignore */}</span>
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
      <legend>{t.agentFields.integrations}</legend>
      {error && <span className="form-error">{error}</span>}
      {data && list.length === 0 ? (
        <span className="field-help">
          {t.agentFields.noIntegrations(<a href="#/settings/integrations">{t.agentFields.integrationsLink}</a>)}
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
            {t.agentFields.integrationsHelp(<a href="#/settings/integrations">{t.agentFields.integrationsLink}</a>)}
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
  const model = claudeModels().find((m) => form.runner === 'claude' && m.value === form.model)?.label.split(' · ')[0] ?? form.model
  return [runner, provider, model || t.agentFields.defaultModel].join(' · ')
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
  const teamNames = names(team.map((a) => a.id), others)
  return (
    <>
      <div className="field">
        <Switch checked={!!form.manager} onChange={(on) => onChange({ ...form, manager: on })} label={t.agentFields.isManager} />
        <span className="field-help">
          {t.agentFields.managerHelp}
          {form.manager && ` ${team.length > 0 ? t.agentFields.itsTeam(teamNames) : t.agentFields.nobodyReports}`}
          {!form.manager && team.length > 0 && ` ${own ? t.agentFields.willReportTo(teamNames, own.name) : t.agentFields.willReportToNobody(teamNames)}`}
        </span>
      </div>
      <label className="field">
        <span>{t.agentFields.reportsTo}</span>
        <select value={form.reports_to ?? ''} onChange={(e) => onChange({ ...form, reports_to: e.target.value })}>
          <option value="">{t.agentFields.nobody}</option>
          {managers.map((m) => (
            <option key={m.id} value={m.id}>
              {m.name}
              {m.title ? ` · ${m.title}` : ''}
            </option>
          ))}
        </select>
        <span className="field-help">{managers.length === 0 ? t.agentFields.noManagers : t.agentFields.managerAbout}</span>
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
      <span>{t.agentFields.budget}</span>
      <input
        type="number"
        min="0"
        step="any"
        inputMode="decimal"
        placeholder={t.agentFields.noLimit}
        value={budget || ''}
        disabled={!isAdmin}
        onChange={(e) => onChange({ ...form, budget: Math.max(0, Number(e.target.value) || 0) })}
      />
      <span className="field-help">
        {budget > 0 ? t.agentFields.spentOf(money(spent), money(budget)) : t.agentFields.spent(money(spent))} {t.agentFields.budgetHelp}
        {form.runner === 'codex' && ` ${t.agentFields.budgetCodex}`}
        {!isAdmin && ` ${t.agentFields.onlyAdmin}`}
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
      <legend>{t.agentFields.modules}</legend>
      {on.length === 0 ? (
        <span className="field-help">{t.agentFields.noModules(<a href="#/settings/modules">{t.agentFields.modulesLink}</a>)}</span>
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
          <span className="field-help">{t.agentFields.modulesHelp}</span>
        </>
      )}
    </fieldset>
  )
}
