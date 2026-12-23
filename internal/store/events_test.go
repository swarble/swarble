package store

import (
	"context"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

func TestEvents(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	a, _ := s.CreateAgent(ctx, writer, "")
	run, _ := s.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "draft the launch post"})

	s.AddEvent(ctx, run.ID, models.EventTool, "Write post.md")
	s.AddEvent(ctx, run.ID, models.EventText, "Drafted.")
	events, err := s.Events(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].Kind != models.EventTool || events[0].Text != "Write post.md" {
		t.Fatalf("events %+v", events)
	}

	// Deleting the agent deletes its runs' events.
	s.DeleteAgent(ctx, a.ID)
	if events, _ := s.Events(ctx, run.ID); len(events) != 0 {
		t.Fatalf("events of a deleted run: %+v", events)
	}
}
