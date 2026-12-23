package store

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/swarble/swarble/internal/models"
)

// Questions agents ask the people (models.Question) are saved with the run
// whose reply asks them (see FinishRun), and stay open until someone
// answers or cancels them, or writes on their post to their agent.

const questionColumns = "q.id, q.run_id, q.root_id, q.agent_id, q.to_user, COALESCE(t.name, ''), q.ref, q.title, q.about, q.fields, q.status, q.answer, " +
	"q.answered_by, COALESCE(b.name, ''), q.answered_at, q.created_at"

const questionFrom = " FROM questions q LEFT JOIN users t ON t.id = q.to_user AND q.to_user != 0 LEFT JOIN users b ON b.id = q.answered_by AND q.answered_by != 0 "

func scanQuestion(row scanner) (models.Question, error) {
	var q models.Question
	var fields string
	err := row.Scan(&q.ID, &q.RunID, &q.RootID, &q.AgentID, &q.To, &q.ToName, &q.Ref, &q.Title, &q.About, &fields, &q.Status, &q.Answer,
		&q.AnsweredBy, &q.ByName, &q.AnsweredAt, &q.CreatedAt)
	if err == nil {
		json.Unmarshal([]byte(fields), &q.Fields)
	}
	if q.Fields == nil {
		q.Fields = []models.QuestionField{}
	}
	return q, err
}

func (s *Store) queryQuestions(ctx context.Context, where string, args ...any) ([]models.Question, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+questionColumns+questionFrom+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	qs := []models.Question{}
	for rows.Next() {
		q, err := scanQuestion(rows)
		if err != nil {
			return nil, err
		}
		qs = append(qs, q)
	}
	return qs, rows.Err()
}

// Question returns question id.
func (s *Store) Question(ctx context.Context, id int64) (models.Question, error) {
	q, err := scanQuestion(s.db.QueryRowContext(ctx, "SELECT "+questionColumns+questionFrom+"WHERE q.id = ?", id))
	return q, notFound(err)
}

// OpenQuestions returns the questions that wait for their answers, the
// oldest first.
func (s *Store) OpenQuestions(ctx context.Context) ([]models.Question, error) {
	return s.queryQuestions(ctx, "WHERE q.status = ? ORDER BY q.id", models.QuestionOpen)
}

// ConversationQuestions returns the questions agent agentID asked in the
// conversation of first run root, oldest first: "" for every agent's.
func (s *Store) ConversationQuestions(ctx context.Context, root int64, agentID string) ([]models.Question, error) {
	if agentID == "" {
		return s.queryQuestions(ctx, "WHERE q.root_id = ? ORDER BY q.id", root)
	}
	return s.queryQuestions(ctx, "WHERE q.root_id = ? AND q.agent_id = ? ORDER BY q.id", root, agentID)
}

// HasOpenQuestions reports whether agent agentID waits for an answer in the
// conversation of first run root.
func (s *Store) HasOpenQuestions(ctx context.Context, root int64, agentID string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM questions WHERE root_id = ? AND agent_id = ? AND status = ?", root, agentID, models.QuestionOpen).Scan(&n)
	return n > 0, err
}

// AnswerQuestion records answer, by person userID, to open question id, and
// queues reply, which tells its agent; it fills in the reply's ParentID. It
// reports false if the question isn't open anymore: someone answered or
// cancelled it meanwhile.
func (s *Store) AnswerQuestion(ctx context.Context, id int64, answer string, userID int64, reply models.Run) (models.Run, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return models.Run{}, false, err
	}
	defer tx.Rollback() // if it didn't commit
	var root int64
	if err := tx.QueryRowContext(ctx, "SELECT root_id FROM questions WHERE id = ?", id).Scan(&root); err != nil {
		return models.Run{}, false, notFound(err)
	}
	ok, err := changed(tx.ExecContext(ctx, "UPDATE questions SET status = ?, answer = ?, answered_by = ?, answered_at = ? WHERE id = ? AND status = ?",
		models.QuestionAnswered, answer, userID, now(), id, models.QuestionOpen))
	if err != nil || !ok {
		return models.Run{}, false, err
	}
	reply.ParentID = root
	runID, err := insertRun(ctx, tx, reply)
	if err != nil {
		return models.Run{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return models.Run{}, false, err
	}
	run, err := s.Run(ctx, runID)
	return run, true, err
}

// AnswerInWords records that person userID wrote text on the conversation of
// first run root to agent agentID: it answers that agent's open questions
// there.
func (s *Store) AnswerInWords(ctx context.Context, root int64, agentID, text string, userID int64) error {
	_, err := s.db.ExecContext(ctx, "UPDATE questions SET status = ?, answer = ?, answered_by = ?, answered_at = ? WHERE root_id = ? AND agent_id = ? AND status = ?",
		models.QuestionAnswered, strings.TrimSpace(text), userID, now(), root, agentID, models.QuestionOpen)
	return err
}

// CancelQuestion closes open question id without an answer, as person
// userID asks, and returns it. It reports false if it isn't open anymore.
func (s *Store) CancelQuestion(ctx context.Context, id, userID int64) (models.Question, bool, error) {
	ok, err := changed(s.db.ExecContext(ctx, "UPDATE questions SET status = ?, answered_by = ?, answered_at = ? WHERE id = ? AND status = ?",
		models.QuestionCancelled, userID, now(), id, models.QuestionOpen))
	if err != nil {
		return models.Question{}, false, err
	}
	q, err := s.Question(ctx, id)
	return q, ok, err
}

// CancelledQuestions returns the questions of run id that someone
// cancelled, oldest first.
func (s *Store) CancelledQuestions(ctx context.Context, id int64) ([]models.Question, error) {
	return s.queryQuestions(ctx, "WHERE q.run_id = ? AND q.status = ? ORDER BY q.id", id, models.QuestionCancelled)
}

// questionsOf gives each of runs, and their replies, the questions its
// reply asks.
func (s *Store) questionsOf(ctx context.Context, roots []any, runs []models.Run) error {
	if len(roots) == 0 {
		return nil
	}
	qs, err := s.queryQuestions(ctx, "WHERE q.root_id IN (?"+strings.Repeat(", ?", len(roots)-1)+") ORDER BY q.id", roots...)
	if err != nil {
		return err
	}
	byRun := map[int64][]models.Question{}
	for _, q := range qs {
		byRun[q.RunID] = append(byRun[q.RunID], q)
	}
	for i := range runs {
		runs[i].Questions = byRun[runs[i].ID]
		for j := range runs[i].Replies {
			runs[i].Replies[j].Questions = byRun[runs[i].Replies[j].ID]
		}
	}
	return nil
}
