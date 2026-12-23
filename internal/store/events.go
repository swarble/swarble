package store

import (
	"context"

	"github.com/swarble/swarble/internal/models"
)

// AddEvent saves a step of run runID: kind is models.EventText or
// models.EventTool.
func (s *Store) AddEvent(ctx context.Context, runID int64, kind, text string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO run_events (run_id, kind, text, created_at) VALUES (?, ?, ?, ?)",
		runID, kind, text, now())
	return err
}

// Events returns the steps of run runID, in order.
func (s *Store) Events(ctx context.Context, runID int64) ([]models.Event, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT id, run_id, kind, text, created_at FROM run_events WHERE run_id = ? ORDER BY id", runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []models.Event{}
	for rows.Next() {
		var e models.Event
		if err := rows.Scan(&e.ID, &e.RunID, &e.Kind, &e.Text, &e.CreatedAt); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}
