package store

import (
	"context"
	"strings"

	"github.com/swarble/swarble/internal/models"
)

const handoffColumns = "id, root_id, kind, from_run, from_agent, to_agent, to_run, depth, task, status, answer, made, back_run, created_at, finished_at"

func scanHandoff(row scanner) (models.Handoff, error) {
	var h models.Handoff
	var made string
	err := row.Scan(&h.ID, &h.RootID, &h.Kind, &h.FromRun, &h.FromAgent, &h.ToAgent, &h.ToRun, &h.Depth, &h.Task, &h.Status, &h.Answer, &made,
		&h.BackRun, &h.CreatedAt, &h.FinishedAt)
	h.Made = lines(made)
	return h, err
}

func (s *Store) queryHandoffs(ctx context.Context, query string, args ...any) ([]models.Handoff, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+handoffColumns+" FROM handoffs "+query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []models.Handoff{}
	for rows.Next() {
		h, err := scanHandoff(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, h)
	}
	return list, rows.Err()
}

// GiveWork records that run h.FromRun of agent h.FromAgent passed agent
// h.ToAgent work of kind h.Kind (a part if it is ""), in the conversation of
// first run h.RootID, h.Depth steps from what a person or a schedule
// started, and queues run, the colleague's first run on it. It returns the
// run and the handoff, which is open.
func (s *Store) GiveWork(ctx context.Context, h models.Handoff, run models.Run) (models.Run, models.Handoff, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return models.Run{}, models.Handoff{}, err
	}
	defer tx.Rollback() // if it didn't commit
	run.ParentID = h.RootID
	if h.ToRun, err = insertRun(ctx, tx, run); err != nil {
		return models.Run{}, models.Handoff{}, err
	}
	h.Status, h.CreatedAt = models.HandoffOpen, now()
	if h.Kind == "" {
		h.Kind = models.HandoffPart
	}
	if h.ID, err = insertID(tx.ExecContext(ctx,
		"INSERT INTO handoffs (root_id, kind, from_run, from_agent, to_agent, to_run, depth, task, status, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		h.RootID, h.Kind, h.FromRun, h.FromAgent, h.ToAgent, h.ToRun, h.Depth, h.Task, h.Status, h.CreatedAt)); err != nil {
		return models.Run{}, models.Handoff{}, err
	}
	if err := tx.Commit(); err != nil {
		return models.Run{}, models.Handoff{}, err
	}
	run, err = s.Run(ctx, h.ToRun)
	return run, h, err
}

// Handoffs returns the work given in the conversation of first run rootID,
// oldest first.
func (s *Store) Handoffs(ctx context.Context, rootID int64) ([]models.Handoff, error) {
	return s.queryHandoffs(ctx, "WHERE root_id = ? ORDER BY id", rootID)
}

// HandoffsWith returns every piece of work with status, oldest first.
func (s *Store) HandoffsWith(ctx context.Context, status string) ([]models.Handoff, error) {
	return s.queryHandoffs(ctx, "WHERE status = ? ORDER BY id", status)
}

// Waiting returns the work agents passed and wait for, by the ID of the
// agent that passed it, oldest first: the colleague is on it, or the agent
// waits for its other colleagues to be done too. Work stopped isn't waited
// for, nor a task handed over.
func (s *Store) Waiting(ctx context.Context) (map[string][]models.Handoff, error) {
	list, err := s.queryHandoffs(ctx, "WHERE status IN (?, ?) AND kind != ? ORDER BY id", models.HandoffOpen, models.HandoffDone, models.HandoffWhole)
	if err != nil {
		return nil, err
	}
	waiting := map[string][]models.Handoff{}
	for _, h := range list {
		waiting[h.FromAgent] = append(waiting[h.FromAgent], h)
	}
	return waiting, nil
}

// FinishHandoff records that the colleague is done with open work id: what
// goes back to the agent that gave it (answer), and the files it made on
// it, as copied into that agent's workspace.
func (s *Store) FinishHandoff(ctx context.Context, id int64, answer string, made []string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE handoffs SET status = ?, answer = ?, made = ?, finished_at = ? WHERE id = ? AND status = ?",
		models.HandoffDone, answer, strings.Join(made, "\n"), now(), id, models.HandoffOpen)
	return err
}

// GiveBack records that the answers of the work ids, which is done, went
// back to the agent that gave it, queueing run, which takes them back. With
// a nil run, as when that agent is gone, they only end.
func (s *Store) GiveBack(ctx context.Context, ids []int64, run *models.Run) error {
	if len(ids) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // if it didn't commit
	var back int64
	if run != nil {
		if back, err = insertRun(ctx, tx, *run); err != nil {
			return err
		}
	}
	args := []any{models.HandoffBack, back}
	for _, id := range ids {
		args = append(args, id)
	}
	args = append(args, models.HandoffDone)
	if _, err := tx.ExecContext(ctx, "UPDATE handoffs SET status = ?, back_run = ? WHERE id IN (?"+strings.Repeat(", ?", len(ids)-1)+") AND status = ?", args...); err != nil {
		return err
	}
	return tx.Commit()
}

// StopHandoffs ends the work ids that isn't over yet as stopped: nothing of
// it goes back.
func (s *Store) StopHandoffs(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	args := []any{models.HandoffStopped, now()}
	for _, id := range ids {
		args = append(args, id)
	}
	args = append(args, models.HandoffOpen, models.HandoffDone)
	_, err := s.db.ExecContext(ctx, "UPDATE handoffs SET status = ?, finished_at = CASE finished_at WHEN 0 THEN ? ELSE finished_at END WHERE id IN (?"+
		strings.Repeat(", ?", len(ids)-1)+") AND status IN (?, ?)", args...)
	return err
}
