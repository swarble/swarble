package projects

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/module"
)

// The statuses of a task, in the order of the board's columns.
const (
	StatusTodo   = "todo"
	StatusDoing  = "doing"
	StatusReview = "review"
	StatusDone   = "done"
)

// Statuses are the statuses of a task, in order.
var Statuses = []string{StatusTodo, StatusDoing, StatusReview, StatusDone}

// statusNames are the statuses as people read them, in English: Swarble
// says them in the company's language with i18n.Say.
var statusNames = map[string]string{
	StatusTodo:   i18n.Mark("To do"),
	StatusDoing:  i18n.Mark("Doing"),
	StatusReview: i18n.Mark("Review"),
	StatusDone:   i18n.Mark("Done"),
}

// The longest name, title, description and note Swarble takes, in bytes.
const (
	MaxName        = 200
	MaxDescription = 32 << 10
	MaxNote        = 8 << 10
)

// Project is a project: what it is, and how many of its tasks are in each
// column.
type Project struct {
	ID             int64          `json:"id"`
	Name           string         `json:"name"`
	Description    string         `json:"description"`
	CreatedByUser  int64          `json:"created_by_user"`  // the person who made it; 0 if an agent did
	CreatedByAgent string         `json:"created_by_agent"` // the agent that made it; "" if a person did
	CreatedBy      string         `json:"created_by"`       // the person's name, if a person made it
	Counts         map[string]int `json:"counts"`           // its tasks, by status
	CreatedAt      int64          `json:"created_at"`       // Unix milliseconds
	UpdatedAt      int64          `json:"updated_at"`
}

// Task is a task of a project.
type Task struct {
	ID             int64  `json:"id"`
	ProjectID      int64  `json:"project_id"`
	Project        string `json:"project"` // its project's name
	Title          string `json:"title"`
	Description    string `json:"description"` // Markdown
	Status         string `json:"status"`      // one of Statuses
	AgentID        string `json:"agent_id"`    // the agent it is given to; "" for none
	UserID         int64  `json:"user_id"`     // the person it is given to; 0 for none
	UserName       string `json:"user_name"`   // the person's name
	CreatedByUser  int64  `json:"created_by_user"`
	CreatedByAgent string `json:"created_by_agent"`
	CreatedBy      string `json:"created_by"` // the person's name, if a person made it
	// RunID is the conversation that worked on it last, by its first run:
	// its post is #/posts/<RunID>. 0 if none has.
	RunID     int64 `json:"run_id"`
	CreatedAt int64 `json:"created_at"`
	UpdatedAt int64 `json:"updated_at"`
}

// Note is something that happened to a task, or that someone said of it.
type Note struct {
	ID        int64  `json:"id"`
	TaskID    int64  `json:"task_id"`
	UserID    int64  `json:"user_id"`   // the person who wrote it; 0 if an agent did, or Swarble
	UserName  string `json:"user_name"` // the person's name
	AgentID   string `json:"agent_id"`  // the agent that wrote it; "" if a person did, or Swarble
	RunID     int64  `json:"run_id"`    // the run it is about, if any
	Text      string `json:"text"`
	CreatedAt int64  `json:"created_at"`
}

// who is who does something to a project or a task: a person, or an agent
// in a run.
type who struct {
	userID  int64
	agentID string
	runID   int64
}

// said is an error written for people, which the API answers with 400 and
// its words, in the company's language, and tools give the agent as it is,
// in English (see answer).
type said struct{ error }

// sayf is an error written for people: format, with args as fmt.Sprintf
// does. format is written out, as the catalogs of the languages have it.
func sayf(format string, args ...any) error { return said{module.Errorf(format, args...)} }

// What checkName checks.
const (
	projectName = "project's name"
	taskTitle   = "title"
)

// checkName checks a project's name or a task's title (what), and returns
// it as it is kept.
func checkName(s, what string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	empty, long := sayf("Write the title."), sayf("The title is too long: at most 200 characters.")
	if what == projectName {
		empty, long = sayf("Write the project's name."), sayf("The project's name is too long: at most 200 characters.")
	}
	switch {
	case s == "":
		return "", empty
	case len(s) > MaxName:
		return "", long
	}
	return s, nil
}

// checkDescription checks a description, and returns it as it is kept.
func checkDescription(s string) (string, error) {
	s = strings.TrimSpace(s)
	if len(s) > MaxDescription {
		return "", sayf("The description is too long: at most 32 KB.")
	}
	return s, nil
}

// checkStatus checks a task's status.
func checkStatus(s string) error {
	if !slices.Contains(Statuses, s) {
		return sayf("A task's status is todo, doing, review or done.")
	}
	return nil
}

// clip shortens s to at most n characters, with … if it cut it.
func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n-1])) + "…"
}
