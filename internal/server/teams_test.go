package server

import (
	"net/http"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

func TestTeamsAndBudgets(t *testing.T) {
	o := newOffice(t, testUI)
	var lead, re models.Agent
	if w := o.do(o.member, "POST", "/api/agents", `{"name":"Lead","manager":true}`, &lead); w.Code != http.StatusCreated || !lead.Manager {
		t.Fatalf("a manager: status %d: %s", w.Code, w.Body)
	}
	for name, body := range map[string]string{
		"nobody":        `{"name":"Researcher","reports_to":"nobody"}`,
		"not a manager": `{"name":"Researcher","reports_to":"writer"}`,
	} {
		o.do(o.member, "POST", "/api/agents", `{"name":"Writer"}`, nil)
		if w := o.do(o.member, "POST", "/api/agents", body, nil); w.Code != http.StatusBadRequest {
			t.Errorf("reporting to %s: status %d", name, w.Code)
		}
	}
	if w := o.do(o.member, "POST", "/api/agents", `{"name":"Researcher","reports_to":"lead"}`, &re); w.Code != http.StatusCreated || re.ReportsTo != "lead" {
		t.Fatalf("on the lead's team: status %d: %s", w.Code, w.Body)
	}
	// Not to itself, nor round in a ring.
	if w := o.do(o.member, "PUT", "/api/agents/lead", `{"name":"Lead","manager":true,"reports_to":"lead"}`, nil); w.Code != http.StatusBadRequest {
		t.Errorf("reporting to itself: status %d", w.Code)
	}
	o.do(o.member, "PUT", "/api/agents/researcher", `{"name":"Researcher","manager":true,"reports_to":"lead"}`, nil)
	if w := o.do(o.member, "PUT", "/api/agents/lead", `{"name":"Lead","manager":true,"reports_to":"researcher"}`, nil); w.Code != http.StatusBadRequest {
		t.Errorf("a ring: status %d: %s", w.Code, w.Body)
	}

	// Only an admin sets a budget; a member saving the agent as it is may.
	if w := o.do(o.member, "PUT", "/api/agents/lead", `{"name":"Lead","manager":true,"budget":20}`, nil); w.Code != http.StatusForbidden {
		t.Errorf("a member's budget: status %d", w.Code)
	}
	if w := o.do(o.member, "POST", "/api/agents", `{"name":"Spender","budget":5}`, nil); w.Code != http.StatusForbidden {
		t.Errorf("a member's new agent with a budget: status %d", w.Code)
	}
	if w := o.do(o.admin, "PUT", "/api/agents/lead", `{"name":"Lead","manager":true,"budget":-1}`, nil); w.Code != http.StatusBadRequest {
		t.Errorf("a budget below 0: status %d", w.Code)
	}
	if w := o.do(o.admin, "PUT", "/api/agents/lead", `{"name":"Lead","manager":true,"budget":20.004}`, &lead); w.Code != http.StatusOK || lead.Budget != 20 {
		t.Fatalf("an admin's budget: status %d: %s", w.Code, w.Body)
	}
	if w := o.do(o.member, "PUT", "/api/agents/lead", `{"name":"Lead","title":"Runs the team","manager":true,"budget":20}`, &lead); w.Code != http.StatusOK || lead.Title != "Runs the team" {
		t.Fatalf("a member's edit: status %d: %s", w.Code, w.Body)
	}

	// The company's budget, and what agents spent this month.
	run, _ := o.st.CreateRun(t.Context(), models.Run{AgentID: "lead", Prompt: "x"})
	o.st.StartRun(t.Context(), run.ID)
	run.Status, run.CostUSD = models.StatusDone, 1.5
	o.st.FinishRun(t.Context(), run, asks(run))
	if w := o.do(o.member, "PUT", "/api/budget", `{"budget":50}`, nil); w.Code != http.StatusForbidden {
		t.Errorf("a member's company budget: status %d", w.Code)
	}
	var b models.Budget
	if w := o.do(o.admin, "PUT", "/api/budget", `{"budget":50}`, &b); w.Code != http.StatusOK || b.Budget != 50 || b.Spent != 1.5 || b.Since == 0 {
		t.Fatalf("the company's budget: status %d: %s", w.Code, w.Body)
	}
	if w := o.do(o.member, "GET", "/api/budget", "", &b); w.Code != http.StatusOK || b.Budget != 50 {
		t.Fatalf("the budget, as a member sees it: status %d: %s", w.Code, w.Body)
	}
	var agents []agentJSON
	o.do(o.member, "GET", "/api/agents", "", &agents)
	for _, a := range agents {
		if a.ID == "lead" && a.Spent != 1.5 {
			t.Fatalf("the lead spent %v", a.Spent)
		}
	}
}
