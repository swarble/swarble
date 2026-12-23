package store

import (
	"context"
	"strings"

	"github.com/swarble/swarble/internal/models"
)

// Schedules are kept in the database. Each knows when it runs next
// (next_run_at), which the queue moves on each time it queues a run of it.

const scheduleColumns = "s.id, s.agent_id, s.skill, s.prompt, s.cron, s.timezone, s.enabled, s.next_run_at, s.created_by, COALESCE(u.name, ''), s.created_at, s.updated_at"

// scheduleFrom names the person who made each schedule beside it.
const scheduleFrom = " FROM schedules s LEFT JOIN users u ON u.id = s.created_by "

func scanSchedule(row scanner) (models.Schedule, error) {
	var sc models.Schedule
	err := row.Scan(&sc.ID, &sc.AgentID, &sc.Skill, &sc.Prompt, &sc.Cron, &sc.Timezone, &sc.Enabled, &sc.NextRunAt,
		&sc.CreatedBy, &sc.CreatedByName, &sc.CreatedAt, &sc.UpdatedAt)
	return sc, err
}

func (s *Store) querySchedules(ctx context.Context, query string, args ...any) ([]models.Schedule, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+scheduleColumns+scheduleFrom+query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []models.Schedule{}
	for rows.Next() {
		sc, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, sc)
	}
	return list, rows.Err()
}

// Schedules returns every agent's schedules, by agent and then oldest
// first, each with its latest run.
func (s *Store) Schedules(ctx context.Context) ([]models.Schedule, error) {
	list, err := s.querySchedules(ctx, "ORDER BY s.agent_id, s.id")
	if err != nil {
		return nil, err
	}
	return s.withLastRuns(ctx, list)
}

// AgentSchedules returns agent agentID's schedules, oldest first, each with
// its latest run.
func (s *Store) AgentSchedules(ctx context.Context, agentID string) ([]models.Schedule, error) {
	list, err := s.querySchedules(ctx, "WHERE s.agent_id = ? ORDER BY s.id", agentID)
	if err != nil {
		return nil, err
	}
	return s.withLastRuns(ctx, list)
}

// withLastRuns gives each of list its latest run.
func (s *Store) withLastRuns(ctx context.Context, list []models.Schedule) ([]models.Schedule, error) {
	if len(list) == 0 {
		return list, nil
	}
	ids := make([]any, len(list))
	for i, sc := range list {
		ids[i] = sc.ID
	}
	runs, err := s.queryRuns(ctx, "WHERE r.id IN (SELECT MAX(id) FROM runs WHERE schedule_id IN (?"+strings.Repeat(", ?", len(ids)-1)+") GROUP BY schedule_id)", ids...)
	if err != nil {
		return nil, err
	}
	for _, r := range runs {
		for i := range list {
			if list[i].ID == r.ScheduleID {
				list[i].LastRun = &r
			}
		}
	}
	return list, nil
}

// Schedule returns schedule id.
func (s *Store) Schedule(ctx context.Context, id int64) (models.Schedule, error) {
	sc, err := scanSchedule(s.db.QueryRowContext(ctx, "SELECT "+scheduleColumns+scheduleFrom+"WHERE s.id = ?", id))
	if err != nil {
		return sc, notFound(err)
	}
	list, err := s.withLastRuns(ctx, []models.Schedule{sc})
	if err != nil {
		return sc, err
	}
	return list[0], nil
}

// ScheduleCounts returns how many schedules each agent that has some has,
// by agent ID.
func (s *Store) ScheduleCounts(ctx context.Context) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT agent_id, COUNT(*) FROM schedules GROUP BY agent_id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		counts[id] = n
	}
	return counts, rows.Err()
}

// CreateSchedule saves new schedule sc, made by sc.CreatedBy, which runs
// next at sc.NextRunAt, and returns it.
func (s *Store) CreateSchedule(ctx context.Context, sc models.Schedule) (models.Schedule, error) {
	t := now()
	id, err := s.insert(ctx, `INSERT INTO schedules (agent_id, skill, prompt, cron, timezone, enabled, next_run_at, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sc.AgentID, sc.Skill, sc.Prompt, sc.Cron, sc.Timezone, sc.Enabled, sc.NextRunAt, sc.CreatedBy, t, t)
	if err != nil {
		return models.Schedule{}, err
	}
	return s.Schedule(ctx, id)
}

// UpdateSchedule saves what schedule sc.ID does and when (its Skill,
// Prompt, Cron, Timezone, Enabled and NextRunAt), and returns it.
func (s *Store) UpdateSchedule(ctx context.Context, sc models.Schedule) (models.Schedule, error) {
	ok, err := changed(s.db.ExecContext(ctx,
		"UPDATE schedules SET skill = ?, prompt = ?, cron = ?, timezone = ?, enabled = ?, next_run_at = ?, updated_at = ? WHERE id = ?",
		sc.Skill, sc.Prompt, sc.Cron, sc.Timezone, sc.Enabled, sc.NextRunAt, now(), sc.ID))
	if err != nil {
		return models.Schedule{}, err
	}
	if !ok {
		return models.Schedule{}, ErrNotFound
	}
	return s.Schedule(ctx, sc.ID)
}

// DeleteSchedule deletes schedule id. Its runs stay.
func (s *Store) DeleteSchedule(ctx context.Context, id int64) error {
	ok, err := changed(s.db.ExecContext(ctx, "DELETE FROM schedules WHERE id = ?", id))
	if err == nil && !ok {
		err = ErrNotFound
	}
	return err
}

// DueSchedules returns the schedules on that are due at t (Unix
// milliseconds), oldest first.
func (s *Store) DueSchedules(ctx context.Context, t int64) ([]models.Schedule, error) {
	return s.querySchedules(ctx, "WHERE s.enabled = 1 AND s.next_run_at > 0 AND s.next_run_at <= ? ORDER BY s.next_run_at, s.id", t)
}

// MoveSchedule sets when schedule id runs next to next, if it is still due
// at from. It reports false if it isn't: someone changed it meanwhile.
func (s *Store) MoveSchedule(ctx context.Context, id, from, next int64) (bool, error) {
	return changed(s.db.ExecContext(ctx, "UPDATE schedules SET next_run_at = ? WHERE id = ? AND next_run_at = ? AND enabled = 1", next, id, from))
}

// ScheduleBusy reports whether a run of schedule id is queued or running.
func (s *Store) ScheduleBusy(ctx context.Context, id int64) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM runs WHERE schedule_id = ? AND status IN (?, ?)",
		id, models.StatusQueued, models.StatusRunning).Scan(&n)
	return n > 0, err
}
