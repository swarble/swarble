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

func TestRemember(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	if _, err := s.CreateAgent(ctx, writer, ""); err != nil {
		t.Fatal(err)
	}
	day := "2026-12-23"
	src := "[post 4](#/posts/4)"
	if got, err := s.Remember(ctx, "writer", Remembering{Fact: "Ada wants figures in a table.", Day: day, Source: src}); err != nil || got != "Remembered, in MEMORY.md." {
		t.Fatalf("remember: %q, %v", got, err)
	}
	// Under a topic: MEMORY.md points to its file.
	got, err := s.Remember(ctx, "writer", Remembering{Fact: "Ada runs a shop in Izmir.", Topic: "Customers", Day: day, Source: src})
	if err != nil || got != "Remembered, in memory-topics/customers.md, which MEMORY.md now points to." {
		t.Fatalf("remember under a topic: %q, %v", got, err)
	}
	s.Remember(ctx, "writer", Remembering{Fact: "Bora pays late.", Topic: "customers", Day: day})
	m, _ := s.AgentMemory(ctx, "writer")
	want := "- Ada wants figures in a table. (2026-12-23, [post 4](#/posts/4))\n- memory-topics/customers.md: Ada runs a shop in Izmir.\n"
	if m.Content != want || len(m.Topics) != 1 || m.Topics[0].Name != "customers.md" || m.Told != models.BudgetFor(200_000).Agent {
		t.Fatalf("memory %+v", m)
	}
	topic, _ := s.AgentTopic(ctx, "writer", "customers.md")
	if topic.Content != "# customers\n- Ada runs a shop in Izmir. (2026-12-23, [post 4](#/posts/4))\n- Bora pays late. (2026-12-23)\n" {
		t.Fatalf("topic %q", topic.Content)
	}

	// What a fact makes untrue goes to the archive, with the day.
	if _, err := s.Remember(ctx, "writer", Remembering{Fact: "Ada wants figures in a chart.", Replaces: "in a table", Day: "2027-01-05"}); err != nil {
		t.Fatal(err)
	}
	m, _ = s.AgentMemory(ctx, "writer")
	if strings.Contains(m.Content, "in a table") || !strings.Contains(m.Content, "- Ada wants figures in a chart. (2027-01-05)") {
		t.Fatalf("memory after replacing %q", m.Content)
	}
	archive, _ := s.AgentTopic(ctx, "writer", models.ArchiveTopic)
	if !strings.Contains(archive.Content, "- Ada wants figures in a table. (2026-12-23, [post 4](#/posts/4)) (no longer true from 2027-01-05)") {
		t.Fatalf("archive %q", archive.Content)
	}

	for _, r := range []Remembering{{Fact: " "}, {Fact: strings.Repeat("x", 2000)}, {Fact: "x", Topic: "!!"}, {Fact: "x", Topic: "archive"}, {Fact: "x", Replaces: "nothing like it"}} {
		if _, err := s.Remember(ctx, "writer", r); err == nil {
			t.Errorf("remember %+v: no error", r)
		}
	}
	if _, err := s.Remember(ctx, "nobody", Remembering{Fact: "x"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("remember for no agent: %v", err)
	}
}

func TestAgentTopics(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	s.CreateAgent(ctx, writer, "")
	if _, err := s.SaveAgentTopic(ctx, "writer", "tools.md", "# Tools\n\n- HubSpot for leads."); err != nil {
		t.Fatal(err)
	}
	// One the agent made itself, and what isn't a topic file.
	dir := filepath.Join(s.workspace("writer"), models.AgentTopicsFolder)
	os.WriteFile(filepath.Join(dir, "people.md"), []byte("- Ada"), 0o644)
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o644)
	m, _ := s.AgentMemory(ctx, "writer")
	if len(m.Topics) != 2 || m.Topics[0].Name != "people.md" || m.Topics[1].Name != "tools.md" {
		t.Fatalf("topics %+v", m.Topics)
	}
	if _, err := s.SaveAgentTopic(ctx, "writer", "tools.md", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AgentTopic(ctx, "writer", "tools.md"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a deleted topic: %v", err)
	}
	for _, name := range []string{"../MEMORY.md", "notes.txt", "Tools.md"} {
		if _, err := s.AgentTopic(ctx, "writer", name); !errors.Is(err, ErrNotFound) {
			t.Errorf("topic %q: %v", name, err)
		}
	}
}
