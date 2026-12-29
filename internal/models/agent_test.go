package models

import (
	"slices"
	"strings"
	"testing"
)

func TestAgentValidate(t *testing.T) {
	writer := Agent{Name: "Writer", Runner: RunnerClaude, Provider: ProviderAnthropic}
	with := func(change func(a *Agent)) Agent {
		a := writer
		change(&a)
		return a
	}
	for _, tc := range []struct {
		name  string
		agent Agent
		ok    bool
	}{
		{"name and runner", writer, true},
		{"everything", with(func(a *Agent) {
			a.Title, a.Instructions, a.Model, a.Tools = "Content writer", "Short sentences.", "claude-opus-5-5", []string{"read", "web"}
		}), true},
		{"model with context size", with(func(a *Agent) { a.Model = "opus[1m]" }), true},
		{"opencode with a Gemini model", with(func(a *Agent) { a.Runner, a.Provider, a.Model = RunnerOpenCode, ProviderGoogle, "gemini-2.5-pro" }), true},
		{"opencode with an OpenAI model, which Codex runs", with(func(a *Agent) { a.Runner, a.Provider, a.Model = RunnerOpenCode, ProviderOpenAI, "gpt-5.2" }), false},
		{"opencode with a local model", with(func(a *Agent) { a.Runner, a.Provider, a.Model = RunnerOpenCode, ProviderOllama, "qwen3:8b" }), true},
		{"no name", with(func(a *Agent) { a.Name = "" }), false},
		{"name too long", with(func(a *Agent) { a.Name = strings.Repeat("a", MaxAgentName+1) }), false},
		{"title too long", with(func(a *Agent) { a.Title = strings.Repeat("a", MaxAgentTitle+1) }), false},
		{"model that is a flag", with(func(a *Agent) { a.Model = "--dangerously-skip-permissions" }), false},
		{"model with a space", with(func(a *Agent) { a.Model = "sonnet --verbose" }), false},
		{"tool Swarble doesn't offer", with(func(a *Agent) { a.Tools = []string{"read", "CronCreate"} }), false},
		{"runner Swarble doesn't know", with(func(a *Agent) { a.Runner = "aider" }), false},
		{"Claude Code with an OpenAI model", with(func(a *Agent) { a.Provider = ProviderOpenAI }), false},
		{"opencode without a model", with(func(a *Agent) { a.Runner, a.Provider = RunnerOpenCode, ProviderGoogle }), false},
		{"Codex with OpenAI's default model", with(func(a *Agent) { a.Runner, a.Provider = RunnerCodex, ProviderOpenAI }), true},
		{"Codex with a local model", with(func(a *Agent) { a.Runner, a.Provider, a.Model = RunnerCodex, ProviderOllama, "qwen3:8b" }), true},
		{"Codex with a local provider and no model", with(func(a *Agent) { a.Runner, a.Provider = RunnerCodex, ProviderOllama }), false},
		{"Codex with an Anthropic model", with(func(a *Agent) { a.Runner = RunnerCodex }), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.agent.Validate(); (err == nil) != tc.ok {
				t.Fatalf("Validate() = %v, want ok %v", err, tc.ok)
			}
		})
	}
}

func TestValidFolderName(t *testing.T) {
	for name, want := range map[string]bool{
		"writer":                true,
		"blog-post":             true,
		"agent-2":               true,
		"Writer":                false,
		"blog_post":             false,
		"-writer":               false,
		"writer-":               false,
		"blog--post":            false,
		"..":                    false,
		"../x":                  false,
		"":                      false,
		strings.Repeat("a", 64): true,
		strings.Repeat("a", 65): false,
	} {
		if got := ValidFolderName(name); got != want {
			t.Errorf("ValidFolderName(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestNormalizeTools(t *testing.T) {
	for _, tc := range []struct{ in, want []string }{
		{[]string{"web", "read"}, []string{"read", "web"}},
		// The first Swarble's agents name Claude Code's tools.
		{[]string{"Read", "Glob", "Grep", "Bash"}, []string{"read", "run"}},
		{[]string{"WebFetch", "Edit", "write"}, []string{"write", "web"}},
		// A name it doesn't know stays, for Validate to report.
		{[]string{"read", "CronCreate"}, []string{"read", "CronCreate"}},
		{nil, []string{}},
	} {
		if got := NormalizeTools(tc.in); !slices.Equal(got, tc.want) {
			t.Errorf("NormalizeTools(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	for _, name := range DefaultTools {
		if !IsTool(name) {
			t.Errorf("default tool %q isn't in Tools", name)
		}
	}
}

func TestRunnersAndProviders(t *testing.T) {
	for _, r := range Runners {
		if len(r.Providers) == 0 {
			t.Errorf("runner %s runs no provider's models", r.ID)
		}
		for _, p := range r.Providers {
			if _, ok := ProviderByID(p); !ok {
				t.Errorf("runner %s names provider %q, which isn't in Providers", r.ID, p)
			}
		}
	}
	for _, p := range Providers {
		if p.Local == (p.KeyEnv != "") {
			t.Errorf("provider %s should need a key or be local, not both or neither", p.ID)
		}
	}
}

func TestCheckNewUser(t *testing.T) {
	good := "correct horse battery"
	for _, tc := range []struct {
		name, email, password string
		ok                    bool
	}{
		{"Alex Morgan", "alex@example.com", good, true},
		{"", "alex@example.com", good, false},
		{"Alex", "alex", good, false},
		{"Alex", "Alex <alex@example.com>", good, false},
		{"Alex", "alex@example.com", "short", false},
		{"Alex", "alex@example.com", strings.Repeat("a", MaxPassword+1), false},
	} {
		if err := CheckNewUser(tc.name, tc.email, tc.password); (err == nil) != tc.ok {
			t.Errorf("CheckNewUser(%q, %q, %q) = %v, want ok %v", tc.name, tc.email, tc.password, err, tc.ok)
		}
	}
}

func TestValidNoteName(t *testing.T) {
	for name, want := range map[string]bool{
		"about-us.md":    true,
		"products.md":    true,
		"about-us":       false,
		"About-us.md":    false,
		"../secret.md":   false,
		".md":            false,
		"notes.md.md":    false,
		"about us.md":    false,
		"tone-of-voice.": false,
	} {
		if got := ValidNoteName(name); got != want {
			t.Errorf("ValidNoteName(%q) = %v, want %v", name, got, want)
		}
	}
}
