package projects

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/module"
)

// What people, through the API, and agents, through their tools, do to
// tasks: the same checks, and the same notes of what changed, which Swarble
// writes in the company's language, that of the context (see i18n).

// taskInput is a new task.
type taskInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Status      string `json:"status"`   // StatusTodo if empty
	AgentID     string `json:"agent_id"` // the agent it is given to, if any
	UserID      int64  `json:"user_id"`  // the person it is given to, if any
}

// taskChange is what changes in a task: nil for what stays. Note is said
// of it, with what changed.
type taskChange struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Status      *string `json:"status"`
	AgentID     *string `json:"agent_id"` // "" takes it from its agent
	UserID      *int64  `json:"user_id"`  // 0 takes it from its person
	Note        string  `json:"note"`
}

// newTask adds a task to project projectID, which by makes. Its errors are
// written for people.
func (p *projects) newTask(ctx context.Context, projectID int64, in taskInput, by who) (Task, error) {
	if _, err := p.project(ctx, projectID); err != nil {
		if errors.Is(err, module.ErrNotFound) {
			return Task{}, sayf("There is no project %d.", projectID)
		}
		return Task{}, err
	}
	t := Task{ProjectID: projectID, Status: in.Status}
	var err error
	if t.Title, err = checkName(in.Title, taskTitle); err != nil {
		return Task{}, err
	}
	if t.Description, err = checkDescription(in.Description); err != nil {
		return Task{}, err
	}
	if t.Status == "" {
		t.Status = StatusTodo
	}
	if err := checkStatus(t.Status); err != nil {
		return Task{}, err
	}
	if in.AgentID = strings.TrimSpace(in.AgentID); in.AgentID != "" && in.UserID != 0 {
		return Task{}, sayf("Give the task to an agent or to a person, not both.")
	}
	if in.AgentID != "" {
		a, err := p.agent(ctx, in.AgentID)
		if err != nil {
			return Task{}, err
		}
		t.AgentID = a.ID
	}
	if in.UserID != 0 {
		if _, ok := p.names(ctx)[in.UserID]; !ok {
			return Task{}, sayf("There is no such person in the company.")
		}
		t.UserID = in.UserID
	}
	t, err = p.createTask(ctx, t, by)
	if err != nil {
		return Task{}, err
	}
	return t, p.addNote(ctx, t.ID, i18n.Sprintf(i18n.Language(ctx), "Added it."), by)
}

// changeTask changes task id as c says, which by does, and notes what
// changed, with c's note. Its errors are written for people.
func (p *projects) changeTask(ctx context.Context, id int64, c taskChange, by who) (Task, error) {
	t, err := p.task(ctx, id)
	if err != nil {
		return Task{}, err
	}
	lang := i18n.Language(ctx)
	var changed []string
	if c.Title != nil {
		title, err := checkName(*c.Title, taskTitle)
		if err != nil {
			return Task{}, err
		}
		if title != t.Title {
			t.Title = title
			changed = append(changed, i18n.Sprintf(lang, "Renamed it “%s”.", title))
		}
	}
	if c.Description != nil {
		d, err := checkDescription(*c.Description)
		if err != nil {
			return Task{}, err
		}
		if d != t.Description {
			t.Description = d
			changed = append(changed, i18n.Sprintf(lang, "Changed its description."))
		}
	}
	if c.Status != nil && *c.Status != t.Status {
		if err := checkStatus(*c.Status); err != nil {
			return Task{}, err
		}
		changed = append(changed, i18n.Sprintf(lang, "Moved it from %s to %s.", i18n.Say(lang, statusNames[t.Status]), i18n.Say(lang, statusNames[*c.Status])))
		t.Status = *c.Status
	}
	if c.AgentID != nil && c.UserID != nil && *c.AgentID != "" && *c.UserID != 0 {
		return Task{}, sayf("Give the task to an agent or to a person, not both.")
	}
	before := p.holder(ctx, t)
	if c.AgentID != nil && strings.TrimSpace(*c.AgentID) != t.AgentID {
		id := strings.TrimSpace(*c.AgentID)
		if id != "" {
			a, err := p.agent(ctx, id)
			if err != nil {
				return Task{}, err
			}
			id, t.UserID = a.ID, 0
		}
		t.AgentID = id
	}
	if c.UserID != nil && *c.UserID != t.UserID {
		if *c.UserID != 0 {
			if _, ok := p.names(ctx)[*c.UserID]; !ok {
				return Task{}, sayf("There is no such person in the company.")
			}
			t.AgentID = ""
		}
		t.UserID = *c.UserID
	}
	if after := p.holder(ctx, t); after != before {
		if after == "" {
			changed = append(changed, i18n.Sprintf(lang, "Took it back from %s.", before))
		} else {
			changed = append(changed, i18n.Sprintf(lang, "Gave it to %s.", after))
		}
	}
	note := strings.TrimSpace(c.Note)
	if len(note) > MaxNote {
		return Task{}, sayf("The note is too long: at most 8 KB.")
	}
	if len(changed) == 0 && note == "" {
		return t, nil
	}
	if len(changed) > 0 {
		if err := p.saveTask(ctx, t); err != nil {
			return Task{}, err
		}
	}
	text := strings.Join(changed, " ")
	if note != "" {
		text = strings.TrimSpace(text + "\n\n" + note)
	}
	if err := p.addNote(ctx, id, text, by); err != nil {
		return Task{}, err
	}
	return p.task(ctx, id)
}

// holder names who has task t: its agent or its person; "" for nobody. A
// person who left is named in the company's language.
func (p *projects) holder(ctx context.Context, t Task) string {
	switch {
	case t.AgentID != "":
		if a, err := p.office.Agent(ctx, t.AgentID); err == nil {
			return a.Name
		}
		return t.AgentID
	case t.UserID != 0:
		if name := p.names(ctx)[t.UserID]; name != "" {
			return name
		}
		return i18n.Sprintf(i18n.Language(ctx), "someone who left")
	}
	return ""
}

// agent returns agent id, with an error written for people if there is
// none.
func (p *projects) agent(ctx context.Context, id string) (models.Agent, error) {
	a, err := p.office.Agent(ctx, id)
	if errors.Is(err, module.ErrNotFound) {
		agents, _ := p.office.Agents(ctx)
		ids := make([]string, len(agents))
		for i, a := range agents {
			ids[i] = a.ID
		}
		return models.Agent{}, sayf("There is no agent %q: the agents' IDs are %s.", id, strings.Join(ids, ", "))
	}
	return a, err
}

// start asks the agent of task id to work on it, for person userID, with
// more that they say, if any: a run, which starts a post on Home. The task
// moves to doing.
func (p *projects) start(ctx context.Context, id, userID int64, more string) (Task, models.Run, error) {
	t, err := p.task(ctx, id)
	if err != nil {
		return Task{}, models.Run{}, err
	}
	if t.AgentID == "" {
		return Task{}, models.Run{}, sayf("Give the task to an agent first.")
	}
	a, err := p.agent(ctx, t.AgentID)
	if err != nil {
		return Task{}, models.Run{}, err
	}
	run, err := p.office.StartRun(ctx, models.Run{AgentID: a.ID, UserID: userID, Prompt: taskPrompt(t, more)})
	if err != nil {
		return Task{}, models.Run{}, said{err} // StartRun's errors are written for people
	}
	if err := p.linkWork(ctx, t.ID, run.ID); err != nil {
		return Task{}, models.Run{}, err
	}
	if t.Status != StatusDoing {
		t.Status = StatusDoing
		if err := p.saveTask(ctx, t); err != nil {
			return Task{}, models.Run{}, err
		}
	}
	if err := p.addNote(ctx, t.ID, i18n.Sprintf(i18n.Language(ctx), "Asked %s to work on it.", a.Name), who{userID: userID, runID: run.ID}); err != nil {
		return Task{}, models.Run{}, err
	}
	t, err = p.task(ctx, t.ID)
	return t, run, err
}

// taskPrompt is the task an agent is given to work on task t, with more
// that the person who asks says, if any.
func taskPrompt(t Task, more string) string {
	prompt := fmt.Sprintf("Work on this task of the project “%s”: task #%d, “%s”.", t.Project, t.ID, t.Title)
	if t.Description != "" {
		prompt += "\n\n" + t.Description
	}
	if more = strings.TrimSpace(more); more != "" {
		prompt += "\n\n---\n\n" + more
	}
	return prompt
}
