package store

import (
	"context"
	"testing"
)

// A module's migrations run once each, in order; a database of a newer
// version of the module is refused; Reset empties the module's tables and
// turns every module off, and the tables stay.
func TestModules(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	steps := []string{
		"CREATE TABLE notes_lines (id INTEGER PRIMARY KEY, text TEXT NOT NULL)",
		"CREATE TABLE notes_tags (line INTEGER NOT NULL REFERENCES notes_lines(id), tag TEXT NOT NULL)",
	}
	if err := s.MigrateModule(ctx, "notes", steps[:1]); err != nil {
		t.Fatal(err)
	}
	if err := s.MigrateModule(ctx, "notes", steps); err != nil {
		t.Fatal(err) // only the second step runs now
	}
	if err := s.MigrateModule(ctx, "notes", steps); err != nil {
		t.Fatal(err) // nothing to run
	}
	if err := s.MigrateModule(ctx, "notes", steps[:1]); err == nil {
		t.Fatal("an older module opened the tables of a newer one")
	}
	if _, err := s.DB().ExecContext(ctx, "INSERT INTO notes_lines (id, text) VALUES (1, 'hello'); INSERT INTO notes_tags (line, tag) VALUES (1, 'greeting')"); err != nil {
		t.Fatal(err)
	}

	if on, _ := s.ModulesOn(ctx); len(on) != 0 {
		t.Fatalf("a module is on at first: %v", on)
	}
	s.SetModuleOn(ctx, "notes", true)
	s.SetModuleOn(ctx, "notes", true)
	s.SetModuleOn(ctx, "other", true)
	s.SetModuleOn(ctx, "other", false)
	if on, _ := s.ModulesOn(ctx); len(on) != 1 || on[0] != "notes" {
		t.Fatalf("on: %v", on)
	}
	if ok, _ := s.ModuleOn(ctx, "notes"); !ok {
		t.Fatal("notes is off")
	}

	if err := s.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"notes_lines", "notes_tags"} {
		var n int
		if err := s.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s after a reset: %d rows, %v", table, n, err)
		}
	}
	if on, _ := s.ModulesOn(ctx); len(on) != 0 {
		t.Fatalf("a module is on after a reset: %v", on)
	}
	// Its tables stay as they were built: nothing runs again.
	if err := s.MigrateModule(ctx, "notes", steps); err != nil {
		t.Fatal(err)
	}
}
