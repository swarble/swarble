package runner

import (
	"cmp"
	"context"
	"log/slog"
	"time"

	"github.com/swarble/swarble/internal/models"
)

// queueDue queues a run of each schedule that is due, and moves it on to
// its next time. A schedule whose last run still goes skips this time, so
// that runs don't pile up, as does one whose agent can't spend more this
// month (see models.Budget); one due while Swarble was stopped runs once,
// as it starts.
func (q *Queue) queueDue(ctx context.Context) {
	t := time.Now()
	due, err := q.store.DueSchedules(ctx, t.UnixMilli())
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("list due schedules", "err", err)
		}
		return
	}
	for _, sc := range due {
		log := slog.With("schedule", sc.ID, "agent", sc.AgentID)
		var next int64
		if at, err := models.NextRun(sc.Cron, sc.Timezone, t); err == nil {
			next = at.UnixMilli()
		} else {
			log.Error("schedule can't run anymore", "err", err) // 0 stops it until someone saves it again
		}
		// Moved first: of two looks at once, one queues the run.
		if ok, err := q.store.MoveSchedule(ctx, sc.ID, sc.NextRunAt, next); err != nil || !ok {
			if err != nil {
				log.Error("move schedule", "err", err)
			}
			continue
		}
		if busy, err := q.store.ScheduleBusy(ctx, sc.ID); err != nil || busy {
			if busy {
				log.Info("schedule skipped: its last run still goes")
			}
			continue
		}
		// Once a budget is used up, schedules skip their times until it isn't.
		if agent, err := q.store.Agent(ctx, sc.AgentID); err == nil {
			if _, used, err := q.budgetLeft(ctx, agent); used != nil || err != nil {
				log.Info("schedule skipped", "why", cmp.Or(used, err))
				continue
			}
		}
		run, err := q.store.CreateRun(ctx, models.Run{AgentID: sc.AgentID, UserID: sc.CreatedBy, ScheduleID: sc.ID, Skill: sc.Skill, Prompt: sc.Prompt})
		if err != nil {
			log.Error("queue scheduled run", "err", err)
			continue
		}
		log.Info("scheduled run queued", "run", run.ID)
	}
}
