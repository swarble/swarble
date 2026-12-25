package models

import (
	"github.com/swarble/swarble/internal/i18n"
)

// Skill is something an agent knows how to do, in the open Agent Skills
// format: a folder in the agent's skills/, named after the skill, with a
// SKILL.md in it. SKILL.md holds Name and Description up top, in YAML, and
// Instructions below. The folder may hold more files that the instructions
// point to, like scripts and templates.
//
// The agent sees the name and description of every skill it has, and reads
// a skill's instructions when a task calls for it. People also run a skill
// with a click: a run of its own, told what Input asks for, if anything.
type Skill struct {
	Name         string `json:"name"`         // its folder's name, e.g. "blog-post"
	Description  string `json:"description"`  // what it does, and when to use it
	Input        string `json:"input"`        // what a run of it needs, e.g. "the page's address"; "" if nothing (argument-hint in SKILL.md)
	Instructions string `json:"instructions"` // how to do it
}

// The longest description and input a skill may have, in bytes.
const (
	MaxSkillDescription = 1024
	MaxSkillInput       = 200
)

// Validate reports what is wrong with the skill, if anything. Its error is
// written for the person who wrote the skill.
func (s Skill) Validate() error {
	switch {
	case !ValidFolderName(s.Name):
		return i18n.Errorf("A skill's name is lowercase letters, digits and hyphens, like blog-post, at most 64 of them.")
	case s.Description == "":
		return i18n.Errorf("A skill needs a description: what it does, and when to use it. Claude picks skills by it.")
	case len(s.Description) > MaxSkillDescription:
		return i18n.Errorf("The description is too long: at most 1024 characters.")
	case len(s.Input) > MaxSkillInput:
		return i18n.Errorf("What it needs is too long: at most 200 characters.")
	case s.Instructions == "":
		return i18n.Errorf("A skill needs instructions: how to do it.")
	}
	return nil
}
