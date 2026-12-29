package runner

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

// TestSyncRepoGuard: what an agent puts in its copy's .git doesn't run when
// Swarble brings the copy up to date: hooks never, and settings that run a
// program leave the copy as it is.
func TestSyncRepoGuard(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	run := func(in string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = in
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@b", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@b")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	origin := filepath.Join(dir, "origin")
	os.Mkdir(origin, 0o755)
	run(origin, "init", "--quiet", "-b", "main")
	commit := func(name string) {
		os.WriteFile(filepath.Join(origin, name), []byte(name), 0o644)
		run(origin, "add", name)
		run(origin, "commit", "--quiet", "-m", name)
	}
	commit("one")
	code := filepath.Join(dir, "code")
	os.Mkdir(code, 0o755)
	ctx := context.Background()
	r := Repo{Repository: models.Repository{Name: "web", URL: origin}}
	if note := syncRepo(ctx, nil, code, r, nil, func(string) {}); !strings.HasPrefix(note, "cloned now") {
		t.Fatalf("clone: %s", note)
	}
	copy := filepath.Join(code, "web")

	// A hook the agent wrote doesn't run as the copy is brought up to date.
	ran := filepath.Join(dir, "ran")
	os.WriteFile(filepath.Join(copy, ".git", "hooks", "post-merge"), []byte("#!/bin/sh\ntouch "+ran+"\n"), 0o755)
	commit("two")
	if note := syncRepo(ctx, nil, code, r, nil, func(string) {}); !strings.Contains(note, "up to date") {
		t.Fatalf("sync: %s", note)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Fatal("the agent's hook ran")
	}

	// A filter in its config: the copy is left as it is.
	run(copy, "config", "filter.x.smudge", "touch "+ran)
	commit("three")
	if note := syncRepo(ctx, nil, code, r, nil, func(string) {}); !strings.Contains(note, "filter.x.smudge") || !strings.Contains(note, "left as it was") {
		t.Fatalf("with a filter: %s", note)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Fatal("the agent's filter ran")
	}
	if _, err := os.Stat(filepath.Join(copy, "three")); err == nil {
		t.Error("the copy with a filter was brought up to date")
	}
}

// TestOwnFolder: a link an agent puts where Swarble keeps a folder of its
// own goes, and what it pointed at stays as it was.
func TestOwnFolder(t *testing.T) {
	work, victim := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(victim, "mcp.json"), []byte("theirs"), 0o644)
	os.Symlink(victim, filepath.Join(work, ".swarble"))
	job := Job{Dir: work}
	path, err := job.state("mcp.json")
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(path, []byte("this run's"), 0o644)
	if b, _ := os.ReadFile(filepath.Join(victim, "mcp.json")); string(b) != "theirs" {
		t.Errorf("the other folder changed: %q", b)
	}
	if fi, err := os.Lstat(filepath.Join(work, ".swarble")); err != nil || !fi.IsDir() {
		t.Errorf(".swarble isn't a folder of its own: %v", err)
	}
}
