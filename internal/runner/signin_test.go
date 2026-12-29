package runner

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
)

// signInTool writes a stand-in for a runner's sign-in: a shell script that
// runs body, in a temporary folder, which it returns too.
func signInTool(t *testing.T, body string) (path, dir string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for a runner is a shell script")
	}
	dir = t.TempDir()
	path = filepath.Join(dir, "runner")
	script := "#!/bin/sh\ncd '" + dir + "'\nenv > env.txt\n" + body + "\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path, dir
}

// waitState waits until the state of s is as ok wants it, or fails.
func waitState(t *testing.T, s *SignIn, ok func(SignInState) bool) SignInState {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		st := s.State()
		if ok(st) {
			return st
		}
		if time.Now().After(deadline) {
			t.Fatalf("the sign-in stands at %+v", st)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// claudeSignIn is a stand-in for `claude auth login` with no terminal, as
// it prints: a page, then a prompt for the code that page shows.
const claudeSignIn = `printf 'Opening browser to sign in…\nIf the browser didn'"'"'t open, visit:\nhttps://claude.ai/oauth/authorize?z-abc\nPaste code here if prompted > '
while read -r code; do
  case "$code" in
    good#code) echo "Login successful."; exit 0 ;;
    *'#'*) echo "Couldn't log in: That code wasn't accepted. Sign in again to get a new code."; exit 1 ;;
    *) echo "That doesn't look like the full code. Copy all of it, including the # in the middle." ;;
  esac
done
exit 1`

func pasteRunner() models.RunnerInfo {
	info, _ := models.RunnerByID(models.RunnerClaude)
	return info
}

func TestSignInPaste(t *testing.T) {
	path, dir := signInTool(t, claudeSignIn)
	s, err := StartSignIn(context.Background(), pasteRunner(), path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	st := waitState(t, s, func(st SignInState) bool { return st.URL != "" })
	if st.URL != "https://claude.ai/oauth/authorize?z-abc" || st.Code != "" {
		t.Fatalf("page %q, code %q", st.URL, st.Code)
	}

	// Part of the code: it says so, and asks again.
	if err := s.Paste("abc"); err != nil {
		t.Fatal(err)
	}
	st = waitState(t, s, func(st SignInState) bool { return st.Answer != "" })
	if !strings.HasPrefix(st.Answer, "That doesn't look like the full code.") {
		t.Fatalf("answer %q", st.Answer)
	}
	if err := s.Paste("good#\ncode"); err == nil {
		t.Fatal("a code with a line break in it went through")
	}
	if err := s.Paste("  good#code "); err != nil {
		t.Fatal(err)
	}
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
	if st := s.State(); st.Answer != "Login successful." || !slices.Contains(st.Log, "Paste code here if prompted >") {
		t.Fatalf("answer %q, log %q", st.Answer, st.Log)
	}
	env, _ := os.ReadFile(filepath.Join(dir, "env.txt"))
	if !strings.Contains(string(env), "\nBROWSER=true\n") {
		t.Fatal("the runner may open a browser on this computer")
	}
	if err := s.Paste("good#code"); err == nil {
		t.Fatal("a code went to a sign-in that has ended")
	}
}

func TestSignInCodeRefused(t *testing.T) {
	path, _ := signInTool(t, claudeSignIn)
	s, err := StartSignIn(context.Background(), pasteRunner(), path, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitState(t, s, func(st SignInState) bool { return st.URL != "" })
	if err := s.Paste("bad#code"); err != nil {
		t.Fatal(err)
	}
	err = s.Err()
	if got := i18n.Text("en", err); got != "It says: Couldn't log in: That code wasn't accepted. Sign in again to get a new code." {
		t.Fatalf("error %q", got)
	}
}

func TestSignInDeviceCode(t *testing.T) {
	// As `codex login --device-auth` prints it, colors and all; it waits
	// until the person has entered the code on the page.
	path, dir := signInTool(t, `printf '\nWelcome to Codex [v\033[90m0.180.0\033[0m]\n\n1. Open this link in your browser and sign in to your account\n   \033[94mhttps://auth.openai.com/codex/device\033[0m\n\n2. Enter this one-time code \033[90m(expires in 15 minutes)\033[0m\n   \033[94mLJCQ-MMEEA\033[0m\n\n'
while [ ! -f entered ]; do sleep 0.05; done
echo "Successfully logged in"`)
	info, _ := models.RunnerByID(models.RunnerCodex)
	s, err := StartSignIn(context.Background(), info, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	st := waitState(t, s, func(st SignInState) bool { return st.Code != "" })
	if st.URL != "https://auth.openai.com/codex/device" || st.Code != "LJCQ-MMEEA" {
		t.Fatalf("page %q, code %q", st.URL, st.Code)
	}
	if err := s.Paste("LJCQ-MMEEA"); err == nil {
		t.Fatal("a code went to a runner that asks for none")
	}
	os.WriteFile(filepath.Join(dir, "entered"), nil, 0o644)
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
}

func TestSignInFails(t *testing.T) {
	// The code first, each line behind a step's mark, as opencode printed
	// it when it signed in to ChatGPT.
	path, _ := signInTool(t, `printf '┌  Connect an integration\n│\n●  Enter code: LJGV-4NHBU\n│\n●  https://auth.openai.com/codex/device\n│\n■  The code expired before it was entered\n│\n└  Failed\n'
exit 1`)
	info, _ := models.RunnerByID(models.RunnerCodex)
	s, err := StartSignIn(context.Background(), info, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	err = s.Err()
	if st := s.State(); st.URL != "https://auth.openai.com/codex/device" || st.Code != "LJGV-4NHBU" {
		t.Fatalf("page %q, code %q", st.URL, st.Code)
	}
	if got := i18n.Text("en", err); got != "It says: The code expired before it was entered" {
		t.Fatalf("error %q", got)
	}
}

func TestSignInStop(t *testing.T) {
	path, _ := signInTool(t, "echo https://auth.openai.com/codex/device; exec sleep 30")
	info, _ := models.RunnerByID(models.RunnerCodex)
	s, err := StartSignIn(context.Background(), info, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitState(t, s, func(st SignInState) bool { return st.URL != "" })
	began := time.Now()
	s.Stop()
	if time.Since(began) > 3*time.Second {
		t.Fatal("stopping took", time.Since(began))
	}
	if err := s.Err(); err != nil {
		t.Fatal("a sign-in stopped failed:", err)
	}

	if _, err := StartSignIn(context.Background(), info, "", nil); err == nil {
		t.Fatal("a sign-in started without the runner")
	}
}
