package runner

import (
	"cmp"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/store"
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

// giveBrowserSecrets lets the browser of the job's run type secrets: its
// MCP server reads them from a file, types the value of one where the agent
// writes its name, and takes the values out of what it tells the agent. The
// file is in the workspace's StateFolder while the run goes (see
// forgetBrowserSecrets). Without a browser or secrets, it does nothing.
func (j *Job) giveBrowserSecrets(secrets []store.SecretValue) error {
	if len(j.Browser) == 0 {
		return nil
	}
	path, err := j.state("browser-secrets.env")
	if err != nil {
		return err
	}
	// One a run left as Swarble was killed, or whatever the agent put there.
	if err := os.RemoveAll(path); err != nil {
		return err
	}
	var file strings.Builder
	for _, sec := range secrets {
		if sec.Missing {
			continue
		}
		value, ok := dotenvValue(sec.Value)
		if !ok {
			slog.Warn("a secret can't be typed in the browser: it has every kind of quote", "secret", sec.Name)
			continue
		}
		file.WriteString(sec.Name + "=" + value + "\n")
	}
	if file.Len() == 0 {
		return nil
	}
	// Only a new file: never through a link to another. Its group, the
	// workspace's, is that of the user that runs agents, whose browser reads it.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return err
	}
	_, err = f.WriteString(file.String())
	if err = errors.Join(err, f.Close()); err != nil {
		os.Remove(path)
		return err
	}
	j.BrowserSecrets = path
	j.Browser = append(j.Browser, "--secrets", path)
	return nil
}

// forgetBrowserSecrets deletes the file giveBrowserSecrets made, if any.
func (j *Job) forgetBrowserSecrets() {
	if j.BrowserSecrets == "" {
		return
	}
	if err := os.Remove(j.BrowserSecrets); err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Error("delete the browser's secrets", "err", err)
	}
}

// dotenvValue writes value as a .env file holds it, as the npm package
// dotenv reads it: in quotes it doesn't have, since there is no escaping
// one. Double quotes come last, as \n and \r in them are line ends. It
// reports false for a value no quotes can hold.
func dotenvValue(value string) (string, bool) {
	for _, quote := range []string{"'", "`", `"`} {
		if strings.Contains(value, quote) || quote == `"` && (strings.Contains(value, `\n`) || strings.Contains(value, `\r`)) {
			continue
		}
		return quote + value + quote, true
	}
	return "", false
}
