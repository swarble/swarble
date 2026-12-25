import type { Agent, Handoff, Run } from './api'
import { AgentFace, PersonFace } from './avatars'
import { clip, names } from './format'
import { t } from './i18n'
import { agentIn } from './PostCard'

// WorkPath is the way the work of a post went, once agents passed it
// between them: who asked the agent that started it, and under it what each
// agent passed a colleague (a part of the task, the whole task, or a
// question), under what the agent was on when it passed it, with how each
// stands now. A click on one shows the colleague's comment (onShow, with
// its first run's ID).

type Step = { h: Handoff; under: Step[] }

/** How a part of the work stands, in a few words, and the tone of its chip. */
type State = { tone: 'working' | 'queued' | 'asking' | 'waiting' | 'done' | 'failed' | 'stopped'; label: string }

export function WorkPath({ root, agents, onShow }: { root: Run; agents: Agent[]; onShow: (runId: number) => void }) {
  const given = root.handoffs ?? []
  if (given.length === 0) return null
  const runs = [root, ...(root.replies ?? [])]

  // Each part under the part its giver was on when it gave it; those the
  // agent that started the post gave, at the top.
  const steps = new Map<number, Step>()
  const top: Step[] = []
  for (const h of given) {
    const step: Step = { h, under: [] }
    steps.set(h.id, step)
    const on = [...given].reverse().find((p) => p.id < h.id && p.to_agent === h.from_agent && (p.finished_at === 0 || p.finished_at >= h.created_at))
    ;(on ? steps.get(on.id)!.under : top).push(step)
  }

  const first = agentIn(agents, root.agent_id)
  const mine = runs.filter((r) => r.agent_id === root.agent_id)
  const firstState = stateOf(mine, given, root.agent_id, 0, agents)

  const draw = (list: Step[]) => (
    <ol className="work-under">
      {list.map(({ h, under }) => {
        const to = agentIn(agents, h.to_agent)
        const st: State =
          h.status === 'open'
            ? stateOf(
                runs.filter((r) => r.agent_id === h.to_agent && r.id >= h.to_run),
                given,
                h.to_agent,
                h.id,
                agents,
              )
            : endedState(h, runs, given, agents)
        return (
          <li key={h.id}>
            <button type="button" className="work-row" onClick={() => onShow(h.to_run)} title={t.workPath.showWhat(to.name)}>
              <span className="work-arrow" aria-hidden="true">
                ↳
              </span>
              <AgentFace agent={to} size={22} />
              <strong>{to.name}</strong>
              {h.kind !== 'part' && <span className="work-kind">{h.kind === 'question' ? t.workPath.wasAsked : t.workPath.tookOver}</span>}
              <span className="work-task muted clamp-1">{t.workPath.quoted(clip(h.task, 120))}</span>
              <span className={`work-state tone-${st.tone}`}>{st.label}</span>
            </button>
            {under.length > 0 && draw(under)}
          </li>
        )
      })}
    </ol>
  )

  return (
    <section className="work-path" aria-label={t.workPath.title}>
      <h3 className="work-title">{t.workPath.title}</h3>
      <div className="work-row work-first">
        <PersonFace name={root.user_name || '?'} id={root.user_id} size={22} />
        <span>{root.user_name || t.common.someone}</span>
        <span className="work-arrow" aria-hidden="true">
          →
        </span>
        <AgentFace agent={first} size={22} />
        <strong>{first.name}</strong>
        <span className={`work-state tone-${firstState.tone}`}>{firstState.label}</span>
      </div>
      {draw(top)}
    </section>
  )
}

/**
 * How work stands while it isn't over, from runs, those of its agent on it,
 * oldest first: working, waiting to start, asking the people, or waiting
 * for the colleagues it gave work in turn, after work id (0 for all).
 */
function stateOf(runs: Run[], given: Handoff[], agent: string, id: number, agents: Agent[]): State {
  const last = runs.at(-1)
  if (runs.some((r) => r.status === 'running')) return { tone: 'working', label: t.workPath.working }
  if (runs.some((r) => r.status === 'queued')) return { tone: 'queued', label: t.workPath.waitingToStart }
  if (last?.asking) return { tone: 'asking', label: t.workPath.asksPeople }
  const mine = given.filter((o) => o.from_agent === agent && o.id > id)
  const waits = mine.filter((o) => o.status === 'open' || o.status === 'done')
  const to = (list: Handoff[]) => names([...new Set(list.map((o) => o.to_agent))], agents)
  if (waits.some((o) => o.kind === 'hand_over')) return { tone: 'waiting', label: t.workPath.handedTo(to(waits)) }
  if (waits.length > 0) return { tone: 'waiting', label: t.workPath.waitsFor(to(waits)) }
  // It handed the task over in its last run: what came of it is the answer.
  const over = mine.filter((o) => o.kind === 'hand_over' && o.status === 'back' && o.from_run === last?.id)
  if (over.length > 0) return { tone: 'done', label: t.workPath.handedTo(to(over)) }
  // Someone stopped the work it gave, after its last run: it was stopped with it.
  if (mine.some((o) => o.status === 'stopped' && o.finished_at >= (last?.finished_at ?? 0))) return { tone: 'stopped', label: t.workPath.stopped }
  if (last?.status === 'failed') return { tone: 'failed', label: t.workPath.couldntFinish }
  if (last?.status === 'stopped') return { tone: 'stopped', label: t.workPath.stopped }
  return { tone: 'done', label: t.workPath.done }
}

/**
 * How work that is done, or was stopped, ended: by how the colleague's last
 * run on it did. A question is answered; work the colleague handed over in
 * turn ended with whoever took it.
 */
function endedState(h: Handoff, runs: Run[], given: Handoff[], agents: Agent[]): State {
  if (h.status === 'stopped') return { tone: 'stopped', label: t.workPath.stopped }
  const last = runs.filter((r) => r.agent_id === h.to_agent && r.id >= h.to_run).at(-1)
  if (!last) return { tone: 'stopped', label: t.workPath.gone }
  if (last.status === 'failed') return { tone: 'failed', label: t.workPath.couldntFinish }
  if (last.status === 'stopped') return { tone: 'stopped', label: t.workPath.stopped }
  const over = given.find((o) => o.kind === 'hand_over' && o.from_agent === h.to_agent && o.from_run === last.id)
  if (over) return { tone: 'done', label: t.workPath.handedTo(names([over.to_agent], agents)) }
  if (h.status !== 'back') return { tone: 'done', label: t.workPath.doneWaitsForRest }
  return { tone: 'done', label: h.kind === 'question' ? t.workPath.answered : t.workPath.done }
}
