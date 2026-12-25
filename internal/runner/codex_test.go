package runner

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

// codexDone is a Codex run, as `codex exec --json` writes it: it runs a
// command, uses a tool of an MCP server, and replies.
const codexDone = `
echo '{"type":"thread.started","thread_id":"0199a213-81c0-7800-8aa1-bbab2a035a53"}'
echo '{"type":"item.completed","item":{"id":"item_0","type":"error","message":"Model metadata not found.","severity":"warning"}}'
echo '{"type":"turn.started"}'
echo '{"type":"item.completed","item":{"id":"item_1","type":"agent_message","text":"Reading the numbers."}}'
echo '{"type":"item.started","item":{"id":"item_2","type":"command_execution","command":"/bin/zsh -lc '"'"'cat sales.csv'"'"'","aggregated_output":"","exit_code":null,"status":"in_progress"}}'
echo '{"type":"item.completed","item":{"id":"item_2","type":"command_execution","command":"/bin/zsh -lc '"'"'cat sales.csv'"'"'","aggregated_output":"month,total","exit_code":0,"status":"completed"}}'
echo '{"type":"item.completed","item":{"id":"item_3","type":"mcp_tool_call","server":"docs","tool":"search","arguments":{"query":"growth"},"result":{"content":[]},"error":null,"status":"completed"}}'
echo '{"type":"item.completed","item":{"id":"item_4","type":"agent_message","text":"Sales grew 4%."}}'
echo '{"type":"turn.completed","usage":{"input_tokens":3000,"cached_input_tokens":1500,"cache_write_input_tokens":0,"output_tokens":14,"reasoning_output_tokens":0}}'`

func TestCodexRun(t *testing.T) {
	ctx := context.Background()
	st, q := start(t, NewCodex(fakeTool(t, "codex", codexDone)))
	st.SetProviderKey(ctx, models.ProviderOpenAI, openAIKey, 0)
	analyst := models.Agent{Name: "Analyst", Instructions: "Numbers first.", Runner: models.RunnerCodex, Provider: models.ProviderOpenAI, Model: "gpt-5.5", Tools: []string{"read", "write"}}
	a, _ := st.CreateAgent(ctx, analyst, "")
	st.CreateSkill(ctx, a.ID, models.Skill{Name: "monthly-report", Description: "Writes the monthly report.", Instructions: "Totals first."})
	os.WriteFile(filepath.Join(a.Folder, models.MCPFile), []byte(`{"mcpServers":{"github":{"command":"npx","args":["-y","github-mcp"],"env":{"TOKEN":"x"}},"docs":{"type":"http","url":"https://docs.example/mcp"}}}`), 0o644)
	run, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "how did sales go?"})
	q.Wake()

	run = waitFor(t, st, run.ID, models.StatusDone)
	if run.Result != "Sales grew 4%." || run.SessionID != "0199a213-81c0-7800-8aa1-bbab2a035a53" || run.InputTokens != 3000 || run.CostUSD != 0 {
		t.Fatalf("run %+v: want the text after the last tool, the session and the tokens it read", run)
	}
	events, _ := st.Events(ctx, run.ID)
	var steps []string
	for _, e := range events {
		steps = append(steps, e.Text)
	}
	if !slices.Contains(steps, "shell cat sales.csv") || !slices.Contains(steps, "search growth") || slices.Contains(steps, "Model metadata not found.") {
		t.Fatalf("steps %q", steps)
	}

	args := readFile(t, a.Workspace, "args.txt")
	files, _ := filepath.EvalSymlinks(st.FilesFolder())
	for _, want := range []string{
		"exec\n--json\n", "--ignore-user-config\n", "--ignore-rules\n",
		"--sandbox\nworkspace-write\n", "--web-search\ndisabled\n", "--add-dir\n" + files + "\n",
		"--disable\napps\n", "--model\ngpt-5.5\n", `approval_policy="never"`, "project_doc_max_bytes=0",
		"sandbox_workspace_write.network_access=false\n", // it may not run commands
		`developer_instructions="You are Analyst`, `Numbers first.`,
		`mcp_servers={docs = {default_tools_approval_mode = "approve", url = "https://docs.example/mcp"}, github = {args = ["-y", "github-mcp"], command = "npx", default_tools_approval_mode = "approve", env = {TOKEN = "x"}}}`,
	} {
		if !strings.Contains(args, want) {
			t.Errorf("Codex's arguments lack %q:\n%s", want, args)
		}
	}
	if !strings.HasSuffix(args, "--no-subagents\n") {
		t.Errorf("a new session's arguments end with --no-subagents:\n%s", args)
	}
	if readFile(t, a.Workspace, "prompt.txt") != "how did sales go?" {
		t.Error("the task isn't on stdin")
	}
	env := readFile(t, a.Workspace, "env.txt")
	home := filepath.Join(a.Workspace, StateFolder, "codex")
	if real, err := filepath.EvalSymlinks(home); err == nil {
		home = real
	}
	if !strings.Contains(env, "CODEX_API_KEY="+openAIKey+"\n") || !strings.Contains(env, "CODEX_HOME="+home+"\n") || strings.Contains(env, anthropicKey) {
		t.Errorf("the run should get the OpenAI key as Codex takes it, and keep its sessions in the workspace:\n%s", env)
	}
	if skill := readFile(t, filepath.Join(a.Workspace, ".agents", "skills", "monthly-report"), "SKILL.md"); !strings.Contains(skill, "Totals first.") {
		t.Errorf("skill copy:\n%s", skill)
	}

	// A reply goes on with the session, with its settings before resume.
	reply, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, ParentID: run.ID, Prompt: "and last month?"})
	q.Wake()
	waitFor(t, st, reply.ID, models.StatusDone)
	args = readFile(t, a.Workspace, "args.txt")
	if !strings.HasSuffix(args, "\nresume\n0199a213-81c0-7800-8aa1-bbab2a035a53\n") || strings.Contains(args, "--no-subagents") || !strings.Contains(args, "--sandbox\nworkspace-write\n") {
		t.Errorf("the reply's arguments:\n%s", args)
	}
}

func TestCodexReplyUpdate(t *testing.T) {
	dir := t.TempDir()
	c := NewCodex(fakeTool(t, "codex", codexDone))
	job := Job{Agent: models.Agent{Tools: models.DefaultTools}, Dir: dir, Prompt: "and last month?", Session: "s1",
		Update: "# This task\n\nAda gave you this task."}
	res, err := c.Run(context.Background(), job, func(kind, text string) {})
	if err != nil || res.IsError {
		t.Fatalf("run: %v %+v", err, res)
	}
	prompt := readFile(t, dir, "prompt.txt")
	if !strings.HasPrefix(prompt, "What Swarble tells you for this reply") || !strings.Contains(prompt, "Ada gave you this task.") || !strings.HasSuffix(prompt, "---\n\nand last month?") {
		t.Errorf("a reply is told %q", prompt)
	}
}

func TestCodexError(t *testing.T) {
	ctx := context.Background()
	st, q := start(t, NewCodex(fakeTool(t, "codex", `
echo '{"type":"thread.started","thread_id":"t2"}'
echo '{"type":"error","message":"Reconnecting... 1/5 (unexpected status 401 Unauthorized)"}'
echo '{"type":"turn.failed","error":{"message":"unexpected status 401 Unauthorized: Incorrect API key provided"}}'
exit 1`)))
	st.SetProviderKey(ctx, models.ProviderOpenAI, openAIKey, 0)
	a, _ := st.CreateAgent(ctx, models.Agent{Name: "Analyst", Runner: models.RunnerCodex, Provider: models.ProviderOpenAI}, "")
	run, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "x"})
	q.Wake()
	if run = waitFor(t, st, run.ID, models.StatusFailed); run.Error != "unexpected status 401 Unauthorized: Incorrect API key provided" {
		t.Fatalf("error %q", run.Error)
	}
	if args := readFile(t, a.Workspace, "args.txt"); strings.Contains(args, "--model") {
		t.Errorf("without a model, Codex picks its own:\n%s", args)
	}
}

func TestCodexAccess(t *testing.T) {
	for _, tc := range []struct {
		name            string
		tools           []string
		access          models.Access
		sandbox, search string
		network         bool
	}{
		{"read only", []string{"read"}, models.DefaultAccess, "read-only", "disabled", false},
		{"write, no commands", []string{"read", "write"}, models.DefaultAccess, "workspace-write", "disabled", false},
		{"commands in the sandbox", []string{"read", "run", "web"}, models.DefaultAccess, "workspace-write", "live", true},
		{"commands without a sandbox", []string{"read", "write", "run"}, models.Access{Commands: true}, "danger-full-access", "disabled", true},
		{"only some programs", []string{"read", "write", "run"}, models.Access{Commands: true, Only: []string{"git"}}, "workspace-write", "disabled", false},
		{"only some sites", []string{"read", "web"}, models.Access{Web: true, Sites: []string{"github.com"}}, "read-only", "cached", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			job := Job{Agent: models.Agent{Runner: models.RunnerCodex, Tools: tc.tools}, Access: tc.access}
			if got := codexSandbox(job); got != tc.sandbox {
				t.Errorf("sandbox %s, want %s", got, tc.sandbox)
			}
			if got := codexWebSearch(job); got != tc.search {
				t.Errorf("web search %s, want %s", got, tc.search)
			}
			if got := codexRuns(job.Agent, job.Access); got != tc.network && tc.sandbox != "read-only" {
				t.Errorf("commands with the network %v, want %v", got, tc.network)
			}
		})
	}

	// What an agent on Codex is told it may do.
	var w strings.Builder
	writeAccess(&w, models.Agent{Runner: models.RunnerCodex, Tools: []string{"read"}}, models.DefaultAccess)
	if s := w.String(); !strings.Contains(s, "Commands: only to read files") || !strings.Contains(s, "change no files") || strings.Contains(s, "keep each command to one line") {
		t.Errorf("a Codex agent that only reads is told:\n%s", s)
	}
	w.Reset()
	writeAccess(&w, models.Agent{Runner: models.RunnerCodex, Tools: []string{"read", "write", "run"}}, models.Access{Files: models.FilesAnywhere, Commands: true, Sandbox: true})
	if s := w.String(); !strings.Contains(s, "you can change them in your workspace and the company's files only") || !strings.Contains(s, "Commands: you can run them.") {
		t.Errorf("a Codex agent in its sandbox, with files anywhere, is told:\n%s", s)
	}
}

func TestCodexLocalProvider(t *testing.T) {
	job := Job{Agent: models.Agent{Tools: models.DefaultTools, ContextWindow: 40_000}, Dir: "/w", Provider: models.ProviderOllama, Address: "http://10.0.0.5:11434/"}
	config, err := codexConfig(job, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`model_provider="swarble-ollama"`,
		`model_providers.swarble-ollama={base_url = "http://10.0.0.5:11434/v1", name = "Ollama", wire_api = "responses"}`,
		"model_context_window=40000",
	} {
		if !slices.Contains(config, want) {
			t.Errorf("config lacks %s: %q", want, config)
		}
	}
}

func TestCodexUserSkills(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	mine := filepath.Join(home, ".agents", "skills", "standup", models.SkillFile)
	os.MkdirAll(filepath.Dir(mine), 0o755)
	os.WriteFile(mine, []byte("---\nname: standup\n---\n"), 0o644)
	off := codexUserSkills(Job{}, filepath.Join(home, ".codex"))
	if !slices.Contains(off, mine) {
		t.Fatalf("the user's skills to turn off: %q", off)
	}
	config, _ := codexConfig(Job{}, off)
	if !slices.ContainsFunc(config, func(kv string) bool {
		return strings.HasPrefix(kv, "skills.config=[{enabled = false, path = ") && strings.Contains(kv, `path = "`+mine+`"`)
	}) {
		t.Errorf("config %q", config)
	}
}

func TestCodexCheck(t *testing.T) {
	for _, tc := range []struct{ status, account string }{
		{`echo 'Logged in using ChatGPT' >&2`, "ChatGPT"},
		{`echo 'API key configured - sk-proj-***p1234' >&2`, "OpenAI API key"},
		{`echo 'Logged in using Amazon Bedrock API key' >&2`, ""},
		{`echo 'Not logged in' >&2; exit 1`, ""},
	} {
		t.Setenv("TMPDIR", t.TempDir()) // the stand-in writes its files where it runs
		c := NewCodex(fakeTool(t, "codex", `if [ "$1" = --version ]; then echo 'codex-cli 0.180.0'; exit 0; fi
if [ "$1" = login ]; then `+tc.status+`; exit 0; fi`))
		st := c.Check(context.Background(), nil)
		if st.Version != "0.180.0" || st.Account != tc.account || (len(st.SignedIn) == 1) != (tc.account != "") {
			t.Errorf("%s: status %+v", tc.status, st)
		}
	}
}

func TestRunnerFoundOnceInstalled(t *testing.T) {
	path := filepath.Join(t.TempDir(), "codex")
	c := NewCodex(path)
	if c.Path() != "" {
		t.Fatal("found a runner that isn't installed")
	}
	os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755)
	if c.Path() != path {
		t.Fatal("didn't find the runner once installed")
	}
	if (&OpenCode{}).Path() != "" {
		t.Fatal("a runner of no executable looks for one")
	}
}

func TestShellCommand(t *testing.T) {
	for in, want := range map[string]string{
		"/bin/zsh -lc 'echo hi > made.txt && ls'": "echo hi > made.txt && ls",
		"bash -lc ls":                         "ls",
		`/bin/bash -lc 'echo '\''quoted'\'''`: "echo 'quoted'",
		"python3 run.py":                      "python3 run.py",
	} {
		if got := shellCommand(in); got != want {
			t.Errorf("shellCommand(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTomlValue(t *testing.T) {
	for _, tc := range []struct {
		v    any
		want string
	}{
		{"line one\n\"two\"", `"line one\n\"two\""`},
		{[]string{"a", "b"}, `["a", "b"]`},
		{map[string]any{"my.server": map[string]any{"url": "u"}, "plain-name": true}, `{"my.server" = {url = "u"}, plain-name = true}`},
	} {
		if got := tomlValue(tc.v); got != tc.want {
			t.Errorf("tomlValue(%v) = %s, want %s", tc.v, got, tc.want)
		}
	}
}
