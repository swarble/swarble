package module

import (
	"context"
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	good := &Module{ID: "projects", Name: "Projects", Migrations: []string{`
-- The projects; DELETE FROM runs in a comment is fine.
CREATE TABLE projects_projects (id INTEGER PRIMARY KEY, name TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS projects_tasks (
	id INTEGER PRIMARY KEY,
	project_id INTEGER NOT NULL REFERENCES projects_projects(id) ON DELETE CASCADE
);
CREATE INDEX projects_tasks_by_project ON projects_tasks (project_id);
CREATE UNIQUE INDEX IF NOT EXISTS projects_x ON projects_tasks (id);
ALTER TABLE projects_tasks ADD COLUMN title TEXT NOT NULL DEFAULT '';
UPDATE projects_tasks SET title = 'Untitled' WHERE title = '';
INSERT OR IGNORE INTO projects_projects (id, name) VALUES (1, 'First');
INSERT INTO projects_projects (id, name) VALUES (2, 'Second') ON CONFLICT (id) DO UPDATE SET name = excluded.name;
CREATE TRIGGER projects_touch AFTER UPDATE ON projects_tasks BEGIN UPDATE projects_projects SET name = name; END;
`}}
	if err := Check(List{good}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		m    *Module
		want string
	}{
		{&Module{ID: "Projects", Name: "P"}, "lowercase"},
		{&Module{ID: "my-mod", Name: "P"}, "lowercase"},
		{&Module{ID: "p", Name: " "}, "needs a name"},
		{&Module{ID: "p", Name: "P", Migrations: []string{"CREATE TABLE tasks (id INTEGER)"}}, `"tasks"`},
		{&Module{ID: "p", Name: "P", Migrations: []string{"CREATE TABLE p_tasks (run INTEGER REFERENCES runs(id))"}}, `"runs"`},
		{&Module{ID: "p", Name: "P", Migrations: []string{"CREATE INDEX p_x ON runs (id)"}}, `"runs"`},
		{&Module{ID: "p", Name: "P", Migrations: []string{"CREATE TRIGGER p_t AFTER INSERT ON runs BEGIN SELECT 1; END"}}, `"runs"`},
		{&Module{ID: "p", Name: "P", Migrations: []string{"DELETE FROM users"}}, `"users"`},
		{&Module{ID: "p", Name: "P", Migrations: []string{"UPDATE settings SET value = ''"}}, `"settings"`},
		{&Module{ID: "p", Name: "P", Migrations: []string{"ALTER TABLE runs ADD COLUMN p TEXT"}}, `"runs"`},
		{&Module{ID: "p", Name: "P", Migrations: []string{"DROP TABLE IF EXISTS secrets"}}, `"secrets"`},
		{&Module{ID: "p", Name: "P", Migrations: []string{"PRAGMA user_version = 1"}}, "pragma"},
		{&Module{ID: "p", Name: "P", Migrations: []string{"CREATE TABLE projects_x (id INTEGER)"}}, `"projects_x"`},
	} {
		err := Check(List{tc.m})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%+v: %v, want an error with %q", tc.m, err, tc.want)
		}
	}
	if err := Check(List{good, {ID: "projects", Name: "Again"}}); err == nil {
		t.Error("two modules of one ID passed")
	}
}

// A module that panics on an event doesn't keep the others from hearing it.
func TestEmit(t *testing.T) {
	var heard []string
	l := List{
		{ID: "a", Name: "A", OnEvent: func(context.Context, Event) { panic("boom") }},
		{ID: "b", Name: "B"},
		{ID: "c", Name: "C", OnEvent: func(_ context.Context, e Event) { heard = append(heard, e.AgentID) }},
	}
	l.Emit(context.Background(), Event{Kind: AgentDeleted, AgentID: "writer"})
	if len(heard) != 1 || heard[0] != "writer" {
		t.Fatalf("heard %v", heard)
	}
	if _, err := (&Module{ID: "a", Tools: func(context.Context, Run) (*Tools, error) { panic("boom") }}).ToolsFor(context.Background(), Run{}); err == nil {
		t.Fatal("a module whose Tools panics gave no error")
	}
}
