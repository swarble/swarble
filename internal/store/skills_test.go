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

func TestSkills(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	a, _ := s.CreateAgent(ctx, writer, "")

	post := models.Skill{Name: "blog-post", Description: "Writes a blog post. Use when asked for one.", Instructions: "Draft, then cut a third."}
	if _, err := s.CreateSkill(ctx, a.ID, post); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateSkill(ctx, a.ID, post); !errors.Is(err, ErrExists) {
		t.Fatalf("second blog-post: %v, want ErrExists", err)
	}
	if _, err := s.CreateSkill(ctx, a.ID, models.Skill{Name: "announcement", Description: "Writes an announcement.", Instructions: "One paragraph."}); err != nil {
		t.Fatal(err)
	}

	skills, err := s.Skills(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(skills) != 2 || skills[0].Name != "announcement" || skills[1] != post {
		t.Fatalf("skills %+v", skills)
	}
	if a, _ = s.Agent(ctx, a.ID); !slices.Equal(a.Skills, []string{"announcement", "blog-post"}) {
		t.Fatalf("agent's skills %v", a.Skills)
	}

	// The file is in the Agent Skills format.
	data, _ := os.ReadFile(filepath.Join(a.Folder, "skills", "blog-post", "SKILL.md"))
	if want := "---\nname: blog-post\ndescription: Writes a blog post. Use when asked for one.\n---\n\nDraft, then cut a third.\n"; string(data) != want {
		t.Fatalf("SKILL.md:\n%s\nwant:\n%s", data, want)
	}

	// Saving a skill keeps the other files of its folder.
	script := filepath.Join(a.Folder, "skills", "blog-post", "count.sh")
	os.WriteFile(script, []byte("wc -w \"$1\"\n"), 0o755)
	post.Instructions = "Draft, then cut a third. Count the words with count.sh."
	if got, err := s.UpdateSkill(ctx, a.ID, post); err != nil || !strings.Contains(got.Instructions, "count.sh") {
		t.Fatalf("updated %+v, %v", got, err)
	}
	if _, err := os.Stat(script); err != nil {
		t.Fatalf("the skill's script: %v", err)
	}
	if _, err := s.UpdateSkill(ctx, a.ID, models.Skill{Name: "nothing", Description: "x", Instructions: "x"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update of a missing skill: %v, want ErrNotFound", err)
	}

	if err := s.DeleteSkill(ctx, a.ID, "blog-post"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(script); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted skill's folder: %v, want it gone", err)
	}
	if err := s.DeleteSkill(ctx, a.ID, "../../writer"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete of a path: %v, want ErrNotFound", err)
	}
	if _, err := s.Skills(ctx, "nobody"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("skills of a missing agent: %v, want ErrNotFound", err)
	}
}
