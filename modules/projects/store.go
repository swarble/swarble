package projects

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/module"
)

// The module's queries, on its own tables. Swarble's database has one
// connection: each query's rows are read to the end before the next one.

func now() int64 { return time.Now().UnixMilli() }

// notFound turns sql.ErrNoRows into module.ErrNotFound.
func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return module.ErrNotFound
	}
	return err
}

// names returns the names of the people of the company, by ID, to show who
// made or has what.
func (p *projects) names(ctx context.Context) map[int64]string {
	users, err := p.office.Users(ctx)
	byID := map[int64]string{}
	if err != nil {
		return byID // the names are left out
	}
	for _, u := range users {
		byID[u.ID] = u.Name
	}
	return byID
}

const projectColumns = "id, name, description, created_by_user, created_by_agent, created_at, updated_at"

func scanProject(row interface{ Scan(...any) error }) (Project, error) {
	var pr Project
	err := row.Scan(&pr.ID, &pr.Name, &pr.Description, &pr.CreatedByUser, &pr.CreatedByAgent, &pr.CreatedAt, &pr.UpdatedAt)
	pr.Counts = map[string]int{}
	return pr, err
}

// listProjects returns the projects, the one changed last first, with how
// many tasks each has in each column.
func (p *projects) listProjects(ctx context.Context) ([]Project, error) {
	rows, err := p.db().QueryContext(ctx, "SELECT "+projectColumns+" FROM projects_projects ORDER BY updated_at DESC, id DESC")
	if err != nil {
		return nil, err
	}
	list := []Project{}
	for rows.Next() {
		pr, err := scanProject(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, pr)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	counts, err := p.counts(ctx)
	if err != nil {
		return nil, err
	}
	names := p.names(ctx)
	for i := range list {
		if c := counts[list[i].ID]; c != nil {
			list[i].Counts = c
		}
		list[i].CreatedBy = names[list[i].CreatedByUser]
	}
	return list, nil
}

// counts returns how many tasks each project has in each column.
func (p *projects) counts(ctx context.Context) (map[int64]map[string]int, error) {
	rows, err := p.db().QueryContext(ctx, "SELECT project_id, status, COUNT(*) FROM projects_tasks GROUP BY project_id, status")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[int64]map[string]int{}
	for rows.Next() {
		var id int64
		var status string
		var n int
		if err := rows.Scan(&id, &status, &n); err != nil {
			return nil, err
		}
		if counts[id] == nil {
			counts[id] = map[string]int{}
		}
		counts[id][status] = n
	}
	return counts, rows.Err()
}

// project returns project id, with its counts.
func (p *projects) project(ctx context.Context, id int64) (Project, error) {
	pr, err := scanProject(p.db().QueryRowContext(ctx, "SELECT "+projectColumns+" FROM projects_projects WHERE id = ?", id))
	if err != nil {
		return Project{}, notFound(err)
	}
	counts, err := p.counts(ctx)
	if err != nil {
		return Project{}, err
	}
	if c := counts[id]; c != nil {
		pr.Counts = c
	}
	pr.CreatedBy = p.names(ctx)[pr.CreatedByUser]
	return pr, nil
}

// createProject makes a project of name and description, which by made.
func (p *projects) createProject(ctx context.Context, name, description string, by who) (Project, error) {
	at := now()
	res, err := p.db().ExecContext(ctx, "INSERT INTO projects_projects (name, description, created_by_user, created_by_agent, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)",
		name, description, by.userID, by.agentID, at, at)
	if err != nil {
		return Project{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Project{}, err
	}
	return p.project(ctx, id)
}

// updateProject saves the name and description of project pr.
func (p *projects) updateProject(ctx context.Context, pr Project) (Project, error) {
	res, err := p.db().ExecContext(ctx, "UPDATE projects_projects SET name = ?, description = ?, updated_at = ? WHERE id = ?", pr.Name, pr.Description, now(), pr.ID)
	if err != nil {
		return Project{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Project{}, module.ErrNotFound
	}
	return p.project(ctx, pr.ID)
}

// deleteProject deletes project id, with its tasks and their notes.
func (p *projects) deleteProject(ctx context.Context, id int64) error {
	res, err := p.db().ExecContext(ctx, "DELETE FROM projects_projects WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return module.ErrNotFound
	}
	return nil
}

// touchProject marks project id as changed now: one of its tasks was.
func (p *projects) touchProject(ctx context.Context, id int64) {
	p.db().ExecContext(ctx, "UPDATE projects_projects SET updated_at = ? WHERE id = ?", now(), id)
}

const taskColumns = `t.id, t.project_id, p.name, t.title, t.description, t.status, t.agent_id, t.user_id,
	t.created_by_user, t.created_by_agent, t.created_at, t.updated_at,
	COALESCE((SELECT MAX(w.run_id) FROM projects_work w WHERE w.task_id = t.id), 0)`

const taskFrom = " FROM projects_tasks t JOIN projects_projects p ON p.id = t.project_id "

func scanTask(row interface{ Scan(...any) error }) (Task, error) {
	var t Task
	err := row.Scan(&t.ID, &t.ProjectID, &t.Project, &t.Title, &t.Description, &t.Status, &t.AgentID, &t.UserID,
		&t.CreatedByUser, &t.CreatedByAgent, &t.CreatedAt, &t.UpdatedAt, &t.RunID)
	return t, err
}

// taskFilter says which tasks listTasks lists: of a project, in a column,
// given to an agent or to a person; zero values for any.
type taskFilter struct {
	projectID int64
	status    string
	agentID   string
	userID    int64
	limit     int // 0 for all
}

// listTasks returns the tasks f picks, the one changed last first.
func (p *projects) listTasks(ctx context.Context, f taskFilter) ([]Task, error) {
	var where []string
	var args []any
	if f.projectID != 0 {
		where, args = append(where, "t.project_id = ?"), append(args, f.projectID)
	}
	if f.status != "" {
		where, args = append(where, "t.status = ?"), append(args, f.status)
	}
	if f.agentID != "" {
		where, args = append(where, "t.agent_id = ?"), append(args, f.agentID)
	}
	if f.userID != 0 {
		where, args = append(where, "t.user_id = ?"), append(args, f.userID)
	}
	q := "SELECT " + taskColumns + taskFrom
	if len(where) > 0 {
		q += "WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY t.updated_at DESC, t.id DESC"
	if f.limit > 0 {
		q += " LIMIT ?"
		args = append(args, f.limit)
	}
	rows, err := p.db().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	list := []Task{}
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	names := p.names(ctx)
	for i := range list {
		list[i].UserName, list[i].CreatedBy = names[list[i].UserID], names[list[i].CreatedByUser]
	}
	return list, nil
}

// task returns task id.
func (p *projects) task(ctx context.Context, id int64) (Task, error) {
	t, err := scanTask(p.db().QueryRowContext(ctx, "SELECT "+taskColumns+taskFrom+"WHERE t.id = ?", id))
	if err != nil {
		return Task{}, notFound(err)
	}
	names := p.names(ctx)
	t.UserName, t.CreatedBy = names[t.UserID], names[t.CreatedByUser]
	return t, nil
}

// createTask adds task t to its project, which by made, and notes it.
func (p *projects) createTask(ctx context.Context, t Task, by who) (Task, error) {
	at := now()
	res, err := p.db().ExecContext(ctx, `INSERT INTO projects_tasks (project_id, title, description, status, agent_id, user_id, created_by_user, created_by_agent, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, t.ProjectID, t.Title, t.Description, t.Status, t.AgentID, t.UserID, by.userID, by.agentID, at, at)
	if err != nil {
		return Task{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Task{}, err
	}
	p.touchProject(ctx, t.ProjectID)
	return p.task(ctx, id)
}

// saveTask saves the title, description, status and who has task t.
func (p *projects) saveTask(ctx context.Context, t Task) error {
	res, err := p.db().ExecContext(ctx, "UPDATE projects_tasks SET title = ?, description = ?, status = ?, agent_id = ?, user_id = ?, updated_at = ? WHERE id = ?",
		t.Title, t.Description, t.Status, t.AgentID, t.UserID, now(), t.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return module.ErrNotFound
	}
	p.touchProject(ctx, t.ProjectID)
	return nil
}

// deleteTask deletes task id, with its notes.
func (p *projects) deleteTask(ctx context.Context, id int64) error {
	res, err := p.db().ExecContext(ctx, "DELETE FROM projects_tasks WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return module.ErrNotFound
	}
	return nil
}

// addNote adds a note to task taskID, written by by.
func (p *projects) addNote(ctx context.Context, taskID int64, text string, by who) error {
	_, err := p.db().ExecContext(ctx, "INSERT INTO projects_notes (task_id, user_id, agent_id, run_id, text, created_at) VALUES (?, ?, ?, ?, ?, ?)",
		taskID, by.userID, by.agentID, by.runID, text, now())
	return err
}

// notes returns the notes of task taskID, oldest first: the last limit.
func (p *projects) notes(ctx context.Context, taskID int64, limit int) ([]Note, error) {
	rows, err := p.db().QueryContext(ctx, `SELECT id, task_id, user_id, agent_id, run_id, text, created_at FROM (
		SELECT * FROM projects_notes WHERE task_id = ? ORDER BY id DESC LIMIT ?) ORDER BY id`, taskID, limit)
	if err != nil {
		return nil, err
	}
	list := []Note{}
	for rows.Next() {
		var n Note
		if err := rows.Scan(&n.ID, &n.TaskID, &n.UserID, &n.AgentID, &n.RunID, &n.Text, &n.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, n)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	names := p.names(ctx)
	for i := range list {
		list[i].UserName = names[list[i].UserID]
	}
	return list, nil
}

// linkWork records that conversation runID works on task taskID.
func (p *projects) linkWork(ctx context.Context, taskID, runID int64) error {
	_, err := p.db().ExecContext(ctx, "INSERT INTO projects_work (run_id, task_id, created_at) VALUES (?, ?, ?) ON CONFLICT (run_id) DO UPDATE SET task_id = excluded.task_id",
		runID, taskID, now())
	return err
}

// taskOf returns the task that conversation runID works on, or
// module.ErrNotFound.
func (p *projects) taskOf(ctx context.Context, runID int64) (Task, error) {
	var id int64
	if err := p.db().QueryRowContext(ctx, "SELECT task_id FROM projects_work WHERE run_id = ?", runID).Scan(&id); err != nil {
		return Task{}, notFound(err)
	}
	return p.task(ctx, id)
}

// conversation returns the conversation of run r: its first run.
func conversation(r models.Run) int64 {
	if r.ParentID != 0 {
		return r.ParentID
	}
	return r.ID
}
