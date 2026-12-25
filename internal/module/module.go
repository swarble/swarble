// Package module is the contract between Swarble and its modules: features,
// such as project management, that each live in a folder of their own under
// modules/ in this repository, are built into the swarble binary, and that a
// company turns on in Settings → Modules. Swarble's core stays the same
// whichever modules there are; a module that is off shows nowhere, and costs
// agents nothing.
//
// A module may have, each optional:
//
//   - tables in Swarble's database, built by its own migrations;
//   - an API, under /api/m/<ID>, for its pages in the web UI
//     (web/src/modules/<ID>/);
//   - tools for agents, served to their runs over MCP, with what they are
//     told of them;
//   - what it does when something happens in the office, such as a run
//     ending or an agent being deleted.
//
// It uses Swarble through Office alone, which is narrow on purpose: a module
// doesn't reach into the store, the queue or the server. modules/README.md
// says how to write one.
//
// This file is the contract; check.go checks a module keeps to it.
package module

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/integrations/mcp"
	"github.com/swarble/swarble/internal/models"
)

// Module is a module: who it is, and what it adds to Swarble. Each field
// but ID and Name may be left out: nil does nothing.
type Module struct {
	// ID is the module's folder's name under modules/, e.g. "projects":
	// lowercase letters and digits. Its tables' names start with it and an
	// underscore, its API is under /api/m/<ID>, its pages under #/m/<ID>, and
	// its tools on an MCP server of that name. It never changes.
	ID string
	// Name is what people call it, e.g. "Projects", and Description says in
	// a sentence what it does, for Settings → Modules. Both are written in
	// English and marked with i18n.Mark, for Swarble to say them in the
	// company's language.
	Name        string
	Description string

	// Migrations build its tables, in order, as the store's own do: each
	// runs once, in a transaction. To change the tables, add a step; never
	// change one that has shipped. They run when Swarble starts, whether the
	// module is on or off, and touch only the module's tables (see Check).
	Migrations []string

	// Routes adds the module's API: in is for everyone signed in, admin for
	// admins only. Both are under /api/m/<ID>, and answer 404 while the
	// module is off. User says who made a request; errors go as {"error":
	// "..."}, written for people (see Error).
	Routes func(in, admin gin.IRouter)

	// Tools returns what an agent gets of the module in run r: tools, and
	// what it is told of them; nil for nothing. Swarble asks only while the
	// module is on. Most modules give their tools only to the agents that
	// were given them (r.Chosen), so that the others' context stays small.
	Tools func(ctx context.Context, r Run) (*Tools, error)

	// OnEvent hears what happens in the office (see Event). Swarble tells
	// it whether the module is on or off, so that its data stays right. It
	// must return quickly: a run's end waits for it.
	OnEvent func(ctx context.Context, e Event)
}

// Office is what a module can use of Swarble.
type Office interface {
	// DB is Swarble's database, SQLite, where the module keeps its tables:
	// its own only. It has one connection: read all the rows of a query
	// before the next one, or it waits forever.
	DB() *sql.DB
	// Agents returns every agent, by name.
	Agents(ctx context.Context) ([]models.Agent, error)
	// Agent returns agent id, or ErrNotFound.
	Agent(ctx context.Context, id string) (models.Agent, error)
	// Users returns the people of the company.
	Users(ctx context.Context) ([]models.User, error)
	// Run returns run id, or ErrNotFound.
	Run(ctx context.Context, id int64) (models.Run, error)
	// StartRun queues a run, as a person does who gives an agent a task:
	// its AgentID, UserID (who asks; 0 for nobody), Prompt, and ParentID to
	// go on with a conversation. It shows on Home like any post. Its errors
	// are written for people.
	StartRun(ctx context.Context, r models.Run) (models.Run, error)
}

// ErrNotFound means what was asked for doesn't exist.
var ErrNotFound = errors.New("not found")

// Run is a run, as Tools is asked about it.
type Run struct {
	Run   models.Run   // the run, as it starts
	Agent models.Agent // its agent
	// Chosen is true if the agent was given the module, on its edit page
	// under Modules: its AGENT.md lists it.
	Chosen bool
}

// Conversation returns the ID of the conversation of r: its first run.
func (r Run) Conversation() int64 {
	if r.Run.ParentID != 0 {
		return r.Run.ParentID
	}
	return r.Run.ID
}

// Tools are what an agent gets of a module in a run.
type Tools struct {
	// Server serves its tools. Swarble names it after the module, or after
	// it and a number if the agent has an MCP server of that name.
	Server mcp.Server
	// Note is what the agent is told of them, in Markdown: Swarble puts it
	// in the agent's system prompt under the module's name, as a heading.
	Note string
}

// Event is something that happened in the office.
type Event struct {
	Kind    string     // what happened: RunEnded, AgentDeleted or UserDeleted
	Run     models.Run // RunEnded: the run, as it ended
	AgentID string     // AgentDeleted: the agent's ID
	UserID  int64      // UserDeleted: the person's ID
}

// What may happen. More may come: a module ignores the kinds it doesn't
// know.
const (
	RunEnded     = "run.ended"     // a run ended: done, failed or stopped
	AgentDeleted = "agent.deleted" // an agent was deleted, with its folder and workspace
	UserDeleted  = "user.deleted"  // a person was removed from the company
)

// List is the modules Swarble was built with, in the order they show.
type List []*Module

// Get returns the module of id, or nil if there is none.
func (l List) Get(id string) *Module {
	for _, m := range l {
		if m.ID == id {
			return m
		}
	}
	return nil
}

// Emit tells every module of l about e. A module that panics is logged,
// and the others are still told.
func (l List) Emit(ctx context.Context, e Event) {
	for _, m := range l {
		if m.OnEvent == nil {
			continue
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					slog.Error("a module failed on an event", "module", m.ID, "event", e.Kind, "panic", p)
				}
			}()
			m.OnEvent(ctx, e)
		}()
	}
}

// ToolsFor asks m what an agent gets of it in run r, as Tools does. A
// module that panics gets an error.
func (m *Module) ToolsFor(ctx context.Context, r Run) (t *Tools, err error) {
	if m.Tools == nil {
		return nil, nil
	}
	defer func() {
		if p := recover(); p != nil {
			t, err = nil, fmt.Errorf("it failed: %v", p)
		}
	}()
	return m.Tools(ctx, r)
}

// userKey is where SetUser keeps who made a request.
const userKey = "swarble.module.user"

// SetUser keeps u as who made the request of c, for User. Swarble calls it
// before a module's handlers.
func SetUser(c *gin.Context, u models.User) { c.Set(userKey, u) }

// User returns who made the request of c: someone signed in.
func User(c *gin.Context) models.User {
	u, _ := c.Get(userKey)
	user, _ := u.(models.User)
	return user
}

// IsAdmin reports whether who made the request of c is an admin, or an
// owner, who may do everything an admin may.
func IsAdmin(c *gin.Context) bool { return models.RoleAtLeast(User(c).Role, models.RoleAdmin) }

// Error answers the request of c with status and a message written for
// people, as Swarble's API does: {"error": "..."}. The message is format,
// with args as fmt.Sprintf does, in the company's language: format must be
// written out, so that the catalogs of the languages have it (see
// internal/i18n).
func Error(c *gin.Context, status int, format string, args ...any) {
	c.AbortWithStatusJSON(status, gin.H{"error": i18n.Sprintf(i18n.Language(c.Request.Context()), format, args...)})
}

// Errorf returns a message written for people, format with args as
// fmt.Errorf does (but without %w), as an error: its Error is in English,
// for agents and logs, and Said answers with it in the company's language.
// As with Error, format must be written out.
func Errorf(format string, args ...any) error { return i18n.Errorf(format, args...) }

// Said answers the request of c with status and err, written for people:
// in the company's language if Errorf made it, else as it is.
func Said(c *gin.Context, status int, err error) {
	c.AbortWithStatusJSON(status, gin.H{"error": i18n.Text(i18n.Language(c.Request.Context()), err)})
}

// Fail answers the request of c with err, as Swarble's API does: 404 for
// ErrNotFound, else 500, which it logs. err is said as Said says it.
func Fail(c *gin.Context, err error) {
	if errors.Is(err, ErrNotFound) {
		Error(c, http.StatusNotFound, "not found")
		return
	}
	slog.Error("api", "method", c.Request.Method, "path", c.Request.URL.Path, "err", err)
	Error(c, http.StatusInternalServerError, "Something went wrong: %s", i18n.Text(i18n.Language(c.Request.Context()), err))
}
