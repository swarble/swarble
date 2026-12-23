package models

import (
	"strings"
	"testing"
)

func TestSkillValidate(t *testing.T) {
	ok := Skill{Name: "blog-post", Description: "Writes a blog post. Use when asked for one.", Instructions: "Draft, then cut."}
	if err := ok.Validate(); err != nil {
		t.Fatalf("valid skill: %v", err)
	}
	for name, change := range map[string]func(*Skill){
		"no name":              func(s *Skill) { s.Name = "" },
		"name with capitals":   func(s *Skill) { s.Name = "Blog-Post" },
		"name with a slash":    func(s *Skill) { s.Name = "../blog-post" },
		"no description":       func(s *Skill) { s.Description = "" },
		"description too long": func(s *Skill) { s.Description = strings.Repeat("a", MaxSkillDescription+1) },
		"no instructions":      func(s *Skill) { s.Instructions = "" },
	} {
		s := ok
		change(&s)
		if s.Validate() == nil {
			t.Errorf("%s: Validate() = nil, want an error", name)
		}
	}
}
