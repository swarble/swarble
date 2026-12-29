package server

import (
	"net/http"
	"slices"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

func TestAgents(t *testing.T) {
	o := newOffice(t, testUI)

	for name, body := range map[string]string{
		"agent without a name":        `{"name":"  "}`,
		"model that is a flag":        `{"name":"Writer","model":"--dangerously-skip-permissions"}`,
		"tool it can't be given":      `{"name":"Writer","tools":["read","RemoteTrigger"]}`,
		"Claude Code with OpenAI":     `{"name":"Writer","runner":"claude","provider":"openai"}`,
		"opencode without a model":    `{"name":"Writer","runner":"opencode","provider":"google"}`,
		"opencode with OpenAI's model": `{"name":"Writer","runner":"opencode","provider":"openai","model":"gpt-5.2"}`,
		"face that isn't one":         `{"name":"Writer","avatar":"../f01"}`,
		"color that isn't one":        `{"name":"Writer","color":"chartreuse"}`,
		"template that doesn't exist": `{"name":"Writer","template":"nothing"}`,
		"body that isn't JSON":        `not JSON`,
	} {
		if w := o.do(o.member, "POST", "/api/agents", body, nil); w.Code != http.StatusBadRequest && w.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 400 or 404", name, w.Code)
		}
	}

	var agent models.Agent
	if w := o.do(o.member, "POST", "/api/agents", `{"name":" Writer ","title":"Content writer","model":"sonnet","tools":["Read","web"]}`, &agent); w.Code != http.StatusCreated {
		t.Fatalf("create: status %d: %s", w.Code, w.Body)
	}
	if agent.ID != "writer" || agent.Name != "Writer" || agent.Runner != models.RunnerClaude || agent.Provider != models.ProviderAnthropic ||
		agent.Workspace == "" || !slices.Equal(agent.Tools, []string{"read", "web"}) {
		t.Fatalf("created %+v", agent)
	}

	var reviewer models.Agent
	body := `{"name":"Code Reviewer","template":"code-reviewer","runner":"opencode","provider":"google","model":"gemini-2.5-pro","tools":["read","write","run","web"]}`
	if w := o.do(o.member, "POST", "/api/agents", body, &reviewer); w.Code != http.StatusCreated || len(reviewer.Skills) != 2 || reviewer.Model != "gemini-2.5-pro" {
		t.Fatalf("from a template: status %d: %s", w.Code, w.Body)
	}

	// The writer asked something, and waits for the answer.
	run, _ := o.st.CreateRun(t.Context(), models.Run{AgentID: "writer", UserID: o.sam.ID, Prompt: "draft the launch post"})
	o.st.StartRun(t.Context(), run.ID)
	run.Status, run.Result, run.Asking = models.StatusDone, "For which launch?", true
	o.st.FinishRun(t.Context(), run, asks(run))
	var agents []agentJSON
	o.do(o.member, "GET", "/api/agents", "", &agents)
	if len(agents) != 2 || agents[0].ID != "code-reviewer" || agents[0].LastRun != nil || agents[1].LastRun == nil || agents[1].LastRun.UserName != "Sam Lee" {
		t.Fatalf("agents %+v", agents)
	}
	if agents[0].Asking == nil || len(agents[0].Asking) != 0 || len(agents[1].Asking) != 1 || agents[1].Asking[0].ID != run.ID {
		t.Fatalf("questions waiting: %+v and %+v, want none and the writer's run", agents[0].Asking, agents[1].Asking)
	}

	var picky models.Agent
	body = `{"name":"Picky","template":"code-reviewer","skills":["pull-request-review"]}`
	if w := o.do(o.member, "POST", "/api/agents", body, &picky); w.Code != http.StatusCreated || !slices.Equal(picky.Skills, []string{"pull-request-review"}) {
		t.Fatalf("from a template, with one of its skills: status %d: %s", w.Code, w.Body)
	}

	if w := o.do(o.member, "PUT", "/api/agents/writer", `{"name":"Writer","title":"Editor","avatar":"f07","color":"teal"}`, &agent); w.Code != http.StatusOK ||
		agent.Title != "Editor" || agent.Avatar != "f07" || agent.Color != "teal" {
		t.Fatalf("update: status %d: %s", w.Code, w.Body)
	}
	if !slices.Equal(agent.Tools, models.DefaultTools) {
		t.Fatalf("agent saved without tools has %v, want the default ones", agent.Tools)
	}
	if w := o.do(o.member, "PUT", "/api/agents/nobody", `{"name":"Nobody"}`, nil); w.Code != http.StatusNotFound {
		t.Fatalf("update of a missing agent: status %d, want 404", w.Code)
	}
	if w := o.do(o.member, "GET", "/api/agents/..", "", nil); w.Code != http.StatusNotFound {
		t.Fatalf("agent ID that is a path: status %d, want 404", w.Code)
	}

	if w := o.do(o.admin, "DELETE", "/api/agents/writer", "", nil); w.Code != http.StatusNoContent {
		t.Fatalf("delete: status %d", w.Code)
	}
	if w := o.do(o.member, "GET", "/api/agents/writer", "", nil); w.Code != http.StatusNotFound {
		t.Fatalf("deleted agent: status %d, want 404", w.Code)
	}
}

// An agent's context window stays as it is when an update leaves it out,
// as a client older than the field does.
func TestContextWindow(t *testing.T) {
	o := newOffice(t, testUI)
	var a models.Agent
	o.do(o.member, "POST", "/api/agents", `{"name":"Local","runner":"opencode","provider":"ollama","model":"qwen3:8b","context_window":65536}`, &a)
	if a.ContextWindow != 65536 || a.Window() != 65536 {
		t.Fatalf("agent %+v", a)
	}
	o.do(o.member, "PUT", "/api/agents/local", `{"name":"Local","runner":"opencode","provider":"ollama","model":"qwen3:8b"}`, &a)
	if a.ContextWindow != 65536 {
		t.Fatalf("an update without it changed it: %d", a.ContextWindow)
	}
	o.do(o.member, "PUT", "/api/agents/local", `{"name":"Local","runner":"opencode","provider":"ollama","model":"qwen3:8b","context_window":0}`, &a)
	if a.ContextWindow != 0 || a.Window() != 32_000 {
		t.Fatalf("cleared: %d", a.ContextWindow)
	}
	if w := o.do(o.member, "PUT", "/api/agents/local", `{"name":"Local","runner":"opencode","provider":"ollama","model":"qwen3:8b","context_window":12}`, nil); w.Code != 400 {
		t.Fatalf("a window of 12 tokens: status %d", w.Code)
	}
}
