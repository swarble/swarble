package store

import (
	"context"
	"slices"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

// finish ends run r as done, with session and result.
func finish(t *testing.T, s *Store, r models.Run, session, result string, asking bool) {
	t.Helper()
	ctx := context.Background()
	if ok, err := s.StartRun(ctx, r.ID); !ok || err != nil {
		t.Fatalf("start run %d: %v, %v", r.ID, ok, err)
	}
	r.Status, r.SessionID, r.Result, r.Asking = models.StatusDone, session, result, asking
	if err := s.FinishRun(ctx, r, asks(r)); err != nil {
		t.Fatal(err)
	}
}

func TestHandoffs(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	alex, _ := s.CreateUser(ctx, models.User{Name: "Alex Morgan", Email: "alex@example.com", Role: models.RoleAdmin}, "correct horse battery")
	a, _ := s.CreateAgent(ctx, writer, "")
	b, _ := s.CreateAgent(ctx, models.Agent{Name: "Analyst", Runner: models.RunnerClaude, Provider: models.ProviderAnthropic}, "")

	root, _ := s.CreateRun(ctx, models.Run{AgentID: a.ID, UserID: alex.ID, Prompt: "write up May's numbers"})
	finish(t, s, root, "a1", "Gave the numbers to Analyst.", false)

	given, h, err := s.GiveWork(ctx, models.Handoff{RootID: root.ID, FromRun: root.ID, FromAgent: a.ID, ToAgent: b.ID, Depth: 1, Task: "sum up May"},
		models.Run{AgentID: b.ID, UserID: alex.ID, Prompt: "sum up May", Files: []string{"uploads/may.csv"}})
	if err != nil {
		t.Fatal(err)
	}
	if given.ParentID != root.ID || given.GivenBy != a.ID || given.UserName != "Alex Morgan" || given.Status != models.StatusQueued ||
		!slices.Equal(given.Files, []string{"uploads/may.csv"}) {
		t.Fatalf("the run given: %+v", given)
	}
	if h.Status != models.HandoffOpen || h.ToRun != given.ID || h.ID == 0 {
		t.Fatalf("the work given: %+v", h)
	}

	// The colleague's run is in the conversation, and in its activities too.
	conv, _ := s.Conversation(ctx, given.ID)
	if conv.ID != root.ID || len(conv.Replies) != 1 || conv.Replies[0].ID != given.ID || len(conv.Handoffs) != 1 || conv.Handoffs[0].ID != h.ID {
		t.Fatalf("conversation %+v", conv)
	}
	for _, agent := range []string{a.ID, b.ID} {
		if runs, _ := s.Runs(ctx, agent, 10); len(runs) != 1 || runs[0].ID != root.ID {
			t.Fatalf("%s's conversations: %+v", agent, runs)
		}
	}
	if waiting, _ := s.Waiting(ctx); len(waiting[a.ID]) != 1 || len(waiting[b.ID]) != 0 {
		t.Fatalf("waiting %+v", waiting)
	}

	// Each agent continues a session of its own in the conversation.
	if session, _ := s.ConversationSession(ctx, root.ID, b.ID); session != "" {
		t.Fatalf("the colleague's session before it ran: %q", session)
	}
	finish(t, s, given, "b1", "Is it May 2026?", true)
	if session, _ := s.ConversationSession(ctx, root.ID, a.ID); session != "a1" {
		t.Fatalf("the writer's session: %q", session)
	}
	if session, _ := s.ConversationSession(ctx, root.ID, b.ID); session != "b1" {
		t.Fatalf("the analyst's session: %q", session)
	}
	// The colleague's question waits, though it isn't the conversation's
	// only run.
	if asking, _ := s.Asking(ctx); len(asking[b.ID]) != 1 || len(asking[a.ID]) != 0 {
		t.Fatalf("questions %+v", asking)
	}
	answer, _ := s.CreateRun(ctx, models.Run{AgentID: b.ID, UserID: alex.ID, ParentID: root.ID, Prompt: "yes"})
	finish(t, s, answer, "b1", "The sum is 42.", false)
	if runs, _ := s.AgentRunsSince(ctx, root.ID, b.ID, given.ID); len(runs) != 2 || runs[1].ID != answer.ID {
		t.Fatalf("the colleague's runs on it: %+v", runs)
	}

	if err := s.FinishHandoff(ctx, h.ID, "The sum is 42.", []string{"uploads/analyst/sum.md"}); err != nil {
		t.Fatal(err)
	}
	if done, _ := s.HandoffsWith(ctx, models.HandoffDone); len(done) != 1 || done[0].Answer != "The sum is 42." ||
		!slices.Equal(done[0].Made, []string{"uploads/analyst/sum.md"}) || done[0].FinishedAt == 0 {
		t.Fatalf("done %+v", done)
	}
	back := models.Run{AgentID: a.ID, UserID: alex.ID, ParentID: root.ID, Prompt: "The work you gave your colleague Analyst is back."}
	if err := s.GiveBack(ctx, []int64{h.ID}, &back); err != nil {
		t.Fatal(err)
	}
	list, _ := s.Handoffs(ctx, root.ID)
	if len(list) != 1 || list[0].Status != models.HandoffBack || list[0].BackRun == 0 {
		t.Fatalf("handoffs %+v", list)
	}
	backRun, _ := s.Run(ctx, list[0].BackRun)
	if backRun.AgentID != a.ID || backRun.ParentID != root.ID || !slices.Equal(backRun.BackFrom, []string{b.ID}) || backRun.Status != models.StatusQueued {
		t.Fatalf("the run that takes it back: %+v", backRun)
	}
	if waiting, _ := s.Waiting(ctx); len(waiting) != 0 {
		t.Fatalf("still waiting: %+v", waiting)
	}

	// Work stopped ends, and isn't waited for.
	other, _ := s.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "and June"})
	_, h2, _ := s.GiveWork(ctx, models.Handoff{RootID: other.ID, FromRun: other.ID, FromAgent: a.ID, ToAgent: b.ID, Depth: 1, Task: "sum up June"},
		models.Run{AgentID: b.ID, Prompt: "sum up June"})
	if err := s.StopHandoffs(ctx, []int64{h2.ID, h.ID}); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.Handoffs(ctx, other.ID); list[0].Status != models.HandoffStopped || list[0].FinishedAt == 0 {
		t.Fatalf("stopped work: %+v", list)
	}
	if list, _ := s.Handoffs(ctx, root.ID); list[0].Status != models.HandoffBack {
		t.Fatalf("work back was stopped too: %+v", list)
	}
	if waiting, _ := s.Waiting(ctx); len(waiting) != 0 {
		t.Fatalf("waiting for stopped work: %+v", waiting)
	}

	// Deleting the agent that started it deletes the conversation, with
	// what its colleague did in it.
	if err := s.DeleteAgent(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Run(ctx, given.ID); err != ErrNotFound {
		t.Fatalf("the colleague's run after the conversation went: %v", err)
	}
	if list, _ := s.Handoffs(ctx, root.ID); len(list) != 0 {
		t.Fatalf("handoffs after the conversation went: %+v", list)
	}
	if runs, _ := s.Runs(ctx, b.ID, 10); len(runs) != 0 {
		t.Fatalf("the colleague's conversations: %+v", runs)
	}
}
