package store

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

// Every template that ships, if any does, makes a valid agent, with skills
// that read.
func TestShippedTemplates(t *testing.T) {
	s, err := Open(t.TempDir(), "", os.DirFS("../../templates"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	list, err := s.Templates(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	checkTemplates(t, s, list)
}

// The templates of the tests (testdata/templates) make valid agents, with
// all their skills or those picked.
func TestTemplates(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	list, err := s.Templates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != "code-reviewer" || list[1].Category != "Marketing" {
		t.Fatalf("templates %+v, want the two of testdata, by name", list)
	}
	checkTemplates(t, s, list)
	// Only the skills picked, if some are.
	tmpl := list[0]
	picked := models.Agent{Name: "Picky", Runner: tmpl.Runner, Provider: tmpl.Provider, Tools: tmpl.Tools, Skills: []string{tmpl.Skills[0].Name}}
	if a, err := s.CreateAgent(ctx, picked, tmpl.ID); err != nil || !slices.Equal(a.Skills, picked.Skills) {
		t.Fatalf("agent from %s with one skill picked: %+v, %v", tmpl.ID, a, err)
	}
	if a, err := s.CreateAgent(ctx, models.Agent{Name: "Bare", Runner: tmpl.Runner, Provider: tmpl.Provider, Skills: []string{}}, tmpl.ID); err != nil || len(a.Skills) != 0 {
		t.Fatalf("agent from %s with no skill picked: %+v, %v", tmpl.ID, a, err)
	}
	if _, err := s.CreateAgent(ctx, writer, "no-such-template"); err == nil {
		t.Fatal("agent from a template that doesn't exist")
	}
	if entries, _ := os.ReadDir(s.agents); len(entries) != len(list)+2 {
		t.Fatalf("%d agent folders after a failed create, want %d", len(entries), len(list)+2)
	}
}

// checkTemplates makes an agent from each template of list, and checks it.
func checkTemplates(t *testing.T, s *Store, list []models.Template) {
	t.Helper()
	ctx := context.Background()
	for _, tmpl := range list {
		if tmpl.Description == "" || len(tmpl.Skills) == 0 {
			t.Errorf("template %s has no description or no skills: %+v", tmpl.ID, tmpl)
		}
		a := models.Agent{Name: tmpl.Name, Title: tmpl.Title, Runner: tmpl.Runner, Provider: tmpl.Provider, Model: tmpl.Model, Tools: tmpl.Tools, Instructions: tmpl.Instructions}
		if err := a.Validate(); err != nil {
			t.Errorf("template %s: %v", tmpl.ID, err)
			continue
		}
		a, err := s.CreateAgent(ctx, a, tmpl.ID)
		if err != nil {
			t.Fatalf("agent from %s: %v", tmpl.ID, err)
		}
		var names []string
		for _, sk := range tmpl.Skills {
			if sk.Description == "" {
				t.Errorf("skill %s of template %s has no description", sk.Name, tmpl.ID)
			}
			names = append(names, sk.Name)
		}
		if !slices.Equal(a.Skills, names) {
			t.Errorf("agent from %s has skills %v, want %v", tmpl.ID, a.Skills, names)
		}
		if tmpl.Category == "" {
			t.Errorf("template %s has no category", tmpl.ID)
		}
		skills, err := s.Skills(ctx, a.ID)
		if err != nil {
			t.Fatalf("skills of %s: %v", tmpl.ID, err)
		}
		for _, sk := range skills {
			if err := sk.Validate(); err != nil {
				t.Errorf("skill %s of %s: %v", sk.Name, tmpl.ID, err)
			}
		}
	}
}
