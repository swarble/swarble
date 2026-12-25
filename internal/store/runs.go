package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
)

const runColumns = "r.id, r.agent_id, r.user_id, COALESCE(u.name, ''), r.schedule_id, r.parent_id, r.skill, r.prompt, r.files, r.made, r.status, r.result, " +
	// It waits for an answer while a question of its reply is open.
	"EXISTS (SELECT 1 FROM questions q WHERE q.run_id = r.id AND q.status = 'open'), r.error, " +
	"r.session_id, r.cost_usd, r.input_tokens, r.context_tokens, r.purpose, r.created_at, r.started_at, r.finished_at, COALESCE(sc.cron, ''), COALESCE(sc.timezone, ''), " +
	// The agent that passed it its task, and as what, and those whose answers it took back.
	"COALESCE((SELECT h.from_agent FROM handoffs h WHERE h.to_run = r.id LIMIT 1), ''), " +
	"COALESCE((SELECT h.kind FROM handoffs h WHERE h.to_run = r.id LIMIT 1), ''), " +
	"COALESCE((SELECT group_concat(h.to_agent, char(10)) FROM (SELECT to_agent FROM handoffs WHERE back_run = r.id ORDER BY id) h), ''), " +
	// The artifacts it published: "<id> <version> <title>" a line each.
	"COALESCE((SELECT group_concat(v.artifact_id || ' ' || v.version || ' ' || a.title, char(10)) FROM artifact_versions v " +
	"JOIN artifacts a ON a.id = v.artifact_id WHERE v.run_id = r.id), '')"

// runFrom names the person who gave each run beside it, and says when the
// schedule it started on runs.
const runFrom = " FROM runs r LEFT JOIN users u ON u.id = r.user_id LEFT JOIN schedules sc ON sc.id = r.schedule_id AND r.schedule_id != 0 "

func scanRun(row scanner) (models.Run, error) {
	var r models.Run
	var files, made, backFrom, published string
	err := row.Scan(&r.ID, &r.AgentID, &r.UserID, &r.UserName, &r.ScheduleID, &r.ParentID, &r.Skill, &r.Prompt, &files, &made, &r.Status, &r.Result, &r.Asking, &r.Error,
		&r.SessionID, &r.CostUSD, &r.InputTokens, &r.ContextTokens, &r.Purpose, &r.CreatedAt, &r.StartedAt, &r.FinishedAt, &r.ScheduleCron, &r.ScheduleTimezone, &r.GivenBy, &r.GivenAs, &backFrom, &published)
	r.Files, r.Made, r.BackFrom = lines(files), lines(made), lines(backFrom)
	for _, line := range lines(published) {
		if f := strings.SplitN(line, " ", 3); len(f) == 3 {
			id, _ := strconv.ParseInt(f[0], 10, 64)
			version, _ := strconv.Atoi(f[1])
			r.Artifacts = append(r.Artifacts, models.ArtifactRef{ID: id, Version: version, Title: f[2]})
		}
	}
	slices.SortFunc(r.Artifacts, func(a, b models.ArtifactRef) int { return cmp.Compare(a.ID, b.ID) })
	return r, err
}

// lines splits a column that holds a line each, as for paths.
func lines(s string) []string {
	if s == "" {
		return []string{}
	}
	return strings.Split(s, "\n")
}

func (s *Store) queryRuns(ctx context.Context, query string, args ...any) ([]models.Run, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+runColumns+runFrom+query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	runs := []models.Run{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		runs = append(runs, r)
	}
	return runs, rows.Err()
}

// CreateRun queues run r: r.AgentID's task r.Prompt, or its skill r.Skill,
// with the files of its workspace r.Files, given by r.UserID, on schedule
// r.ScheduleID if that isn't 0, a reply to run r.ParentID if that isn't 0.
func (s *Store) CreateRun(ctx context.Context, r models.Run) (models.Run, error) {
	id, err := insertRun(ctx, s.db, r)
	if err != nil {
		return models.Run{}, err
	}
	return s.Run(ctx, id)
}

// insertRun queues run r on db, as CreateRun does, and returns its ID.
func insertRun(ctx context.Context, db execer, r models.Run) (int64, error) {
	return insertID(db.ExecContext(ctx, "INSERT INTO runs (agent_id, user_id, schedule_id, parent_id, skill, prompt, files, purpose, status, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		r.AgentID, r.UserID, r.ScheduleID, r.ParentID, r.Skill, r.Prompt, strings.Join(r.Files, "\n"), r.Purpose, models.StatusQueued, now()))
}

// Run returns run id.
func (s *Store) Run(ctx context.Context, id int64) (models.Run, error) {
	r, err := scanRun(s.db.QueryRowContext(ctx, "SELECT "+runColumns+runFrom+"WHERE r.id = ?", id))
	return r, notFound(err)
}

// Runs returns agent agentID's latest conversations, newest first: each
// first run, with its replies. They are those it started, and those where
// a colleague gave it work.
func (s *Store) Runs(ctx context.Context, agentID string, limit int) ([]models.Run, error) {
	runs, err := s.queryRuns(ctx, `WHERE r.parent_id = 0 AND r.id IN (
		SELECT CASE parent_id WHEN 0 THEN id ELSE parent_id END FROM runs WHERE agent_id = ?) ORDER BY r.id DESC LIMIT ?`, agentID, limit)
	if err != nil {
		return nil, err
	}
	return s.withReplies(ctx, runs)
}

// Feed returns the conversations of every agent, the one where something
// happened last first: each first run, with its replies. before, if it
// isn't 0, leaves out those whose last run is before (Run.LastID) or newer,
// for the next page.
func (s *Store) Feed(ctx context.Context, before int64, limit int) ([]models.Run, error) {
	if before <= 0 {
		before = 1 << 62
	}
	rows, err := s.db.QueryContext(ctx, `SELECT CASE parent_id WHEN 0 THEN id ELSE parent_id END AS root, MAX(id) AS last
		FROM runs GROUP BY root HAVING last < ? ORDER BY last DESC LIMIT ?`, before, limit)
	if err != nil {
		return nil, err
	}
	var ids []any
	order := map[int64]int{}
	for rows.Next() {
		var root, last int64
		if err := rows.Scan(&root, &last); err != nil {
			rows.Close()
			return nil, err
		}
		order[root] = len(ids)
		ids = append(ids, root)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(ids) == 0 {
		return []models.Run{}, err
	}
	runs, err := s.queryRuns(ctx, "WHERE r.id IN (?"+strings.Repeat(", ?", len(ids)-1)+")", ids...)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(runs, func(a, b models.Run) int { return order[a.ID] - order[b.ID] })
	return s.withReplies(ctx, runs)
}

// withReplies gives each of runs, first runs of their conversations, its
// replies, and the work agents gave in it, oldest first.
func (s *Store) withReplies(ctx context.Context, runs []models.Run) ([]models.Run, error) {
	if len(runs) == 0 {
		return runs, nil
	}
	// The replies to these runs, in one query.
	ids := make([]any, len(runs))
	for i, r := range runs {
		ids[i] = r.ID
	}
	replies, err := s.queryRuns(ctx, "WHERE r.parent_id IN (?"+strings.Repeat(", ?", len(ids)-1)+") ORDER BY r.id", ids...)
	if err != nil {
		return nil, err
	}
	// And the work agents gave in them.
	given, err := s.queryHandoffs(ctx, "WHERE root_id IN (?"+strings.Repeat(", ?", len(ids)-1)+") ORDER BY id", ids...)
	if err != nil {
		return nil, err
	}
	for i := range runs {
		runs[i].LastID = runs[i].ID
	}
	for _, reply := range replies {
		for i := range runs {
			if runs[i].ID == reply.ParentID {
				runs[i].Replies = append(runs[i].Replies, reply)
				runs[i].LastID = max(runs[i].LastID, reply.ID)
			}
		}
	}
	for _, h := range given {
		for i := range runs {
			if runs[i].ID == h.RootID {
				runs[i].Handoffs = append(runs[i].Handoffs, h)
			}
		}
	}
	// And the questions they ask.
	if err := s.questionsOf(ctx, ids, runs); err != nil {
		return nil, err
	}
	return runs, nil
}

// ActiveRuns returns the runs of the conversation of first run rootID that
// are queued or running, oldest first.
func (s *Store) ActiveRuns(ctx context.Context, rootID int64) ([]models.Run, error) {
	return s.queryRuns(ctx, "WHERE (r.id = ? OR r.parent_id = ?) AND r.status IN (?, ?) ORDER BY r.id", rootID, rootID, models.StatusQueued, models.StatusRunning)
}

// Conversation returns the conversation run id is in: its first run, with
// its replies.
func (s *Store) Conversation(ctx context.Context, id int64) (models.Run, error) {
	run, err := s.Run(ctx, id)
	if err != nil {
		return models.Run{}, err
	}
	if run.ParentID != 0 {
		if run, err = s.Run(ctx, run.ParentID); err != nil {
			return models.Run{}, err
		}
	}
	runs, err := s.withReplies(ctx, []models.Run{run})
	if err != nil {
		return models.Run{}, err
	}
	return runs[0], nil
}

// LastRuns returns the last run of each agent that has one, by agent ID.
func (s *Store) LastRuns(ctx context.Context) (map[string]models.Run, error) {
	runs, err := s.queryRuns(ctx, "WHERE r.id IN (SELECT MAX(id) FROM runs GROUP BY agent_id)")
	if err != nil {
		return nil, err
	}
	last := make(map[string]models.Run, len(runs))
	for _, r := range runs {
		last[r.AgentID] = r
	}
	return last, nil
}

// Asking returns the runs whose agent waits for an answer, by agent ID,
// newest first: runs whose reply asks something nobody has answered yet (see
// models.Question).
func (s *Store) Asking(ctx context.Context) (map[string][]models.Run, error) {
	runs, err := s.queryRuns(ctx, `WHERE r.id IN (SELECT run_id FROM questions WHERE status = 'open') ORDER BY r.id DESC`)
	if err != nil {
		return nil, err
	}
	asking := map[string][]models.Run{}
	for _, r := range runs {
		asking[r.AgentID] = append(asking[r.AgentID], r)
	}
	return asking, nil
}

// ConversationSession returns the runner's session that a run of agent
// agentID in the conversation of first run rootID continues: the latest one
// of the agent's runs there, as each agent in a conversation has a session
// of its own. It returns "" if none of them has a session.
func (s *Store) ConversationSession(ctx context.Context, rootID int64, agentID string) (string, error) {
	var session string
	err := s.db.QueryRowContext(ctx,
		"SELECT session_id FROM runs WHERE (id = ? OR parent_id = ?) AND agent_id = ? AND session_id != '' ORDER BY id DESC LIMIT 1",
		rootID, rootID, agentID).Scan(&session)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return session, err
}

// AgentRunsSince returns the runs of agent agentID in the conversation of
// first run rootID from run id on, oldest first.
func (s *Store) AgentRunsSince(ctx context.Context, rootID int64, agentID string, id int64) ([]models.Run, error) {
	return s.queryRuns(ctx, "WHERE (r.id = ? OR r.parent_id = ?) AND r.agent_id = ? AND r.id >= ? ORDER BY r.id", rootID, rootID, agentID, id)
}

// QueuedRuns returns the runs waiting to start, oldest first.
func (s *Store) QueuedRuns(ctx context.Context) ([]models.Run, error) {
	return s.queryRuns(ctx, "WHERE r.status = ? ORDER BY r.id", models.StatusQueued)
}

// StartRun marks queued run id running. It reports false if the run isn't
// queued anymore: it was stopped, or deleted with its agent.
func (s *Store) StartRun(ctx context.Context, id int64) (bool, error) {
	return changed(s.db.ExecContext(ctx, "UPDATE runs SET status = ?, started_at = ? WHERE id = ? AND status = ?",
		models.StatusRunning, now(), id, models.StatusQueued))
}

// StopQueuedRun marks queued run id stopped, so it never starts. It reports
// false if the run isn't queued.
func (s *Store) StopQueuedRun(ctx context.Context, id int64) (bool, error) {
	return changed(s.db.ExecContext(ctx, "UPDATE runs SET status = ?, finished_at = ? WHERE id = ? AND status = ?",
		models.StatusStopped, now(), id, models.StatusQueued))
}

// FinishRun records how running run r.ID ended: its Status, Result, Error,
// SessionID, CostUSD, the tokens its model read, the files it Made, and the
// questions its reply asks (see models.Question), whose To it has.
func (s *Store) FinishRun(ctx context.Context, r models.Run, questions []models.Question) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // if it didn't commit
	ok, err := changed(tx.ExecContext(ctx,
		"UPDATE runs SET status = ?, result = ?, asking = ?, error = ?, session_id = ?, cost_usd = ?, input_tokens = ?, context_tokens = ?, made = ?, finished_at = ? WHERE id = ? AND status = ?",
		r.Status, r.Result, len(questions) > 0, r.Error, r.SessionID, r.CostUSD, r.InputTokens, r.ContextTokens, strings.Join(r.Made, "\n"), now(), r.ID, models.StatusRunning))
	if err != nil || !ok {
		return err
	}
	root := r.ID
	if r.ParentID != 0 {
		root = r.ParentID
	}
	for _, q := range questions {
		fields, err := json.Marshal(q.Fields)
		if err != nil {
			return err
		}
		if q.Fields == nil {
			fields = []byte("[]")
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO questions (run_id, root_id, agent_id, to_user, ref, title, about, fields, status, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
			r.ID, root, r.AgentID, q.To, q.Ref, q.Title, q.About, string(fields), models.QuestionOpen, now()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// LastSessionRun returns the latest run of agent agentID in the
// conversation of first run rootID that has a runner's session: the one
// whose session the agent's next run there continues. It returns
// ErrNotFound if there is none.
func (s *Store) LastSessionRun(ctx context.Context, rootID int64, agentID string) (models.Run, error) {
	runs, err := s.queryRuns(ctx, "WHERE (r.id = ? OR r.parent_id = ?) AND r.agent_id = ? AND r.session_id != '' ORDER BY r.id DESC LIMIT 1", rootID, rootID, agentID)
	if err != nil {
		return models.Run{}, err
	}
	if len(runs) == 0 {
		return models.Run{}, ErrNotFound
	}
	return runs[0], nil
}

// FailUnfinishedRuns marks the runs left running as failed: Swarble stopped
// while they ran, so nothing is working on them now. Their error says so in
// the company's language, that of ctx (see i18n.Language). Call it at start.
func (s *Store) FailUnfinishedRuns(ctx context.Context) (int64, error) {
	res, err := s.db.ExecContext(ctx, "UPDATE runs SET status = ?, error = ?, finished_at = ? WHERE status = ?",
		models.StatusFailed, i18n.Sprintf(i18n.Language(ctx), "Swarble stopped before the run ended."), now(), models.StatusRunning)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
