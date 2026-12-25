package models

import (
	"regexp"
	"slices"
	"strings"

	"github.com/swarble/swarble/internal/i18n"
)

// Where agents may read and write files (Access.Files).
const (
	FilesInWorkspace = "workspace" // in their own workspace and the company's files only
	FilesAnywhere    = "anywhere"  // anywhere this computer's user that runs them can, by full path
)

// Access is what agents may do on this computer, as an admin allows it:
// the most an agent's tools give it. Each agent picks its tools (see Tools)
// among those allowed here, and gets only those.
//
// Reading and writing files in its own workspace and in the company's
// files is always allowed: an agent works there. Swarble's own data (the
// database, secret.key, the HTTPS certificates, the other agents' folders
// and workspaces) stays out of every agent's reach, and no agent changes an
// agent's folder or the company memory. The runners keep to that: Claude
// Code's sandbox even for commands; opencode, which has no sandbox, only in
// its own tools, so its commands keep out of it only as another user of the
// computer (see runner.Account).
type Access struct {
	Files string `json:"files"` // FilesInWorkspace or FilesAnywhere

	Commands bool     `json:"commands"` // agents may run commands ("run")
	Sandbox  bool     `json:"sandbox"`  // in the runner's sandbox, which keeps their changes in the workspace and the company's files
	Only     []string `json:"only"`     // the only programs they may run, e.g. git and npm; none for any

	Web   bool     `json:"web"`   // agents may search the web and read pages ("web")
	Sites []string `json:"sites"` // the only sites they may read, e.g. github.com; none for any

	Browser       bool `json:"browser"`        // agents may use a web browser ("browser"), which needs Node.js and Chrome
	BrowserWindow bool `json:"browser_window"` // its window shows on this computer's screen; else it has none
}

// DefaultAccess is what agents may do on a new Swarble: files in their
// workspace, commands in a sandbox, and the web.
var DefaultAccess = Access{Files: FilesInWorkspace, Commands: true, Sandbox: true, Web: true}

// Allows reports whether agents may use tool here (see Tools).
func (a Access) Allows(tool string) bool {
	switch tool {
	case "run":
		return a.Commands
	case "web":
		return a.Web
	case "browser":
		return a.Browser
	}
	return IsTool(tool)
}

// ToolsOf returns the tools of tools that agents may use here.
func (a Access) ToolsOf(tools []string) []string {
	return slices.DeleteFunc(slices.Clone(tools), func(t string) bool { return !a.Allows(t) })
}

// programName is what a program agents may run looks like: git, npm, gh,
// python3.
var programName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]*$`)

// siteName is what a site agents may read looks like: github.com, or
// *.example.com for every site under it.
var siteName = regexp.MustCompile(`^(\*\.)?[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

// Clean returns the access in the form Swarble keeps it, and what is wrong
// with it, if anything, written for the admin who set it.
func (a Access) Clean() (Access, error) {
	if a.Files != FilesAnywhere {
		a.Files = FilesInWorkspace
	}
	a.Only = cleanList(a.Only, strings.TrimSpace)
	a.Sites = cleanList(a.Sites, func(s string) string {
		s = strings.ToLower(strings.TrimSpace(s))
		s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
		s, _, _ = strings.Cut(s, "/")
		return s
	})
	switch {
	case len(a.Only) > 50 || len(a.Sites) > 100:
		return a, i18n.Errorf("That is too many programs or sites.")
	case slices.ContainsFunc(a.Only, func(p string) bool { return !programName.MatchString(p) }):
		return a, i18n.Errorf("Write each program as its name alone, like git or npm.")
	case slices.ContainsFunc(a.Sites, func(s string) bool { return !siteName.MatchString(s) }):
		return a, i18n.Errorf("Write each site as its name alone, like github.com, or *.example.com for every site under it.")
	}
	return a, nil
}

// cleanList cleans each item of list with clean, and drops the empty ones
// and the repeated ones.
func cleanList(list []string, clean func(string) string) []string {
	out := []string{}
	for _, item := range list {
		if item = clean(item); item != "" && !slices.Contains(out, item) {
			out = append(out, item)
		}
	}
	return out
}
