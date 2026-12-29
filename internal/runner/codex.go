package runner

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
)

// Codex runs agents with Codex, OpenAI's agent tool, headless:
//
//	codex exec --json --sandbox <mode> -c <setting>=<value> …
//
// with the task on stdin, in the agent's workspace, with the company's
// files folder beside it (--add-dir). It reads none of this computer's
// Codex settings, rules or AGENTS.md files: Swarble gives it all it has on
// the command line, what it is told (Job.System) as its developer
// instructions, its sandbox, its MCP servers and its provider (see
// codexConfig). Its skills are copied into the workspace's .agents/skills
// folder, where Codex finds them, anew before each run, so the agent can't
// change them for good; the skills of this computer's user are turned off.
//
// Codex reads files with commands, so its agents always run some: without
// the "run" tool, in its sandbox, which keeps them off the network and lets
// them change files in the workspace and the company's files ("write"), or
// none. It can't keep to a list of programs (Access.Only): with one, its
// commands run as without "run" (see codexRuns and codexSandbox).
//
// With the company's OpenAI API key (CODEX_API_KEY), or a model of Ollama's,
// it keeps its sessions in the workspace (StateFolder, CODEX_HOME), with the
// rest of the company's data. Without a key, it thinks with its own sign-in
// on this computer (`codex login`: a ChatGPT plan, say), and keeps its
// sessions where it keeps them. With its own sign-in, it reads the AGENTS.md
// of its own folder (~/.codex), if there is one: nothing turns that off.
//
// Codex says nothing of what a run cost, so its runs count nothing against
// the budgets. A session keeps the developer instructions it began with: a
// reply carries what changed since (Job.Update) at the top of its task.
type Codex struct {
	locator // the codex executable
}

// NewCodex returns the runner of Codex at path, or of the codex Swarble
// finds if path is "", as soon as it is installed.
func NewCodex(path string) *Codex {
	c := &Codex{}
	c.look(path, FindCodex)
	return c
}

func (c *Codex) ID() string { return models.RunnerCodex }

// FindCodex returns the path of Codex's executable: on PATH, or where its
// installers put it.
func FindCodex() (string, error) {
	if path, err := exec.LookPath("codex"); err == nil {
		return path, nil
	}
	home, _ := os.UserHomeDir()
	for _, path := range []string{
		filepath.Join(home, ".local", "bin", "codex"),
		"/opt/homebrew/bin/codex",
		"/usr/local/bin/codex",
	} {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, nil
		}
	}
	return "", errors.New("codex (Codex) isn't on PATH: install it from https://developers.openai.com/codex, or pass -codex")
}

// codexSkillsFolder is the folder of a workspace where Codex finds the
// agent's skills.
var codexSkillsFolder = filepath.Join(".agents", "skills")

// codexLocalProvider is the name of the provider a run of a model of
// Ollama's thinks with: Codex's own "ollama" can't be given an address.
const codexLocalProvider = "swarble-ollama"

// codexRuns reports whether agent a runs commands with Codex as the "run"
// tool lets it, with access: on the network, and out of the sandbox if
// access allows. Codex can't keep to a list of programs (Access.Only): with
// one, its commands run only to read, as without "run".
func codexRuns(a models.Agent, access models.Access) bool {
	return slices.Contains(a.Tools, "run") && len(access.Only) == 0
}

// codexSandbox is the sandbox of a run of job: none if its commands may run
// without one; else one that lets it change files in its workspace and the
// company's files, if it may write or run commands; else one that lets it
// change nothing.
func codexSandbox(job Job) string {
	switch {
	case codexRuns(job.Agent, job.Access) && !job.Access.Sandbox:
		return "danger-full-access"
	case codexRuns(job.Agent, job.Access) || slices.Contains(job.Agent.Tools, "write"):
		return "workspace-write"
	}
	return "read-only"
}

// codexWebSearch is the web search of a run of job: live, or none if it
// may not use the web. Codex can't keep to a list of sites (Access.Sites):
// with one, it searches what OpenAI keeps of the web, without reading pages.
func codexWebSearch(job Job) string {
	switch {
	case !slices.Contains(job.Agent.Tools, "web"):
		return "disabled"
	case len(job.Access.Sites) > 0:
		return "cached"
	}
	return "live"
}

// codexArgs are the arguments of a headless Codex run of job. config are
// its settings (see codexConfig).
func codexArgs(job Job, config []string) []string {
	args := []string{
		"exec", "--json",
		"--skip-git-repo-check", // a workspace isn't a git repository
		"--ignore-user-config",  // none of this computer's settings
		"--ignore-rules",        // nor its rules of what commands may run
		"--sandbox", codexSandbox(job),
		"--web-search", codexWebSearch(job),
		// None of ChatGPT's apps, Codex's plugins or its goals: the agent is
		// its folder and nothing else.
		"--disable", "apps", "--disable", "plugins", "--disable", "goals",
	}
	if job.Files != "" {
		// The company's files: a folder it works in too, where its sandbox
		// lets it write.
		args = append(args, "--add-dir", job.Files)
	}
	for _, kv := range config {
		args = append(args, "-c", kv)
	}
	if job.Agent.Model != "" {
		args = append(args, "--model", job.Agent.Model)
	}
	if job.Session != "" {
		// Its settings go before resume, which keeps the session's own.
		return append(args, "resume", job.Session)
	}
	// A run ends with its reply: no agents of its own to wait for.
	return append(args, "--no-subagents")
}

// codexConfig are the settings of a run of job, as Codex's -c takes them:
// key=value, the value in TOML. off are the skills Codex would find for the
// user that runs it besides the agent's, which it turns off (see
// codexUserSkills).
func codexConfig(job Job, off []string) ([]string, error) {
	config := []string{
		`approval_policy="never"`, // nobody is there to approve anything
		"developer_instructions=" + tomlValue(job.System),
		"project_doc_max_bytes=0",      // none of the AGENTS.md files of the folders it works in
		"skills.bundled.enabled=false", // none of Codex's own skills
		`history.persistence="none"`,   // the tasks stay out of Codex's history of prompts
		"features.memories=false",      // what an agent knows is its memory and the company's
		"check_for_update_on_startup=false",
	}
	if codexSandbox(job) == "workspace-write" {
		config = append(config, "sandbox_workspace_write.network_access="+strconv.FormatBool(codexRuns(job.Agent, job.Access)))
	}
	if len(off) > 0 {
		skills := make([]any, len(off))
		for i, path := range off {
			skills[i] = map[string]any{"path": path, "enabled": false}
		}
		config = append(config, "skills.config="+tomlValue(skills))
	}
	if p, ok := models.ProviderByID(job.Provider); ok && p.Local {
		address := strings.TrimSuffix(strings.TrimRight(job.Address, "/"), "/v1")
		config = append(config,
			"model_provider="+tomlValue(codexLocalProvider),
			"model_providers."+codexLocalProvider+"="+tomlValue(map[string]any{"name": p.Name, "base_url": address + "/v1", "wire_api": "responses"}))
	}
	if n := job.Agent.ContextWindow; n > 0 {
		config = append(config, "model_context_window="+strconv.Itoa(n))
	}
	servers, err := codexMCPServers(job)
	if err != nil {
		return nil, err
	}
	if len(servers) > 0 {
		config = append(config, "mcp_servers="+tomlValue(servers))
	}
	return config, nil
}

// codexMCPServers are the MCP servers of a run of job, in Codex's settings:
// those of the agent's mcp.json, its browser and its integrations. Nobody is
// there to approve a call of their tools.
func codexMCPServers(job Job) (map[string]any, error) {
	own, err := agentMCPServers(job.Agent)
	if err != nil {
		return nil, err
	}
	servers := map[string]any{}
	for name, s := range own {
		server := map[string]any{"default_tools_approval_mode": "approve"}
		if s.URL != "" {
			server["url"] = s.URL
			if len(s.Headers) > 0 {
				server["http_headers"] = s.Headers
			}
		} else {
			server["command"], server["args"] = s.Command, s.Args
			if len(s.Env) > 0 {
				server["env"] = s.Env
			}
		}
		servers[name] = server
	}
	if len(job.Browser) > 0 {
		server := map[string]any{"command": job.Browser[0], "args": job.Browser[1:], "default_tools_approval_mode": "approve"}
		// npx runs node by its name, on the PATH the browser was given.
		if path := envValue(job.Env, "PATH"); path != "" {
			server["env"] = map[string]string{"PATH": path}
		}
		servers[browserServer] = server
	}
	for name, url := range job.Integrations {
		servers[name] = map[string]any{"url": url, "default_tools_approval_mode": "approve"}
	}
	return servers, nil
}

// envValue returns the value of key in env, a list of KEY=value: the last
// one, as a program gets it; "" if there is none.
func envValue(env []string, key string) string {
	for i := len(env) - 1; i >= 0; i-- {
		if k, v, ok := strings.Cut(env[i], "="); ok && k == key {
			return v
		}
	}
	return ""
}

// codexUserSkills are the skills Codex would find for the user that runs
// job besides the agent's, by the paths of their SKILL.md: those of the
// user (~/.agents/skills), of Codex's folder (codexHome) and of the
// computer (/etc/codex/skills).
func codexUserSkills(job Job, codexHome string) []string {
	home, _ := os.UserHomeDir()
	if job.Account != nil {
		home = job.Account.Home
	}
	var paths []string
	for _, dir := range []string{filepath.Join(home, ".agents", "skills"), filepath.Join(codexHome, "skills"), "/etc/codex/skills"} {
		found, _ := filepath.Glob(filepath.Join(globEscape(dir), "*", models.SkillFile))
		for _, path := range found {
			paths = append(paths, path)
			if real, err := filepath.EvalSymlinks(path); err == nil && real != path {
				paths = append(paths, real) // Codex may name it so
			}
		}
	}
	return paths
}

// codexHomeOf returns the folder where Codex keeps its sign-in and sessions
// for the user that runs job, when it thinks with its own sign-in.
func codexHomeOf(job Job) string {
	if home := os.Getenv("CODEX_HOME"); home != "" {
		return home
	}
	home, _ := os.UserHomeDir()
	if job.Account != nil {
		home = job.Account.Home
	}
	return filepath.Join(home, ".codex")
}

// writeCodexSkills copies the agent's skills into the .agents/skills folder
// of its workspace, in place of the last run's.
func writeCodexSkills(job Job) error {
	if _, err := ownFolder(job.Dir, filepath.Dir(codexSkillsFolder)); err != nil {
		return err
	}
	dir := filepath.Join(job.Dir, codexSkillsFolder)
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if len(job.Agent.Skills) == 0 {
		return nil
	}
	// The group may write: with another user running agents (see Account),
	// what is here is still Swarble's to delete.
	if err := os.MkdirAll(dir, 0o770); err != nil {
		return err
	}
	return copyFolder(filepath.Join(job.Agent.Folder, models.SkillsFolder), dir)
}

// Run runs Codex headless on job. What it writes for people, why a run
// failed and the steps it marks failed, is in the language of ctx (see
// i18n.Language).
func (c *Codex) Run(ctx context.Context, job Job, step func(kind, text string)) (*Result, error) {
	lang := i18n.Language(ctx)
	if err := writeCodexSkills(job); err != nil {
		return nil, i18n.Errorf("Its skills couldn't be copied for Codex: %w", err)
	}
	codexHome, env := codexHomeOf(job), []string(nil)
	if !job.SignIn {
		// Its sessions stay in the workspace, with the company's data.
		home, err := job.state("codex")
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(home, 0o770); err != nil {
			return nil, err
		}
		// Codex would read an AGENTS.md the agent left there: what it is
		// told is Swarble's.
		for _, name := range []string{"AGENTS.md", "AGENTS.override.md"} {
			os.Remove(filepath.Join(home, name))
		}
		codexHome, env = home, append(env, "CODEX_HOME="+home)
		if key := envValue(job.Env, "OPENAI_API_KEY"); key != "" {
			env = append(env, "CODEX_API_KEY="+key)
		}
	}
	if job.Session != "" && job.Update != "" {
		job.Prompt = "What Swarble tells you for this reply, besides what it told you when this conversation began:\n\n" +
			job.Update + "\n\n---\n\n" + job.Prompt
	}
	config, err := codexConfig(job, codexUserSkills(job, codexHome))
	if err != nil {
		return nil, i18n.Errorf("Its MCP servers couldn't be set up: %w", err)
	}
	cmd := command(ctx, job, c.Path(), codexArgs(job, config)...)
	cmd.Env = append(cmd.Env, env...)
	var out codexOutput
	stderr, err := output(cmd, func(line []byte) { out.read(line, job.Dir, lang, step) })
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	// It says it reads the task from stdin: that is no news.
	stderr = cmp.Or(strings.TrimSpace(strings.Replace(stderr, "Reading prompt from stdin...", "", 1)), "no output")
	res := &Result{Text: strings.Join(out.reply, "\n\n"), SessionID: out.session, InputTokens: out.input}
	switch {
	case out.failed != "":
		res.Text, res.IsError = out.failed, true
	case err != nil && out.session == "":
		return nil, i18n.Errorf("Codex ended without a result (%v): %s", err, cmp.Or(out.lastError, stderr))
	case err != nil:
		res.Text, res.IsError = i18n.Sprintf(lang, "Codex ended with an error: %s", cmp.Or(out.lastError, stderr)), true
	}
	return res, nil
}

// codexOutput is what a run of `codex exec --json` wrote, read line by
// line.
type codexOutput struct {
	session   string
	input     int64    // the tokens its model read, cached or not
	reply     []string // what the agent said since the last tool it used
	failed    string   // why its turn failed, if it did
	lastError string   // the last error it reported, which it may have got over
}

// codexItem is a thing a Codex run did: said something (agent_message),
// ran a command, changed files, used a tool of an MCP server, or searched
// the web. It skips the rest.
type codexItem struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Command   string          `json:"command"`
	Status    string          `json:"status"`
	Tool      string          `json:"tool"`
	Arguments json.RawMessage `json:"arguments"`
	Error     json.RawMessage `json:"error"`
	Query     string          `json:"query"`
	Changes   []struct {
		Path string `json:"path"`
	} `json:"changes"`
}

// read reads a line of Codex's output: it passes what the agent says and
// the tools it uses to step. What it says itself, of a tool that failed and
// of an error Codex doesn't say, is in language lang. It skips what it
// doesn't know.
func (o *codexOutput) read(line []byte, dir, lang string, step func(kind, text string)) {
	var ev struct {
		Type     string    `json:"type"`
		ThreadID string    `json:"thread_id"`
		Message  string    `json:"message"`
		Item     codexItem `json:"item"`
		Error    struct {
			Message string `json:"message"`
		} `json:"error"`
		Usage struct {
			Input int64 `json:"input_tokens"` // the cached ones too
		} `json:"usage"`
	}
	if json.Unmarshal(line, &ev) != nil {
		return
	}
	switch ev.Type {
	case "thread.started":
		o.session = ev.ThreadID
	case "item.completed":
		o.item(ev.Item, dir, lang, step)
	case "turn.completed":
		o.input += ev.Usage.Input
	case "turn.failed":
		o.failed = cmp.Or(ev.Error.Message, i18n.Sprintf(lang, "Codex reported an error."))
	case "error":
		o.lastError = ev.Message // it may try again
	}
}

// item reads a thing the run did, once done.
func (o *codexOutput) item(it codexItem, dir, lang string, step func(kind, text string)) {
	var use string
	switch it.Type {
	case "agent_message":
		if text := strings.TrimSpace(it.Text); text != "" {
			step(models.EventText, text)
			o.reply = append(o.reply, text)
		}
		return
	case "command_execution":
		use = toolUse("shell", map[string]any{"command": shellCommand(it.Command)}, dir)
	case "file_change":
		use = "edit"
		if len(it.Changes) > 0 {
			use = toolUse("edit", map[string]any{"path": it.Changes[0].Path}, dir)
			if len(it.Changes) > 1 {
				use += fmt.Sprintf(" (+%d)", len(it.Changes)-1)
			}
		}
	case "mcp_tool_call":
		var input map[string]any
		json.Unmarshal(it.Arguments, &input)
		use = toolUse(it.Tool, input, dir)
		if len(it.Error) > 0 && string(it.Error) != "null" {
			it.Status = "failed"
		}
	case "web_search":
		use = toolUse("web_search", map[string]any{"query": it.Query}, dir)
	default:
		return // its reasoning, its plan, a warning
	}
	if it.Status == "failed" || it.Status == "declined" {
		use = i18n.Sprintf(lang, "%s (failed)", use)
	}
	step(models.EventTool, use)
	o.reply = nil
}

// loginShell matches a command as Codex runs it, in a shell: /bin/zsh -lc
// 'ls -la'.
var loginShell = regexp.MustCompile(`(?s)^(?:\S*/)?(?:ba|z|da|k)?sh -l?c (.+)$`)

// shellCommand returns the command Codex ran, without the shell it ran it
// in.
func shellCommand(command string) string {
	m := loginShell.FindStringSubmatch(command)
	if m == nil {
		return command
	}
	inner := m[1]
	if len(inner) >= 2 && inner[0] == '\'' && inner[len(inner)-1] == '\'' {
		inner = strings.ReplaceAll(inner[1:len(inner)-1], `'\''`, `'`)
	}
	return inner
}

// tomlKey matches a key TOML takes as it is.
var tomlKey = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// tomlValue writes v in TOML, on one line, as Codex's -c takes a value: a
// string, a bool, a number, a list, or a table (a map, its keys in order).
func tomlValue(v any) string {
	switch v := v.(type) {
	case string:
		// A JSON string is a TOML one: the same escapes.
		data, _ := json.Marshal(v)
		return string(data)
	case bool:
		return strconv.FormatBool(v)
	case int:
		return strconv.Itoa(v)
	case []string:
		items := make([]any, len(v))
		for i, s := range v {
			items[i] = s
		}
		return tomlValue(items)
	case []any:
		parts := make([]string, len(v))
		for i, item := range v {
			parts[i] = tomlValue(item)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case map[string]string:
		table := make(map[string]any, len(v))
		for k, s := range v {
			table[k] = s
		}
		return tomlValue(table)
	case map[string]any:
		parts := make([]string, 0, len(v))
		for _, k := range slices.Sorted(maps.Keys(v)) {
			key := k
			if !tomlKey.MatchString(k) {
				key = tomlValue(k)
			}
			parts = append(parts, key+" = "+tomlValue(v[k]))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	return `""`
}
