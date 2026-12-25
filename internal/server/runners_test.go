package server

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/runner"
)

// installer stands in for runner id's installer, with a script at a file
// address, which curl fetches as it would the real one, until the test
// ends.
func installer(t *testing.T, id, script string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), id+"-install.sh")
	if err := os.WriteFile(path, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(models.Runners, func(r models.RunnerInfo) bool { return r.ID == id })
	old := models.Runners[i]
	models.Runners[i].InstallScript, models.Runners[i].InstallShell = "file://"+path, "sh"
	t.Cleanup(func() { models.Runners[i] = old })
}

// waitForInstall waits until the install of a runner ends, and returns it.
func waitForInstall(t *testing.T, o *office) runnerInstall {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		var got *runnerInstall
		o.do(o.admin, "GET", "/api/runners/install", "", &got)
		if got != nil && !got.Running {
			return *got
		}
		if time.Now().After(deadline) {
			t.Fatalf("the install didn't end: %+v", got)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestInstallRunner(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the installers are shell scripts")
	}
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl isn't installed")
	}
	o := newOffice(t, testUI)
	codex := filepath.Join(t.TempDir(), "codex")
	claude := filepath.Join(t.TempDir(), "claude")
	o.h = New(o.st, runner.NewQueue(o.st, []runner.Runner{runner.NewCodex(codex), runner.NewClaude(claude)}, nil), testUI, Host{})
	installer(t, models.RunnerCodex, "echo '\x1b[1m==> Downloading Codex\x1b[0m'\nprintf '#!/bin/sh\\necho codex-cli 0.180.0\\n' > '"+codex+"'\nchmod +x '"+codex+"'\necho 'Codex installed.'\n")
	installer(t, models.RunnerClaude, "echo 'No network.' >&2\nexit 1\n")

	var none *runnerInstall
	if w := o.do(o.admin, "GET", "/api/runners/install", "", &none); w.Code != http.StatusOK || none != nil {
		t.Fatalf("before any install: %d %+v", w.Code, none)
	}
	if w := o.do(o.member, "POST", "/api/runners/codex/install", "", nil); w.Code != http.StatusForbidden {
		t.Fatalf("an editor installs a runner: status %d", w.Code)
	}
	if w := o.do(o.admin, "POST", "/api/runners/aider/install", "", nil); w.Code != http.StatusNotFound {
		t.Fatalf("a runner Swarble doesn't know: status %d", w.Code)
	}

	var started runnerInstall
	if w := o.do(o.admin, "POST", "/api/runners/codex/install", "", &started); w.Code != http.StatusAccepted || started.Runner != "codex" || started.By != "Alex Morgan" {
		t.Fatalf("install: status %d %+v", w.Code, started)
	}
	done := waitForInstall(t, o)
	if done.Error != "" || !slices.Contains(done.Log, "==> Downloading Codex") || !slices.Contains(done.Log, "Codex installed.") || done.EndedAt == 0 {
		t.Fatalf("install %+v", done)
	}
	// Swarble finds it, with no restart.
	var info struct {
		Runners []runnerJSON `json:"runners"`
	}
	o.do(o.admin, "GET", "/api/info", "", &info)
	if i := slices.IndexFunc(info.Runners, func(r runnerJSON) bool { return r.RunnerInfo.ID == "codex" }); info.Runners[i].Path != codex || info.Runners[i].Version != "0.180.0" {
		t.Fatalf("codex after its install: %+v", info.Runners[i])
	}
	if w := o.do(o.admin, "POST", "/api/runners/codex/install", "", nil); w.Code != http.StatusConflict {
		t.Fatalf("installing it again: status %d", w.Code)
	}

	// An installer that fails says why.
	o.do(o.admin, "POST", "/api/runners/claude/install", "", nil)
	if failed := waitForInstall(t, o); !strings.Contains(failed.Error, "Claude Code didn't install") || !slices.Contains(failed.Log, "No network.") {
		t.Fatalf("a failed install %+v", failed)
	}
}

// waitForSignIn waits until the sign-in of a runner is as ok wants it, and
// returns it.
func waitForSignIn(t *testing.T, o *office, ok func(*runnerSignIn) bool) *runnerSignIn {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var got *runnerSignIn
		o.do(o.admin, "GET", "/api/runners/sign-in", "", &got)
		if ok(got) {
			return got
		}
		if time.Now().After(deadline) {
			t.Fatalf("the sign-in stands at %+v", got)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestSignInRunner(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the runners are shell scripts")
	}
	o := newOffice(t, testUI)
	dir := t.TempDir()
	// Stand-ins for Claude Code and Codex: their checks, and their
	// sign-ins, as they print them with no terminal.
	claude, codex := filepath.Join(dir, "claude"), filepath.Join(dir, "codex")
	os.WriteFile(claude, []byte(`#!/bin/sh
case "$1 $2" in
"--version ") echo "2.1.358 (Claude Code)" ;;
"auth status")
  if [ -f '`+dir+`/signed-in' ]; then echo '{"loggedIn":true,"authMethod":"claude.ai","apiProvider":"firstParty","email":"ada@example.com","subscriptionType":"max"}'
  else echo '{"loggedIn":false}'; exit 1; fi ;;
"auth login")
  printf 'If the browser didn'"'"'t open, visit:\nhttps://claude.ai/oauth/authorize?z-abc\nPaste code here if prompted > '
  read -r code
  if [ "$code" = "good#code" ]; then touch '`+dir+`/signed-in'; echo "Login successful."
  else echo "Couldn't log in: That code wasn't accepted."; exit 1; fi ;;
esac
`), 0o755)
	os.WriteFile(codex, []byte(`#!/bin/sh
case "$1 $2" in
"--version ") echo "codex-cli 0.180.0" ;;
"login status") echo "Not logged in" >&2; exit 1 ;;
"login --device-auth") printf '1. Open this link\n   https://auth.openai.com/codex/device\n2. Enter this one-time code\n   LJCQ-MMEEA\n' ;;
esac
`), 0o755)
	o.h = New(o.st, runner.NewQueue(o.st, []runner.Runner{runner.NewClaude(claude), runner.NewCodex(codex), runner.NewOpenCode(filepath.Join(dir, "opencode"))}, nil), testUI, Host{})

	var none *runnerSignIn
	if w := o.do(o.admin, "GET", "/api/runners/sign-in", "", &none); w.Code != http.StatusOK || none != nil {
		t.Fatalf("before any sign-in: %d %+v", w.Code, none)
	}
	if w := o.do(o.member, "POST", "/api/runners/claude/sign-in", "", nil); w.Code != http.StatusForbidden {
		t.Fatalf("an editor signs a runner in: status %d", w.Code)
	}
	if w := o.do(o.admin, "POST", "/api/runners/aider/sign-in", "", nil); w.Code != http.StatusNotFound {
		t.Fatalf("a runner Swarble doesn't know: status %d", w.Code)
	}
	if w := o.do(o.admin, "POST", "/api/runners/opencode/sign-in", "", nil); w.Code != http.StatusConflict {
		t.Fatalf("a runner that isn't installed: status %d", w.Code)
	}

	// Started, then canceled: nothing of it is left.
	var started runnerSignIn
	if w := o.do(o.admin, "POST", "/api/runners/claude/sign-in", "", &started); w.Code != http.StatusAccepted || started.Runner != "claude" || !started.Paste || started.Plan != "Claude" || started.By != "Alex Morgan" {
		t.Fatalf("sign-in: status %d %+v", w.Code, started)
	}
	if w := o.do(o.admin, "POST", "/api/runners/codex/sign-in", "", nil); w.Code != http.StatusConflict {
		t.Fatalf("a second sign-in at once: status %d", w.Code)
	}
	waitForSignIn(t, o, func(s *runnerSignIn) bool { return s.URL == "https://claude.ai/oauth/authorize?z-abc" })
	if w := o.do(o.admin, "POST", "/api/runners/codex/sign-in/code", `{"code":"good#code"}`, nil); w.Code != http.StatusConflict {
		t.Fatalf("a code for a runner not signing in: status %d", w.Code)
	}
	if w := o.do(o.admin, "DELETE", "/api/runners/claude/sign-in", "", nil); w.Code != http.StatusNoContent {
		t.Fatalf("cancel: status %d", w.Code)
	}
	o.do(o.admin, "GET", "/api/runners/sign-in", "", &none)
	if none != nil {
		t.Fatalf("after cancel: %+v", none)
	}

	// A code the sign-in page showed: it is signed in.
	o.do(o.admin, "POST", "/api/runners/claude/sign-in", "", nil)
	waitForSignIn(t, o, func(s *runnerSignIn) bool { return s.URL != "" })
	if w := o.do(o.admin, "POST", "/api/runners/claude/sign-in/code", `{"code":" "}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("no code: status %d", w.Code)
	}
	if w := o.do(o.admin, "POST", "/api/runners/claude/sign-in/code", `{"code":"good#code"}`, nil); w.Code != http.StatusOK {
		t.Fatalf("code: status %d", w.Code)
	}
	done := waitForSignIn(t, o, func(s *runnerSignIn) bool { return !s.Running })
	if done.Error != "" || done.EndedAt == 0 {
		t.Fatalf("signed in: %+v", done)
	}
	var info struct {
		Runners []runnerJSON `json:"runners"`
	}
	o.do(o.admin, "GET", "/api/info", "", &info)
	if i := slices.IndexFunc(info.Runners, func(r runnerJSON) bool { return r.RunnerInfo.ID == "claude" }); info.Runners[i].Account != "Claude Max · ada@example.com" {
		t.Fatalf("claude after its sign-in: %+v", info.Runners[i])
	}

	// A code it refuses: it says why.
	o.do(o.admin, "POST", "/api/runners/claude/sign-in", "", nil)
	waitForSignIn(t, o, func(s *runnerSignIn) bool { return s.URL != "" })
	o.do(o.admin, "POST", "/api/runners/claude/sign-in/code", `{"code":"old#code"}`, nil)
	failed := waitForSignIn(t, o, func(s *runnerSignIn) bool { return !s.Running })
	if failed.Error != "Claude Code didn't sign in. It says: Couldn't log in: That code wasn't accepted." {
		t.Fatalf("refused: %+v", failed)
	}

	// A sign-in that ends without signing in says so.
	o.do(o.admin, "POST", "/api/runners/codex/sign-in", "", nil)
	ended := waitForSignIn(t, o, func(s *runnerSignIn) bool { return !s.Running })
	if ended.Code != "LJCQ-MMEEA" || ended.URL != "https://auth.openai.com/codex/device" || ended.Paste || ended.Error != "Its sign-in ended, but Codex isn't signed in to OpenAI." {
		t.Fatalf("codex: %+v", ended)
	}
}

func TestSignOutRunner(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the runners are shell scripts")
	}
	o := newOffice(t, testUI)
	dir := t.TempDir()
	// Stand-ins: Claude Code signed in, which signs out; Codex, whose
	// sign-out ends without signing it out; and opencode 2, with two
	// credentials, one of which it can't remove.
	claude, codex, opencode := filepath.Join(dir, "claude"), filepath.Join(dir, "codex"), filepath.Join(dir, "opencode")
	os.WriteFile(filepath.Join(dir, "signed-in"), nil, 0o644)
	os.WriteFile(claude, []byte(`#!/bin/sh
case "$1 $2" in
"--version ") echo "2.1.358 (Claude Code)" ;;
"auth status")
  if [ -f '`+dir+`/signed-in' ]; then echo '{"loggedIn":true,"authMethod":"claude.ai","apiProvider":"firstParty","email":"ada@example.com","subscriptionType":"max"}'
  else echo '{"loggedIn":false}'; exit 1; fi ;;
"auth login") printf 'https://claude.ai/oauth/authorize?z-abc\nPaste code here if prompted > '; read -r code ;;
"auth logout") rm '`+dir+`/signed-in' && echo "Successfully logged out from your Anthropic account." ;;
esac
`), 0o755)
	os.WriteFile(codex, []byte(`#!/bin/sh
case "$1 $2" in
"--version ") echo "codex-cli 0.180.0" ;;
"login status") echo "Logged in using ChatGPT" >&2 ;;
"logout ") echo "Logged out" ;;
esac
`), 0o755)
	o.h = New(o.st, runner.NewQueue(o.st, []runner.Runner{runner.NewClaude(claude), runner.NewCodex(codex), runner.NewOpenCode(opencode)}, nil), testUI, Host{})

	if w := o.do(o.member, "POST", "/api/runners/claude/sign-out", "", nil); w.Code != http.StatusForbidden {
		t.Fatalf("an editor signs a runner out: status %d", w.Code)
	}
	if w := o.do(o.admin, "POST", "/api/runners/aider/sign-out", "", nil); w.Code != http.StatusNotFound {
		t.Fatalf("a runner Swarble doesn't know: status %d", w.Code)
	}
	if w := o.do(o.admin, "POST", "/api/runners/opencode/sign-out", "", nil); w.Code != http.StatusConflict {
		t.Fatalf("a runner that isn't installed: status %d", w.Code)
	}

	// Not while it signs in.
	o.do(o.admin, "POST", "/api/runners/claude/sign-in", "", nil)
	if w := o.do(o.admin, "POST", "/api/runners/claude/sign-out", "", nil); w.Code != http.StatusConflict {
		t.Fatalf("sign-out during a sign-in: status %d", w.Code)
	}
	o.do(o.admin, "DELETE", "/api/runners/claude/sign-in", "", nil)

	account := func(id string) runnerJSON {
		var info struct {
			Runners []runnerJSON `json:"runners"`
		}
		o.do(o.admin, "GET", "/api/info?fresh=1", "", &info)
		return info.Runners[slices.IndexFunc(info.Runners, func(r runnerJSON) bool { return r.RunnerInfo.ID == id })]
	}
	if r := account("claude"); r.Account != "Claude Max · ada@example.com" {
		t.Fatalf("claude before: %+v", r)
	}
	if w := o.do(o.admin, "POST", "/api/runners/claude/sign-out", "", nil); w.Code != http.StatusNoContent {
		t.Fatalf("sign-out: status %d %s", w.Code, w.Body)
	}
	if r := account("claude"); r.Account != "" || len(r.SignedIn) != 0 {
		t.Fatalf("claude after its sign-out: %+v", r)
	}

	// A sign-out that leaves it signed in says so.
	var failed struct{ Error string }
	if w := o.do(o.admin, "POST", "/api/runners/codex/sign-out", "", &failed); w.Code != http.StatusInternalServerError || failed.Error != "Its sign-out ended, but Codex is still signed in to OpenAI." {
		t.Fatalf("codex: status %d %+v", w.Code, failed)
	}

	// opencode: each credential, by its ID; one it can't remove says why.
	os.WriteFile(filepath.Join(dir, "openai"), nil, 0o644)
	os.WriteFile(opencode, []byte(`#!/bin/sh
case "$1 $2 $3" in
"--version  ") echo "2.6.7" ;;
"auth list --format")
  printf '['
  [ -f '`+dir+`/openai' ] && printf '{"id":"openai","name":"OpenAI","connections":[{"type":"credential","id":"cred_1"}]},'
  printf '{"id":"anthropic","name":"Anthropic","connections":[{"type":"credential","id":"cred_2"}]}]\n' ;;
"auth logout openai") [ "$4" = cred_1 ] && rm '`+dir+`/openai' && echo "◇  Removed account from OpenAI" ;;
"auth logout anthropic") printf '┌  Log out of an account\n│\n■  No stored credentials for Anthropic\n│\n└  Failed\n'; exit 1 ;;
esac
`), 0o755)
	if r := account("opencode"); r.Account != "OpenAI, Anthropic" {
		t.Fatalf("opencode before: %+v", r)
	}
	if w := o.do(o.admin, "POST", "/api/runners/opencode/sign-out", "", &failed); w.Code != http.StatusInternalServerError || failed.Error != "opencode didn't sign out. It says: No stored credentials for Anthropic" {
		t.Fatalf("opencode: status %d %+v", w.Code, failed)
	}
	if r := account("opencode"); r.Account != "Anthropic" {
		t.Fatalf("opencode after: %+v", r)
	}
}
