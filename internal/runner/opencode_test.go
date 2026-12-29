package runner

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

const (
	openAIKey = "sk-proj-test-0123456789abcdef"
	googleKey = "AIza-test-0123456789abcdef"
)

const openCodeDone = `
echo '{"type":"step_start","timestamp":1,"sessionID":"ses_1","part":{}}'
echo '{"type":"text","timestamp":2,"sessionID":"ses_1","part":{"id":"p1","type":"text","text":"Reading the numbers."}}'
echo '{"type":"tool_use","timestamp":3,"sessionID":"ses_1","part":{"type":"tool","tool":"read","state":{"status":"completed","input":{"filePath":"'"$(pwd -P)"'/sales.csv"}}}}'
echo '{"type":"step_finish","timestamp":4,"sessionID":"ses_1","part":{"cost":0.01}}'
echo '{"type":"text","timestamp":5,"sessionID":"ses_1","part":{"id":"p2","type":"text","text":"Sales grew 4%."}}'
echo '{"type":"step_finish","timestamp":6,"sessionID":"ses_1","part":{"cost":0.02}}'`

func TestOpenCodeRun(t *testing.T) {
	ctx := context.Background()
	st, q := start(t, NewOpenCode(fakeTool(t, "opencode", openCodeDone)))
	st.SetProviderKey(ctx, models.ProviderGoogle, googleKey, 0)
	analyst := models.Agent{Name: "Analyst", Instructions: "Numbers first.", Runner: models.RunnerOpenCode, Provider: models.ProviderGoogle, Model: "gemini-2.5-pro", Tools: []string{"read", "write"}}
	a, _ := st.CreateAgent(ctx, analyst, "")
	st.CreateSkill(ctx, a.ID, models.Skill{Name: "monthly-report", Description: "Writes the monthly report.", Instructions: "Totals first."})
	os.WriteFile(filepath.Join(a.Folder, models.MCPFile), []byte(`{"mcpServers":{"github":{"command":"npx","args":["-y","github-mcp"],"env":{"TOKEN":"x"}},"docs":{"type":"http","url":"https://docs.example/mcp"}}}`), 0o644)
	run, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "how did sales go?"})
	q.Wake()

	run = waitFor(t, st, run.ID, models.StatusDone)
	if run.Result != "Sales grew 4%." || run.SessionID != "ses_1" || run.CostUSD < 0.0299 || run.CostUSD > 0.0301 {
		t.Fatalf("run %+v: want the text after the last tool, the session and the cost of both steps", run)
	}
	events, _ := st.Events(ctx, run.ID)
	if len(events) != 3 || events[1].Text != "read sales.csv" {
		t.Fatalf("steps %+v", events)
	}

	args := readFile(t, a.Workspace, "args.txt")
	for _, want := range []string{"run\n--standalone\n", "--format\njson\n", "--auto\n", "--model\ngoogle/gemini-2.5-pro\n"} {
		if !strings.Contains(args, want) {
			t.Errorf("opencode's arguments lack %q:\n%s", want, args)
		}
	}
	if readFile(t, a.Workspace, "prompt.txt") != "how did sales go?" {
		t.Error("the task isn't on stdin")
	}
	env := readFile(t, a.Workspace, "env.txt")
	if !strings.Contains(env, "GOOGLE_GENERATIVE_AI_API_KEY="+googleKey+"\n") || strings.Contains(env, anthropicKey) {
		t.Error("the run should get the Google key, and only it")
	}

	// What opencode reads from the workspace.
	folder := filepath.Join(a.Workspace, ".opencode")
	if system := readFile(t, folder, "swarble.md"); !strings.Contains(system, "You are Analyst") || !strings.Contains(system, "Numbers first.") {
		t.Errorf("swarble.md:\n%s", system)
	}
	if skill := readFile(t, filepath.Join(folder, "skills", "monthly-report"), "SKILL.md"); !strings.Contains(skill, "Totals first.") {
		t.Errorf("skill copy:\n%s", skill)
	}
	var config struct {
		Instructions []string                  `json:"instructions"`
		Permissions  []map[string]string       `json:"permissions"`
		Providers    map[string]map[string]any `json:"providers"`
		MCP          map[string]map[string]any `json:"mcp"`
	}
	if err := json.Unmarshal([]byte(readFile(t, folder, "opencode.json")), &config); err != nil {
		t.Fatal(err)
	}
	// The workspace by its real path, as runs name it.
	if len(config.Instructions) != 1 || !strings.HasSuffix(config.Instructions[0], "/workspaces/analyst/.opencode/swarble.md") {
		t.Errorf("instructions %q", config.Instructions)
	}
	denied := map[string]bool{}
	for _, p := range config.Permissions {
		if p["effect"] == "deny" && p["resource"] == "*" {
			denied[p["action"]] = true
		}
	}
	for action, want := range map[string]bool{"read": false, "edit": false, "shell": true, "webfetch": true, "websearch": true, "question": true, "external_directory": true} {
		if denied[action] != want {
			t.Errorf("%s denied = %v, want %v (it may read and write, not run or use the web)", action, denied[action], want)
		}
	}
	// Out of its workspace, the company's files only; and never Swarble's data.
	has := func(action, resource, effect string) bool {
		return slices.ContainsFunc(config.Permissions, func(p map[string]string) bool {
			return p["action"] == action && p["resource"] == resource && p["effect"] == effect
		})
	}
	files, _ := filepath.EvalSymlinks(st.FilesFolder())
	data := filepath.Dir(files)
	for _, want := range [][3]string{
		{"external_directory", files, "allow"},
		{"external_directory", filepath.Join(files, "*"), "allow"},
		{"read", filepath.Join(data, "secret.key"), "deny"},
		{"read", filepath.Join(data, "swarble.db"), "deny"},
		{"edit", filepath.Join(data, "agents", "*"), "deny"},
	} {
		if !has(want[0], want[1], want[2]) {
			t.Errorf("opencode.json lacks %v: %v", want, config.Permissions)
		}
	}
	if key := config.Providers["google"]["settings"].(map[string]any)["apiKey"]; key != "{env:GOOGLE_GENERATIVE_AI_API_KEY}" {
		t.Errorf("google's key comes from %v", key)
	}
	servers := config.MCP["servers"]
	if gh := servers["github"].(map[string]any); gh["type"] != "local" || len(gh["command"].([]any)) != 3 {
		t.Errorf("github MCP server %v", gh)
	}
	if docs := servers["docs"].(map[string]any); docs["type"] != "remote" || docs["url"] != "https://docs.example/mcp" {
		t.Errorf("docs MCP server %v", docs)
	}

	// A reply continues the session.
	reply, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, ParentID: run.ID, Prompt: "and last month?"})
	q.Wake()
	waitFor(t, st, reply.ID, models.StatusDone)
	if args := readFile(t, a.Workspace, "args.txt"); !strings.Contains(args, "--session\nses_1\n") {
		t.Errorf("the reply's arguments lack --session ses_1:\n%s", args)
	}
}

func TestOpenCodeError(t *testing.T) {
	ctx := context.Background()
	st, q := start(t, NewOpenCode(fakeTool(t, "opencode", `echo '{"type":"error","timestamp":1,"sessionID":"ses_2","error":{"type":"unknown","message":"Model not found: google/gemini-9"}}'; exit 1`)))
	st.SetProviderKey(ctx, models.ProviderGoogle, googleKey, 0)
	a, _ := st.CreateAgent(ctx, models.Agent{Name: "Analyst", Runner: models.RunnerOpenCode, Provider: models.ProviderGoogle, Model: "gemini-9"}, "")
	run, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "x"})
	q.Wake()
	if run = waitFor(t, st, run.ID, models.StatusFailed); run.Error != "Model not found: google/gemini-9" {
		t.Fatalf("error %q", run.Error)
	}
}

func TestOpenCodeLocalProvider(t *testing.T) {
	job := Job{Agent: models.Agent{Tools: models.DefaultTools}, Dir: "/w", Provider: models.ProviderOllama, Address: "http://10.0.0.5:11434/"}
	config, err := openCodeConfig(job)
	if err != nil {
		t.Fatal(err)
	}
	settings := config["providers"].(map[string]any)["ollama"].(map[string]any)["settings"].(map[string]any)
	if settings["baseURL"] != "http://10.0.0.5:11434/v1" {
		t.Fatalf("ollama's settings %v", settings)
	}
}
