// Package projects is Swarble's Projects module: the office's work in
// projects, each with tasks on a board (to do, doing, review, done) that
// people and agents share. A task is given to an agent or a person; someone
// asks its agent to work on it, which starts a post on Home, and the agent
// keeps the task up to date with its tools as it works.
//
// It is also the example of a module (see internal/module and
// modules/README.md). Its files:
//
//	projects.go     the module: what it adds to Swarble
//	migrations.go   its tables
//	models.go       projects, tasks and their notes, as the API shows them
//	store.go        its queries
//	handlers.go     its API, under /api/m/projects, for its pages
//	tools.go        its tools for agents, and what they are told
//	events.go       what it does when a run ends, or an agent or a person goes
//
// Its pages are in web/src/modules/projects/.
package projects

import (
	"database/sql"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/module"
)

// ID is the module's ID.
const ID = "projects"

// projects is the module at work: what it uses of Swarble.
type projects struct {
	office module.Office
}

// New returns the Projects module, which works with Swarble through office.
func New(office module.Office) *module.Module {
	p := &projects{office: office}
	return &module.Module{
		ID:          ID,
		Name:        i18n.Mark("Projects"),
		Description: i18n.Mark("Projects with tasks on a board, for people and agents: give a task to an agent, ask it to work on it, and it keeps the task up to date as it works."),
		Migrations:  migrations,
		Routes:      p.routes,
		Tools:       p.tools,
		OnEvent:     p.onEvent,
	}
}

// db is Swarble's database, where the module keeps its tables.
func (p *projects) db() *sql.DB { return p.office.DB() }
