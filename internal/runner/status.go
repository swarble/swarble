package runner

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/swarble/swarble/internal/models"
)

// Status is how a runner stands on this computer: where it is, its version,
// and the AI providers it is signed in to by itself, as the user that runs
// agents: Claude Code with `claude auth login` (a Claude plan, or an
// Anthropic Console account), opencode with `opencode auth login`. A run
// thinks with the company's API key for its provider when an admin added
// one; without one, with the runner's own sign-in.
type Status struct {
	ID       string   `json:"-"`         // models.RunnerClaude or models.RunnerOpenCode, which RunnerInfo says
	Path     string   `json:"path"`      // its executable; "" if it isn't installed
	Version  string   `json:"version"`   // e.g. "2.1.3"
	SignedIn []string `json:"signed_in"` // the providers it is signed in to, e.g. ["anthropic"]
	Account  string   `json:"account"`   // who it is signed in as, e.g. "Claude Max · ada@acme.com"
}

// statusAge is how long a runner's status is good for before it is checked
// again: signing in or out of a runner takes a terminal, and a minute.
const statusAge = time.Minute

// statusCache keeps the runners' statuses, as they were checked last.
type statusCache struct {
	mu      sync.Mutex
	checked map[string]time.Time
	status  map[string]Status
}

// Statuses returns how each runner stands, checking those not checked
// lately, or all of them if fresh.
func (q *Queue) Statuses(ctx context.Context, fresh bool) []Status {
	out := make([]Status, 0, len(models.Runners))
	for _, info := range models.Runners {
		out = append(out, q.Status(ctx, info.ID, fresh))
	}
	return out
}

// Status returns how runner id stands (see Statuses).
func (q *Queue) Status(ctx context.Context, id string, fresh bool) Status {
	c := &q.statuses
	c.mu.Lock()
	defer c.mu.Unlock() // one check at a time: they are quick, and rare
	if c.status == nil {
		c.status, c.checked = map[string]Status{}, map[string]time.Time{}
	}
	if st, ok := c.status[id]; ok && !fresh && time.Since(c.checked[id]) < statusAge {
		return st
	}
	st := Status{ID: id, SignedIn: []string{}}
	if rn := q.runners[id]; rn != nil && rn.Path() != "" {
		st = rn.Check(ctx, q.account)
		st.ID, st.Path = id, rn.Path()
		if st.SignedIn == nil {
			st.SignedIn = []string{}
		}
	}
	if ctx.Err() == nil { // a check cut short says nothing of the runner
		c.status[id], c.checked[id] = st, time.Now()
	}
	return st
}

// probe runs exe with args as account, as a run would, and returns what it
// wrote: for checking a runner, which takes seconds at most.
func probe(ctx context.Context, account *Account, exe string, args ...string) (string, error) {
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
	out, err := cmd.Output()
	return string(out), err
}

// versionPattern finds a version in what `--version` prints.
var versionPattern = regexp.MustCompile(`\d+\.\d+(\.\d+)?`)

// Check returns how Claude Code stands: its version, and whether it is
// signed in to Anthropic (`claude auth status`).
func (c *Claude) Check(ctx context.Context, account *Account) Status {
	st := Status{}
	if out, err := probe(ctx, account, c.path, "--version"); err == nil {
		st.Version = versionPattern.FindString(out)
	}
	out, _ := probe(ctx, account, c.path, "auth", "status", "--json")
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
		plan = "Claude plan"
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
	if out, err := probe(ctx, account, o.path, "--version"); err == nil {
		st.Version = versionPattern.FindString(out)
	}
	out, err := probe(ctx, account, o.path, "auth", "list")
	if err != nil {
		return st
	}
	var names []string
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
