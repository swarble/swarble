package projects

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/swarble/swarble/internal/integrations/mcp"
	"github.com/swarble/swarble/internal/module"
)

// The tools agents get of the module, and what they are told of them. An
// agent gets them in two cases: it was given the module (its edit page,
// under Modules), or its run is in a conversation that works on a task,
// which someone asked it, or a colleague, to work on. Others get nothing,
// so that their context stays small.

// tools returns what the agent of run r gets of the module: nil for
// nothing (see module.Module).
func (p *projects) tools(ctx context.Context, r module.Run) (*module.Tools, error) {
	task, err := p.taskOf(ctx, r.Conversation())
	onTask := err == nil
	if err != nil && !errors.Is(err, module.ErrNotFound) {
		return nil, err
	}
	if !r.Chosen && !onTask {
		return nil, nil
	}
	note := "The office keeps its work in projects, each with tasks on a board: to do, doing, review and done. " +
		"With your projects tools you list the projects and their tasks, read a task with its notes, add tasks and projects, " +
		"and change a task: its status, who has it, and a note of what happened. Giving a task to a colleague doesn't start its work: " +
		"someone in the office asks it to. Keep the tasks you work on up to date."
	if onTask {
		note = fmt.Sprintf("This conversation is about task #%d, “%s”, of the project “%s”, now %s. read_task reads it with its notes. "+
			"Keep it up to date with update_task as you work: once you are done, move it to review with a note of what you did and where it is "+
			"(the files you made, a branch); if you can't finish it, leave it in doing with a note of why. "+
			"Leave done to the people of the office, who move it there once they have checked it, unless they ask you to.",
			task.ID, task.Title, task.Project, task.Status)
		if r.Chosen {
			note += " Your projects tools also reach the office's other projects and tasks."
		}
	}
	by := who{agentID: r.Agent.ID, runID: r.Run.ID}
	return &module.Tools{
		Server: mcp.Server{
			Name:         "swarble-projects",
			Title:        "Projects",
			Version:      "1",
			Instructions: "The office's projects and their tasks: list, read, add and change them.",
			Tools:        toolList,
			Call: func(ctx context.Context, name string, args json.RawMessage) (any, error) {
				return p.call(ctx, name, args, by)
			},
		},
		Note: note,
	}, nil
}

// toolList is the module's tools.
var toolList = []mcp.Tool{
	{
		Name:        "list_projects",
		Title:       "List the projects",
		Description: "List the office's projects: each one's ID, name, description, and how many tasks it has in each column.",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false},
		Annotations: map[string]any{"readOnlyHint": true},
	},
	{
		Name:        "list_tasks",
		Title:       "List tasks",
		Description: "List tasks, the one changed last first: of a project, in a column, given to an agent, or all. Each with its ID, project, title, status and who has it.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"project_id":  map[string]any{"type": "integer", "description": "The project's ID. Leave it out for every project."},
				"status":      map[string]any{"type": "string", "enum": Statuses, "description": "The column. Leave it out for every column."},
				"assigned_to": map[string]any{"type": "string", "description": "An agent's ID, or me for yours. Leave it out for anyone's."},
			},
			"additionalProperties": false,
		},
		Annotations: map[string]any{"readOnlyHint": true},
	},
	{
		Name:        "read_task",
		Title:       "Read a task",
		Description: "Read a task: its title, description, status, who has it, and its notes, the last 50, oldest first.",
		InputSchema: map[string]any{
			"type":                 "object",
			"properties":           map[string]any{"id": map[string]any{"type": "integer", "description": "The task's ID."}},
			"required":             []string{"id"},
			"additionalProperties": false,
		},
		Annotations: map[string]any{"readOnlyHint": true},
	},
	{
		Name:        "create_task",
		Title:       "Add a task",
		Description: "Add a task to a project. Giving it to a colleague doesn't start its work.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"project_id":  map[string]any{"type": "integer", "description": "The project's ID."},
				"title":       map[string]any{"type": "string", "description": "What is to be done, in a line."},
				"description": map[string]any{"type": "string", "description": "All one needs to know to do it, in Markdown."},
				"status":      map[string]any{"type": "string", "enum": Statuses, "description": "Its column: todo if left out."},
				"assign_to":   map[string]any{"type": "string", "description": "The ID of the agent it is given to, or me for you. Leave it out for nobody yet."},
			},
			"required":             []string{"project_id", "title"},
			"additionalProperties": false,
		},
	},
	{
		Name:  "update_task",
		Title: "Change a task",
		Description: "Change a task: move it to another column, rename it, change its description, give it to an agent, " +
			"or only add a note of what happened. What changed goes in its notes, with your note.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"id":          map[string]any{"type": "integer", "description": "The task's ID."},
				"status":      map[string]any{"type": "string", "enum": Statuses, "description": "Its new column."},
				"title":       map[string]any{"type": "string", "description": "Its new title."},
				"description": map[string]any{"type": "string", "description": "Its new description, all of it, in Markdown."},
				"assign_to":   map[string]any{"type": "string", "description": "The ID of the agent it is given to, me for you, or an empty string for nobody."},
				"note":        map[string]any{"type": "string", "description": "What to say of it: what you did, where it is, why it waits."},
			},
			"required":             []string{"id"},
			"additionalProperties": false,
		},
	},
	{
		Name:        "create_project",
		Title:       "Add a project",
		Description: "Add a project, for tasks that belong together. Look at list_projects first: add one only if none fits.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name":        map[string]any{"type": "string", "description": "Its name."},
				"description": map[string]any{"type": "string", "description": "What it is for, in a few lines."},
			},
			"required":             []string{"name"},
			"additionalProperties": false,
		},
	},
}

// toolArgs are the arguments of every tool: each takes some of them.
type toolArgs struct {
	ID          int64   `json:"id"`
	ProjectID   int64   `json:"project_id"`
	Status      *string `json:"status"`
	AssignedTo  string  `json:"assigned_to"`
	AssignTo    *string `json:"assign_to"`
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Name        string  `json:"name"`
	Note        string  `json:"note"`
}

// taskLine is a task as list_tasks gives it.
type taskLine struct {
	ID         int64  `json:"id"`
	ProjectID  int64  `json:"project_id"`
	Project    string `json:"project"`
	Title      string `json:"title"`
	Status     string `json:"status"`
	AssignedTo string `json:"assigned_to,omitempty"` // an agent's ID, or a person's name
}

// call runs tool name with args, for the agent of by. Its errors are what
// the agent is told.
func (p *projects) call(ctx context.Context, name string, raw json.RawMessage, by who) (any, error) {
	var in toolArgs
	if err := mcp.DecodeArgs(raw, &in); err != nil {
		return nil, errors.New("the arguments aren't what " + name + " takes: " + err.Error())
	}
	me := func(id string) string {
		if id = strings.TrimSpace(id); strings.EqualFold(id, "me") {
			return by.agentID
		}
		return id
	}
	switch name {
	case "list_projects":
		list, err := p.listProjects(ctx)
		if err != nil {
			return nil, err
		}
		type line struct {
			ID          int64          `json:"id"`
			Name        string         `json:"name"`
			Description string         `json:"description,omitempty"`
			Tasks       map[string]int `json:"tasks"`
		}
		out := make([]line, len(list))
		for i, pr := range list {
			out[i] = line{pr.ID, pr.Name, clip(pr.Description, 300), pr.Counts}
		}
		return out, nil
	case "list_tasks":
		f := taskFilter{projectID: in.ProjectID, agentID: me(in.AssignedTo), limit: 100}
		if in.Status != nil {
			if err := checkStatus(*in.Status); err != nil {
				return nil, err
			}
			f.status = *in.Status
		}
		list, err := p.listTasks(ctx, f)
		if err != nil {
			return nil, err
		}
		out := make([]taskLine, len(list))
		for i, t := range list {
			out[i] = taskLine{ID: t.ID, ProjectID: t.ProjectID, Project: t.Project, Title: t.Title, Status: t.Status, AssignedTo: t.AgentID}
			if t.AgentID == "" {
				out[i].AssignedTo = t.UserName
			}
		}
		return out, nil
	case "read_task":
		t, err := p.task(ctx, in.ID)
		if errors.Is(err, module.ErrNotFound) {
			return nil, fmt.Errorf("There is no task %d: list_tasks lists them.", in.ID)
		}
		if err != nil {
			return nil, err
		}
		notes, err := p.notes(ctx, t.ID, 50)
		if err != nil {
			return nil, err
		}
		return map[string]any{"task": t, "notes": notes}, nil
	case "create_task":
		t := taskInput{Title: deref(in.Title), Description: deref(in.Description), Status: deref(in.Status)}
		if in.AssignTo != nil {
			t.AgentID = me(*in.AssignTo)
		}
		return p.newTask(ctx, in.ProjectID, t, by)
	case "update_task":
		c := taskChange{Title: in.Title, Description: in.Description, Status: in.Status, Note: in.Note}
		if in.AssignTo != nil {
			id := me(*in.AssignTo)
			c.AgentID = &id
		}
		t, err := p.changeTask(ctx, in.ID, c, by)
		if errors.Is(err, module.ErrNotFound) {
			return nil, fmt.Errorf("There is no task %d: list_tasks lists them.", in.ID)
		}
		return t, err
	case "create_project":
		pi, err := projectInput{Name: in.Name, Description: deref(in.Description)}.check()
		if err != nil {
			return nil, err
		}
		return p.createProject(ctx, pi.Name, pi.Description, by)
	}
	return nil, fmt.Errorf("there is no tool %q", name)
}

// deref returns what s points to, or "".
func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
