package store

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

// templates are the agent templates of the tests: none ships in the
// repository's templates/ (TestShippedTemplates checks any that does).
var templates = os.DirFS("testdata/templates")

// open opens a store in a new folder for a test, and closes it when the
// test ends.
func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.TempDir(), "", templates)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// writer is an agent for the tests.
var writer = models.Agent{Name: "Writer", Runner: models.RunnerClaude, Provider: models.ProviderAnthropic}

func TestReopen(t *testing.T) {
	dir := t.TempDir()
	for range 2 {
		s, err := Open(dir, "", templates)
		if err != nil {
			t.Fatal(err)
		}
		s.Close()
	}
	for _, name := range []string{"swarble.db", "secret.key"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("%s has mode %v, want 0600: only Swarble reads it", name, info.Mode().Perm())
		}
	}
}

// The first Swarble's database was runs.db: its runs stay.
func TestOldDatabaseName(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := Open(dir, "", templates)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := s.CreateAgent(ctx, writer, "")
	run, _ := s.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "draft the launch post"})
	s.Close()
	if err := os.Rename(filepath.Join(dir, "swarble.db"), filepath.Join(dir, "runs.db")); err != nil {
		t.Fatal(err)
	}

	s, err = Open(dir, "", templates)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got, err := s.Run(ctx, run.ID); err != nil || got.Prompt != run.Prompt {
		t.Fatalf("run after the rename: %+v, %v", got, err)
	}
}

// asks is what a run of a test asks the people: a question answered in
// words, if it is Asking.
func asks(r models.Run) []models.Question {
	if r.Asking {
		return []models.Question{{}}
	}
	return nil
}
