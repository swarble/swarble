package runner

import (
	"cmp"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/swarble/swarble/internal/i18n"
)

// An agent uses a browser through Playwright's MCP server, which npx (from
// Node.js) starts for each run, and which drives Google Chrome: a profile of
// its own for each agent, in its workspace's StateFolder, so that what it
// signs in to stays signed in, and its screenshots in BrowserFolder.

// findNpx returns the path of npx: on PATH, or where Node.js's installers
// put it. "" if there is none.
func findNpx() string {
	if path, err := exec.LookPath("npx"); err == nil {
		return path
	}
	for _, path := range []string{"/opt/homebrew/bin/npx", "/usr/local/bin/npx", "/usr/bin/npx"} {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

// hasChrome reports whether Google Chrome is installed, where Playwright
// looks for it.
func hasChrome() bool {
	var paths []string
	switch runtime.GOOS {
	case "darwin":
		home, _ := os.UserHomeDir()
		paths = []string{"/Applications/Google Chrome.app", filepath.Join(home, "Applications", "Google Chrome.app")}
	default:
		paths = []string{"/opt/google/chrome/chrome"}
		for _, name := range []string{"google-chrome", "google-chrome-stable"} {
			if p, err := exec.LookPath(name); err == nil {
				paths = append(paths, p)
			}
		}
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

// BrowserProblem says why agents can't use a browser on this computer, in
// language lang (a code of models.Languages); "" if they can.
func BrowserProblem(lang string) string {
	switch {
	case findNpx() == "":
		return i18n.Sprintf(lang, "Node.js isn't installed on this computer (npx wasn't found): install it from nodejs.org, then restart Swarble.")
	case !hasChrome():
		return i18n.Sprintf(lang, "Google Chrome isn't installed on this computer: the browser is Chrome.")
	}
	return ""
}

// browserCommand returns the command of the browser's MCP server for a run
// of job, and the environment it needs, or nil if this computer has no
// browser. Its sign-ins stay in the workspace; its screenshots go in the
// company's files, for people to see. window shows its window on this
// computer's screen.
func browserCommand(job Job, window bool) ([]string, []string) {
	npx := findNpx()
	if npx == "" || !hasChrome() {
		return nil, nil
	}
	profile, err := job.state("browser")
	if err != nil {
		return nil, nil
	}
	cmd := []string{npx, "-y", "@playwright/mcp@latest",
		"--user-data-dir", profile,
		"--output-dir", filepath.Join(cmp.Or(job.Files, job.Dir), BrowserFolder)}
	if !window {
		cmd = append(cmd, "--headless")
	}
	// npx runs node by its name: the folder it is in goes on the PATH.
	env := []string{"PATH=" + filepath.Dir(npx) + string(os.PathListSeparator) + os.Getenv("PATH")}
	return cmd, env
}
