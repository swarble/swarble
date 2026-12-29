package runner

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
)

// An agent works on a code repository in a copy of its own: a git clone in
// its workspace (models.CodeFolder/<name>), made the first time it runs
// with it. Before each run, Swarble fetches, and brings the copy up to date
// while it is on the repository's branch with nothing of the agent's in
// it; a copy with the agent's work (changes, commits not pushed, a branch
// of its own) is left as it is, and the agent is told so. git runs as the
// user that runs agents, so that the copy is the agent's to change.

// Repo is a repository a run works on, with its token, if any.
type Repo struct {
	models.Repository
	Token string // for a private repository over HTTPS; "" for none
}

// repoState is an agent's copy of a repository, as it is told.
type repoState struct {
	Name, URL string
	Note      string // how the copy is, e.g. "up to date with origin/main"
}

// gitTimeout bounds what git does for one repository before a run.
const gitTimeout = 5 * time.Minute

// tokenEnv returns the environment that has git send each repository's
// token, in place of a password: git's settings in GIT_CONFIG_* variables,
// out of any command line. Runs get it too, so that agents push.
func tokenEnv(repos []Repo) []string {
	var env []string
	n := 0
	for _, r := range repos {
		if r.Token == "" || !strings.HasPrefix(r.URL, "https://") {
			continue
		}
		auth := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + r.Token))
		env = append(env,
			fmt.Sprintf("GIT_CONFIG_KEY_%d=http.%s.extraHeader", n, r.URL),
			fmt.Sprintf("GIT_CONFIG_VALUE_%d=Authorization: Basic %s", n, auth))
		n++
	}
	if n == 0 {
		return nil
	}
	return append(env, "GIT_CONFIG_COUNT="+strconv.Itoa(n))
}

// gitEnv is what git runs with, besides a run's environment: it never asks
// for a password or a host key, since nobody is there to answer.
var gitEnv = []string{"GIT_TERMINAL_PROMPT=0", "GIT_SSH_COMMAND=ssh -o BatchMode=yes"}

// gitGuard goes before every git command Swarble runs. A copy of a
// repository is the agents': they may write in its .git, and Swarble's own
// git, which runs outside their sandbox, must not run what they put there.
// So no hooks, no file system monitor, and no ext:: remotes; safeGitKey
// keeps out the other settings that run programs.
var gitGuard = []string{"-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null", "-c", "protocol.ext.allow=never"}

// safeGitKey matches the settings of a copy's own .git/config that Swarble
// brings it up to date with: those git itself, a clone, and people's
// everyday commands write, none of which runs a program. A copy with
// another (a filter, an include, a merge driver, url.insteadOf, a remote's
// uploadpack…) is left as it is (unsafeGitKey).
var safeGitKey = regexp.MustCompile(`(?i)^(` +
	`core\.(repositoryformatversion|filemode|bare|logallrefupdates|ignorecase|precomposeunicode|symlinks|autocrlf|eol|safecrlf|quotepath|longpaths|sparsecheckout|sparsecheckoutcone)` +
	`|remote\..+\.(url|pushurl|fetch|push|prune|prunetags|tagopt|mirror|skipdefaultupdate|skipfetchall)` +
	`|branch\..+\.(remote|pushremote|merge|rebase|description)` +
	`|user\.(name|email)|pull\.(rebase|ff)|push\.(default|autosetupremote)|fetch\.(prune|prunetags)` +
	`|init\.defaultbranch|advice\..+|color\..+|gc\.auto|extensions\.(objectformat|partialclone|preciousobjects)` +
	`|submodule\..+\.(url|active|branch)|lfs\..+` +
	`)$`)

// unsafeGitKey returns the first setting of the copy at dir's own config
// that safeGitKey doesn't take; "" if there is none. Reading it runs
// nothing.
func unsafeGitKey(ctx context.Context, account *Account, dir string, env []string) (string, error) {
	keys, err := git(ctx, account, dir, env, "config", "--local", "--no-includes", "--name-only", "--list")
	if err != nil {
		return "", err
	}
	for _, k := range strings.Split(keys, "\n") {
		if k = strings.TrimSpace(k); k != "" && !safeGitKey.MatchString(k) {
			return k, nil
		}
	}
	return "", nil
}

// git runs git with args in dir, as account, with env added, and returns
// what it wrote. Its error says what git said, or that there is no git (a
// message of i18n's).
func git(ctx context.Context, account *Account, dir string, env []string, args ...string) (string, error) {
	exe, err := exec.LookPath("git")
	if err != nil {
		return "", i18n.Errorf("git isn't installed on this computer")
	}
	name := exe
	args = append(append([]string{}, gitGuard...), args...)
	if account != nil {
		name, args = account.wrap(exe, args)
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = append(append(environment(account), gitEnv...), env...)
	var out, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", errors.New(cut(strings.ReplaceAll(msg, "\n", " "), 300))
	}
	return strings.TrimSpace(out.String()), nil
}

// syncRepos brings the job's copies of repos up to date (see the top of
// this file), and returns how each is, for the agent. step says what it
// does, as a run's step does, in the language of ctx (see i18n.Language).
func syncRepos(ctx context.Context, job Job, repos []Repo, step func(text string)) []repoState {
	if len(repos) == 0 {
		return nil
	}
	env := tokenEnv(repos)
	code := filepath.Join(job.Dir, models.CodeFolder)
	if err := os.Mkdir(code, 0o770); err == nil {
		os.Chmod(code, 0o770|os.ModeSetgid)
	}
	states := make([]repoState, 0, len(repos))
	for _, r := range repos {
		rctx, cancel := context.WithTimeout(ctx, gitTimeout)
		note := syncRepo(rctx, job.Account, code, r, env, step)
		cancel()
		states = append(states, repoState{Name: r.Name, URL: r.URL, Note: note})
	}
	return states
}

// syncRepo brings the copy of r in folder code up to date, and says how it is.
func syncRepo(ctx context.Context, account *Account, code string, r Repo, env []string, step func(string)) string {
	dir := filepath.Join(code, r.Name)
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 {
			return "this folder isn't a clone of it: left as it is"
		}
		step(i18n.Sprintf(i18n.Language(ctx), "Clone %s into %s/%s", r.URL, models.CodeFolder, r.Name))
		args := []string{"clone", "--quiet"}
		if r.Branch != "" {
			args = append(args, "--branch", r.Branch)
		}
		if _, err := git(ctx, account, code, env, append(args, "--", r.URL, r.Name)...); err != nil {
			os.RemoveAll(dir)
			return "it couldn't be cloned: " + err.Error()
		}
		branch, _ := git(ctx, account, dir, env, "branch", "--show-current")
		return "cloned now, on " + branch
	}

	if key, err := unsafeGitKey(ctx, account, dir, env); err != nil {
		return "its git settings can't be read: " + err.Error()
	} else if key != "" {
		return "its .git/config has " + key + ", a setting that can run a program, which Swarble's own git doesn't do: left as it was. Remove it from .git/config to have the copy brought up to date"
	}
	step(i18n.Sprintf(i18n.Language(ctx), "Fetch %s/%s", models.CodeFolder, r.Name))
	fetchErr := ""
	if _, err := git(ctx, account, dir, env, "fetch", "--quiet", "--prune", "origin"); err != nil {
		fetchErr = "; it couldn't be fetched: " + err.Error()
	}
	branch := r.Branch
	if branch == "" {
		head, _ := git(ctx, account, dir, env, "symbolic-ref", "--short", "refs/remotes/origin/HEAD")
		branch = strings.TrimPrefix(head, "origin/")
	}
	current, _ := git(ctx, account, dir, env, "branch", "--show-current")
	changes, err := git(ctx, account, dir, env, "status", "--porcelain")
	switch {
	case err != nil:
		return "its state can't be read: " + err.Error()
	case changes != "":
		on := "on " + current
		if current == "" {
			on = "with no branch checked out"
		}
		return "it has changes of yours not committed, " + on + ": left as it was" + fetchErr
	case branch == "" || current != branch:
		if current == "" {
			return "no branch is checked out: left as it was" + fetchErr
		}
		return "on your branch " + current + ": left as it was; origin/" + branch + " is the repository's" + fetchErr
	}
	ahead, _ := git(ctx, account, dir, env, "rev-list", "--count", "origin/"+branch+"..HEAD")
	if ahead != "0" {
		return "on " + branch + ", with commits of yours not pushed: left as it was" + fetchErr
	}
	if _, err := git(ctx, account, dir, env, "merge", "--quiet", "--ff-only", "origin/"+branch); err != nil {
		return "on " + branch + "; it couldn't be brought up to date: " + err.Error()
	}
	if fetchErr != "" {
		return "on " + branch + fetchErr
	}
	return "on " + branch + ", up to date with origin/" + branch
}

// CheckRepository checks that agents can clone repository r with its
// token, as account, and returns the URL to keep: for a folder of this
// computer, the top folder of its git repository. Its errors are written
// for people (see i18n.Errorf).
func CheckRepository(ctx context.Context, account *Account, r Repo) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if r.Local() {
		info, err := os.Stat(r.URL)
		if err != nil || !info.IsDir() {
			return "", i18n.Errorf("There is no folder %s on this computer.", r.URL)
		}
		top, err := git(ctx, account, r.URL, nil, "rev-parse", "--show-toplevel")
		if err != nil {
			return "", i18n.Errorf("The folder isn't in a git repository, or the user that runs agents can't read it: %w", err)
		}
		r.URL = top
	}
	args := []string{"ls-remote", "--exit-code", "--", r.URL}
	if r.Branch != "" {
		args = append(args, "refs/heads/"+r.Branch)
	} else {
		args = append(args, "HEAD")
	}
	if _, err := git(ctx, account, os.TempDir(), tokenEnv([]Repo{r}), args...); err != nil {
		if r.Branch != "" && strings.Contains(err.Error(), "exit status 2") {
			return "", i18n.Errorf("The repository has no branch %s.", r.Branch)
		}
		return "", i18n.Errorf("Swarble couldn't reach the repository: %w", err)
	}
	return r.URL, nil
}
