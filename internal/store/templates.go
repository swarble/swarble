package store

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/swarble/swarble/internal/models"
)

// templateFront is the front matter of a template's AGENT.md: an agent's
// (see agentFront), its description and its category. An agent made from a
// template with manager set is a manager.
type templateFront struct {
	Name        string   `yaml:"name"`
	Title       string   `yaml:"title"`
	Description string   `yaml:"description"`
	Category    string   `yaml:"category"`
	Runner      string   `yaml:"runner"`
	Provider    string   `yaml:"provider"`
	Model       string   `yaml:"model"`
	Tools       []string `yaml:"tools"`
	Manager     bool     `yaml:"manager"`
}

// Templates returns the agent templates, by name. It skips a template that
// can't be read.
func (s *Store) Templates(ctx context.Context) ([]models.Template, error) {
	entries, err := fs.ReadDir(s.templates, ".")
	if err != nil {
		return nil, err
	}
	templates := []models.Template{}
	for _, e := range entries {
		if !e.IsDir() || !models.ValidFolderName(e.Name()) {
			continue
		}
		if t, err := s.Template(ctx, e.Name()); err == nil {
			templates = append(templates, t)
		}
	}
	slices.SortStableFunc(templates, func(a, b models.Template) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return templates, nil
}

// Template returns template id.
func (s *Store) Template(ctx context.Context, id string) (models.Template, error) {
	if !models.ValidFolderName(id) {
		return models.Template{}, ErrNotFound
	}
	data, err := fs.ReadFile(s.templates, path.Join(id, models.AgentFile))
	if err != nil {
		return models.Template{}, notExist(err)
	}
	var front templateFront
	body, err := readFrontMatter(data, &front)
	if err != nil {
		return models.Template{}, fmt.Errorf("template %s: %w", id, err)
	}
	t := models.Template{
		ID:           id,
		Name:         front.Name,
		Title:        front.Title,
		Description:  front.Description,
		Category:     front.Category,
		Runner:       front.Runner,
		Provider:     front.Provider,
		Model:        front.Model,
		Tools:        models.NormalizeTools(front.Tools),
		Manager:      front.Manager,
		Instructions: body,
		Skills:       []models.TemplateSkill{},
	}
	fillAgentDefaults(&t.Name, id, &t.Runner, &t.Provider, &t.Tools)
	skills, _ := fs.ReadDir(s.templates, path.Join(id, models.SkillsFolder))
	for _, e := range skills {
		if !e.IsDir() || !models.ValidFolderName(e.Name()) {
			continue
		}
		data, err := fs.ReadFile(s.templates, path.Join(id, models.SkillsFolder, e.Name(), models.SkillFile))
		if err != nil {
			continue
		}
		var sk skillFront
		if _, err := readFrontMatter(data, &sk); err != nil {
			return models.Template{}, fmt.Errorf("template %s, skill %s: %w", id, e.Name(), err)
		}
		t.Skills = append(t.Skills, models.TemplateSkill{Name: e.Name(), Description: sk.Description, Input: sk.Input})
	}
	return t, nil
}

// copyTemplateSkills copies the skills of template id, every file of their
// folders, into an agent's folder: those named in only, or all of them if
// only is nil.
func (s *Store) copyTemplateSkills(id, agentFolder string, only []string) error {
	from := path.Join(id, models.SkillsFolder)
	if _, err := fs.Stat(s.templates, from); err != nil {
		return nil // a template without skills
	}
	return fs.WalkDir(s.templates, from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(p, id+"/")
		// skills/<name>/…: a skill that wasn't picked stays out, folder and all.
		if parts := strings.Split(rel, "/"); only != nil && len(parts) > 1 && !slices.Contains(only, parts[1]) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		to := filepath.Join(agentFolder, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(to, 0o755)
		}
		data, err := fs.ReadFile(s.templates, p)
		if err != nil {
			return err
		}
		return writeFile(to, data)
	})
}
