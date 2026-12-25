package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

func TestNotes(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	if notes, files, _ := s.MemoryForAgents(ctx); len(notes) != 0 || len(files) != 0 {
		t.Fatalf("memory before any: %v, %v", notes, files)
	}

	if _, err := s.SaveNote(ctx, "about-us.md", "# About us\n\nWe make invoices simple.\n\n"); err != nil {
		t.Fatal(err)
	}
	s.SaveNote(ctx, "tone-of-voice.md", "Short sentences.")
	note, err := s.MemoryNote(ctx, "about-us.md")
	if err != nil || note.Content != "# About us\n\nWe make invoices simple.\n" || !note.Note || note.Always != nil || note.Description != "" {
		t.Fatalf("note %+v, %v", note, err)
	}
	// A note nobody set anything of is written as it was before notes had
	// front matter: all text.
	if data, _ := os.ReadFile(filepath.Join(s.memory, "about-us.md")); string(data) != "# About us\n\nWe make invoices simple.\n" {
		t.Fatalf("about-us.md is %q", data)
	}
	notes, _, _ := s.MemoryForAgents(ctx)
	if len(notes) != 2 || notes[0].Name != "about-us.md" || notes[1].Content != "Short sentences.\n" {
		t.Fatalf("notes for agents %+v", notes)
	}

	if err := s.DeleteMemoryFile(ctx, "about-us.md"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"about-us.md", "../swarble.db", "secret.key"} {
		if _, err := s.MemoryNote(ctx, name); !errors.Is(err, ErrNotFound) {
			t.Errorf("note %q: %v, want ErrNotFound", name, err)
		}
	}
}

func TestNoteFrontMatter(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	path := filepath.Join(s.memory, "pricing.md")
	// A note written outside Swarble, with a field Swarble doesn't know.
	os.WriteFile(path, []byte("---\nowner: ada\ndescription: Our prices\n---\n\n# Prices\n\nBasic is 9.\n"), 0o600)
	note, err := s.MemoryNote(ctx, "pricing.md")
	if err != nil || note.Content != "# Prices\n\nBasic is 9.\n" || note.Description != "Our prices" || note.Always != nil {
		t.Fatalf("note %+v, %v", note, err)
	}
	files, _ := s.Memory(ctx)
	if files[0].Preview != "# Prices\n\nBasic is 9." || files[0].Description != "Our prices" {
		t.Fatalf("listed as %+v", files[0])
	}

	// Saving its text keeps its front matter, the unknown field too.
	s.SaveNote(ctx, "pricing.md", "# Prices\n\nBasic is 12.")
	if data, _ := os.ReadFile(path); string(data) != "---\nowner: ada\ndescription: Our prices\n---\n\n# Prices\n\nBasic is 12.\n" {
		t.Fatalf("pricing.md is %q", data)
	}
	// "always" false is written, and nil takes it out.
	no := false
	if n, _ := s.UpdateNote(ctx, "pricing.md", NoteChange{SetAlways: true, Always: &no}, "Ada"); n.Always == nil || *n.Always {
		t.Fatalf("always %v", n.Always)
	}
	if data, _ := os.ReadFile(path); !strings.Contains(string(data), "always: false") {
		t.Fatalf("pricing.md is %q", data)
	}
	empty := ""
	n, _ := s.UpdateNote(ctx, "pricing.md", NoteChange{SetAlways: true, Description: &empty}, "Ada")
	if n.Always != nil || n.Description != "" {
		t.Fatalf("note %+v", n)
	}
	if data, _ := os.ReadFile(path); string(data) != "---\nowner: ada\n---\n\n# Prices\n\nBasic is 12.\n" {
		t.Fatalf("pricing.md is %q", data)
	}

	// Front matter Swarble can't read is text, kept as it is.
	os.WriteFile(path, []byte("---\n: : bad\n---\nBasic is 9.\n"), 0o600)
	if n, err := s.MemoryNote(ctx, "pricing.md"); err != nil || !strings.Contains(n.Content, ": : bad") {
		t.Fatalf("note %+v, %v", n, err)
	}
}

func TestNoteVersions(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	// A note from before Swarble kept versions gets its old text kept first.
	os.WriteFile(filepath.Join(s.memory, "about-us.md"), []byte("We make invoices.\n"), 0o600)
	s.UpdateNote(ctx, "about-us.md", NoteChange{Content: ptr("We make invoices simple.")}, "Ada")
	s.UpdateNote(ctx, "about-us.md", NoteChange{Content: ptr("We make invoices simple.")}, "Ada") // no change, no version
	versions, err := s.NoteVersions(ctx, "about-us.md")
	if err != nil || len(versions) != 2 || versions[0].SavedBy != "Ada" || versions[1].SavedBy != "" {
		t.Fatalf("versions %+v, %v", versions, err)
	}
	if n, err := s.RestoreNote(ctx, "about-us.md", versions[1].ID, "Sam"); err != nil || n.Content != "We make invoices.\n" {
		t.Fatalf("restored %+v, %v", n, err)
	}
	if v, _ := s.NoteVersions(ctx, "about-us.md"); len(v) != 3 || v[0].SavedBy != "Sam" {
		t.Fatalf("versions after restoring %+v", v)
	}
	if _, err := s.NoteVersion(ctx, "other.md", versions[0].ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a version of another note: %v", err)
	}
	// Only the last ones are kept.
	for i := range models.MaxNoteVersions + 5 {
		s.UpdateNote(ctx, "about-us.md", NoteChange{Content: ptr(strings.Repeat("x", i+1))}, "Ada")
	}
	if v, _ := s.NoteVersions(ctx, "about-us.md"); len(v) != models.MaxNoteVersions {
		t.Fatalf("%d versions kept", len(v))
	}
}

func ptr[T any](v T) *T { return &v }

func TestDescribeMemoryFile(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	s.SaveNote(ctx, "about-us.md", "We make invoices simple.")
	s.SaveMemoryFile(ctx, "prices.pdf", strings.NewReader("%PDF"))
	if f, err := s.DescribeMemoryFile(ctx, "prices.pdf", " Our prices, plan by plan ", models.DescribedByLibrarian); err != nil || f.Description != "Our prices, plan by plan" {
		t.Fatalf("described %+v, %v", f, err)
	}
	files, _ := s.Memory(ctx)
	if files[1].Description != "Our prices, plan by plan" || files[1].DescribedBy != models.DescribedByLibrarian {
		t.Fatalf("listed as %+v", files[1])
	}
	for _, name := range []string{"about-us.md", "missing.pdf", "../swarble.db"} {
		if _, err := s.DescribeMemoryFile(ctx, name, "x", ""); !errors.Is(err, ErrNotFound) {
			t.Errorf("describe %s: %v", name, err)
		}
	}
	// A deleted file's description goes with it.
	s.DeleteMemoryFile(ctx, "prices.pdf")
	s.SaveMemoryFile(ctx, "prices.pdf", strings.NewReader("%PDF"))
	if files, _ := s.Memory(ctx); files[1].Description != "" {
		t.Fatalf("a new file has the old one's description: %+v", files[1])
	}
}

func TestMemoryFiles(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	s.SaveNote(ctx, "about-us.md", "We make invoices simple.")
	f, err := s.SaveMemoryFile(ctx, "../../Price list.csv", strings.NewReader("plan,price\nbasic,9\n"))
	if err != nil || f.Name != "Price list.csv" || f.Note || f.Size != 19 {
		t.Fatalf("saved %+v, %v", f, err)
	}
	// A second file of the same name gets a number.
	if again, _ := s.SaveMemoryFile(ctx, "Price list.csv", strings.NewReader("x")); again.Name != "Price list (2).csv" {
		t.Fatalf("second file named %q", again.Name)
	}
	files, _ := s.Memory(ctx)
	if len(files) != 3 || files[0].Name != "about-us.md" || !files[0].Note || files[1].Name != "Price list (2).csv" {
		t.Fatalf("memory %+v", files)
	}
	_, others, _ := s.MemoryForAgents(ctx)
	if len(others) != 2 {
		t.Fatalf("files for agents %+v", others)
	}
	r, info, err := s.OpenMemoryFile(ctx, "Price list.csv")
	if err != nil || info.Size() != 19 {
		t.Fatalf("open: %v, %v", info, err)
	}
	r.Close()
	if _, _, err := s.OpenMemoryFile(ctx, "../swarble.db"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("open outside the memory: %v", err)
	}
}

func TestCopyMemory(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	if _, err := s.CreateAgent(ctx, writer, ""); err != nil {
		t.Fatal(err)
	}
	s.SaveNote(ctx, "about-us.md", "We make invoices simple.")
	s.SaveMemoryFile(ctx, "prices.csv", strings.NewReader("basic,9"))
	copied := filepath.Join(s.workspace("writer"), models.MemoryFolder)
	// Whatever the agent left in the copy goes, and a link in its place too.
	os.MkdirAll(copied, 0o755)
	os.WriteFile(filepath.Join(copied, "mine.txt"), []byte("x"), 0o644)
	os.Symlink(s.memory, filepath.Join(copied, "prices.csv"))

	if err := s.CopyMemory(ctx, "writer"); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(copied)
	if len(entries) != 2 || entries[0].Name() != "about-us.md" || entries[1].Name() != "prices.csv" || !entries[1].Type().IsRegular() {
		t.Fatalf("copy has %v", entries)
	}
	if data, _ := os.ReadFile(filepath.Join(copied, "prices.csv")); string(data) != "basic,9" {
		t.Fatalf("prices.csv copied as %q", data)
	}

	// A deleted file goes from the copy; a changed one changes.
	s.DeleteMemoryFile(ctx, "prices.csv")
	s.SaveNote(ctx, "about-us.md", "We make invoices simple, for small shops.")
	if err := s.CopyMemory(ctx, "writer"); err != nil {
		t.Fatal(err)
	}
	entries, _ = os.ReadDir(copied)
	data, _ := os.ReadFile(filepath.Join(copied, "about-us.md"))
	if len(entries) != 1 || string(data) != "We make invoices simple, for small shops.\n" {
		t.Fatalf("copy has %v, about-us.md %q", entries, data)
	}

	// A link in place of the folder is replaced, not followed.
	os.RemoveAll(copied)
	os.Symlink(s.memory, copied)
	if err := s.CopyMemory(ctx, "writer"); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Lstat(copied); !info.IsDir() {
		t.Fatalf("%s is %v", copied, info.Mode())
	}
}

func TestReset(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	s.Setup(ctx, "Acme", "", models.User{Name: "Alex", Email: "alex@example.com"}, password)
	if _, err := s.CreateAgent(ctx, writer, ""); err != nil {
		t.Fatal(err)
	}
	s.SaveNote(ctx, "about-us.md", "We make invoices simple.")
	s.SaveFile(ctx, "reports", "may.md", strings.NewReader("May"))
	s.SetProviderKey(ctx, models.ProviderAnthropic, "sk-ant-api03-a-long-test-key", 1)
	oldKey, _ := os.ReadFile(s.secretPath())

	if err := s.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	if needed, _ := s.SetupNeeded(ctx); !needed {
		t.Fatal("after a reset Swarble should need setting up")
	}
	if company, _ := s.Company(ctx); company != "" {
		t.Fatalf("company %q after a reset", company)
	}
	for _, folder := range []string{s.agents, s.workspaces, s.memory, s.files} {
		if entries, err := os.ReadDir(folder); err != nil || len(entries) != 0 {
			t.Errorf("%s after a reset: %v, %v", folder, entries, err)
		}
	}
	if p, _ := s.Provider(ctx, models.ProviderAnthropic); p.HasKey {
		t.Fatal("the API key is still there")
	}
	if newKey, _ := os.ReadFile(s.secretPath()); string(newKey) == string(oldKey) || len(newKey) != 32 {
		t.Fatal("secret.key didn't change")
	}
	// The new key works.
	s.SetProviderKey(ctx, models.ProviderAnthropic, "sk-ant-api03-another-test-key", 1)
	if key, err := s.ProviderKey(ctx, models.ProviderAnthropic); err != nil || key != "sk-ant-api03-another-test-key" {
		t.Fatalf("key after a reset %q, %v", key, err)
	}
	// The first person to set it up again is admin, number 1.
	u, err := s.Setup(ctx, "Beta", "", models.User{Name: "Sam", Email: "sam@example.com"}, password)
	if err != nil || u.ID != 1 {
		t.Fatalf("setup after a reset: %+v, %v", u, err)
	}
}
