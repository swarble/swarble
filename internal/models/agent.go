// Package models holds Swarble's data: agents and their skills, the people
// who use Swarble, the runs they give agents, and the rest of what Swarble
// keeps. The store saves them, the server sends them as JSON, and the runner
// works on them. It imports no other Swarble package.
package models

import (
	"regexp"
	"slices"
	"strings"

	"github.com/swarble/swarble/internal/i18n"
)

// Agent is an agent: who it is, what it runs on, what it may do, and how it
// works.
//
// An agent is a folder of plain files, which people can read, edit, copy and
// keep in git without Swarble:
//
//	agents/writer/                  its folder, named by its ID
//	├── AGENT.md                    Name, Title, Avatar, Color, Runner, Provider, Model, Tools, Repositories, Integrations, Modules, Manager, ReportsTo, Budget and ContextWindow up top, in YAML; Instructions below
//	├── skills/blog-post/SKILL.md   its skills (see Skill)
//	└── mcp.json                    its MCP servers, if any: tools from outside, in Claude Code's format
//
// It works in another folder, its workspace (workspaces/writer/), which
// nobody else sees: its scratch files, its memory (MemoryFile) and its
// copies of the code repositories (CodeFolder). What it makes for people
// goes in the company's files folder, which every agent and person shares.
// Its own folder is out of its reach in a run: it can't change its
// instructions or skills.
type Agent struct {
	ID           string   `json:"id"`           // its folder's name, e.g. "writer"; it never changes
	Name         string   `json:"name"`         // what people call it, e.g. "Writer"
	Title        string   `json:"title"`        // its role, e.g. "Content writer"
	Avatar       string   `json:"avatar"`       // its face, as the web UI names them, e.g. "f07"; "" for the one its ID gives it
	Color        string   `json:"color"`        // its color (see Colors); "" for the one its ID gives it
	Runner       string   `json:"runner"`       // the agent tool that does its work: RunnerClaude, RunnerOpenCode or RunnerCodex
	Provider     string   `json:"provider"`     // the AI provider of its model, e.g. "anthropic" (see Providers)
	Model        string   `json:"model"`        // the model, as its provider names it; empty for the runner's default
	Tools        []string `json:"tools"`        // what it may do (see Tools); DefaultTools if AGENT.md names none
	Repositories []string `json:"repositories"` // the code repositories it works on, by name (see Repository)
	Integrations []string `json:"integrations"` // the integrations it uses, by ID (see Integration)
	Modules      []string `json:"modules"`      // the modules whose tools it gets, by ID (see internal/module); a module that is off, or that Swarble no longer has, gives nothing
	Manager      bool     `json:"manager"`      // it runs the work of a team: the agents that report to it
	ReportsTo    string   `json:"reports_to"`   // the ID of its manager, an agent with Manager set; "" for none
	Budget       float64  `json:"budget"`       // the most its runs may cost in a calendar month, in US dollars; 0 for no limit (see Budget)
	// ContextWindow is how many tokens its model takes at once; 0 for what
	// Swarble supposes of its provider and model (see Window).
	ContextWindow int    `json:"context_window"`
	Instructions  string `json:"instructions"` // its character and how it works, in plain words; a manager's say how work goes through its team

	// What the store finds in the agent's folder. AGENT.md doesn't hold it.
	Folder     string   `json:"folder"`      // the agent's folder
	Workspace  string   `json:"workspace"`   // the folder it works in, outside its folder, which only it sees
	Skills     []string `json:"skills"`      // the names of its skills
	MCPServers []string `json:"mcp_servers"` // the names of the MCP servers in its mcp.json
}

// The files and folders of an agent's folder.
const (
	AgentFile    = "AGENT.md"
	SkillsFolder = "skills"
	SkillFile    = "SKILL.md"
	MCPFile      = "mcp.json"
)

// Colors are the colors an agent may wear, as the web UI names them.
var Colors = []string{"blue", "violet", "teal", "amber", "rose", "green", "orange", "slate"}

// The longest name and title an agent may have, in bytes.
const (
	MaxAgentName  = 100
	MaxAgentTitle = 200
)

// modelName is what a model may look like: an alias (sonnet) or a full name
// (claude-opus-5-5, opus[1m], gpt-5.2, qwen3:8b). It starts with a letter or
// digit, so that it can't pass for a flag of a runner.
var modelName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:\[\]/-]*$`)

// Validate reports what is wrong with the fields people write, if anything.
// Its error is written for the person who wrote the agent.
func (a Agent) Validate() error {
	switch {
	case a.Name == "":
		return i18n.Errorf("An agent needs a name.")
	case len(a.Name) > MaxAgentName || len(a.Title) > MaxAgentTitle:
		return i18n.Errorf("The name or title is too long.")
	case a.Model != "" && !modelName.MatchString(a.Model):
		return i18n.Errorf("The model should be a model's name as its provider writes it, like sonnet or gpt-5.2.")
	case a.Avatar != "" && !ValidFolderName(a.Avatar):
		return i18n.Errorf("%q isn't a face Swarble has.", a.Avatar)
	case a.Color != "" && !slices.Contains(Colors, a.Color):
		return i18n.Errorf("%q isn't a color Swarble has.", a.Color)
	case a.ReportsTo != "" && !ValidFolderName(a.ReportsTo):
		return i18n.Errorf("%q isn't an agent's ID.", a.ReportsTo)
	case a.ReportsTo != "" && a.ReportsTo == a.ID:
		return i18n.Errorf("An agent can't report to itself.")
	}
	if err := CheckBudget(a.Budget); err != nil {
		return err
	}
	if a.ContextWindow != 0 && (a.ContextWindow < MinContextWindow || a.ContextWindow > MaxContextWindow) {
		return i18n.Errorf("The context window is a number of tokens, from %d to %d; leave it empty for what Swarble supposes.", MinContextWindow, MaxContextWindow)
	}
	runner, ok := RunnerByID(a.Runner)
	if !ok {
		return i18n.Errorf("%q isn't a runner Swarble knows: pick Claude Code, opencode or Codex.", a.Runner)
	}
	if !slices.Contains(runner.Providers, a.Provider) {
		return i18n.Errorf("%s can't run models from %q.", runner.Name, a.Provider)
	}
	if a.Runner == RunnerOpenCode && a.Model == "" {
		return i18n.Errorf("opencode needs a model: write its name as the provider writes it.")
	}
	if p, ok := ProviderByID(a.Provider); ok && p.Local && a.Model == "" {
		return i18n.Errorf("%s needs a model for %s: write its name as %s writes it.", runner.Name, p.Name, p.Name)
	}
	for _, t := range a.Tools {
		if !IsTool(t) {
			return i18n.Errorf("%q isn't something Swarble can let an agent do.", t)
		}
	}
	for _, r := range a.Repositories {
		if !ValidFolderName(r) {
			return i18n.Errorf("%q isn't a code repository's name.", r)
		}
	}
	for _, id := range a.Integrations {
		if !ValidFolderName(id) {
			return i18n.Errorf("%q isn't an integration's ID.", id)
		}
	}
	for _, id := range a.Modules {
		if !ValidFolderName(id) {
			return i18n.Errorf("%q isn't a module's ID.", id)
		}
	}
	return nil
}

// AgentMemoryFile is the agent's memory, in its workspace: what it learned
// that helps it in later work, which it writes itself, and is told before
// every run, as much as its memory budget allows (see MemoryBudget).
// MaxAgentMemory is how much of it an agent was told before the budget.
const (
	AgentMemoryFile = "MEMORY.md"
	MaxAgentMemory  = 16 << 10
)

// The context windows Swarble takes, in tokens.
const (
	MinContextWindow = 2_000
	MaxContextWindow = 10_000_000
)

// Window returns how many tokens the agent's model takes at once: its
// ContextWindow, or else what Swarble supposes of its provider and model,
// low rather than high: 200,000 for Anthropic's (1,000,000 with "[1m]"),
// 128,000 for OpenAI's and Google's, and 32,000 for any other, such as a
// local model's.
func (a Agent) Window() int {
	if a.ContextWindow > 0 {
		return a.ContextWindow
	}
	switch {
	case a.Provider == ProviderAnthropic && strings.HasSuffix(a.Model, "[1m]"):
		return 1_000_000
	case a.Provider == ProviderAnthropic:
		return 200_000
	case a.Provider == ProviderOpenAI, a.Provider == ProviderGoogle:
		return 128_000
	}
	return 32_000
}

// folderName is what the name of an agent's or a skill's folder looks like:
// lowercase letters and digits, in words joined by single hyphens.
var folderName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// MaxFolderName is the longest name of an agent's or a skill's folder.
const MaxFolderName = 64

// ValidFolderName reports whether name can name an agent's folder (its ID)
// or a skill's: "writer" and "blog-post" can, "Writer" and "../x" can't.
func ValidFolderName(name string) bool {
	return len(name) <= MaxFolderName && folderName.MatchString(name)
}
