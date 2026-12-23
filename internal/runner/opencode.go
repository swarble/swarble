package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/swarble/swarble/internal/models"
)

// OpenCode runs agents with opencode, headless:
//
//	opencode run --standalone --format json --auto --model <provider>/<model> …
//
// with the task on stdin, in the agent's workspace, which its settings let
// it leave for the company's files folder. opencode reads its settings from
// the folders it works in, so before each run Swarble writes
// the agent into the workspace's .opencode/ folder: opencode.json with what
// it may do, its MCP servers and its provider; swarble.md with what it is
// told (Job.System); and a copy of its skills. The next run writes the
// folder anew, so the agent can't change its own settings for good.
//
// --standalone runs opencode's server in the run's process, so it gets the
// run's API key; --auto lets the agent do what its settings don't deny,
// since nobody is there to answer. With the company's API key, its sessions
// stay in the workspace (StateFolder, OPENCODE_DB); without one, it thinks
// with its own sign-in on this computer (`opencode auth login`), and keeps
// its sessions where it keeps them.
type OpenCode struct {
	path string // the opencode executable; "" if there is none
}

// NewOpenCode returns the runner of opencode at path, or of the opencode
// Swarble finds if path is "".
func NewOpenCode(path string) *OpenCode {
	if path == "" {
		path, _ = FindOpenCode()
	} else if _, err := exec.LookPath(path); err != nil {
		path = "" // no such executable: the runner isn't installed
	}
	return &OpenCode{path: path}
}

func (o *OpenCode) ID() string   { return models.RunnerOpenCode }
func (o *OpenCode) Path() string { return o.path }

// FindOpenCode returns the path of opencode's executable: on PATH, or where
// its installers put it.
func FindOpenCode() (string, error) {
	if path, err := exec.LookPath("opencode"); err == nil {
		return path, nil
	}
	home, _ := os.UserHomeDir()
	for _, path := range []string{
		filepath.Join(home, ".opencode", "bin", "opencode"),
		"/opt/homebrew/bin/opencode",
		"/usr/local/bin/opencode",
	} {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, nil
		}
	}
	return "", errors.New("opencode isn't on PATH: install it from https://opencode.ai, or pass -opencode")
}

// openCodeFolder is the folder of opencode's settings in a workspace.
const openCodeFolder = ".opencode"

// openCodeArgs are the arguments of a headless opencode run of job.
func openCodeArgs(job Job) []string {
	args := []string{
		"run", "--standalone", "--format", "json", "--auto",
		"--archived", // out of the session lists of anyone using opencode here
		"--model", job.Provider + "/" + job.Agent.Model,
	}
	if job.Session != "" {
		args = append(args, "--session", job.Session)
	}
	return args
}

// openCodeActions are opencode's permission actions for each of Swarble's
// tools (models.Tools).
var openCodeActions = map[string][]string{
	"read":  {"read", "glob", "grep"},
	"write": {"edit"},
	"run":   {"shell"},
	"web":   {"webfetch", "websearch"},
	// The browser is an MCP server's, which only an agent with it has.
}

// openCodeConfig is the opencode.json of a run of job. Its permission
// rules go in order, and the last that matches a use of a tool decides.
func openCodeConfig(job Job) (map[string]any, error) {
	type rule = map[string]string
	access := job.Access
	has := func(t string) bool { return slices.Contains(job.Agent.Tools, t) }
	permissions := []rule{
		// Nobody is there to answer a question.
		{"action": "question", "resource": "*", "effect": "deny"},
	}
	if access.Files != models.FilesAnywhere {
		// It works in its workspace and the company's files only.
		permissions = append(permissions, rule{"action": "external_directory", "resource": "*", "effect": "deny"})
		if job.Files != "" {
			permissions = append(permissions,
				rule{"action": "external_directory", "resource": job.Files, "effect": "allow"},
				rule{"action": "external_directory", "resource": filepath.Join(job.Files, "*"), "effect": "allow"})
		}
	}
	for _, t := range models.Tools {
		if !has(t.Name) {
			for _, action := range openCodeActions[t.Name] {
				permissions = append(permissions, rule{"action": action, "resource": "*", "effect": "deny"})
			}
		}
	}
	if has("run") && len(access.Only) > 0 {
		permissions = append(permissions, rule{"action": "shell", "resource": "*", "effect": "deny"})
		for _, p := range access.Only {
			permissions = append(permissions,
				rule{"action": "shell", "resource": p, "effect": "allow"},
				rule{"action": "shell", "resource": p + " *", "effect": "allow"})
		}
	}
	if has("web") && len(access.Sites) > 0 {
		permissions = append(permissions, rule{"action": "webfetch", "resource": "*", "effect": "deny"})
		for _, site := range access.Sites {
			for _, scheme := range []string{"https://", "http://"} {
				permissions = append(permissions,
					rule{"action": "webfetch", "resource": scheme + site, "effect": "allow"},
					rule{"action": "webfetch", "resource": scheme + site + "/*", "effect": "allow"})
			}
		}
	}
	// Its settings are Swarble's, and so is Swarble's own data (see
	// offLimits): its tools keep out of it, but its commands, which run
	// with no sandbox, keep out of it only as another user of the computer.
	permissions = append(permissions, rule{"action": "edit", "resource": "*" + openCodeFolder + "/*", "effect": "deny"})
	hidden, readOnly := offLimits(job)
	for _, p := range hidden {
		for _, action := range []string{"read", "edit"} {
			permissions = append(permissions, rule{"action": action, "resource": openCodePath(p), "effect": "deny"})
		}
	}
	for _, p := range readOnly {
		permissions = append(permissions, rule{"action": "edit", "resource": openCodePath(p), "effect": "deny"})
	}

	config := map[string]any{
		"$schema":      "https://opencode.ai/config.json",
		"instructions": []string{filepath.Join(job.Dir, openCodeFolder, "swarble.md")},
		"permissions":  permissions,
		"share":        "disabled",
	}
	if p, ok := models.ProviderByID(job.Provider); ok {
		switch {
		case p.Local:
			address := strings.TrimSuffix(strings.TrimRight(job.Address, "/"), "/v1")
			config["providers"] = map[string]any{p.ID: map[string]any{"settings": map[string]any{"baseURL": address + "/v1"}}}
		case p.KeyEnv != "" && !job.SignIn:
			config["providers"] = map[string]any{p.ID: map[string]any{"settings": map[string]any{"apiKey": "{env:" + p.KeyEnv + "}"}}}
		}
	}
	servers, err := openCodeMCPServers(job.Agent)
	if err != nil {
		return nil, err
	}
	if servers == nil {
		servers = map[string]any{}
	}
	if len(job.Browser) > 0 {
		servers[browserServer] = map[string]any{"type": "local", "command": job.Browser}
	}
	for name, url := range job.Integrations {
		servers[name] = map[string]any{"type": "remote", "url": url}
	}
	if len(servers) > 0 {
		config["mcp"] = map[string]any{"servers": servers}
	}
	return config, nil
}

// openCodePath is p as a resource of opencode's permission rules, where "*"
// is anything, "/" too.
func openCodePath(p aPath) string {
	if p.folder {
		return filepath.Join(p.path, "*")
	}
	return p.path
}

// openCodeMCPServers are the MCP servers of agent a's mcp.json, which is in
// Claude Code's format, in opencode's.
func openCodeMCPServers(a models.Agent) (map[string]any, error) {
	if len(a.MCPServers) == 0 {
		return nil, nil
	}
	data, err := os.ReadFile(filepath.Join(a.Folder, models.MCPFile))
	if err != nil {
		return nil, err
	}
	var file struct {
		MCPServers map[string]struct {
			Command string            `json:"command"`
			Args    []string          `json:"args"`
			Env     map[string]string `json:"env"`
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("%s: %w", models.MCPFile, err)
	}
	servers := map[string]any{}
	for name, s := range file.MCPServers {
		if s.URL != "" {
			servers[name] = map[string]any{"type": "remote", "url": s.URL, "headers": s.Headers}
		} else {
			servers[name] = map[string]any{"type": "local", "command": append([]string{s.Command}, s.Args...), "environment": s.Env}
		}
	}
	return servers, nil
}

// writeOpenCodeFolder writes the agent of job into the .opencode/ folder of
// its workspace, in place of the last run's.
func writeOpenCodeFolder(job Job) error {
	dir := filepath.Join(job.Dir, openCodeFolder)
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	// The group may write: with another user running agents (see Account),
	// what opencode keeps here is still Swarble's to delete.
	if err := os.Mkdir(dir, 0o770); err != nil {
		return err
	}
	config, err := openCodeConfig(job)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "opencode.json"), data, 0o660); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "swarble.md"), []byte(job.System+"\n"), 0o660); err != nil {
		return err
	}
	if len(job.Agent.Skills) == 0 {
		return nil
	}
	return copyFolder(filepath.Join(job.Agent.Folder, models.SkillsFolder), filepath.Join(dir, "skills"))
}

// copyFolder copies folder from, with every file and folder in it, to to.
// It skips links.
func copyFolder(from, to string) error {
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		target := filepath.Join(to, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(target, 0o770)
		case d.Type().IsRegular():
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return os.WriteFile(target, data, 0o660)
		}
		return nil
	})
}

// Run runs opencode headless on job.
func (o *OpenCode) Run(ctx context.Context, job Job, step func(kind, text string)) (*Result, error) {
	if job.Agent.Model == "" {
		return &Result{Text: "opencode needs a model: edit the agent and write one.", IsError: true}, nil
	}
	if err := writeOpenCodeFolder(job); err != nil {
		return nil, fmt.Errorf("Its opencode settings couldn't be written: %w", err)
	}
	cmd := command(ctx, job, o.path, openCodeArgs(job)...)
	// None of this computer's CLAUDE.md files and .claude skills: the agent
	// is its folder and nothing else.
	cmd.Env = append(cmd.Env, "OPENCODE_DISABLE_CLAUDE_CODE=1")
	if !job.SignIn {
		// Its sessions stay in the workspace, with the company's data.
		db, err := job.state("opencode.db")
		if err != nil {
			return nil, err
		}
		cmd.Env = append(cmd.Env, "OPENCODE_DB="+db)
	}
	var out openCodeOutput
	stderr, err := output(cmd, func(line []byte) { out.read(line, job.Dir, step) })
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	res := &Result{Text: strings.Join(out.reply, "\n\n"), SessionID: out.session, CostUSD: out.cost,
		InputTokens: out.tokens.input, ContextTokens: out.tokens.last}
	switch {
	case out.err != "":
		res.Text, res.IsError = out.err, true
	case err != nil && out.session == "":
		return nil, fmt.Errorf("opencode ended without a result (%v): %s", err, stderr)
	case err != nil:
		res.Text, res.IsError = "opencode ended with an error: "+stderr, true
	}
	return res, nil
}

// openCodeOutput is what a run of `opencode run --format json` wrote, read
// line by line.
type openCodeOutput struct {
	session  string
	cost     float64
	tokens   usage    // the tokens its model read
	reply    []string // what the agent said since the last tool it used
	lastPart string   // the ID of the part of text last read
	err      string   // what went wrong, if something did
}

// read reads a line of opencode's output: it passes what the agent says and
// the tools it uses to step. It skips what it doesn't know.
func (o *openCodeOutput) read(line []byte, dir string, step func(kind, text string)) {
	var ev struct {
		Type      string `json:"type"`
		SessionID string `json:"sessionID"`
		Part      struct {
			ID     string  `json:"id"`
			Text   string  `json:"text"`
			Tool   string  `json:"tool"`
			Cost   float64 `json:"cost"`
			Tokens struct {
				Input int64 `json:"input"`
				Cache struct {
					Read  int64 `json:"read"`
					Write int64 `json:"write"`
				} `json:"cache"`
			} `json:"tokens"`
			State struct {
				Status string         `json:"status"`
				Input  map[string]any `json:"input"`
			} `json:"state"`
		} `json:"part"`
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(line, &ev) != nil {
		return
	}
	if ev.SessionID != "" {
		o.session = ev.SessionID
	}
	switch ev.Type {
	case "text":
		text := strings.TrimSpace(ev.Part.Text)
		if text == "" {
			return
		}
		step(models.EventText, text)
		if ev.Part.ID != "" && ev.Part.ID == o.lastPart && len(o.reply) > 0 {
			o.reply[len(o.reply)-1] += ev.Part.Text // more of the same part
		} else {
			o.reply = append(o.reply, text)
		}
		o.lastPart = ev.Part.ID
	case "tool_use":
		use := toolUse(ev.Part.Tool, ev.Part.State.Input, dir)
		if ev.Part.State.Status == "error" {
			use += " (failed)"
		}
		step(models.EventTool, use)
		o.reply, o.lastPart = nil, ""
	case "step_finish":
		// A step is a call to the model: what it read is its input, and
		// what it read from the provider's cache and wrote to it.
		o.cost += ev.Part.Cost
		t := ev.Part.Tokens
		o.tokens.add("", t.Input+t.Cache.Read+t.Cache.Write)
	case "error":
		o.err = ev.Error.Message
		if o.err == "" {
			o.err = "opencode reported an error."
		}
	}
}
