package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
)

// Claude runs agents with Claude Code, headless:
//
//	claude -p --output-format stream-json …
//
// with the task on stdin, in the agent's workspace, with the company's files
// folder beside it (--add-dir), and the agent's folder as all it has: its
// instructions in the system prompt, its tools in --tools, its skills in
// --plugin-dir and its MCP servers in --mcp-config. None of this computer's
// settings, MCP servers, CLAUDE.md files or memory reach a run.
//
// With the company's Anthropic API key, a run is --bare: Claude Code uses
// the key and nothing else, and keeps its sessions in the workspace
// (StateFolder), with the rest of the company's data. Without a key, it
// thinks with its own sign-in on this computer (a Claude plan, or an
// Anthropic Console account), which keeps its sessions in its own folder.
type Claude struct {
	locator // the claude executable
}

// NewClaude returns the runner of Claude Code at path, or of the claude
// Swarble finds if path is "", as soon as it is installed.
func NewClaude(path string) *Claude {
	c := &Claude{}
	c.look(path, FindClaude)
	return c
}

func (c *Claude) ID() string { return models.RunnerClaude }

// FindClaude returns the path of Claude Code's executable: on PATH, or where
// its installers put it (an app started from the Dock may not have the
// shell's PATH).
func FindClaude() (string, error) {
	if path, err := exec.LookPath("claude"); err == nil {
		return path, nil
	}
	home, _ := os.UserHomeDir()
	for _, path := range []string{
		filepath.Join(home, ".local", "bin", "claude"),
		filepath.Join(home, ".claude", "local", "claude"),
		"/opt/homebrew/bin/claude",
		"/usr/local/bin/claude",
	} {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, nil
		}
	}
	return "", errors.New("claude (Claude Code) isn't on PATH: install it from https://claude.com/claude-code, or pass -claude")
}

// claudeTools are the Claude Code tools of each of Swarble's (models.Tools).
// The browser is an MCP server's (see Job.Browser).
var claudeTools = map[string][]string{
	"read":  {"Read", "Glob", "Grep"},
	"write": {"Write", "Edit"},
	"run":   {"Bash"},
	"web":   {"WebSearch", "WebFetch"},
}

// claudeArgs are the arguments of a headless Claude Code run of job. mcp is
// the file of its MCP servers, if it has any.
func claudeArgs(job Job, mcp string) []string {
	a := job.Agent
	args := []string{"-p"}
	if !job.SignIn {
		args = append(args, "--bare")
	}
	args = append(args,
		"--output-format", "stream-json", "--verbose",
		"--setting-sources", "", // none of this computer's settings
		"--strict-mcp-config", // none of its MCP servers
		"--settings", claudeSettings(job),
		// Edits in the workspace need no approval. Nobody is there to answer
		// a permission prompt, so anything else that would ask is denied,
		// but for the tools in --allowedTools.
		"--permission-mode", "acceptEdits",
		"--permission-prompts", "none",
		// The built-in tools it has; the others don't exist in its run.
		"--tools="+strings.Join(claudeBuiltInTools(a), ","),
		// With "=", a prompt that starts with "-" isn't taken for a flag.
		"--append-system-prompt="+job.System,
	)
	if job.Files != "" {
		// The company's files: a folder it works in too, where its edits
		// need no approval and its sandboxed commands may write.
		args = append(args, "--add-dir="+job.Files)
	}
	if len(a.Skills) > 0 {
		// Claude Code loads the agent's folder as a plugin, and with it the
		// skills in its skills/ folder.
		args = append(args, "--plugin-dir", a.Folder)
	}
	if mcp != "" {
		args = append(args, "--mcp-config="+mcp)
	}
	if tools := claudeAllowed(job); len(tools) > 0 {
		args = append(args, "--allowedTools="+strings.Join(tools, ","))
	}
	if a.Model != "" {
		args = append(args, "--model="+a.Model)
	}
	if job.Session != "" {
		args = append(args, "--resume="+job.Session)
	}
	if job.MaxCost > 0 {
		// It stops once it has spent what the budgets leave.
		args = append(args, "--max-budget-usd="+strconv.FormatFloat(math.Floor(job.MaxCost*100)/100, 'f', 2, 64))
	}
	return args
}

// claudeSettings are the --settings of a run of job. Commands run in Claude
// Code's sandbox, which keeps their writes in the workspace and the
// company's files, unless an admin let them run without it. Swarble's own
// data stays out of reach (see claudeDenied), of the sandbox's commands too.
// A run signed in by itself, without --bare, also reads none of this
// computer's CLAUDE.md files and keeps no memory of Claude Code's own: what
// an agent knows is its folder, its memory and the company memory.
func claudeSettings(job Job) string {
	access := job.Access
	sandbox := !slices.Contains(job.Agent.Tools, "run") || access.Sandbox
	settings := map[string]any{
		"sandbox": map[string]any{
			"enabled":                  sandbox,
			"autoAllowBashIfSandboxed": sandbox && len(access.Only) == 0,
		},
		// An agent's commits are its own: no "Co-Authored-By: Claude".
		"attribution": map[string]string{"commit": "", "pr": ""},
	}
	if deny := claudeDenied(job); len(deny) > 0 {
		settings["permissions"] = map[string]any{"deny": deny}
	}
	if job.SignIn {
		settings["autoMemoryEnabled"] = false
		settings["claudeMdExcludes"] = claudeMdExcludes(job.Dir, job.Files)
	}
	data, _ := json.Marshal(settings)
	return string(data)
}

// claudeBuiltInTools are the Claude Code tools of agent a: those of its
// tools, and Skill, which uses skills, if it has skills.
func claudeBuiltInTools(a models.Agent) []string {
	var tools []string
	for _, t := range a.Tools {
		tools = append(tools, claudeTools[t]...)
	}
	if len(a.Skills) > 0 {
		tools = append(tools, "Skill")
	}
	return tools
}

// claudeAllowed are the tools, and the uses of tools, that a run of job
// does without asking anyone, since nobody is there to answer: its web
// tools, its commands, its files anywhere if this computer allows it, and
// the tools of its MCP servers and its browser.
func claudeAllowed(job Job) []string {
	a, access := job.Agent, job.Access
	has := func(t string) bool { return slices.Contains(a.Tools, t) }
	var tools []string
	if has("web") {
		tools = append(tools, "WebSearch")
		if len(access.Sites) == 0 {
			tools = append(tools, "WebFetch")
		}
		for _, site := range access.Sites {
			tools = append(tools, "WebFetch(domain:"+site+")")
		}
	}
	if has("run") {
		for _, p := range access.Only {
			tools = append(tools, "Bash("+p+")", "Bash("+p+" *)")
		}
		if len(access.Only) == 0 && !access.Sandbox {
			tools = append(tools, "Bash")
		}
	}
	if access.Files == models.FilesAnywhere {
		if has("read") {
			tools = append(tools, "Read(//**)")
		}
		if has("write") {
			tools = append(tools, "Edit(//**)")
		}
	}
	for _, server := range a.MCPServers {
		tools = append(tools, "mcp__"+server) // every tool of the server
	}
	if len(job.Browser) > 0 {
		tools = append(tools, "mcp__"+browserServer)
	}
	for _, server := range slices.Sorted(maps.Keys(job.Integrations)) {
		tools = append(tools, "mcp__"+server)
	}
	return tools
}

// claudeDenied are what a run of job never reads or changes, whatever the
// access allows (see offLimits). Claude Code applies them to its sandbox's
// commands too: a command there can't read Swarble's database or key,
// though it may read the rest of the computer.
func claudeDenied(job Job) []string {
	hidden, readOnly := offLimits(job)
	var deny []string
	for _, p := range hidden {
		deny = append(deny, "Read("+claudePath(p)+")", "Edit("+claudePath(p)+")")
	}
	for _, p := range readOnly {
		deny = append(deny, "Edit("+claudePath(p)+")")
	}
	return deny
}

// claudePath is p as a path of Claude Code's permission rules: "//" starts
// a path from the root, and "/**" is everything in a folder.
func claudePath(p aPath) string {
	rule := "/" + p.path
	if p.folder {
		rule += "/**"
	}
	return rule
}

// claudeMdExcludes are the CLAUDE.md files and rules that a run in
// workspace dir reads none of: those of this computer's user (~/.claude),
// and those of the workspace, of the company's files folder, and of every
// folder above them. Those of a code
// repository in the workspace are the repository's, and apply.
func claudeMdExcludes(dirs ...string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(folder string) {
		if seen[folder] {
			return
		}
		seen[folder] = true
		for _, p := range []string{"CLAUDE.md", "CLAUDE.local.md", filepath.Join(".claude", "CLAUDE.md")} {
			out = append(out, globEscape(filepath.Join(folder, p)))
		}
		out = append(out, globEscape(filepath.Join(folder, ".claude", "rules"))+"/**")
	}
	if home, err := os.UserHomeDir(); err == nil {
		add(home)
	}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		for folder := dir; ; folder = filepath.Dir(folder) {
			add(folder)
			if filepath.Dir(folder) == folder {
				break
			}
		}
	}
	return out
}

// globEscape escapes what a path has that a glob pattern takes for more
// than itself.
func globEscape(path string) string {
	var b strings.Builder
	for _, r := range path {
		if strings.ContainsRune(`\*?[]{}()!+@`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// mcpConfig returns the file of the MCP servers of a run of job, "" if it
// has none: the agent's mcp.json, or with a browser or integrations, a file
// in the workspace's StateFolder with its servers and those. An
// integration's is only its address, which works for this run only.
func mcpConfig(job Job) (string, error) {
	a := job.Agent
	own := filepath.Join(a.Folder, models.MCPFile)
	if len(job.Browser) == 0 && len(job.Integrations) == 0 {
		if len(a.MCPServers) == 0 {
			return "", nil
		}
		return own, nil
	}
	config := struct {
		MCPServers map[string]any `json:"mcpServers"`
	}{map[string]any{}}
	if len(a.MCPServers) > 0 {
		data, err := os.ReadFile(own)
		if err != nil {
			return "", err
		}
		if err := json.Unmarshal(data, &config); err != nil {
			return "", fmt.Errorf("%s: %w", models.MCPFile, err)
		}
	}
	if len(job.Browser) > 0 {
		config.MCPServers[browserServer] = map[string]any{"command": job.Browser[0], "args": job.Browser[1:]}
	}
	for name, url := range job.Integrations {
		config.MCPServers[name] = map[string]any{"type": "http", "url": url}
	}
	path, err := job.state("mcp.json")
	if err != nil {
		return "", err
	}
	data, _ := json.Marshal(config)
	return path, os.WriteFile(path, data, 0o660)
}

// claudeResult is the last line of `claude -p --output-format stream-json`.
type claudeResult struct {
	Type         string      `json:"type"` // "result"
	Subtype      string      `json:"subtype"`
	IsError      bool        `json:"is_error"`
	Result       string      `json:"result"`
	SessionID    string      `json:"session_id"`
	TotalCostUSD float64     `json:"total_cost_usd"`
	Usage        claudeUsage `json:"usage"`
}

// claudeUsage is the tokens of a call to the model, or of all of a run's,
// as Claude Code reports them: those it read are input, cache_creation and
// cache_read.
type claudeUsage struct {
	Input         int64 `json:"input_tokens"`
	CacheCreation int64 `json:"cache_creation_input_tokens"`
	CacheRead     int64 `json:"cache_read_input_tokens"`
}

func (u claudeUsage) read() int64 { return u.Input + u.CacheCreation + u.CacheRead }

// Run runs Claude Code headless on job. What it writes for people, why a
// run failed, is in the language of ctx (see i18n.Language).
func (c *Claude) Run(ctx context.Context, job Job, step func(kind, text string)) (*Result, error) {
	lang := i18n.Language(ctx)
	mcp, err := mcpConfig(job)
	if err != nil {
		return nil, i18n.Errorf("Its MCP servers couldn't be set up: %w", err)
	}
	cmd := command(ctx, job, c.Path(), claudeArgs(job, mcp)...)
	// A run ends with its reply: work left running in the background would
	// be stopped, and what it found lost.
	cmd.Env = append(cmd.Env, "CLAUDE_CODE_DISABLE_BACKGROUND_TASKS=1", "CLAUDE_CODE_DISABLE_AUTO_MEMORY=1")
	if !job.SignIn {
		// Its sessions stay in the workspace, with the company's data.
		home, err := job.state("claude")
		if err != nil {
			return nil, err
		}
		cmd.Env = append(cmd.Env, "CLAUDE_CONFIG_DIR="+home)
	}
	var res *Result
	var tokens usage
	stderr, err := output(cmd, func(line []byte) {
		if r := readClaudeLine(line, job.Dir, lang, step, &tokens); r != nil {
			res = r
		}
	})
	if res != nil {
		return res, nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return nil, i18n.Errorf("Claude Code ended without a result (%v): %s", err, stderr)
}

// readClaudeLine reads a line of Claude Code's stream-json output: it passes
// what the agent says and the tools it uses to step, counts the tokens its
// model read in tokens, and returns the result line, with why it failed in
// language lang if Claude Code doesn't say. It skips what it doesn't know.
func readClaudeLine(line []byte, dir, lang string, step func(kind, text string), tokens *usage) *Result {
	var ev struct {
		Type    string `json:"type"`
		Message struct {
			ID      string          `json:"id"`
			Usage   claudeUsage     `json:"usage"`
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &ev) != nil {
		return nil
	}
	switch ev.Type {
	case "assistant":
		tokens.add(ev.Message.ID, ev.Message.Usage.read())
		var blocks []struct {
			Type  string         `json:"type"`
			Text  string         `json:"text"`
			Name  string         `json:"name"`
			Input map[string]any `json:"input"`
		}
		json.Unmarshal(ev.Message.Content, &blocks)
		for _, b := range blocks {
			switch b.Type {
			case "text":
				if text := strings.TrimSpace(b.Text); text != "" {
					step(models.EventText, text)
				}
			case "tool_use":
				step(models.EventTool, toolUse(b.Name, b.Input, dir))
			}
		}
	case "result":
		var r claudeResult
		if json.Unmarshal(line, &r) == nil {
			if strings.Contains(r.Subtype, "budget") {
				r.IsError = true
				r.Result = i18n.Sprintf(lang, "It stopped once it had spent what was left of this month's budget. An admin can raise the budget.")
			}
			if r.IsError && r.Result == "" {
				r.Result = i18n.Sprintf(lang, "Claude Code reported an error (%s).", r.Subtype)
			}
			res := &Result{Text: r.Result, SessionID: r.SessionID, CostUSD: r.TotalCostUSD, IsError: r.IsError,
				InputTokens: tokens.input, ContextTokens: tokens.last}
			if res.InputTokens == 0 {
				res.InputTokens = r.Usage.read() // all of its calls'
			}
			return res
		}
	}
	return nil
}
