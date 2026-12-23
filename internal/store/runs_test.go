package store

import (
	"context"
	"errors"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

func TestRuns(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	a, _ := s.CreateAgent(ctx, writer, "")

	first, err := s.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "draft the launch post"})
	if err != nil {
		t.Fatal(err)
	}
	second, _ := s.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "and the newsletter"})
	if first.Status != models.StatusQueued {
		t.Fatalf("new run is %q, want queued", first.Status)
	}
	queued, _ := s.QueuedRuns(ctx)
	if len(queued) != 2 || queued[0].ID != first.ID {
		t.Fatalf("queued %+v, want both, oldest first", queued)
	}

	if ok, err := s.StartRun(ctx, first.ID); !ok || err != nil {
		t.Fatalf("start: %v, %v", ok, err)
	}
	if ok, _ := s.StartRun(ctx, first.ID); ok {
		t.Fatal("a run started twice")
	}
	if ok, _ := s.StopQueuedRun(ctx, first.ID); ok {
		t.Fatal("stopped a running run as if it were queued")
	}
	if ok, _ := s.StopQueuedRun(ctx, second.ID); !ok {
		t.Fatal("couldn't stop a queued run")
	}

	first.Status, first.Result, first.SessionID, first.CostUSD = models.StatusDone, "Drafted.", "s1", 0.25
	first.Made = []string{"launch.md", "images/hero.svg"}
	if err := s.FinishRun(ctx, first, asks(first)); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Run(ctx, first.ID)
	if got.Status != models.StatusDone || got.Result != "Drafted." || got.SessionID != "s1" || got.FinishedAt == 0 || len(got.Made) != 2 || got.Made[1] != "images/hero.svg" {
		t.Fatalf("finished run %+v", got)
	}
	if got.ScheduleCron != "" {
		t.Fatalf("a run someone started has a schedule: %q", got.ScheduleCron)
	}

	// A run of a schedule says when the schedule runs.
	sc, err := s.CreateSchedule(ctx, models.Schedule{AgentID: a.ID, Prompt: "tell a joke", Cron: "0 * * * *", Timezone: "Europe/Istanbul", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	byItself, _ := s.CreateRun(ctx, models.Run{AgentID: a.ID, ScheduleID: sc.ID, Prompt: sc.Prompt})
	if byItself.ScheduleCron != "0 * * * *" || byItself.ScheduleTimezone != "Europe/Istanbul" {
		t.Fatalf("run of a schedule %+v", byItself)
	}
	s.CreateRun(ctx, models.Run{AgentID: a.ID, ScheduleID: sc.ID, Prompt: sc.Prompt})

	runs, _ := s.Runs(ctx, a.ID, 10)
	if len(runs) != 4 || runs[2].ID != second.ID {
		t.Fatalf("runs %+v, want all four, newest first", runs)
	}

	// Deleting the agent deletes its runs.
	s.DeleteAgent(ctx, a.ID)
	if _, err := s.Run(ctx, first.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("run of a deleted agent: %v, want ErrNotFound", err)
	}
}

func TestFailUnfinishedRuns(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	a, _ := s.CreateAgent(ctx, writer, "")
	running, _ := s.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "one"})
	queued, _ := s.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "two"})
	s.StartRun(ctx, running.ID)

	if n, err := s.FailUnfinishedRuns(ctx); n != 1 || err != nil {
		t.Fatalf("failed %d runs, %v; want 1", n, err)
	}
	if r, _ := s.Run(ctx, running.ID); r.Status != models.StatusFailed || r.Error == "" {
		t.Fatalf("interrupted run %+v, want failed with a reason", r)
	}
	if r, _ := s.Run(ctx, queued.ID); r.Status != models.StatusQueued {
		t.Fatalf("queued run is %q, want still queued", r.Status)
	}
}

func TestReplies(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	alex, _ := s.CreateUser(ctx, models.User{Name: "Alex Morgan", Email: "alex@example.com", Role: models.RoleAdmin}, "correct horse battery")
	a, _ := s.CreateAgent(ctx, writer, "")
	b, _ := s.CreateAgent(ctx, models.Agent{Name: "Analyst"}, "")

	first, _ := s.CreateRun(ctx, models.Run{AgentID: a.ID, UserID: alex.ID, Prompt: "draft the launch post"})
	if first.UserName != "Alex Morgan" {
		t.Fatalf("run %+v, want it given by Alex Morgan", first)
	}
	// No session yet: there is nothing to continue.
	if session, err := s.ConversationSession(ctx, first.ID, a.ID); session != "" || err != nil {
		t.Fatalf("session of a new run: %q, %v", session, err)
	}
	s.StartRun(ctx, first.ID)
	first.Status, first.SessionID = models.StatusDone, "s1"
	s.FinishRun(ctx, first, asks(first))

	reply, _ := s.CreateRun(ctx, models.Run{AgentID: a.ID, UserID: alex.ID, ParentID: first.ID, Prompt: "shorter, please"})
	if session, _ := s.ConversationSession(ctx, first.ID, a.ID); session != "s1" {
		t.Fatalf("session to continue: %q, want s1", session)
	}
	s.StartRun(ctx, reply.ID)
	reply.Status, reply.SessionID = models.StatusDone, "s2" // a runner may fork it
	s.FinishRun(ctx, reply, asks(reply))
	if session, _ := s.ConversationSession(ctx, first.ID, a.ID); session != "s2" {
		t.Fatalf("session to continue: %q, want the latest, s2", session)
	}

	other, _ := s.CreateRun(ctx, models.Run{AgentID: b.ID, Prompt: "sum up the numbers"})
	runs, _ := s.Runs(ctx, a.ID, 10)
	if len(runs) != 1 || runs[0].ID != first.ID || len(runs[0].Replies) != 1 || runs[0].Replies[0].ID != reply.ID {
		t.Fatalf("conversations %+v, want the first run with its reply", runs)
	}
	for _, id := range []int64{first.ID, reply.ID} {
		if c, err := s.Conversation(ctx, id); err != nil || c.ID != first.ID || len(c.Replies) != 1 || c.LastID != reply.ID {
			t.Fatalf("conversation of run %d: %+v, %v; want the first run with its reply", id, c, err)
		}
	}
	if _, err := s.Conversation(ctx, 99); err != ErrNotFound {
		t.Fatalf("conversation of a missing run: %v, want ErrNotFound", err)
	}
	last, _ := s.LastRuns(ctx)
	if last[a.ID].ID != reply.ID || last[b.ID].ID != other.ID {
		t.Fatalf("last runs %+v", last)
	}

	// The runs of someone who is gone stay, without a name.
	s.CreateUser(ctx, models.User{Name: "Second Admin", Email: "admin2@example.com", Role: models.RoleAdmin}, "correct horse battery")
	if err := s.DeleteUser(ctx, alex.ID); err != nil {
		t.Fatal(err)
	}
	if r, _ := s.Run(ctx, first.ID); r.UserName != "" || r.UserID != alex.ID {
		t.Fatalf("run of someone gone: %+v", r)
	}
}
