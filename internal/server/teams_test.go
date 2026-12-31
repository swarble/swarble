package server

import (
	"net/http"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

func TestBudget(t *testing.T) {
	o := newOffice(t, testUI)
	o.do(o.member, "POST", "/api/agents", `{"name":"Lead"}`, nil)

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
