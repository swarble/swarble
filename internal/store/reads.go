package store

import (
	"context"

	"github.com/swarble/swarble/internal/models"
)

// Reads are up to when each person read what agents said (see Unread): what
// one agent said, or every agent (agent_id ""). Someone who never read
// anything has read what was said before they joined.

// MarkRead records that person userID read what agent agentID said, up to
// now: "" for every agent.
func (s *Store) MarkRead(ctx context.Context, userID int64, agentID string) error {
	if agentID == "" {
		// Reading everything leaves no agent's own mark behind it.
		if _, err := s.db.ExecContext(ctx, "DELETE FROM reads WHERE user_id = ? AND agent_id != ''", userID); err != nil {
			return err
		}
	}
	_, err := s.db.ExecContext(ctx, "INSERT INTO reads (user_id, agent_id, read_at) VALUES (?, ?, ?) ON CONFLICT (user_id, agent_id) DO UPDATE SET read_at = excluded.read_at",
		userID, agentID, now())
	return err
}

// Unread returns what each agent said that person userID hasn't read yet,
// by agent ID: its replies that ended after they last read it, and after
// since (when they joined). Swarble's own runs, such as the librarian's,
// say nothing to anyone.
func (s *Store) Unread(ctx context.Context, userID, since int64) (map[string]models.Unread, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT r.agent_id, COUNT(*), MIN(r.id) FROM runs r
		LEFT JOIN reads a ON a.user_id = ? AND a.agent_id = r.agent_id
		LEFT JOIN reads e ON e.user_id = ? AND e.agent_id = ''
		WHERE r.status = ? AND r.result != '' AND r.purpose = ''
			AND r.finished_at > MAX(?, COALESCE(a.read_at, 0), COALESCE(e.read_at, 0))
		GROUP BY r.agent_id`, userID, userID, models.StatusDone, since)
	if err != nil {
		return nil, err
	}
	unread := map[string]models.Unread{}
	for rows.Next() {
		var agent string
		var u models.Unread
		if err := rows.Scan(&agent, &u.Count, &u.RunID); err != nil {
			rows.Close()
			return nil, err
		}
		unread[agent] = u
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for agent, u := range unread {
		run, err := s.Run(ctx, u.RunID)
		if err != nil {
			return nil, err
		}
		u.RootID, u.Text = rootOf(run), clipRunes(run.Result, 300)
		unread[agent] = u
	}
	return unread, nil
}

// rootOf returns the first run of the conversation run is in.
func rootOf(run models.Run) int64 {
	if run.ParentID != 0 {
		return run.ParentID
	}
	return run.ID
}

// clipRunes cuts s to at most n characters.
func clipRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// ActiveRunsOfAll returns the runs queued or running, of every agent,
// oldest first.
func (s *Store) ActiveRunsOfAll(ctx context.Context) ([]models.Run, error) {
	return s.queryRuns(ctx, "WHERE r.status IN (?, ?) ORDER BY r.id", models.StatusQueued, models.StatusRunning)
}
