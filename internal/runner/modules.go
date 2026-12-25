package runner

// The modules (see internal/module): the queue builds their tables, gives
// them what they use of Swarble (moduleOffice), serves their tools to runs,
// and tells them when a run ends.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/integrations"
	"github.com/swarble/swarble/internal/integrations/mcp"
	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/module"
	"github.com/swarble/swarble/internal/store"
)

// UseModules has the queue work with the modules of list: it checks them,
// builds their tables, then serves their tools to runs and tells them of
// runs that end.
func (q *Queue) UseModules(ctx context.Context, list module.List) error {
	if err := module.Check(list); err != nil {
		return err
	}
	for _, m := range list {
		if err := q.store.MigrateModule(ctx, m.ID, m.Migrations); err != nil {
			return fmt.Errorf("the %s module's tables: %w", m.Name, err)
		}
	}
	q.modules = list
	return nil
}

// Office returns what modules use of Swarble.
func (q *Queue) Office() module.Office { return moduleOffice{q} }

// moduleOffice is what modules use of Swarble (module.Office).
type moduleOffice struct{ q *Queue }

func (o moduleOffice) DB() *sql.DB { return o.q.store.DB() }

func (o moduleOffice) Agents(ctx context.Context) ([]models.Agent, error) {
	return o.q.store.Agents(ctx)
}

func (o moduleOffice) Agent(ctx context.Context, id string) (models.Agent, error) {
	a, err := o.q.store.Agent(ctx, id)
	return a, moduleErr(err)
}

func (o moduleOffice) Users(ctx context.Context) ([]models.User, error) { return o.q.store.Users(ctx) }

func (o moduleOffice) Run(ctx context.Context, id int64) (models.Run, error) {
	r, err := o.q.store.Run(ctx, id)
	return r, moduleErr(err)
}

func (o moduleOffice) StartRun(ctx context.Context, r models.Run) (models.Run, error) {
	a, err := o.q.store.Agent(ctx, r.AgentID)
	if errors.Is(err, store.ErrNotFound) {
		return models.Run{}, i18n.Errorf("There is no agent %q.", r.AgentID)
	}
	if err != nil {
		return models.Run{}, err
	}
	switch prompt := strings.TrimSpace(r.Prompt); {
	case prompt == "":
		return models.Run{}, i18n.Errorf("The task is empty.")
	case len(prompt) > models.MaxPrompt:
		return models.Run{}, i18n.Errorf("The task is too long: at most 100 KB.")
	}
	if r.ParentID != 0 {
		root, err := o.q.store.Run(ctx, r.ParentID)
		if err != nil {
			return models.Run{}, moduleErr(err)
		}
		if root.ParentID != 0 {
			r.ParentID = root.ParentID // a conversation is its first run
		}
	}
	run, err := o.q.store.CreateRun(ctx, models.Run{AgentID: a.ID, UserID: r.UserID, ParentID: r.ParentID, Prompt: r.Prompt})
	if err != nil {
		return models.Run{}, err
	}
	o.q.Wake()
	return run, nil
}

// moduleErr is err as modules know it: store.ErrNotFound is
// module.ErrNotFound.
func moduleErr(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return module.ErrNotFound
	}
	return err
}

// moduleNote is what an agent is told of a module whose tools it has.
type moduleNote struct {
	name string // the module's, e.g. "Projects"
	text string
}

// moduleTools serves the run of job j the tools of the modules that are
// on, as each module wants for it, on MCP servers named after them, and
// returns what the agent is told of them. A module that fails is left out,
// and logged: the run goes on without it.
func (q *Queue) moduleTools(ctx context.Context, run models.Run, j Job, tools *integrations.Tools) []moduleNote {
	if q.tools == nil || len(q.modules) == 0 {
		return nil
	}
	on, err := q.store.ModulesOn(ctx)
	if err != nil {
		slog.Error("read which modules are on", "err", err)
		return nil
	}
	var notes []moduleNote
	servers := map[string]mcp.Server{}
	for _, m := range q.modules {
		if !slices.Contains(on, m.ID) {
			continue
		}
		t, err := m.ToolsFor(ctx, module.Run{Run: run, Agent: j.Agent, Chosen: slices.Contains(j.Agent.Modules, m.ID)})
		if err != nil {
			slog.Error("a module's tools", "module", m.ID, "run", run.ID, "err", err)
			continue
		}
		if t == nil {
			continue
		}
		name := m.ID
		for n := 2; q.serverTaken(name, j, tools, servers); n++ {
			name = fmt.Sprintf("%s-%d", m.ID, n)
		}
		servers[name] = t.Server
		if note := strings.TrimSpace(t.Note); note != "" {
			notes = append(notes, moduleNote{name: m.Name, text: note})
		}
	}
	tools.Add(q.tools, servers)
	return notes
}

// serverTaken reports whether a run of job j has an MCP server named name
// already: Swarble's own, its agent's, an integration's, or another
// module's.
func (q *Queue) serverTaken(name string, j Job, tools *integrations.Tools, servers map[string]mcp.Server) bool {
	if name == browserServer || name == officeServer || name == officeServerAlt || slices.Contains(j.Agent.MCPServers, name) {
		return true
	}
	if _, ok := tools.Servers[name]; ok {
		return true
	}
	_, ok := servers[name]
	return ok
}

// writeModules tells an agent of the modules whose tools it has.
func writeModules(w *strings.Builder, notes []moduleNote) {
	for _, n := range notes {
		w.WriteString("\n\n# " + n.name + "\n\n" + n.text)
	}
}
