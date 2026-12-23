package projects

// migrations build the module's tables, in order (see module.Module): to
// change them, add a step; never change one that has shipped. Each table's
// name starts with projects_.
var migrations = []string{`
-- The projects.
CREATE TABLE projects_projects (
	id               INTEGER PRIMARY KEY AUTOINCREMENT,
	name             TEXT    NOT NULL,
	description      TEXT    NOT NULL DEFAULT '',
	created_by_user  INTEGER NOT NULL DEFAULT 0,  -- the person who made it, if one did
	created_by_agent TEXT    NOT NULL DEFAULT '', -- the agent that made it, if one did
	created_at       INTEGER NOT NULL,
	updated_at       INTEGER NOT NULL
);

-- Their tasks, each given to an agent or a person, or to nobody yet.
CREATE TABLE projects_tasks (
	id               INTEGER PRIMARY KEY AUTOINCREMENT,
	project_id       INTEGER NOT NULL REFERENCES projects_projects(id) ON DELETE CASCADE,
	title            TEXT    NOT NULL,
	description      TEXT    NOT NULL DEFAULT '',
	status           TEXT    NOT NULL,            -- todo, doing, review or done
	agent_id         TEXT    NOT NULL DEFAULT '', -- the agent it is given to
	user_id          INTEGER NOT NULL DEFAULT 0,  -- the person it is given to
	created_by_user  INTEGER NOT NULL DEFAULT 0,
	created_by_agent TEXT    NOT NULL DEFAULT '',
	created_at       INTEGER NOT NULL,
	updated_at       INTEGER NOT NULL
);
CREATE INDEX projects_tasks_by_project ON projects_tasks (project_id, status);
CREATE INDEX projects_tasks_by_agent ON projects_tasks (agent_id);

-- The conversations that worked on a task, by their first run: their runs
-- get the task's tools, and what they say goes in its notes.
CREATE TABLE projects_work (
	run_id     INTEGER PRIMARY KEY,
	task_id    INTEGER NOT NULL REFERENCES projects_tasks(id) ON DELETE CASCADE,
	created_at INTEGER NOT NULL
);
CREATE INDEX projects_work_by_task ON projects_work (task_id, run_id);

-- What happened to a task, and what people and agents said of it.
CREATE TABLE projects_notes (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	task_id    INTEGER NOT NULL REFERENCES projects_tasks(id) ON DELETE CASCADE,
	user_id    INTEGER NOT NULL DEFAULT 0,  -- the person who wrote it, if one did
	agent_id   TEXT    NOT NULL DEFAULT '', -- the agent that wrote it, if one did
	run_id     INTEGER NOT NULL DEFAULT 0,  -- the run it is about, if any: its post links it
	text       TEXT    NOT NULL,
	created_at INTEGER NOT NULL
);
CREATE INDEX projects_notes_by_task ON projects_notes (task_id, id);
`}
