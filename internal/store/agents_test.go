package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

func TestAgents(t *testing.T) {
	ctx := context.Background()
	s := open(t)

	a, err := s.CreateAgent(ctx, models.Agent{Name: "Writer", Title: "Content writer", Instructions: "Short sentences.", Runner: "claude", Provider: "anthropic", Model: "sonnet", Tools: []string{"read", "web"}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if a.ID != "writer" || a.Name != "Writer" || a.Instructions != "Short sentences." || !slices.Equal(a.Tools, []string{"read", "web"}) {
		t.Fatalf("created %+v", a)
	}
	if info, err := os.Stat(a.Workspace); err != nil || !info.IsDir() {
		t.Fatalf("workspace: %v", err)
	}
	if strings.HasPrefix(a.Workspace, a.Folder) {
		t.Fatalf("workspace %s is in the agent's folder, which runs keep out of their reach", a.Workspace)
	}
	if info, _ := os.Stat(a.Workspace); info.Mode()&os.ModeSetgid == 0 || info.Mode().Perm() != 0o770 {
		t.Fatalf("workspace has mode %v: the group that runs agents needs to write in it", info.Mode())
	}

	// Another agent of the same name gets a folder of its own; one without
	// tools gets the default ones.
	b, err := s.CreateAgent(ctx, models.Agent{Name: "writer"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if b.ID != "writer-2" || !slices.Equal(b.Tools, models.DefaultTools) {
		t.Fatalf("second writer %+v", b)
	}
	if _, err := s.CreateAgent(ctx, models.Agent{Name: "Analyst"}, ""); err != nil {
		t.Fatal(err)
	}
	agents, err := s.Agents(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, a := range agents {
		names = append(names, a.ID)
	}
	if !slices.Equal(names, []string{"analyst", "writer", "writer-2"}) {
		t.Fatalf("agents %v, want analyst, writer, writer-2", names)
	}

	a.Title, a.Name = "Editor", "Writer Two" // its ID stays
	if a, err = s.UpdateAgent(ctx, a); err != nil || a.Title != "Editor" || a.ID != "writer" {
		t.Fatalf("updated %+v, %v", a, err)
	}
	if _, err := s.UpdateAgent(ctx, models.Agent{ID: "nobody", Name: "Nobody"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update of a missing agent: %v, want ErrNotFound", err)
	}

	run, _ := s.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "draft the launch post"})
	if err := s.DeleteAgent(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Agent(ctx, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted agent: %v, want ErrNotFound", err)
	}
	for _, folder := range []string{a.Folder, a.Workspace} {
		if _, err := os.Stat(folder); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("deleted agent's %s: %v, want it gone", folder, err)
		}
	}
	if _, err := s.Run(ctx, run.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("run of a deleted agent: %v, want ErrNotFound", err)
	}
}

func TestAgentWrittenByHand(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	folder := filepath.Join(s.agents, "reviewer")
	os.MkdirAll(folder, 0o755)
	os.WriteFile(filepath.Join(folder, "AGENT.md"), []byte(`---
name: Reviewer
description: kept, though Swarble doesn't use it
tools: [Read, Grep]
---

Review the code you are given.
`), 0o644)
	os.WriteFile(filepath.Join(folder, "mcp.json"), []byte(`{"mcpServers": {"linear": {}, "github": {}}}`), 0o644)

	a, err := s.Agent(ctx, "reviewer")
	if err != nil {
		t.Fatal(err)
	}
	// It has the first Swarble's fields: Claude Code's tool names, and no
	// runner.
	if a.Name != "Reviewer" || a.Instructions != "Review the code you are given." || a.Runner != "claude" || a.Provider != "anthropic" ||
		!slices.Equal(a.Tools, []string{"read"}) || !slices.Equal(a.MCPServers, []string{"github", "linear"}) {
		t.Fatalf("read %+v", a)
	}

	// Saving it keeps the fields Swarble doesn't know.
	a.Model = "opus"
	if _, err := s.UpdateAgent(ctx, a); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(folder, "AGENT.md"))
	if !strings.Contains(string(data), "description: kept") || !strings.Contains(string(data), "model: opus") || !strings.Contains(string(data), "runner: claude") {
		t.Fatalf("saved AGENT.md:\n%s", data)
	}

	// A folder without AGENT.md isn't an agent.
	os.MkdirAll(filepath.Join(s.agents, "notes"), 0o755)
	if agents, _ := s.Agents(ctx); len(agents) != 1 {
		t.Fatalf("agents %+v, want only the reviewer", agents)
	}
}

func TestAgentIDsArePaths(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	for _, id := range []string{"..", "../agents", "a/b", ""} {
		if _, err := s.Agent(ctx, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("agent %q: %v, want ErrNotFound", id, err)
		}
		if err := s.DeleteAgent(ctx, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("delete agent %q: %v, want ErrNotFound", id, err)
		}
	}
}

func TestFolderNameOf(t *testing.T) {
	for name, want := range map[string]string{
		"Writer":                 "writer",
		"Content Writer":         "content-writer",
		"  SEO / ASO expert! ":   "seo-aso-expert",
		"Ayşe Işık":              "ayse-isik",
		"Ünal Çağrı":             "unal-cagri",
		"R2-D2":                  "r2-d2",
		"日本":                     "agent",
		strings.Repeat("a", 100): strings.Repeat("a", models.MaxFolderName-6),
	} {
		if got := folderNameOf(name); got != want {
			t.Errorf("folderNameOf(%q) = %q, want %q", name, got, want)
		}
		if got := folderNameOf(name); !models.ValidFolderName(got) {
			t.Errorf("folderNameOf(%q) = %q, which isn't a valid folder name", name, got)
		}
	}
}
