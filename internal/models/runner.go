package models

// The runners: the agent tools that Swarble runs agents with. Swarble has no
// agent loop of its own; a runner is a program that has one.
const (
	RunnerClaude   = "claude"   // Claude Code
	RunnerOpenCode = "opencode" // opencode
)

// RunnerInfo is a runner, as people choose it for an agent.
type RunnerInfo struct {
	ID        string   `json:"id"`        // RunnerClaude or RunnerOpenCode
	Name      string   `json:"name"`      // e.g. "Claude Code"
	Providers []string `json:"providers"` // the AI providers whose models it runs, the first its default
}

// Runners are the runners Swarble knows.
var Runners = []RunnerInfo{
	{RunnerClaude, "Claude Code", []string{ProviderAnthropic}},
	{RunnerOpenCode, "opencode", []string{ProviderOpenAI, ProviderGoogle, ProviderOllama, ProviderAnthropic}},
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
