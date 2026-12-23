package store

import (
	"context"
	"fmt"
)

// migrations are the steps that build the schema, in order. The database
// keeps in its user_version how many it has had, and gets only the rest.
// To change the schema, add a step; never change one that has shipped.
var migrations = []string{`
CREATE TABLE runs (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	agent_id    TEXT    NOT NULL, -- the agent's ID: its folder's name
	prompt      TEXT    NOT NULL,
	status      TEXT    NOT NULL,
	result      TEXT    NOT NULL DEFAULT '',
	error       TEXT    NOT NULL DEFAULT '',
	session_id  TEXT    NOT NULL DEFAULT '',
	cost_usd    REAL    NOT NULL DEFAULT 0,
	created_at  INTEGER NOT NULL,
	started_at  INTEGER NOT NULL DEFAULT 0,
	finished_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX runs_by_agent ON runs (agent_id, id);
CREATE INDEX runs_by_status ON runs (status, id);

CREATE TABLE run_events (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	run_id     INTEGER NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
	kind       TEXT    NOT NULL,
	text       TEXT    NOT NULL,
	created_at INTEGER NOT NULL
);
CREATE INDEX run_events_by_run ON run_events (run_id, id);
`, `
-- People, who sign in; who gave each run; and replies, which are runs too.
CREATE TABLE users (
	id             INTEGER PRIMARY KEY AUTOINCREMENT,
	name           TEXT    NOT NULL,
	email          TEXT    NOT NULL UNIQUE COLLATE NOCASE,
	password_hash  TEXT    NOT NULL,
	role           TEXT    NOT NULL,
	created_at     INTEGER NOT NULL,
	last_active_at INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE sessions (
	token_hash TEXT    PRIMARY KEY, -- SHA-256 of the cookie's token
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	created_at INTEGER NOT NULL,
	expires_at INTEGER NOT NULL
);
CREATE INDEX sessions_by_user ON sessions (user_id);

CREATE TABLE invites (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	token_hash TEXT    NOT NULL UNIQUE, -- SHA-256 of the link's token
	role       TEXT    NOT NULL,
	created_by INTEGER NOT NULL,
	created_at INTEGER NOT NULL,
	expires_at INTEGER NOT NULL,
	used_at    INTEGER NOT NULL DEFAULT 0
);

-- The AI providers an admin set up: an API key, encrypted, or an address.
CREATE TABLE providers (
	id         TEXT    PRIMARY KEY,
	secret     BLOB,
	hint       TEXT    NOT NULL DEFAULT '',
	address    TEXT    NOT NULL DEFAULT '',
	updated_by INTEGER NOT NULL DEFAULT 0,
	updated_at INTEGER NOT NULL DEFAULT 0
);

-- Settings of the whole server, such as the company's name.
CREATE TABLE settings (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

ALTER TABLE runs ADD COLUMN user_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE runs ADD COLUMN parent_id INTEGER NOT NULL DEFAULT 0;
CREATE INDEX runs_by_parent ON runs (parent_id, id);
`, `
-- The files given with a task: paths in the agent's workspace, a line each.
ALTER TABLE runs ADD COLUMN files TEXT NOT NULL DEFAULT '';
`, `
-- The recovery code of earlier versions: Swarble has none now.
DELETE FROM settings WHERE key = 'recovery_code';

-- The skill a run uses, when someone runs one with a click.
ALTER TABLE runs ADD COLUMN skill TEXT NOT NULL DEFAULT '';

-- The secrets agents' commands get as environment variables, encrypted.
CREATE TABLE secrets (
	name        TEXT    PRIMARY KEY,
	description TEXT    NOT NULL DEFAULT '',
	secret      BLOB    NOT NULL,
	hint        TEXT    NOT NULL DEFAULT '',
	agents      TEXT    NOT NULL DEFAULT '', -- the agents' IDs, a line each; * for every agent
	updated_by  INTEGER NOT NULL DEFAULT 0,
	updated_at  INTEGER NOT NULL DEFAULT 0
);

-- The code repositories agents work on; a token, encrypted, for a private one.
CREATE TABLE repositories (
	name     TEXT    PRIMARY KEY,
	url      TEXT    NOT NULL,
	branch   TEXT    NOT NULL DEFAULT '',
	token    BLOB,
	added_by INTEGER NOT NULL DEFAULT 0,
	added_at INTEGER NOT NULL DEFAULT 0
);
`, `
-- Every agent gets every secret: the agents picked for one go.
ALTER TABLE secrets DROP COLUMN agents;

-- What agents do on their own, again and again: a task or a skill, on a
-- cron schedule in a time zone.
CREATE TABLE schedules (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	agent_id    TEXT    NOT NULL,
	skill       TEXT    NOT NULL DEFAULT '',
	prompt      TEXT    NOT NULL DEFAULT '',
	cron        TEXT    NOT NULL,
	timezone    TEXT    NOT NULL DEFAULT '',
	enabled     INTEGER NOT NULL DEFAULT 1,
	next_run_at INTEGER NOT NULL DEFAULT 0, -- 0 while paused
	created_by  INTEGER NOT NULL DEFAULT 0,
	created_at  INTEGER NOT NULL,
	updated_at  INTEGER NOT NULL
);
CREATE INDEX schedules_by_agent ON schedules (agent_id, id);
CREATE INDEX schedules_due ON schedules (enabled, next_run_at);

-- The schedule a run is for, when it started on its own.
ALTER TABLE runs ADD COLUMN schedule_id INTEGER NOT NULL DEFAULT 0;
CREATE INDEX runs_by_schedule ON runs (schedule_id, id);
`, `
-- The files a run made or changed in its agent's workspace, a line each.
ALTER TABLE runs ADD COLUMN made TEXT NOT NULL DEFAULT '';
`, `
-- Whether a run's reply asks something, and its agent waits for the answer.
ALTER TABLE runs ADD COLUMN asking INTEGER NOT NULL DEFAULT 0;
`, `
-- The integrations agents use: their settings, as JSON, and their secret
-- settings, as JSON, encrypted.
CREATE TABLE integrations (
	id         TEXT    PRIMARY KEY,
	type       TEXT    NOT NULL,
	name       TEXT    NOT NULL,
	settings   TEXT    NOT NULL DEFAULT '{}',
	secrets    BLOB,
	updated_by INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL
);

-- What is said in the chats linked to Telegram integrations, for a day.
CREATE TABLE telegram_messages (
	integration_id TEXT    NOT NULL,
	chat           TEXT    NOT NULL,
	chat_name      TEXT    NOT NULL DEFAULT '',
	message_id     INTEGER NOT NULL,
	sender         TEXT    NOT NULL DEFAULT '',
	text           TEXT    NOT NULL DEFAULT '',
	file           TEXT    NOT NULL DEFAULT '',
	reply_to       INTEGER NOT NULL DEFAULT 0,
	at             INTEGER NOT NULL,
	PRIMARY KEY (integration_id, chat, message_id)
);
CREATE INDEX telegram_messages_by_time ON telegram_messages (integration_id, at);
`, `
-- Work agents give each other in a conversation: the run that gave it, the
-- colleague's first run on it, and the run that took its answer back.
CREATE TABLE handoffs (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	root_id     INTEGER NOT NULL, -- the conversation: its first run
	from_run    INTEGER NOT NULL,
	from_agent  TEXT    NOT NULL,
	to_agent    TEXT    NOT NULL,
	to_run      INTEGER NOT NULL,
	depth       INTEGER NOT NULL,
	task        TEXT    NOT NULL,
	status      TEXT    NOT NULL,
	answer      TEXT    NOT NULL DEFAULT '',
	made        TEXT    NOT NULL DEFAULT '',
	back_run    INTEGER NOT NULL DEFAULT 0,
	created_at  INTEGER NOT NULL,
	finished_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX handoffs_by_root ON handoffs (root_id, id);
CREATE INDEX handoffs_by_status ON handoffs (status, id);
CREATE INDEX handoffs_by_to_run ON handoffs (to_run);
CREATE INDEX handoffs_by_back_run ON handoffs (back_run);
`, `
-- What an agent passed a colleague: a part of its task, the whole task, or
-- a question (see models.Handoff); and the runs of a month, for budgets.
ALTER TABLE handoffs ADD COLUMN kind TEXT NOT NULL DEFAULT 'part';
CREATE INDEX runs_by_start ON runs (started_at);
`, `
-- A secret's hint showed its start too, which can be most of a short value:
-- it keeps the last 4 characters only (see secretHint).
UPDATE secrets SET hint = '…' || substr(hint, -4) WHERE hint <> '…';
`, `
-- Pages agents publish, which Swarble keeps and refreshes (models.Artifact),
-- and their versions: the files of each are in artifacts/<id>/<version>/.
CREATE TABLE IF NOT EXISTS artifacts (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	title        TEXT    NOT NULL,
	description  TEXT    NOT NULL DEFAULT '',
	version      INTEGER NOT NULL,
	refreshed_at INTEGER NOT NULL DEFAULT 0,
	created_at   INTEGER NOT NULL,
	updated_at   INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS artifact_versions (
	artifact_id     INTEGER NOT NULL REFERENCES artifacts(id) ON DELETE CASCADE,
	version         INTEGER NOT NULL,
	agent_id        TEXT    NOT NULL DEFAULT '',
	run_id          INTEGER NOT NULL DEFAULT 0,
	user_id         INTEGER NOT NULL DEFAULT 0,
	note            TEXT    NOT NULL DEFAULT '',
	sources         TEXT    NOT NULL DEFAULT '[]', -- JSON
	refresh_minutes INTEGER NOT NULL,
	created_at      INTEGER NOT NULL,
	PRIMARY KEY (artifact_id, version)
);
CREATE INDEX IF NOT EXISTS artifact_versions_by_run ON artifact_versions (run_id);
`, `
-- The tokens a run's model read: in all its calls, and in its last one,
-- which is how full its context was (see models.Run); and what Swarble
-- started it for itself, such as the librarian's review.
ALTER TABLE runs ADD COLUMN input_tokens INTEGER NOT NULL DEFAULT 0;
ALTER TABLE runs ADD COLUMN context_tokens INTEGER NOT NULL DEFAULT 0;
ALTER TABLE runs ADD COLUMN purpose TEXT NOT NULL DEFAULT '';

-- What each uploaded file of the company memory is, for the index agents
-- are told; notes keep theirs in their front matter.
CREATE TABLE memory_files (
	name        TEXT    PRIMARY KEY,
	description TEXT    NOT NULL DEFAULT '',
	by          TEXT    NOT NULL DEFAULT '', -- '' for a person, 'librarian'
	updated_at  INTEGER NOT NULL
);

-- The versions of the company memory's notes, as they were saved: the last
-- models.MaxNoteVersions of each.
CREATE TABLE note_versions (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	name       TEXT    NOT NULL,
	content    TEXT    NOT NULL,
	saved_by   TEXT    NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL
);
CREATE INDEX note_versions_by_name ON note_versions (name, id);

-- What the librarian suggests changing in the company memory, for a person
-- to accept or turn down (see models.Suggestion).
CREATE TABLE memory_suggestions (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	run_id      INTEGER NOT NULL DEFAULT 0,
	name        TEXT    NOT NULL,
	kind        TEXT    NOT NULL,
	content     TEXT    NOT NULL DEFAULT '',
	description TEXT    NOT NULL DEFAULT '',
	reason      TEXT    NOT NULL DEFAULT '',
	base        TEXT    NOT NULL DEFAULT '',
	status      TEXT    NOT NULL,
	decided_by  INTEGER NOT NULL DEFAULT 0,
	created_at  INTEGER NOT NULL,
	decided_at  INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX memory_suggestions_by_status ON memory_suggestions (status, id);
`, `
-- How far the tables of each module are built: how many of its migrations
-- it has had (see MigrateModule). A module's tables are named after it.
CREATE TABLE module_schema (
	module  TEXT    PRIMARY KEY,
	version INTEGER NOT NULL
);
`, `
-- Organizations, and the people who are members of each, with their role
-- and profile there (see models.Org). Each organization has a database and a
-- folder of its own: the home organization's are this database and its data
-- folder (folder ''); another's are in orgs/<id>/. People sign in to the
-- server: these tables, with users, sessions and invites, are used in the
-- home organization's database only.
CREATE TABLE orgs (
	id         TEXT    PRIMARY KEY,
	folder     TEXT    NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL
);

CREATE TABLE members (
	org_id     TEXT    NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	role       TEXT    NOT NULL,
	title      TEXT    NOT NULL DEFAULT '',
	about      TEXT    NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	PRIMARY KEY (org_id, user_id)
);
CREATE INDEX members_by_user ON members (user_id);

-- A Swarble with people in it is the home organization: its first admin is
-- its owner, its other admins stay admins, and its members, who made and ran
-- agents, are editors.
INSERT INTO orgs (id, folder, created_at)
	SELECT lower(hex(randomblob(6))), '', CAST(strftime('%s', 'now') AS INTEGER) * 1000 WHERE EXISTS (SELECT 1 FROM users);
INSERT INTO members (org_id, user_id, role, created_at)
	SELECT (SELECT id FROM orgs), u.id,
		CASE WHEN u.id = (SELECT MIN(id) FROM users WHERE role = 'admin') THEN 'owner' WHEN u.role = 'admin' THEN 'admin' ELSE 'editor' END,
		u.created_at
	FROM users u;
ALTER TABLE users DROP COLUMN role;

-- Each invite is to an organization.
ALTER TABLE invites ADD COLUMN org_id TEXT NOT NULL DEFAULT '';
UPDATE invites SET org_id = COALESCE((SELECT id FROM orgs), ''), role = CASE role WHEN 'member' THEN 'editor' ELSE role END;
`, `
-- What agents ask the people, and wait for the answers to: a form each,
-- with its fields as JSON (see models.Question).
CREATE TABLE questions (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	run_id      INTEGER NOT NULL,
	root_id     INTEGER NOT NULL,
	agent_id    TEXT    NOT NULL,
	to_user     INTEGER NOT NULL DEFAULT 0, -- 0 for everyone
	ref         TEXT    NOT NULL DEFAULT '',
	title       TEXT    NOT NULL DEFAULT '',
	about       TEXT    NOT NULL DEFAULT '',
	fields      TEXT    NOT NULL DEFAULT '[]',
	status      TEXT    NOT NULL,
	answer      TEXT    NOT NULL DEFAULT '',
	answered_by INTEGER NOT NULL DEFAULT 0,
	answered_at INTEGER NOT NULL DEFAULT 0,
	created_at  INTEGER NOT NULL
);
CREATE INDEX questions_by_status ON questions (status, id);
CREATE INDEX questions_by_root ON questions (root_id, agent_id, id);
CREATE INDEX questions_by_run ON questions (run_id);

-- The questions of before forms: a run whose reply asked, the last of its
-- agent in its conversation, waits for its answer in words.
INSERT INTO questions (run_id, root_id, agent_id, status, created_at)
	SELECT r.id, CASE r.parent_id WHEN 0 THEN r.id ELSE r.parent_id END, r.agent_id, 'open', r.finished_at FROM runs r
	WHERE r.asking = 1 AND r.id IN (SELECT MAX(id) FROM runs GROUP BY CASE parent_id WHEN 0 THEN id ELSE parent_id END, agent_id);

-- What people say to each other on Home, which no agent answers: the
-- people it names, their IDs, a line each, and its files' paths, a line
-- each (see models.Message).
CREATE TABLE messages (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id    INTEGER NOT NULL,
	text       TEXT    NOT NULL,
	files      TEXT    NOT NULL DEFAULT '',
	mentions   TEXT    NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL
);
CREATE INDEX messages_by_time ON messages (created_at, id);

-- Up to when each person read what agents said: what one agent said
-- (agent_id), or every agent (agent_id ''). Those of before have read all.
CREATE TABLE reads (
	user_id  INTEGER NOT NULL,
	agent_id TEXT    NOT NULL,
	read_at  INTEGER NOT NULL,
	PRIMARY KEY (user_id, agent_id)
);
INSERT INTO reads (user_id, agent_id, read_at) SELECT id, '', CAST(strftime('%s', 'now') AS INTEGER) * 1000 FROM users;
`}

// Schema is the version of the database this Swarble builds: how many
// migrations it has.
func Schema() int { return len(migrations) }

// migrate runs the migrations the database hasn't had yet, each in a
// transaction of its own.
func (s *Store) migrate(ctx context.Context) error {
	var version int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > len(migrations) {
		return fmt.Errorf("the database is from a newer Swarble (schema %d, this one knows %d)", version, len(migrations))
	}
	for i := version; i < len(migrations); i++ {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", i+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
