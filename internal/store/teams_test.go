package store

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

func TestTeamsAndBudgets(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	add := func(a models.Agent) models.Agent {
		t.Helper()
		a.Runner, a.Provider = models.RunnerClaude, models.ProviderAnthropic
		a, err := s.CreateAgent(ctx, a, "")
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	boss := add(models.Agent{Name: "Boss", Manager: true})
	lead := add(models.Agent{Name: "Lead", Manager: true, ReportsTo: boss.ID, Budget: 12.5})
	re := add(models.Agent{Name: "Researcher", ReportsTo: lead.ID})
	wr := add(models.Agent{Name: "Writer", ReportsTo: lead.ID})
	if !lead.Manager || lead.ReportsTo != boss.ID || lead.Budget != 12.5 {
		t.Fatalf("the lead as stored: %+v", lead)
	}
	file, _ := os.ReadFile(filepath.Join(lead.Folder, models.AgentFile))
	if !strings.Contains(string(file), "manager: true\nreports_to: boss\nbudget: 12.5\n") {
		t.Fatalf("its AGENT.md:\n%s", file)
	}
	// What it doesn't have isn't written.
	file, _ = os.ReadFile(filepath.Join(boss.Folder, models.AgentFile))
	if strings.Contains(string(file), "reports_to") || strings.Contains(string(file), "budget") {
		t.Fatalf("the boss's AGENT.md:\n%s", file)
	}

	// A manager no more: its team reports to its own manager.
	lead.Manager, lead.Budget = false, 0
	if _, err := s.UpdateAgent(ctx, lead); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{re.ID, wr.ID} {
		if a, _ := s.Agent(ctx, id); a.ReportsTo != boss.ID {
			t.Fatalf("%s reports to %q", id, a.ReportsTo)
		}
	}
	file, _ = os.ReadFile(filepath.Join(lead.Folder, models.AgentFile))
	if strings.Contains(string(file), "manager") || strings.Contains(string(file), "budget") {
		t.Fatalf("the lead's AGENT.md:\n%s", file)
	}
	// A manager deleted: those that reported to it report to nobody, as it did.
	if err := s.DeleteAgent(ctx, boss.ID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{lead.ID, re.ID, wr.ID} {
		if a, _ := s.Agent(ctx, id); a.ReportsTo != "" {
			t.Fatalf("%s reports to %q", id, a.ReportsTo)
		}
	}

	// What runs cost this month, and the company's budget.
	if b, err := s.Budget(ctx); b != 0 || err != nil {
		t.Fatalf("no budget: %v, %v", b, err)
	}
	s.SetBudget(ctx, 99.5)
	if b, _ := s.Budget(ctx); b != 99.5 {
		t.Fatalf("budget %v", b)
	}
	for _, cost := range []float64{0.25, 1} {
		r, _ := s.CreateRun(ctx, models.Run{AgentID: re.ID, Prompt: "x"})
		s.StartRun(ctx, r.ID)
		r.Status, r.CostUSD = models.StatusDone, cost
		s.FinishRun(ctx, r, asks(r))
	}
	s.CreateRun(ctx, models.Run{AgentID: wr.ID, Prompt: "not started"})
	spent, since, err := s.Spent(ctx)
	if err != nil || spent[re.ID] != 1.25 || len(spent) != 1 || since == 0 {
		t.Fatalf("spent %v since %d: %v", spent, since, err)
	}
}

// An agent that handed a task over doesn't wait for it.
func TestWaitingHandOver(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	root, _ := s.CreateRun(ctx, models.Run{AgentID: "writer", Prompt: "x"})
	for _, kind := range []string{models.HandoffWhole, models.HandoffQuestion} {
		s.GiveWork(ctx, models.Handoff{RootID: root.ID, Kind: kind, FromRun: root.ID, FromAgent: "writer", ToAgent: "analyst", Task: kind}, models.Run{AgentID: "analyst", Prompt: kind})
	}
	waiting, _ := s.Waiting(ctx)
	if len(waiting["writer"]) != 1 || waiting["writer"][0].Kind != models.HandoffQuestion {
		t.Fatalf("waiting: %+v", waiting)
	}
}
