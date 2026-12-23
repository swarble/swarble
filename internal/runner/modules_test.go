package runner

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/swarble/swarble/internal/integrations"
	"github.com/swarble/swarble/internal/integrations/mcp"
	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/module"
)

// A module's tools reach a run only while the module is on, and as the
// module wants them; the run is told of them under the module's name, and
// the module hears that it ended.
func TestRunWithModules(t *testing.T) {
	ctx := context.Background()
	st, q := start(t, NewClaude(fakeTool(t, "claude", `
for a in "$@"; do case "$a" in --mcp-config=*) cp "${a#--mcp-config=}" mcp-copy.json;; esac; done
`+claudeDone)))
	h, err := integrations.Listen()
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	q.ServeIntegrations(h)

	var mu sync.Mutex
	var ended []models.Run
	notes := &module.Module{
		ID: "notes", Name: "Notes",
		Migrations: []string{"CREATE TABLE notes_lines (id INTEGER PRIMARY KEY, text TEXT NOT NULL)"},
		Tools: func(_ context.Context, r module.Run) (*module.Tools, error) {
			if !r.Chosen {
				return nil, nil
			}
			return &module.Tools{
				Server: mcp.Server{Name: "notes", Tools: []mcp.Tool{{Name: "jot", Description: "Jot a line.", InputSchema: map[string]any{"type": "object"}}},
					Call: func(context.Context, string, json.RawMessage) (any, error) { return "ok", nil }},
				Note: "You can jot lines with jot.",
			}, nil
		},
		OnEvent: func(_ context.Context, e module.Event) {
			if e.Kind == module.RunEnded {
				mu.Lock()
				ended = append(ended, e.Run)
				mu.Unlock()
			}
		},
	}
	if err := q.UseModules(ctx, module.List{notes}); err != nil {
		t.Fatal(err)
	}
	// Its table is there, empty.
	var n int
	if err := st.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM notes_lines").Scan(&n); err != nil || n != 0 {
		t.Fatalf("its table: %d, %v", n, err)
	}

	a := writer
	a.Modules = []string{"notes"}
	a, _ = st.CreateAgent(ctx, a, "")
	other, _ := st.CreateAgent(ctx, models.Agent{Name: "Editor", Runner: models.RunnerClaude, Provider: models.ProviderAnthropic}, "")
	run := func(agent models.Agent) (servers map[string]map[string]string, prompt string) {
		t.Helper()
		r, _ := st.CreateRun(ctx, models.Run{AgentID: agent.ID, Prompt: "jot it down"})
		q.Wake()
		waitFor(t, st, r.ID, models.StatusDone)
		var config struct {
			MCPServers map[string]map[string]string `json:"mcpServers"`
		}
		json.Unmarshal([]byte(readFile(t, agent.Workspace, "mcp-copy.json")), &config)
		return config.MCPServers, systemPromptOf(t, agent)
	}

	// Off: nothing of it, even for the agent given it.
	servers, prompt := run(a)
	if _, ok := servers["notes"]; ok || strings.Contains(prompt, "# Notes") {
		t.Fatalf("a module that is off reached a run: %v\n%s", servers, prompt)
	}
	if err := st.SetModuleOn(ctx, "notes", true); err != nil {
		t.Fatal(err)
	}
	servers, prompt = run(a)
	if servers["notes"]["type"] != "http" || !strings.Contains(prompt, "# Notes\n\nYou can jot lines with jot.") {
		t.Fatalf("the module's tools and note: %v\n%s", servers, prompt)
	}
	if args := readFile(t, a.Workspace, "args.txt"); !strings.Contains(args, "mcp__notes") {
		t.Errorf("its tools aren't allowed: %s", args)
	}
	// An agent that wasn't given it gets nothing, as the module wants.
	servers, prompt = run(other)
	if _, ok := servers["notes"]; ok || strings.Contains(prompt, "# Notes") {
		t.Fatalf("an agent not given the module got it: %v", servers)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(ended) != 3 || ended[2].AgentID != other.ID || ended[2].Status != models.StatusDone || ended[2].Result != "Drafted post.md." {
		t.Fatalf("the runs it heard end: %+v", ended)
	}
}

// What a module starts through the office is a run like any other, on the
// conversation's first run.
func TestModuleOfficeStartsRuns(t *testing.T) {
	ctx := context.Background()
	st, q := start(t)
	a, _ := st.CreateAgent(ctx, writer, "")
	o := q.Office()
	first, err := o.StartRun(ctx, models.Run{AgentID: a.ID, UserID: 3, Prompt: "Draft the post"})
	if err != nil || first.Status != models.StatusQueued || first.UserID != 3 {
		t.Fatalf("%+v, %v", first, err)
	}
	reply, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, ParentID: first.ID, Prompt: "Shorter"})
	again, err := o.StartRun(ctx, models.Run{AgentID: a.ID, ParentID: reply.ID, Prompt: "And a title"})
	if err != nil || again.ParentID != first.ID {
		t.Fatalf("a run on a reply: %+v, %v", again, err)
	}
	for _, bad := range []models.Run{{AgentID: "nobody", Prompt: "x"}, {AgentID: a.ID, Prompt: "  "}} {
		if _, err := o.StartRun(ctx, bad); err == nil {
			t.Errorf("%+v started", bad)
		}
	}
	if _, err := o.Agent(ctx, "nobody"); err != module.ErrNotFound {
		t.Errorf("an agent that isn't there: %v", err)
	}
}
