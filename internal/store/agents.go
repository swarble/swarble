package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/goccy/go-yaml"
	"golang.org/x/text/unicode/norm"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
)

// agentFront is the front matter of AGENT.md.
type agentFront struct {
	Name          string   `yaml:"name"`
	Title         string   `yaml:"title"`
	Avatar        string   `yaml:"avatar"`
	Color         string   `yaml:"color"`
	Runner        string   `yaml:"runner"`
	Provider      string   `yaml:"provider"`
	Model         string   `yaml:"model"`
	Tools         []string `yaml:"tools"`
	Repositories  []string `yaml:"repositories"`
	Integrations  []string `yaml:"integrations"`
	Modules       []string `yaml:"modules"`
	Manager       bool     `yaml:"manager"`
	ReportsTo     string   `yaml:"reports_to"`
	Budget        float64  `yaml:"budget"`
	ContextWindow int      `yaml:"context_window"`
}

// Agents returns every agent, by name. It skips a folder whose files can't
// be read, and logs why.
func (s *Store) Agents(ctx context.Context) ([]models.Agent, error) {
	entries, err := os.ReadDir(s.agents)
	if err != nil {
		return nil, err
	}
	agents := []models.Agent{}
	for _, e := range entries {
		if !e.IsDir() || !models.ValidFolderName(e.Name()) {
			continue
		}
		a, err := s.Agent(ctx, e.Name())
		if errors.Is(err, ErrNotFound) {
			continue // a folder without AGENT.md
		}
		if err != nil {
			slog.Warn("an agent's folder can't be read", "folder", filepath.Join(s.agents, e.Name()), "err", err)
			continue
		}
		agents = append(agents, a)
	}
	slices.SortStableFunc(agents, func(a, b models.Agent) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return agents, nil
}

// Agent returns agent id, read from its folder.
func (s *Store) Agent(ctx context.Context, id string) (models.Agent, error) {
	folder, err := s.agentFolder(id)
	if err != nil {
		return models.Agent{}, err
	}
	path := filepath.Join(folder, models.AgentFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return models.Agent{}, notExist(err)
	}
	var front agentFront
	body, err := readFrontMatter(data, &front)
	if err != nil {
		return models.Agent{}, fmt.Errorf("%s: %w", path, err)
	}
	a := models.Agent{
		ID:            id,
		Name:          front.Name,
		Title:         front.Title,
		Avatar:        front.Avatar,
		Color:         front.Color,
		Runner:        front.Runner,
		Provider:      front.Provider,
		Model:         front.Model,
		Tools:         models.NormalizeTools(front.Tools),
		Repositories:  front.Repositories,
		Integrations:  front.Integrations,
		Modules:       front.Modules,
		Manager:       front.Manager,
		ReportsTo:     front.ReportsTo,
		Budget:        front.Budget,
		ContextWindow: front.ContextWindow,
		Instructions:  body,
		Folder:        folder,
		Workspace:     s.workspace(id),
	}
	fillAgentDefaults(&a.Name, id, &a.Runner, &a.Provider, &a.Tools)
	if a.Repositories == nil {
		a.Repositories = []string{}
	}
	if a.Integrations == nil {
		a.Integrations = []string{}
	}
	if a.Modules == nil {
		a.Modules = []string{}
	}
	if a.Skills, err = skillNames(folder); err != nil {
		return models.Agent{}, err
	}
	if a.MCPServers, err = mcpServers(filepath.Join(folder, models.MCPFile)); err != nil {
		return models.Agent{}, err
	}
	return a, nil
}

// fillAgentDefaults fills in what an AGENT.md may leave out: the name is the
// folder's, the runner Claude Code, the provider the runner's first, and the
// tools the default ones. The first Swarble's agents have no runner.
func fillAgentDefaults(name *string, id string, runner, provider *string, tools *[]string) {
	if *name == "" {
		*name = id
	}
	if *runner == "" {
		*runner = models.RunnerClaude
	}
	if *provider == "" {
		if r, ok := models.RunnerByID(*runner); ok {
			*provider = r.Providers[0]
		}
	}
	if len(*tools) == 0 {
		*tools = slices.Clone(models.DefaultTools)
	}
}

// CreateAgent makes a folder for agent a and returns it as stored. Its ID is
// its name, as a folder name: "Content Writer" is content-writer, and the
// second agent called Writer is writer-2. If templateID isn't "", the agent
// gets that template's skills: those a.Skills names, or all of them if
// a.Skills is nil.
func (s *Store) CreateAgent(ctx context.Context, a models.Agent, templateID string) (models.Agent, error) {
	if templateID != "" {
		if _, err := s.Template(ctx, templateID); err != nil {
			return models.Agent{}, err
		}
	}
	id, folder, err := s.newAgentFolder(a.Name)
	if err != nil {
		return models.Agent{}, err
	}
	err = writeAgentFile(folder, a)
	if err == nil && templateID != "" {
		err = s.copyTemplateSkills(templateID, folder, a.Skills)
	}
	if err == nil {
		err = s.makeWorkspace(id)
	}
	if err != nil {
		os.RemoveAll(folder)
		return models.Agent{}, err
	}
	return s.Agent(ctx, id)
}

// UpdateAgent saves the AGENT.md of agent a.ID and returns the agent as
// stored. If it was a manager and isn't any more, those that reported to it
// report to its own manager, if it has one.
func (s *Store) UpdateAgent(ctx context.Context, a models.Agent) (models.Agent, error) {
	folder, err := s.existingAgentFolder(a.ID)
	if err != nil {
		return models.Agent{}, err
	}
	if err := writeAgentFile(folder, a); err != nil {
		return models.Agent{}, err
	}
	if !a.Manager {
		if err := s.moveReports(ctx, a.ID, a.ReportsTo); err != nil {
			return models.Agent{}, err
		}
	}
	return s.Agent(ctx, a.ID)
}

// moveReports has the agents that report to agent from report to agent to
// instead; to nobody if to is "".
func (s *Store) moveReports(ctx context.Context, from, to string) error {
	agents, err := s.Agents(ctx)
	if err != nil {
		return err
	}
	for _, a := range agents {
		if a.ReportsTo != from {
			continue
		}
		a.ReportsTo = to
		if err := writeAgentFile(a.Folder, a); err != nil {
			return err
		}
	}
	return nil
}

// DeleteAgent deletes agent id: its schedules, its runs, the conversations
// it started, with what colleagues did in them, its folder, with its
// skills, and its workspace. Work it gave or was given in other
// conversations ends without it (see runner.Queue). Those that reported to
// it report to its own manager, if it has one.
func (s *Store) DeleteAgent(ctx context.Context, id string) error {
	folder, err := s.existingAgentFolder(id)
	if err != nil {
		return err
	}
	if a, err := s.Agent(ctx, id); err == nil {
		if err := s.moveReports(ctx, id, a.ReportsTo); err != nil {
			return err
		}
	}
	// Its schedules and runs first, so that none of those queued starts.
	started := "SELECT id FROM runs WHERE agent_id = ? AND parent_id = 0"
	for _, query := range []string{"DELETE FROM handoffs WHERE root_id IN (" + started + ")", "DELETE FROM runs WHERE parent_id IN (" + started + ")"} {
		if _, err := s.db.ExecContext(ctx, query, id); err != nil {
			return err
		}
	}
	for _, table := range []string{"schedules", "runs"} {
		if _, err := s.db.ExecContext(ctx, "DELETE FROM "+table+" WHERE agent_id = ?", id); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(folder); err != nil {
		return err
	}
	return os.RemoveAll(s.workspace(id))
}

// writeAgentFile writes the AGENT.md of agent a in folder. Its face and
// color are written only when someone picked them, and its team, budget and
// context window only when it has them.
func writeAgentFile(folder string, a models.Agent) error {
	front := yaml.MapSlice{
		{Key: "name", Value: a.Name},
		{Key: "title", Value: a.Title},
	}
	if a.Avatar != "" {
		front = append(front, yaml.MapItem{Key: "avatar", Value: a.Avatar})
	}
	if a.Color != "" {
		front = append(front, yaml.MapItem{Key: "color", Value: a.Color})
	}
	front = append(front, yaml.MapSlice{
		{Key: "runner", Value: a.Runner},
		{Key: "provider", Value: a.Provider},
		{Key: "model", Value: a.Model},
		{Key: "tools", Value: a.Tools},
		{Key: "repositories", Value: a.Repositories},
		// None takes it out (see setField), as false, "" and 0 do these.
		{Key: "integrations", Value: a.Integrations},
		{Key: "modules", Value: a.Modules},
		{Key: "manager", Value: a.Manager},
		{Key: "reports_to", Value: a.ReportsTo},
		{Key: "budget", Value: a.Budget},
		{Key: "context_window", Value: a.ContextWindow},
	}...)
	return writeFrontMatter(filepath.Join(folder, models.AgentFile), front, a.Instructions)
}

// agentFolder returns the folder of agent id. It returns ErrNotFound if id
// can't be an agent's ID, so that an ID like "../x" never names a path.
func (s *Store) agentFolder(id string) (string, error) {
	if !models.ValidFolderName(id) {
		return "", ErrNotFound
	}
	return filepath.Join(s.agents, id), nil
}

// existingAgentFolder returns the folder of agent id, or ErrNotFound if
// there is no such agent.
func (s *Store) existingAgentFolder(id string) (string, error) {
	folder, err := s.agentFolder(id)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(folder, models.AgentFile)); err != nil {
		return "", notExist(err)
	}
	return folder, nil
}

// newAgentFolder makes the folder of a new agent called name, and returns
// its ID and the folder.
func (s *Store) newAgentFolder(name string) (id, folder string, err error) {
	base := folderNameOf(name)
	for n := 1; ; n++ {
		id = base
		if n > 1 {
			id = fmt.Sprintf("%s-%d", base, n)
		}
		folder = filepath.Join(s.agents, id)
		err = os.Mkdir(folder, 0o755) // fails if another agent has it
		if !errors.Is(err, fs.ErrExist) {
			return id, folder, err
		}
	}
}

// letters spells letters that have no accent to take off: ı is i.
var letters = strings.NewReplacer("ı", "i", "ß", "ss", "æ", "ae", "ø", "o", "ł", "l", "đ", "d")

// folderNameOf turns a name into a folder name: "Content Writer" into
// content-writer, and "Ayşe" into ayse. It keeps room for a number after it.
func folderNameOf(name string) string {
	var b strings.Builder
	hyphen := false
	for _, r := range norm.NFKD.String(letters.Replace(strings.ToLower(name))) {
		switch {
		case 'a' <= r && r <= 'z', '0' <= r && r <= '9':
			if hyphen && b.Len() > 0 {
				b.WriteByte('-')
			}
			hyphen = false
			b.WriteRune(r)
		case unicode.Is(unicode.Mn, r):
			// an accent, taken off its letter: ş is s and a cedilla
		default:
			hyphen = true
		}
	}
	s := b.String()
	if len(s) > models.MaxFolderName-6 {
		s = strings.TrimRight(s[:models.MaxFolderName-6], "-")
	}
	if s == "" {
		return "agent"
	}
	return s
}

// mcpServerName is what the name of an MCP server may look like.
var mcpServerName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// mcpServers returns the names of the MCP servers in the mcp.json at path,
// in order; none if there is no such file.
func mcpServers(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var config struct {
		MCPServers map[string]json.RawMessage `json:"mcpServers"`
	}
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	names := slices.Sorted(maps.Keys(config.MCPServers))
	for _, name := range names {
		if !mcpServerName.MatchString(name) {
			return nil, i18n.Errorf("%s: the MCP server %q needs a name of letters, digits, - and _", path, name)
		}
	}
	if names == nil {
		names = []string{}
	}
	return names, nil
}
