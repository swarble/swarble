import { moduleCall, type Run } from '../../api'
import { t } from './i18n'

// The Projects module's API, under /api/m/projects (modules/projects/
// handlers.go).

export type Status = 'todo' | 'doing' | 'review' | 'done'

// statuses are the board's columns, in order.
export const statuses: Status[] = ['todo', 'doing', 'review', 'done']

// statusName is a column's name, in the language the UI is in.
export const statusName: Record<Status, string> = {
  get todo() {
    return t.status.todo
  },
  get doing() {
    return t.status.doing
  },
  get review() {
    return t.status.review
  },
  get done() {
    return t.status.done
  },
}

export type Project = {
  id: number
  name: string
  description: string
  created_by_user: number
  created_by_agent: string
  created_by: string // the person's name, if a person made it
  counts: Partial<Record<Status, number>> // its tasks, by column
  created_at: number
  updated_at: number
}

export type Task = {
  id: number
  project_id: number
  project: string
  title: string
  description: string
  status: Status
  agent_id: string // the agent it is given to; '' for none
  user_id: number // the person it is given to; 0 for none
  user_name: string
  created_by_user: number
  created_by_agent: string
  created_by: string
  run_id: number // the conversation that worked on it last: its post is #/posts/<run_id>; 0 for none
  created_at: number
  updated_at: number
}

export type Note = {
  id: number
  task_id: number
  user_id: number // who wrote it: a person, an agent, or Swarble
  user_name: string
  agent_id: string
  run_id: number // the run it is about, if any
  text: string
  created_at: number
}

export type Person = { id: number; name: string }

// TaskChange is what changes in a task: what is left out stays.
export type TaskChange = Partial<Pick<Task, 'title' | 'description' | 'status' | 'agent_id' | 'user_id'>> & { note?: string }

const call = <T>(method: string, path: string, body?: unknown) => moduleCall<T>('projects', method, path, body)

export const projectsApi = {
  projects: () => call<Project[]>('GET', '/projects'),
  createProject: (p: { name: string; description: string }) => call<Project>('POST', '/projects', p),
  project: (id: number) => call<{ project: Project; tasks: Task[] }>('GET', `/projects/${id}`),
  updateProject: (id: number, p: { name: string; description: string }) => call<Project>('PUT', `/projects/${id}`, p),
  deleteProject: (id: number) => call<void>('DELETE', `/projects/${id}`),
  createTask: (projectId: number, t: { title: string; description: string; status?: Status; agent_id?: string; user_id?: number }) =>
    call<Task>('POST', `/projects/${projectId}/tasks`, t),
  tasks: (f: { agent?: string; user?: number; status?: Status }) =>
    call<Task[]>('GET', `/tasks?${new URLSearchParams(Object.entries(f).flatMap(([k, v]) => (v ? [[k, String(v)]] : [])))}`),
  task: (id: number) => call<{ task: Task; notes: Note[] }>('GET', `/tasks/${id}`),
  updateTask: (id: number, c: TaskChange) => call<Task>('PUT', `/tasks/${id}`, c),
  deleteTask: (id: number) => call<void>('DELETE', `/tasks/${id}`),
  addNote: (id: number, text: string) => call<Task>('POST', `/tasks/${id}/notes`, { text }),
  start: (id: number, more: string) => call<{ task: Task; run: Run }>('POST', `/tasks/${id}/start`, { more }),
  people: () => call<Person[]>('GET', '/people'),
}
