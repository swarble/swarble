package models

import "slices"

// Tool is something an agent may be allowed to do. The names are Swarble's
// own, the same for every runner: each runner turns them into its own tools
// (Claude Code's Read, Glob and Grep are "read").
type Tool struct {
	Name        string `json:"name"`        // e.g. "read"
	Description string `json:"description"` // what it lets an agent do
}

// Tools are what an agent can be allowed to do, within what agents may do on
// this computer (see Access). It does what it may without asking anyone,
// since nobody is there to answer while it works.
var Tools = []Tool{
	{"read", "Read files"},
	{"write", "Write files"},
	{"run", "Run commands"},
	{"web", "Search and read the web"},
	{"browser", "Use a web browser"},
}

// DefaultTools are the tools of an agent whose AGENT.md names none: all but
// the web.
var DefaultTools = []string{"read", "write", "run"}

// IsTool reports whether name is one of Tools.
func IsTool(name string) bool {
	return slices.ContainsFunc(Tools, func(t Tool) bool { return t.Name == name })
}

// claudeToolNames are the names of Claude Code's tools, which agents made by
// the first Swarble have in their AGENT.md, and what each is in Swarble.
var claudeToolNames = map[string]string{
	"Read": "read", "Glob": "read", "Grep": "read",
	"Write": "write", "Edit": "write",
	"Bash":      "run",
	"WebSearch": "web", "WebFetch": "web",
}

// NormalizeTools turns the tools in an AGENT.md into Swarble's names, once
// each, in the order of Tools. It keeps a name it doesn't know, at the end, so
// that Validate can say what is wrong.
func NormalizeTools(names []string) []string {
	have := map[string]bool{}
	var unknown []string
	for _, n := range names {
		if t, ok := claudeToolNames[n]; ok {
			n = t
		}
		if IsTool(n) {
			have[n] = true
		} else if !slices.Contains(unknown, n) {
			unknown = append(unknown, n)
		}
	}
	tools := []string{}
	for _, t := range Tools {
		if have[t.Name] {
			tools = append(tools, t.Name)
		}
	}
	return append(tools, unknown...)
}
