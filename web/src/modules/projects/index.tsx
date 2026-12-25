import type { ModulePageProps, WebModule } from '../contract'
import { Board } from './Board'
import { t } from './i18n'
import { BoardIcon, TasksIcon } from './parts'
import { ProjectList } from './ProjectList'
import './projects.css'
import { AgentTasks, MyTasks } from './TaskList'
import { TaskPage } from './TaskPage'

// The Projects module's pages (modules/projects/ is its Go side): the
// projects (#/m/projects), a project's board (#/m/projects/3), a task
// (#/m/projects/tasks/12) and the tasks given to the person signed in
// (#/m/projects/mine); and the Tasks tab of an agent's page, the tasks
// given to it.

export const projects: WebModule = {
  id: 'projects',
  icon: (size) => <BoardIcon size={size} />,
  menu: [
    {
      get label() {
        return t.menu.allProjects
      },
      icon: (size) => <BoardIcon size={size} />,
    },
    {
      get label() {
        return t.menu.myTasks
      },
      icon: (size) => <TasksIcon size={size} />,
      sub: 'mine',
    },
  ],
  agentTab: {
    get label() {
      return t.menu.agentTab
    },
    Tab: AgentTasks,
  },
  Page: ProjectsPages,
}

function ProjectsPages(props: ModulePageProps) {
  const [first, second] = props.sub.split('/')
  if (first === 'tasks' && Number(second) > 0) return <TaskPage key={second} id={Number(second)} {...props} />
  if (first === 'mine') return <MyTasks {...props} />
  if (Number(first) > 0) return <Board key={first} id={Number(first)} {...props} />
  return <ProjectList {...props} />
}
