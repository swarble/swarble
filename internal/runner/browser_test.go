package runner

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

// The browser of a run reads its agent's secrets from a file the agent
// can't, which goes once the run ends.
func TestBrowserSecrets(t *testing.T) {
	dir := t.TempDir()
	secret := func(name, value string) store.SecretValue {
		return store.SecretValue{Secret: models.Secret{Name: name, Missing: value == ""}, Value: value}
	}
	secrets := []store.SecretValue{secret("K12USERNAME", "ada@school.org"), secret("K12PASSWORD", "it's #1"), secret("LOST", "")}

	// Whatever the agent left in its place isn't written through.
	other := filepath.Join(dir, "other")
	os.WriteFile(other, []byte("untouched"), 0o600)
	os.Mkdir(filepath.Join(dir, StateFolder), 0o770)
	path := filepath.Join(dir, StateFolder, "browser-secrets.env")
	if err := os.Symlink(other, path); err != nil {
		t.Fatal(err)
	}

	job := Job{Dir: dir, Data: "/data", Browser: []string{"npx", "@playwright/mcp"}}
	if err := job.giveBrowserSecrets(secrets); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, dir, "other"); got != "untouched" {
		t.Errorf("wrote through a link: %q", got)
	}
	if got, want := readFile(t, dir, filepath.Join(StateFolder, "browser-secrets.env")), "K12USERNAME='ada@school.org'\nK12PASSWORD=`it's #1`\n"; got != want {
		t.Errorf("the file says %q, want %q", got, want)
	}
	if !slices.Equal(job.Browser[2:], []string{"--secrets", path}) {
		t.Errorf("the browser's command: %q", job.Browser)
	}
	if denied := claudeDenied(job); !slices.Contains(denied, "Read(/"+path+")") {
		t.Errorf("the agent may read it: %q", denied)
	}
	job.forgetBrowserSecrets()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the file is still there: %v", err)
	}

	// No browser, or no secrets: no file.
	for _, job := range []Job{{Dir: dir}, {Dir: dir, Browser: []string{"npx"}}} {
		given := secrets
		if len(job.Browser) > 0 {
			given = nil
		}
		if err := job.giveBrowserSecrets(given); err != nil || job.BrowserSecrets != "" || slices.Contains(job.Browser, "--secrets") {
			t.Errorf("%+v, %v", job, err)
		}
	}
}

func TestSecretsInPrompt(t *testing.T) {
	b := briefing{secrets: []models.Secret{{Name: "K12PASSWORD"}}}
	if p := systemPrompt(models.Agent{Name: "Writer", Tools: []string{"browser"}}, b); !strings.Contains(p, "In your browser, type the name alone") {
		t.Errorf("with a browser:\n%s", p)
	}
	if p := systemPrompt(models.Agent{Name: "Writer"}, b); strings.Contains(p, "In your browser") || !strings.Contains(p, "- K12PASSWORD") {
		t.Errorf("without one:\n%s", p)
	}
}

func TestDotenvValue(t *testing.T) {
	for value, want := range map[string]string{
		"plain":      "'plain'",
		"it's":       "`it's`",
		"'`":         "\"'`\"",
		"two\nlines": "'two\nlines'",
		"'`\"":       "",
		"'`\\n":      "",
	} {
		if got, ok := dotenvValue(value); got != want || ok != (want != "") {
			t.Errorf("dotenvValue(%q) = %q, %v, want %q", value, got, ok, want)
		}
	}
}
