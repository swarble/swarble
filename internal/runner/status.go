package runner

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
)

// Status is how a runner stands on this computer: where it is, its version,
// and the AI providers it is signed in to by itself, as the user that runs
// agents: Claude Code with `claude auth login` (a Claude plan, or an
// Anthropic Console account), opencode with `opencode auth login`, Codex
// with `codex login`; or from Settings → AI (see SignIn). A run
// thinks with the company's API key for its provider when an admin added
// one; without one, with the runner's own sign-in.
type Status struct {
	ID       string   `json:"-"`         // models.RunnerClaude, models.RunnerOpenCode or models.RunnerCodex, which RunnerInfo says
	Path     string   `json:"path"`      // its executable; "" if it isn't installed
	Version  string   `json:"version"`   // e.g. "2.1.3"
	SignedIn []string `json:"signed_in"` // the providers it is signed in to, e.g. ["anthropic"]
	Account  string   `json:"account"`   // who it is signed in as, e.g. "Claude Max · ada@acme.com"
	// Checking says a check of it is under way (see Queue.Known): the rest
	// is what the one before found, or only Path if none did yet.
	Checking bool `json:"checking"`
}

// statusAge is how long a runner's status is good for before it is checked
// again. A sign-in from Settings → AI checks its runner again as it ends;
// one in a terminal shows within a minute, or at Check again.
const statusAge = time.Minute

// statusCache keeps the runners' statuses, as they were checked last, and
// the checks under way. A check runs on its own: it goes on when whoever
// asked for it stops waiting, as a page that closes does, and what it finds
// is kept for the next to ask.
type statusCache struct {
	mu      sync.Mutex
	status  map[string]Status
	checked map[string]time.Time     // when the check that found status began
	running map[string]chan struct{} // the checks under way, closed as each ends
}

func (c *statusCache) init() {
	if c.status == nil {
		c.status, c.checked, c.running = map[string]Status{}, map[string]time.Time{}, map[string]chan struct{}{}
	}
}

// Statuses returns how each runner stands, checking those not checked
// lately, or all of them if fresh, side by side. What a check says in
// words is in the language of ctx (see i18n.Language).
func (q *Queue) Statuses(ctx context.Context, fresh bool) []Status {
	out := make([]Status, len(models.Runners))
	var wg sync.WaitGroup
	for i, info := range models.Runners {
		wg.Go(func() { out[i] = q.Status(ctx, info.ID, fresh) })
	}
	wg.Wait()
	return out
}

// Status returns how runner id stands (see Statuses): as checked within
// statusAge, or if fresh, by a check that began after it was asked. If ctx
// ends first, it returns what is known.
func (q *Queue) Status(ctx context.Context, id string, fresh bool) Status {
	asked := time.Now()
	c := &q.statuses
	for {
		c.mu.Lock()
		c.init()
		st, ok := c.status[id]
		if ok && (fresh && !c.checked[id].Before(asked) || !fresh && time.Since(c.checked[id]) < statusAge) {
			c.mu.Unlock()
			return st
		}
		done := q.check(ctx, id)
		c.mu.Unlock()
		select {
		case <-done:
		case <-ctx.Done():
			return q.known(id)
		}
	}
}

// Known returns how each runner stands as it was checked last, at once.
// A runner not checked lately is checked in the background, and says
// Checking until that ends; its Path is always today's.
func (q *Queue) Known(ctx context.Context) []Status {
	c := &q.statuses
	c.mu.Lock()
	c.init()
	for _, info := range models.Runners {
		path := ""
		if rn := q.runners[info.ID]; rn != nil {
			path = rn.Path()
		}
		st, ok := c.status[info.ID]
		switch {
		case path == "" && (!ok || st.Path != ""):
			// Not installed: there is nothing to run.
			c.status[info.ID], c.checked[info.ID] = Status{ID: info.ID, SignedIn: []string{}}, time.Now()
		case path != "" && (!ok || st.Path != path || time.Since(c.checked[info.ID]) >= statusAge):
			q.check(ctx, info.ID)
		}
	}
	c.mu.Unlock()
	out := make([]Status, 0, len(models.Runners))
	for _, info := range models.Runners {
		out = append(out, q.known(info.ID))
	}
	return out
}

// known returns runner id's status as it was checked last, with today's
// Path, and whether a check of it is under way.
func (q *Queue) known(id string) Status {
	path := ""
	if rn := q.runners[id]; rn != nil {
		path = rn.Path()
	}
	c := &q.statuses
	c.mu.Lock()
	defer c.mu.Unlock()
	c.init()
	st := c.status[id]
	if st.Path != path {
		st = Status{} // it was installed, or removed, since
	}
	st.ID, st.Path, st.Checking = id, path, c.running[id] != nil
	if st.SignedIn == nil {
		st.SignedIn = []string{}
	}
	return st
}

// check starts a check of runner id, unless one is under way, and returns
// a channel that closes when it ends. What it says in words is in the
// language of ctx; it doesn't end with ctx. c.mu is held.
func (q *Queue) check(ctx context.Context, id string) chan struct{} {
	c := &q.statuses
	if done, ok := c.running[id]; ok {
		return done
	}
	done := make(chan struct{})
	c.running[id] = done
	began, lang := time.Now(), i18n.Language(ctx)
	go func() {
		defer close(done)
		ctx := i18n.WithLanguage(context.Background(), func() string { return lang })
		st := Status{ID: id, SignedIn: []string{}}
		if rn := q.runners[id]; rn != nil && rn.Path() != "" {
			st = rn.Check(ctx, q.account)
			st.ID, st.Path = id, rn.Path()
			if st.SignedIn == nil {
				st.SignedIn = []string{}
			}
		}
		c.mu.Lock()
		c.status[id], c.checked[id] = st, began
		delete(c.running, id)
		c.mu.Unlock()
	}()
	return done
}

// probe runs exe with args as account, as a run would, and returns what it
// wrote to stdout: for checking a runner, which takes seconds at most.
func probe(ctx context.Context, account *Account, exe string, args ...string) (string, error) {
	return probeOutput(ctx, account, false, exe, args...)
}

// probeOutput is probe, with what exe wrote to stderr too if all.
func probeOutput(ctx context.Context, account *Account, all bool, exe string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	name := exe
	if account != nil {
		name, args = account.wrap(exe, args)
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = environment(account)
	cmd.Dir = os.TempDir()
	if account != nil {
		cmd.Dir = account.Home
	}
	if all {
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := cmd.Output()
	return string(out), err
}

// versionPattern finds a version in what `--version` prints.
var versionPattern = regexp.MustCompile(`\d+\.\d+(\.\d+)?`)

// Check returns how Claude Code stands: its version, and whether it is
// signed in to Anthropic (`claude auth status`), and as whom, in the
// language of ctx (see i18n.Language).
func (c *Claude) Check(ctx context.Context, account *Account) Status {
	st := Status{}
	if out, err := probe(ctx, account, c.Path(), "--version"); err == nil {
		st.Version = versionPattern.FindString(out)
	}
	out, _ := probe(ctx, account, c.Path(), "auth", "status", "--json")
	var auth struct {
		LoggedIn         bool   `json:"loggedIn"`
		AuthMethod       string `json:"authMethod"`
		APIProvider      string `json:"apiProvider"`
		Email            string `json:"email"`
		SubscriptionType string `json:"subscriptionType"`
	}
	if json.Unmarshal([]byte(out), &auth) != nil || !auth.LoggedIn {
		return st
	}
	if auth.APIProvider != "" && auth.APIProvider != "firstParty" {
		return st // Bedrock or Vertex: not Anthropic's own
	}
	st.SignedIn = []string{models.ProviderAnthropic}
	plan := "Anthropic Console"
	if auth.SubscriptionType != "" {
		plan = "Claude " + strings.ToUpper(auth.SubscriptionType[:1]) + auth.SubscriptionType[1:]
	} else if auth.AuthMethod == "claude.ai" {
		plan = i18n.Sprintf(i18n.Language(ctx), "Claude plan")
	}
	st.Account = strings.Trim(plan+" · "+auth.Email, " ·")
	return st
}

// ansi matches the colors and the cursor moves of a terminal.
var ansi = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

// Check returns how opencode stands: its version, and the providers it is
// signed in to (`opencode auth list`, which names each).
func (o *OpenCode) Check(ctx context.Context, account *Account) Status {
	st := Status{}
	if out, err := probe(ctx, account, o.Path(), "--version"); err == nil {
		st.Version = versionPattern.FindString(out)
	}
	var names []string
	if list, err := o.integrations(ctx, account); err == nil { // opencode 2
		for _, in := range list {
			p, ok := models.ProviderByID(in.ID)
			if !ok || p.Local || len(in.Connections) == 0 || slices.Contains(st.SignedIn, p.ID) {
				continue
			}
			st.SignedIn = append(st.SignedIn, p.ID)
			names = append(names, p.Name)
		}
		st.Account = strings.Join(names, ", ")
		return st
	}
	out, err := probe(ctx, account, o.Path(), "auth", "list") // opencode 1
	if err != nil {
		return st
	}
	for _, line := range strings.Split(ansi.ReplaceAllString(out, ""), "\n") {
		line = strings.ToLower(line)
		if !strings.Contains(line, "●") {
			continue // a credential's line starts with a dot
		}
		for _, p := range models.Providers {
			if !p.Local && strings.Contains(line, p.ID) && !slices.Contains(st.SignedIn, p.ID) {
				st.SignedIn = append(st.SignedIn, p.ID)
				names = append(names, p.Name)
			}
		}
	}
	st.Account = strings.Join(names, ", ")
	return st
}

// Check returns how Codex stands: its version, and whether it is signed in
// to OpenAI by itself (`codex login status`, which says so on stderr):
// with ChatGPT, or with an API key it keeps. A sign-in to Amazon Bedrock
// isn't OpenAI's own. What it says of the sign-in is in the language of ctx
// (see i18n.Language).
func (c *Codex) Check(ctx context.Context, account *Account) Status {
	st := Status{}
	if out, err := probe(ctx, account, c.Path(), "--version"); err == nil {
		st.Version = versionPattern.FindString(out)
	}
	out, err := probeOutput(ctx, account, true, c.Path(), "login", "status")
	if err != nil {
		return st // not logged in
	}
	switch {
	case strings.Contains(out, "Bedrock"):
		return st
	case strings.Contains(out, "API key configured"):
		st.Account = i18n.Sprintf(i18n.Language(ctx), "OpenAI API key")
	case strings.Contains(out, "Logged in"):
		st.Account = "ChatGPT"
	default:
		return st
	}
	st.SignedIn = []string{models.ProviderOpenAI}
	return st
}

// SandboxProblem says why Codex's sandbox can't start on this computer, as
// account, in Codex's words: "" if it starts, or if Codex has none here.
// On Linux it is bubblewrap's, which needs to make a user namespace: Docker
// doesn't let it by default. Without it, Codex's agents can't run commands,
// nor read files, while commands run in a sandbox (see codexSandbox).
func (c *Codex) SandboxProblem(ctx context.Context, account *Account) string {
	if runtime.GOOS != "linux" || c.Path() == "" {
		return ""
	}
	out, err := probeOutput(ctx, account, true, c.Path(), "sandbox", "--", "true")
	if err == nil {
		return ""
	}
	line, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	return cmpOr(line, err.Error())
}
