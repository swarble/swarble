package runner

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

func TestClaudeArgs(t *testing.T) {
	plain := Job{Agent: models.Agent{ID: "writer", Name: "Writer", Folder: "/data/agents/writer", Tools: []string{"read", "write"}}, System: "You are Writer.", Access: models.DefaultAccess, Files: "/data/files"}
	args := claudeArgs(plain, "")
	for _, want := range []string{"-p", "--bare", "--tools=Read,Glob,Grep,Write,Edit", "--strict-mcp-config", "--permission-prompts", "--append-system-prompt=You are Writer.",
		"--add-dir=/data/files"} {
		if !slices.Contains(args, want) {
			t.Errorf("args lack %q: %q", want, args)
		}
	}
	if i := slices.Index(args, "--setting-sources"); i < 0 || args[i+1] != "" {
		t.Errorf("args should load no setting sources: %q", args)
	}
	for _, arg := range args {
		for _, flag := range []string{"--plugin-dir", "--mcp-config", "--allowedTools", "--model", "--resume"} {
			if strings.HasPrefix(arg, flag) {
				t.Errorf("a plain agent's new run has %q", arg)
			}
		}
	}

	full := plain
	full.Agent.Tools = []string{"read", "web"}
	full.Agent.Skills = []string{"blog-post"}
	full.Agent.MCPServers = []string{"github", "linear"}
	full.Agent.Model = "opus"
	full.Session = "s1"
	args = claudeArgs(full, "/data/agents/writer/mcp.json")
	for _, want := range []string{
		"--tools=Read,Glob,Grep,WebSearch,WebFetch,Skill",
		"--mcp-config=/data/agents/writer/mcp.json",
		"--allowedTools=WebSearch,WebFetch,mcp__github,mcp__linear",
		"--model=opus",
		"--resume=s1",
	} {
		if !slices.Contains(args, want) {
			t.Errorf("args lack %q: %q", want, args)
		}
	}
	if i := slices.Index(args, "--plugin-dir"); i < 0 || args[i+1] != "/data/agents/writer" {
		t.Errorf("args should load the agent's folder as a plugin: %q", args)
	}
}

func TestClaudeSignInAndAccess(t *testing.T) {
	job := Job{Agent: models.Agent{ID: "writer", Folder: "/data/agents/writer", Tools: []string{"read", "write", "run"}}, Dir: "/data/workspaces/writer", Files: "/srv/company files",
		Data: "/data", Others: []string{"analyst"}, Access: models.DefaultAccess}
	denied := func(s map[string]any) []any {
		perms, _ := s["permissions"].(map[string]any)
		deny, _ := perms["deny"].([]any)
		return deny
	}
	settings := func(args []string) map[string]any {
		var s map[string]any
		if i := slices.Index(args, "--settings"); i < 0 || json.Unmarshal([]byte(args[i+1]), &s) != nil {
			t.Fatalf("args have no settings: %q", args)
		}
		return s
	}
	allowed := func(args []string) string {
		for _, a := range args {
			if v, ok := strings.CutPrefix(a, "--allowedTools="); ok {
				return v
			}
		}
		return ""
	}

	// With a key: --bare, and commands in the sandbox, as any.
	args := claudeArgs(job, "")
	s := settings(args)
	if !slices.Contains(args, "--bare") || s["claudeMdExcludes"] != nil || s["sandbox"].(map[string]any)["autoAllowBashIfSandboxed"] != true {
		t.Errorf("a run with a key: %q", args)
	}
	// Even in its workspace and the company's files only, and its commands
	// in the sandbox, which reads the rest of the computer: Swarble's data
	// and the other agents' are denied, and no agent's folder changes.
	deny := denied(s)
	for _, want := range []string{"Read(//data/secret.key)", "Edit(//data/secret.key)", "Read(//data/swarble.db)", "Read(//data/swarble.db-wal)", "Read(//data/index.db)",
		"Read(//data/certs/**)", "Read(//data/workspaces/analyst/**)", "Read(//data/agents/analyst/**)", "Edit(//data/agents/**)",
		"Edit(//data/memory/**)", "Edit(//srv/company files/.claude/**)"} {
		if !slices.Contains(deny, any(want)) {
			t.Errorf("deny lacks %q: %v", want, deny)
		}
	}
	for _, not := range []string{"Read(//data/workspaces/writer/**)", "Read(//data/agents/writer/**)", "Read(//data/agents/**)"} {
		if slices.Contains(deny, any(not)) {
			t.Errorf("deny has %q: the agent's own: %v", not, deny)
		}
	}

	// Signed in by itself: no --bare, and none of this computer's CLAUDE.md.
	job.SignIn = true
	args = claudeArgs(job, "")
	s = settings(args)
	excludes, _ := s["claudeMdExcludes"].([]any)
	if slices.Contains(args, "--bare") || s["autoMemoryEnabled"] != false || !slices.Contains(excludes, any("/data/workspaces/writer/CLAUDE.md")) || !slices.Contains(excludes, any("/data/CLAUDE.md")) ||
		!slices.Contains(excludes, any("/srv/company files/CLAUDE.md")) {
		t.Errorf("a run signed in by itself: %q", args)
	}

	// Only git and npm, out of the sandbox, and files anywhere but Swarble's.
	job.Access = models.Access{Files: models.FilesAnywhere, Commands: true, Only: []string{"git", "npm"}}
	args = claudeArgs(job, "")
	if got := allowed(args); got != "Bash(git),Bash(git *),Bash(npm),Bash(npm *),Read(//**),Edit(//**)" {
		t.Errorf("allowed tools %q", got)
	}
	s = settings(args)
	deny = denied(s)
	for _, want := range []string{"Read(//data/secret.key)", "Read(//data/swarble.db)", "Edit(//data/agents/**)"} {
		if !slices.Contains(deny, any(want)) {
			t.Errorf("deny lacks %q: %v", want, deny)
		}
	}
	if s["sandbox"].(map[string]any)["enabled"] != false {
		t.Errorf("commands should run out of the sandbox: %v", s["sandbox"])
	}

	// Sites: WebFetch of those only.
	job.Agent.Tools = []string{"web"}
	job.Access = models.Access{Web: true, Sites: []string{"github.com"}}
	if got := allowed(claudeArgs(job, "")); got != "WebSearch,WebFetch(domain:github.com)" {
		t.Errorf("allowed tools %q", got)
	}
}

func TestEnvironment(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "the developer's own")
	t.Setenv("OPENAI_API_KEY", "the developer's own")
	t.Setenv("HOME", "/home/dev")
	t.Setenv("CLAUDE_CODE_ADDITIONAL_DIRECTORIES_CLAUDE_MD", "1")
	for _, kv := range environment(nil) {
		if key := strings.SplitN(kv, "=", 2)[0]; strings.HasSuffix(key, "_API_KEY") || key == "CLAUDE_CODE_ADDITIONAL_DIRECTORIES_CLAUDE_MD" {
			t.Errorf("a run gets Swarble's %s", kv)
		}
	}
	env := environment(&Account{Name: "swarble-agent", Home: "/var/lib/swarble-agent"})
	if !slices.Contains(env, "HOME=/var/lib/swarble-agent") || slices.Contains(env, "HOME=/home/dev") {
		t.Errorf("a run as swarble-agent has the environment %q", env)
	}
}

func TestSystemPrompt(t *testing.T) {
	a := models.Agent{Name: "Writer", Title: "Content writer", Instructions: "Short sentences.", Tools: []string{"read", "write"}}
	mem := planMemory(models.BudgetFor(200_000),
		[]models.MemoryFile{{Name: "about-us.md", Note: true, Content: "We make invoices simple."}},
		[]models.MemoryFile{{Name: "Price list.pdf", Description: "Our prices, plan by plan"}},
		models.AgentMemory{Content: "- Ada wants figures in a table."}, nil)
	got := systemPrompt(a, briefing{
		company: "Acme",
		rules:   "- Never promise a date.",
		memory:  mem,
		files:   "/data/files",
		secrets: []models.Secret{{Name: "STRIPE_API_KEY", Description: "Stripe, read only"}, {Name: "SENTRY_AUTH_TOKEN", Missing: true}},
		repos:   []repoState{{Name: "website", URL: "https://github.com/acme/website", Note: "on main, up to date with origin/main"}},
		access:  models.DefaultAccess,
	})
	for _, want := range []string{"You are Writer (Content writer), an AI agent in a Swarble office at Acme", "\n\nShort sentences.",
		"# Company rules", "before your own instructions:\n\n- Never promise a date.\n\nShort sentences.",
		"# Company memory", "## about-us.md\n\nWe make invoices simple.", "read one in .memory/ when your task needs it.\n- Price list.pdf: Our prices, plan by plan",
		"# Your memory", "MEMORY.md says now:\n\n- Ada wants figures in a table.", "Keep MEMORY.md under 3 KB", "- STRIPE_API_KEY: Stripe, read only\n",
		"- SENTRY_AUTH_TOKEN (not set: it has no value until an admin enters it in Settings → Secrets)",
		"- code/website: https://github.com/acme/website (on main, up to date with origin/main)",
		"Files: you can read and change files in your workspace and in the company's files only.", "Commands: you can't run any.",
		"The company's files are in /data/files, a folder that every person and agent of the office shares",
		"Link such a file in your reply by its path in that folder, like [the report](reports/may.md)",
		"The current folder is your workspace, which only you see",
		// A company that picked no language works in the default one.
		"# Language\n\nThe company works in English. Write in English everything people and your colleagues read from you"} {
		if !strings.Contains(got, want) {
			t.Errorf("system prompt lacks %q:\n%s", want, got)
		}
	}
	// One that picked a language has its agents write in it.
	got = systemPrompt(a, briefing{language: models.Language{Code: "tr", Name: "Turkish", Native: "Türkçe"}})
	if !strings.Contains(got, "The company works in Turkish. Write in Turkish everything") || strings.Contains(got, "English") {
		t.Errorf("an agent of a company that works in Turkish is told:\n%s", got)
	}
	if strings.Contains(got, "keep each command to one line") {
		t.Errorf("an agent that can't run commands is told how to:\n%s", got)
	}
	// One that runs commands is told how to, so that they aren't refused.
	sandboxed := models.DefaultAccess
	sandboxed.Commands, sandboxed.Sandbox = true, true
	got = systemPrompt(models.Agent{Name: "Analyst", Tools: []string{"read", "write", "run"}}, briefing{access: sandboxed})
	for _, want := range []string{"Commands: you can run them.", "keep each command to one line", "write it to a file in your workspace with your file tools first",
		"change files only in your workspace and the company's files", "If a command is refused, do it another way"} {
		if !strings.Contains(got, want) {
			t.Errorf("an agent that runs commands isn't told %q:\n%s", want, got)
		}
	}
	got = systemPrompt(models.Agent{Name: "Writer", Tools: []string{"read"}}, briefing{access: models.DefaultAccess})
	for _, not := range []string{"Company rules", "Company memory", "Swarble office at", "# Your memory", "# Secrets", "# Code repositories"} {
		if strings.Contains(got, not) {
			t.Errorf("system prompt of a reader without company, memory, secrets or code has %q:\n%s", not, got)
		}
	}
}

func TestTaskPrompt(t *testing.T) {
	if got := taskPrompt(models.Run{Prompt: "sum it up"}, nil, "", "/data/files"); got != "sum it up" {
		t.Errorf("task without files: %q", got)
	}
	got := taskPrompt(models.Run{Prompt: "sum it up", Files: []string{"uploads/may.csv", "uploads/june.csv"}}, nil, "", "/data/files")
	if want := "sum it up\n\nThe files given with this task, in the company's files:\n- /data/files/uploads/may.csv\n- /data/files/uploads/june.csv"; got != want {
		t.Errorf("task with files:\n%s\nwant:\n%s", got, want)
	}
	audit := &models.Skill{Name: "page-audit", Input: "the page's address", Instructions: "Read the page."}
	got = taskPrompt(models.Run{Skill: "page-audit", Prompt: "https://acme.com"}, audit, "", "/data/files")
	if want := "Use your skill page-audit now: someone in the office ran it with a click. Its instructions:\n\nRead the page.\n\n---\n\nWhat this run is for (the page's address): https://acme.com"; got != want {
		t.Errorf("a skill's run:\n%s\nwant:\n%s", got, want)
	}
	if got := taskPrompt(models.Run{Skill: "joke"}, &models.Skill{Name: "joke", Instructions: "Tell one."}, "", "/data/files"); strings.Contains(got, "What this run is for") {
		t.Errorf("a skill's run with nothing to say what it is for: %q", got)
	}
}

func TestAccountWrap(t *testing.T) {
	a := &Account{Name: "swarble-agent", UID: 998, GID: 997, setpriv: "/usr/bin/setpriv"}
	name, args := a.wrap("/home/agent/claude", []string{"-p", "--bare"})
	got := name + " " + strings.Join(args, " ")
	want := `/usr/bin/setpriv --reuid=998 --regid=997 --clear-groups --inh-caps=-all --ambient-caps=-all -- /bin/sh -c umask 007 && exec "$0" "$@" /home/agent/claude -p --bare`
	if got != want {
		t.Fatalf("wrapped command:\n%s\nwant:\n%s", got, want)
	}
}
