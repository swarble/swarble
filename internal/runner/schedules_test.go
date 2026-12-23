package runner

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/swarble/swarble/internal/models"
)

func TestScheduleRuns(t *testing.T) {
	ctx := context.Background()
	st, q := start(t, NewClaude(fakeTool(t, "claude", claudeDone)))
	a, _ := st.CreateAgent(ctx, writer, "")
	// Due a minute ago: as if Swarble was stopped then.
	sc, err := st.CreateSchedule(ctx, models.Schedule{AgentID: a.ID, Prompt: "sum up the week", Cron: "0 9 * * 1", Timezone: "UTC",
		Enabled: true, NextRunAt: time.Now().Add(-time.Minute).UnixMilli()})
	if err != nil {
		t.Fatal(err)
	}
	q.Wake()

	var run models.Run
	deadline := time.Now().Add(10 * time.Second)
	for {
		if sc, _ = st.Schedule(ctx, sc.ID); sc.LastRun != nil {
			run = waitFor(t, st, sc.LastRun.ID, models.StatusDone)
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the schedule that was due didn't run")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if run.ScheduleID != sc.ID || run.Prompt != "sum up the week" {
		t.Errorf("the scheduled run: %+v", run)
	}
	// It runs next on Monday at 9:00, once.
	next := time.UnixMilli(sc.NextRunAt).UTC()
	if next.Weekday() != time.Monday || next.Hour() != 9 || !next.After(time.Now()) {
		t.Errorf("next run at %s", next)
	}
	if runs, _ := st.Runs(ctx, a.ID, 10); len(runs) != 1 {
		t.Errorf("%d runs, want 1", len(runs))
	}

	// A paused schedule doesn't run, even when it was due.
	sc.Enabled, sc.NextRunAt = false, 0
	st.UpdateSchedule(ctx, sc)
	if due, _ := st.DueSchedules(ctx, time.Now().Add(365*24*time.Hour).UnixMilli()); len(due) != 0 {
		t.Errorf("a paused schedule is due: %+v", due)
	}
}

func TestRunnerOff(t *testing.T) {
	ctx := context.Background()
	st, q := start(t, NewClaude(fakeTool(t, "claude", claudeDone)))
	a, _ := st.CreateAgent(ctx, writer, "")
	st.SetRunnerOn(ctx, models.RunnerClaude, false)
	run, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "draft the launch post"})
	q.Wake()
	if run = waitFor(t, st, run.ID, models.StatusFailed); !strings.Contains(run.Error, "Claude Code is turned off") {
		t.Errorf("error %q", run.Error)
	}

	st.SetRunnerOn(ctx, models.RunnerClaude, true)
	run, _ = st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "draft the launch post"})
	q.Wake()
	waitFor(t, st, run.ID, models.StatusDone)
}
