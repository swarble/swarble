package store

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

// evalMemory fills the company memory of s with the test company's, in
// testdata/memory-eval/memory: Kalem, which sells notebooks, with notes in
// Turkish and English, two long ones, and two uploaded files, one of them a
// PDF described by the librarian.
func evalMemory(t *testing.T, s *Store) {
	t.Helper()
	ctx := context.Background()
	dir := filepath.Join("testdata", "memory-eval", "memory")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(s.memory, e.Name()), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.DescribeMemoryFile(ctx, "Brand guide.pdf", "The brand guide: logo, colors and type, as a PDF", models.DescribedByLibrarian); err != nil {
		t.Fatal(err)
	}
}

// evalQuestions are the questions of the eval, with the note or file each
// should find, and what should find nothing.
type evalQuestions struct {
	Found []struct {
		Q    string `json:"q"`
		Want string `json:"want"`
	} `json:"found"`
	Nothing []string `json:"nothing"`
}

func readEvalQuestions(t *testing.T) evalQuestions {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "memory-eval", "questions.json"))
	if err != nil {
		t.Fatal(err)
	}
	var q evalQuestions
	if err := json.Unmarshal(data, &q); err != nil {
		t.Fatal(err)
	}
	return q
}

// TestSearchEval is the eval of the memory's search: each question finds
// its note or file among the first three of what Swarble searches before a
// run, and a greeting finds nothing.
func TestSearchEval(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	evalMemory(t, s)
	q := readEvalQuestions(t)
	found := 0
	for _, c := range q.Found {
		hits, err := s.Search(ctx, SearchQuery{Text: c.Q, Scopes: []string{models.ScopeCompany}, Limit: 6, MinTerms: 2})
		if err != nil {
			t.Fatal(err)
		}
		var refs []string
		for _, h := range hits {
			if !slices.Contains(refs, h.Ref) {
				refs = append(refs, h.Ref)
			}
		}
		if i := slices.Index(refs, c.Want); i >= 0 && i < 3 {
			found++
		} else {
			t.Errorf("%q found %v, not %s among the first three", c.Q, refs, c.Want)
		}
	}
	t.Logf("%d of %d questions found what they need", found, len(q.Found))
	for _, text := range q.Nothing {
		if hits, _ := s.Search(ctx, SearchQuery{Text: text, Scopes: []string{models.ScopeCompany}, MinTerms: 2}); len(hits) > 0 {
			t.Errorf("%q found %v", text, hits)
		}
	}
}

func TestSearch(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	for _, a := range []models.Agent{writer, {Name: "Analyst", Runner: models.RunnerClaude, Provider: models.ProviderAnthropic}} {
		if _, err := s.CreateAgent(ctx, a, ""); err != nil {
			t.Fatal(err)
		}
	}
	s.SaveNote(ctx, "pricing.md", "# Pricing\n\n## Plans\n\nThe Pro plan is 29 USD a month.")
	s.SaveAgentMemory(ctx, "writer", "- Ada wants figures in a table.")
	s.SaveAgentMemory(ctx, "analyst", "- Ada wants figures in a chart.")

	// Without case or diacritics, a word inside another, by its stem.
	hits, err := s.Search(ctx, SearchQuery{Text: "PRICES of the pro plan", AgentID: "writer"})
	if err != nil || len(hits) == 0 || hits[0].Ref != "company:pricing.md" || hits[0].Title != "pricing.md › Plans" || hits[0].Scope != models.ScopeCompany {
		t.Fatalf("hits %+v, %v", hits, err)
	}
	// An agent finds its own memory, and never another's.
	hits, _ = s.Search(ctx, SearchQuery{Text: "Ada figures", AgentID: "writer"})
	if len(hits) != 1 || hits[0].Ref != "own:MEMORY.md" || !strings.Contains(hits[0].Text, "table") {
		t.Fatalf("writer found %+v", hits)
	}
	if hits, _ := s.Search(ctx, SearchQuery{Text: "Ada figures"}); len(hits) != 0 {
		t.Fatalf("a search for no agent found %+v", hits)
	}
	// A change is found at once, and what was deleted isn't.
	s.SaveNote(ctx, "pricing.md", "# Pricing\n\nThe Pro plan is 35 USD a month.")
	if hits, _ := s.Search(ctx, SearchQuery{Text: "pro plan"}); len(hits) != 1 || !strings.Contains(hits[0].Text, "35 USD") {
		t.Fatalf("after a change %+v", hits)
	}
	s.DeleteMemoryFile(ctx, "pricing.md")
	if hits, _ := s.Search(ctx, SearchQuery{Text: "pro plan"}); len(hits) != 0 {
		t.Fatalf("after deleting %+v", hits)
	}

	// Posts: a conversation is found once one of its runs is done.
	run, _ := s.CreateRun(ctx, models.Run{AgentID: "writer", UserID: 0, Prompt: "Draft the newsletter about the autumn collection"})
	s.StartRun(ctx, run.ID)
	run.Status, run.Result = models.StatusDone, "Drafted newsletter.md: three planners, one notebook."
	s.FinishRun(ctx, run, asks(run))
	hits, _ = s.Search(ctx, SearchQuery{Text: "autumn newsletter", Scopes: []string{models.ScopePosts}})
	if len(hits) != 1 || hits[0].Ref != "post:1" || !strings.HasPrefix(hits[0].Title, "Post 1: Draft the newsletter") {
		t.Fatalf("posts found %+v", hits)
	}
	title, text, err := s.ReadMemory(ctx, "writer", "post:1", 0)
	if err != nil || !strings.Contains(text, "writer answered:\nDrafted newsletter.md") || !strings.HasPrefix(title, "Post 1") {
		t.Fatalf("read post: %q, %q, %v", title, text, err)
	}
	// A deleted agent's posts go from the index.
	s.DeleteAgent(ctx, "writer")
	if hits, _ := s.Search(ctx, SearchQuery{Text: "autumn newsletter", Scopes: []string{models.ScopePosts}}); len(hits) != 0 {
		t.Fatalf("a deleted agent's post found %+v", hits)
	}
}

func TestReadMemory(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	s.CreateAgent(ctx, writer, "")
	evalMemory(t, s)
	s.SaveAgentTopic(ctx, "writer", "customers.md", "# Customers\n\n- Ada runs a shop in Izmir.")

	if _, text, err := s.ReadMemory(ctx, "writer", "company:pricing.md", 0); err != nil || !strings.HasPrefix(text, "(Our subscription plans and their prices)\n\n# Pricing") {
		t.Fatalf("a note: %q, %v", text, err)
	}
	if _, text, _ := s.ReadMemory(ctx, "writer", "company:Fiyat listesi 2027.csv", 0); !strings.Contains(text, "Yıllık planlayıcı,450") {
		t.Fatalf("a CSV: %q", text)
	}
	if _, text, _ := s.ReadMemory(ctx, "writer", "company:Brand guide.pdf", 0); !strings.Contains(text, "can't read as text: read it as .memory/Brand guide.pdf") {
		t.Fatalf("a PDF: %q", text)
	}
	if _, text, _ := s.ReadMemory(ctx, "writer", "own:memory-topics/customers.md", 0); !strings.Contains(text, "Ada runs a shop") {
		t.Fatalf("a topic: %q", text)
	}
	if _, text, _ := s.ReadMemory(ctx, "writer", "company:calisan-el-kitabi.md", 1000); !strings.HasSuffix(text, "(cut here: it goes on)") || len(text) > 1100 {
		t.Fatalf("a long note isn't cut: %d bytes", len(text))
	}
	for _, ref := range []string{"company:missing.md", "own:../../swarble.db", "own:notes.txt", "post:x", "post:99", "secret.key", "other:x"} {
		if _, _, err := s.ReadMemory(ctx, "writer", ref, 0); !errors.Is(err, ErrNotFound) {
			t.Errorf("read %s: %v", ref, err)
		}
	}
}

func TestSearchIndexIsACache(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := Open(dir, "", templates)
	if err != nil {
		t.Fatal(err)
	}
	s.SaveNote(ctx, "pricing.md", "The Pro plan is 29 USD a month.")
	if hits, _ := s.Search(ctx, SearchQuery{Text: "pro plan"}); len(hits) != 1 {
		t.Fatalf("hits %+v", hits)
	}
	s.Close()
	// An index of another version, or a damaged one, is made again.
	for _, junk := range []string{"not a database", ""} {
		if junk == "" {
			os.Remove(filepath.Join(dir, IndexFile))
		} else {
			os.WriteFile(filepath.Join(dir, IndexFile), []byte(junk), 0o600)
		}
		os.Remove(filepath.Join(dir, IndexFile+"-wal"))
		s, err := Open(dir, "", templates)
		if err != nil {
			t.Fatal(err)
		}
		if hits, err := s.Search(ctx, SearchQuery{Text: "pro plan"}); err != nil || len(hits) != 1 {
			t.Fatalf("after %q: %+v, %v", junk, hits, err)
		}
		s.Close()
	}
	// It is left out of backups.
	s, _ = Open(dir, "", templates)
	defer s.Close()
	var b bytes.Buffer
	if err := s.Backup(ctx, &b); err != nil {
		t.Fatal(err)
	}
	gz, err := gzip.NewReader(&b)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err != nil {
			break
		}
		if strings.Contains(hdr.Name, IndexFile) {
			t.Fatalf("the backup has %s", hdr.Name)
		}
	}
}

func TestSearchTerms(t *testing.T) {
	for text, want := range map[string]string{
		"Müşteri İADE politikası":       "muste iade polit",
		"merhaba, nasılsın?":            "",
		"Hello there! Thanks":           "",
		"Ürünlerin fiyatları 2027 için": "urunl fiyat 2027",
		"a an to of":                    "",
	} {
		if got := strings.Join(searchTerms(text), " "); got != want {
			t.Errorf("searchTerms(%q) = %q, want %q", text, got, want)
		}
	}
}
