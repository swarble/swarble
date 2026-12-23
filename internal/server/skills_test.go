package server

import (
	"net/http"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

func TestSkills(t *testing.T) {
	o := newOffice(t, testUI)
	o.do(o.member, "POST", "/api/agents", `{"name":"Writer"}`, nil)

	if w := o.do(o.member, "POST", "/api/agents/writer/skills", `{"name":"Blog Post","description":"x","instructions":"x"}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("skill name with capitals and a space: status %d, want 400", w.Code)
	}
	if w := o.do(o.member, "POST", "/api/agents/writer/skills", `{"name":"blog-post","instructions":"x"}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("skill without a description: status %d, want 400", w.Code)
	}

	post := `{"name":"blog-post","description":"Writes a blog post.","instructions":"Draft, then cut."}`
	var skill models.Skill
	if w := o.do(o.member, "POST", "/api/agents/writer/skills", post, &skill); w.Code != http.StatusCreated || skill.Name != "blog-post" {
		t.Fatalf("create: status %d: %s", w.Code, w.Body)
	}
	if w := o.do(o.member, "POST", "/api/agents/writer/skills", post, nil); w.Code != http.StatusConflict {
		t.Fatalf("second blog-post: status %d, want 409", w.Code)
	}
	if w := o.do(o.member, "POST", "/api/agents/nobody/skills", post, nil); w.Code != http.StatusNotFound {
		t.Fatalf("skill of a missing agent: status %d, want 404", w.Code)
	}

	// The name in the path wins over one in the body.
	if w := o.do(o.member, "PUT", "/api/agents/writer/skills/blog-post", `{"name":"other","description":"Writes a post.","instructions":"Draft."}`, &skill); w.Code != http.StatusOK || skill.Name != "blog-post" || skill.Description != "Writes a post." {
		t.Fatalf("update: status %d: %s", w.Code, w.Body)
	}
	if w := o.do(o.member, "PUT", "/api/agents/writer/skills/nothing", `{"description":"x","instructions":"x"}`, nil); w.Code != http.StatusNotFound {
		t.Fatalf("update of a missing skill: status %d, want 404", w.Code)
	}

	var skills []models.Skill
	o.do(o.member, "GET", "/api/agents/writer/skills", "", &skills)
	if len(skills) != 1 || skills[0].Instructions != "Draft." {
		t.Fatalf("skills %+v", skills)
	}
	var agent models.Agent
	o.do(o.member, "GET", "/api/agents/writer", "", &agent)
	if len(agent.Skills) != 1 || agent.Skills[0] != "blog-post" {
		t.Fatalf("agent's skills %v", agent.Skills)
	}

	if w := o.do(o.member, "DELETE", "/api/agents/writer/skills/blog-post", "", nil); w.Code != http.StatusNoContent {
		t.Fatalf("delete: status %d", w.Code)
	}
	if w := o.do(o.member, "DELETE", "/api/agents/writer/skills/blog-post", "", nil); w.Code != http.StatusNotFound {
		t.Fatalf("second delete: status %d, want 404", w.Code)
	}
}
