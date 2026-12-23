package store

import (
	"context"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

// A database of every older Swarble opens in this one: each migration
// builds on what the ones before it made, and on nothing else. This is what
// keeps every change backward compatible.
func TestMigrationsFromEveryVersion(t *testing.T) {
	for n := range len(migrations) {
		dir := t.TempDir()
		old := oldDatabase(t, dir, n)
		if n > 0 {
			// A run of then: what it didn't have yet reads as nothing.
			if _, err := old.Exec("INSERT INTO runs (agent_id, prompt, status, created_at) VALUES ('writer', 'Draft it', 'done', 1)"); err != nil {
				t.Fatal(err)
			}
		}
		old.Close()
		s, err := Open(dir, "", templates)
		if err != nil {
			t.Fatalf("a database of version %d: %v", n, err)
		}
		if n > 0 {
			run, err := s.Run(context.Background(), 1)
			if err != nil || run.Prompt != "Draft it" || run.InputTokens != 0 || run.Purpose != "" || run.Status != models.StatusDone {
				t.Fatalf("a run of version %d: %+v, %v", n, run, err)
			}
		}
		s.Close()
	}
}
