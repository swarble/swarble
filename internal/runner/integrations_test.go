package runner

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/integrations"
	"github.com/swarble/swarble/internal/models"
)

// A run gets its integrations' MCP servers, which Swarble serves, by their
// addresses alone, beside the agent's own and the browser's.
func TestIntegrationServers(t *testing.T) {
	folder, dir := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(folder, models.MCPFile), []byte(`{"mcpServers":{"docs":{"command":"docs-mcp"}}}`), 0o600)
	job := Job{
		Agent:        models.Agent{Folder: folder, MCPServers: []string{"docs"}, Tools: []string{"read"}},
		Dir:          dir,
		Access:       models.DefaultAccess,
		Integrations: map[string]string{"acme-jira": "http://127.0.0.1:4100/k1/acme-jira", "team-calendar": "http://127.0.0.1:4100/k1/team-calendar"},
	}
	path, err := mcpConfig(job)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(path, filepath.Join(dir, StateFolder)) {
		t.Errorf("the run's MCP servers are in %s", path)
	}
	var config struct {
		MCPServers map[string]map[string]any `json:"mcpServers"`
	}
	data, _ := os.ReadFile(path)
	json.Unmarshal(data, &config)
	if config.MCPServers["acme-jira"]["type"] != "http" || config.MCPServers["acme-jira"]["url"] != "http://127.0.0.1:4100/k1/acme-jira" ||
		config.MCPServers["docs"]["command"] != "docs-mcp" || len(config.MCPServers) != 3 {
		t.Errorf("mcp.json = %s", data)
	}
	if allowed := claudeAllowed(job); !slices.Equal(allowed, []string{"mcp__docs", "mcp__acme-jira", "mcp__team-calendar"}) {
		t.Errorf("allowed = %q", allowed)
	}

	oc, err := openCodeConfig(job)
	if err != nil {
		t.Fatal(err)
	}
	servers := oc["mcp"].(map[string]any)["servers"].(map[string]any)
	if s := servers["team-calendar"].(map[string]any); s["type"] != "remote" || s["url"] != "http://127.0.0.1:4100/k1/team-calendar" {
		t.Errorf("opencode's servers = %v", servers)
	}
}

func TestSystemPromptIntegrations(t *testing.T) {
	a := models.Agent{Name: "Support", Tools: []string{"read"}}
	if p := systemPrompt(a, briefing{}); strings.Contains(p, "# Integrations") {
		t.Errorf("an agent without integrations is told of them:\n%s", p)
	}
	p := systemPrompt(a, briefing{tools: []string{"Jira (Acme Jira): you work on https://acme.atlassian.net."}})
	if !strings.Contains(p, "# Integrations") || !strings.Contains(p, "- Jira (Acme Jira): you work on https://acme.atlassian.net.") ||
		!strings.Contains(p, "you never see their tokens") {
		t.Errorf("prompt:\n%s", p)
	}
}

// A run of an agent with integrations gets their tools, served by Swarble
// for that run only, and is told of them; the secrets stay out of the run.
func TestRunWithIntegrations(t *testing.T) {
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
	mail, err := st.AddIntegration(ctx, models.Integration{Type: "email", Name: "Support inbox", Values: map[string]string{"address": "ada@acme.com"},
		Secrets: map[string]string{"password": "app-pass-1234"}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	a := writer
	a.Integrations = []string{mail.ID, "removed-since"}
	a, _ = st.CreateAgent(ctx, a, "")
	run, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "answer the new mail"})
	q.Wake()
	run = waitFor(t, st, run.ID, models.StatusDone)

	var config struct {
		MCPServers map[string]map[string]string `json:"mcpServers"`
	}
	json.Unmarshal([]byte(readFile(t, a.Workspace, "mcp-copy.json")), &config)
	url := config.MCPServers[mail.ID]["url"]
	// Its integration's, and Swarble's own.
	if config.MCPServers[mail.ID]["type"] != "http" || !strings.HasPrefix(url, "http://127.0.0.1:") || len(config.MCPServers) != 2 ||
		config.MCPServers["swarble"]["type"] != "http" {
		t.Fatalf("the run's MCP servers: %+v", config)
	}
	args := readFile(t, a.Workspace, "args.txt")
	// Artifacts are off, as Swarble runs unless SWARBLE_ARTIFACTS=1: it isn't told of them.
	if !strings.Contains(args, "# Integrations") || strings.Contains(args, "# Artifacts") || strings.Contains(args, "publish_artifact") || !strings.Contains(args, "Email (Support inbox): you work in the mailbox ada@acme.com") ||
		!strings.Contains(args, "--allowedTools=") || !strings.Contains(args, "mcp__"+mail.ID) {
		t.Errorf("args:\n%s", args)
	}
	for _, f := range []string{"args.txt", "env.txt", "mcp-copy.json"} {
		if strings.Contains(readFile(t, a.Workspace, f), "app-pass-1234") {
			t.Errorf("the password is in the run's %s", f)
		}
	}
	// Once the run has ended, nothing answers at the address it had.
	res, err := http.Post(url, "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	if err != nil || res.StatusCode != http.StatusNotFound {
		t.Errorf("after the run: %v, %v", res, err)
	}
}
