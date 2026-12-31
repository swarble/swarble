package store

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

// An agent's team, budget and context window, which earlier versions had,
// count for nothing, and go from its AGENT.md once it is saved.
func TestFieldsOfEarlierVersions(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	a, err := s.CreateAgent(ctx, models.Agent{Name: "Lead", Runner: models.RunnerClaude, Provider: models.ProviderAnthropic}, "")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(a.Folder, models.AgentFile)
	old := "---\nname: Lead\nrunner: claude\nmanager: true\nreports_to: boss\nbudget: 12.5\ncontext_window: 65536\nmine: kept\n---\n\nYou lead.\n"
	if err := os.WriteFile(path, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	if a, err = s.Agent(ctx, a.ID); err != nil || a.Instructions != "You lead." || a.Window() != 200_000 {
		t.Fatalf("read: %+v, %v", a, err)
	}
	a.Secrets = []string{"K12USERNAME"}
	if a, err = s.UpdateAgent(ctx, a); err != nil || len(a.Secrets) != 1 {
		t.Fatalf("saved: %+v, %v", a, err)
	}
	file, _ := os.ReadFile(path)
	for _, gone := range []string{"manager", "reports_to", "budget", "context_window"} {
		if strings.Contains(string(file), gone) {
			t.Errorf("AGENT.md still has %s:\n%s", gone, file)
		}
	}
	if !strings.Contains(string(file), "mine: kept") || !strings.Contains(string(file), "secrets:\n- K12USERNAME") {
		t.Errorf("AGENT.md:\n%s", file)
	}
}

func TestBudget(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	// What runs cost this month, and the company's budget.
	if b, err := s.Budget(ctx); b != 0 || err != nil {
		t.Fatalf("no budget: %v, %v", b, err)
	}
	s.SetBudget(ctx, 99.5)
	if b, _ := s.Budget(ctx); b != 99.5 {
		t.Fatalf("budget %v", b)
	}
	for _, cost := range []float64{0.25, 1} {
		r, _ := s.CreateRun(ctx, models.Run{AgentID: "researcher", Prompt: "x"})
		s.StartRun(ctx, r.ID)
		r.Status, r.CostUSD = models.StatusDone, cost
		s.FinishRun(ctx, r, asks(r))
	}
	s.CreateRun(ctx, models.Run{AgentID: "writer", Prompt: "not started"})
	spent, since, err := s.Spent(ctx)
	if err != nil || spent["researcher"] != 1.25 || len(spent) != 1 || since == 0 {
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
