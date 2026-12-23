package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/goccy/go-yaml"

	"github.com/swarble/swarble/internal/models"
)

// skillFront is the front matter of SKILL.md. argument-hint is Claude
// Code's name for what a skill is run with.
type skillFront struct {
	Description string `yaml:"description"`
	Input       string `yaml:"argument-hint"`
}

// Skill returns skill name of agent agentID.
func (s *Store) Skill(ctx context.Context, agentID, name string) (models.Skill, error) {
	folder, err := s.existingAgentFolder(agentID)
	if err != nil {
		return models.Skill{}, err
	}
	return readSkill(folder, name)
}

// Skills returns agent agentID's skills, by name.
func (s *Store) Skills(ctx context.Context, agentID string) ([]models.Skill, error) {
	folder, err := s.existingAgentFolder(agentID)
	if err != nil {
		return nil, err
	}
	names, err := skillNames(folder)
	if err != nil {
		return nil, err
	}
	skills := make([]models.Skill, 0, len(names))
	for _, name := range names {
		sk, err := readSkill(folder, name)
		if err != nil {
			return nil, err
		}
		skills = append(skills, sk)
	}
	return skills, nil
}

// CreateSkill adds skill sk to agent agentID and returns it as stored. It
// returns ErrExists if the agent has a skill of that name.
func (s *Store) CreateSkill(ctx context.Context, agentID string, sk models.Skill) (models.Skill, error) {
	folder, err := s.existingAgentFolder(agentID)
	if err != nil {
		return models.Skill{}, err
	}
	dir, err := skillFolder(folder, sk.Name)
	if err != nil {
		return models.Skill{}, err
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return models.Skill{}, err
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return models.Skill{}, ErrExists
		}
		return models.Skill{}, err
	}
	if err := writeSkillFile(dir, sk); err != nil {
		os.RemoveAll(dir)
		return models.Skill{}, err
	}
	return readSkill(folder, sk.Name)
}

// UpdateSkill saves the SKILL.md of skill sk of agent agentID and returns
// the skill as stored. The other files of its folder stay.
func (s *Store) UpdateSkill(ctx context.Context, agentID string, sk models.Skill) (models.Skill, error) {
	folder, err := s.existingAgentFolder(agentID)
	if err != nil {
		return models.Skill{}, err
	}
	if _, err := readSkill(folder, sk.Name); err != nil {
		return models.Skill{}, err
	}
	dir, _ := skillFolder(folder, sk.Name)
	if err := writeSkillFile(dir, sk); err != nil {
		return models.Skill{}, err
	}
	return readSkill(folder, sk.Name)
}

// DeleteSkill deletes skill name of agent agentID: its folder, with every
// file in it.
func (s *Store) DeleteSkill(ctx context.Context, agentID, name string) error {
	folder, err := s.existingAgentFolder(agentID)
	if err != nil {
		return err
	}
	if _, err := readSkill(folder, name); err != nil {
		return err
	}
	dir, _ := skillFolder(folder, name)
	return os.RemoveAll(dir)
}

// skillFolder returns the folder of skill name in the agent's folder. It
// returns ErrNotFound if name can't be a skill's name, so that a name like
// "../x" never names a path.
func skillFolder(agentFolder, name string) (string, error) {
	if !models.ValidFolderName(name) {
		return "", ErrNotFound
	}
	return filepath.Join(agentFolder, models.SkillsFolder, name), nil
}

// readSkill reads skill name from the agent's folder.
func readSkill(agentFolder, name string) (models.Skill, error) {
	dir, err := skillFolder(agentFolder, name)
	if err != nil {
		return models.Skill{}, err
	}
	path := filepath.Join(dir, models.SkillFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return models.Skill{}, notExist(err)
	}
	var front skillFront
	body, err := readFrontMatter(data, &front)
	if err != nil {
		return models.Skill{}, fmt.Errorf("%s: %w", path, err)
	}
	return models.Skill{Name: name, Description: front.Description, Input: front.Input, Instructions: body}, nil
}

// writeSkillFile writes the SKILL.md of skill sk in its folder, dir.
func writeSkillFile(dir string, sk models.Skill) error {
	return writeFrontMatter(filepath.Join(dir, models.SkillFile), yaml.MapSlice{
		{Key: "name", Value: sk.Name},
		{Key: "description", Value: sk.Description},
		{Key: "argument-hint", Value: sk.Input},
	}, sk.Instructions)
}

// skillNames returns the names of the skills in the agent's folder, in
// order: the folders in its skills/ that have a SKILL.md.
func skillNames(agentFolder string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(agentFolder, models.SkillsFolder))
	if errors.Is(err, fs.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, e := range entries {
		if !e.IsDir() || !models.ValidFolderName(e.Name()) {
			continue
		}
		if _, err := os.Stat(filepath.Join(agentFolder, models.SkillsFolder, e.Name(), models.SkillFile)); err == nil {
			names = append(names, e.Name())
		}
	}
	return names, nil
}
