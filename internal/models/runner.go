package models

// The runners: the agent tools that Swarble runs agents with. Swarble has no
// agent loop of its own; a runner is a program that has one.
const (
	RunnerClaude   = "claude"   // Claude Code
	RunnerOpenCode = "opencode" // opencode
	RunnerCodex    = "codex"    // Codex, OpenAI's
)

// How a runner pays for its own provider's models, as an admin chooses it
// in Settings → AI (see PaysWith): with the company's API key, or with a
// plan of someone's, which the runner's own sign-in is to.
const (
	PayKey  = "key"
	PayPlan = "plan"
)

// PaysWith returns what a run thinks with: "key" (the company's API key),
// "sign-in" (the runner's own), or "" (nothing: it can't run). chose is
// how an admin chose the runner pays for the provider, PayKey or PayPlan;
// "" for either, which is the key if there is one, else the sign-in.
func PaysWith(chose string, hasKey, signedIn bool) string {
	switch {
	case chose == PayKey && hasKey, chose == "" && hasKey:
		return "key"
	case chose == PayPlan && signedIn, chose == "" && signedIn:
		return "sign-in"
	}
	return ""
}

// RunnerInfo is a runner, as people choose it for an agent, and how it is
// installed: by its own installer, a script that its shell runs, fetched
// as `curl -fsSL <InstallScript> | <InstallShell>`.
type RunnerInfo struct {
	ID            string        `json:"id"`             // RunnerClaude, RunnerOpenCode or RunnerCodex
	Name          string        `json:"name"`           // e.g. "Claude Code"
	Providers     []string      `json:"providers"`      // the AI providers whose models it runs, the first its default
	InstallScript string        `json:"install_script"` // the address of its installer
	InstallShell  string        `json:"install_shell"`  // the shell that runs it: bash or sh
	SignIn        *RunnerSignIn `json:"sign_in"`        // how it signs in to a plan from Settings → AI; nil if it can't
}

// RunnerSignIn is how a runner signs in by itself, to a plan, without a
// terminal: Settings → AI runs it with Args, and shows the page it prints
// to sign in on. There, a person signs in, and either enters the code the
// runner printed, while the runner waits; or, if Paste, copies the code
// that page shows back to the runner.
type RunnerSignIn struct {
	Args     []string `json:"args"`     // its arguments, e.g. ["auth", "login"]
	Plan     string   `json:"plan"`     // what it signs in with: "Claude" or "ChatGPT"
	Provider string   `json:"provider"` // the AI provider it signs in to
	Paste    bool     `json:"paste"`    // it asks for the code its sign-in page shows
}

// Runners are the runners Swarble knows.
var Runners = []RunnerInfo{
	{
		ID: RunnerClaude, Name: "Claude Code", Providers: []string{ProviderAnthropic},
		InstallScript: "https://claude.ai/install.sh", InstallShell: "bash",
		SignIn: &RunnerSignIn{Args: []string{"auth", "login"}, Plan: "Claude", Provider: ProviderAnthropic, Paste: true},
	},
	{
		// Claude's models run on Claude Code, and OpenAI's on Codex: opencode
		// runs the others', with the company's keys (see Settings → AI).
		ID: RunnerOpenCode, Name: "opencode", Providers: []string{ProviderGoogle, ProviderOllama},
		InstallScript: "https://opencode.ai/v2/install", InstallShell: "bash",
	},
	{
		ID: RunnerCodex, Name: "Codex", Providers: []string{ProviderOpenAI, ProviderOllama},
		InstallScript: "https://chatgpt.com/codex/install.sh", InstallShell: "sh",
		SignIn: &RunnerSignIn{Args: []string{"login", "--device-auth"}, Plan: "ChatGPT", Provider: ProviderOpenAI},
	},
}

// RunnerByID returns runner id, and reports whether there is one.
func RunnerByID(id string) (RunnerInfo, bool) {
	for _, r := range Runners {
		if r.ID == id {
			return r, true
		}
	}
	return RunnerInfo{}, false
}
