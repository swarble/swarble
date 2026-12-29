package update

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/swarble/swarble/internal/i18n"
)

const (
	// freshFor is how long an answer is believed. Releases are occasional:
	// a day-old answer is a current one.
	freshFor = 24 * time.Hour
	// retryAfter spaces out checks after a failure, so a Swarble that can't
	// reach GitHub tries at most once an hour, however often people look.
	retryAfter = time.Hour
	// againAfter is how soon someone may ask to check again, with the
	// button, whatever the last answer was.
	againAfter = 30 * time.Second
	// checkTimeout bounds a check, which a page waits for.
	checkTimeout = 10 * time.Second
)

// State is what Swarble knows of its releases, for the web UI.
type State struct {
	// Current is this swarble's version: a release's tag, a build from the
	// code after one (v0.1.0-rc.3-2-g429c24e), or dev for a development
	// build.
	Current string `json:"current"`
	// Release is true when Current is a release's.
	Release bool `json:"release"`
	// Base is the release Current is, or is built after; "" for dev.
	Base string `json:"base,omitempty"`
	// Ahead is how many changes Current is built after Base.
	Ahead int `json:"ahead,omitempty"`
	// Latest is the latest release's tag, once a check found it.
	Latest string `json:"latest,omitempty"`
	// Notes is the address of the latest release's page: what changed.
	Notes string `json:"notes,omitempty"`
	// Available is true when Latest is newer than Current.
	Available bool `json:"available"`
	// NoRelease is true when GitHub has no release of Swarble for this
	// computer yet: nothing to update to, and nothing wrong.
	NoRelease bool `json:"no_release,omitempty"`
	// MacApp is the release whose Mac app the latest release carries: the
	// newest app, once a check found it (see Manifest).
	MacApp string `json:"mac_app,omitempty"`
	// CheckedAt is when Swarble last asked; zero if it never has.
	CheckedAt time.Time `json:"checked_at,omitzero"`
	// Error says why the last check failed, in the language of whoever
	// asks (see Checker.State); "" if it didn't.
	Error string `json:"error,omitempty"`
}

// Checker remembers the latest release, asking GitHub only when someone
// wants to know (an admin opens Swarble), at most once a day, or an hour
// after a check failed. It asks for the latest release's address and sends
// nothing about this Swarble: no identifier, no count, no version. One per
// server.
type Checker struct {
	current string
	plat    string
	// latest finds the latest release: Latest, but tests give their own.
	latest func(ctx context.Context, plat string) (string, error)
	// manifest reads the latest release's manifest: LatestManifest; nil
	// skips it.
	manifest func(ctx context.Context) (Manifest, error)

	// mu makes one check at a time: two people opening Swarble at once make
	// one between them.
	mu    sync.Mutex
	state State
	// failed is why the last check failed; nil if it didn't. The state
	// says it in the language of whoever asks.
	failed error
}

// NewChecker returns a checker for this swarble, of version current.
func NewChecker(current string) *Checker {
	c := NewCheckerWith(current, Latest)
	c.manifest = LatestManifest
	return c
}

// NewCheckerWith returns a checker that finds the latest release with
// latest, and reads no manifest: tests give their own.
func NewCheckerWith(current string, latest func(ctx context.Context, plat string) (string, error)) *Checker {
	return &Checker{current: current, plat: Platform(), latest: latest}
}

// State returns what Swarble knows of its releases, checking first if the
// last answer is old: or if force, and it is older than half a minute. A
// failed check is part of the state, not an error, said in the language of
// ctx (see i18n.Language): the last release found stays.
func (c *Checker) State(ctx context.Context, force bool) State {
	c.mu.Lock()
	defer c.mu.Unlock()
	age := time.Since(c.state.CheckedAt)
	stale := c.state.CheckedAt.IsZero() || age >= freshFor || (c.failed != nil && age >= retryAfter) || (force && age >= againAfter)
	if stale {
		// The check outlives the request that asked for it: a person who
		// leaves the page shouldn't leave it unanswered for the next.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), checkTimeout)
		defer cancel()
		tag, err := c.latest(ctx, c.plat)
		c.state.CheckedAt = time.Now()
		c.failed, c.state.NoRelease = nil, false
		switch {
		case errors.Is(err, ErrNoRelease):
			c.state.NoRelease = true
			c.state.Latest, c.state.Notes = "", ""
		case err != nil:
			c.failed = err
		default:
			c.state.Latest, c.state.Notes = tag, NotesURL(tag)
			// The newest Mac app, as the latest release says; the last one
			// found stays if it can't be read.
			if c.manifest != nil {
				if m, err := c.manifest(ctx); err == nil {
					c.state.MacApp = m.MacApp
				}
			}
		}
	}
	return c.said(i18n.Language(ctx))
}

// WithManifest makes c read the latest release's manifest with manifest:
// tests give their own.
func (c *Checker) WithManifest(manifest func(ctx context.Context) (Manifest, error)) *Checker {
	c.manifest = manifest
	return c
}

// Cached returns what Swarble knows of its releases without checking, as
// State does, in the language of ctx.
func (c *Checker) Cached(ctx context.Context) State {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.said(i18n.Language(ctx))
}

// said returns the state, with why the last check failed in language lang.
// The caller holds mu.
func (c *Checker) said(lang string) State {
	st := c.state
	st.Current, st.Release, st.Base, st.Ahead = c.current, IsRelease(c.current), Base(c.current), Ahead(c.current)
	st.Available = st.Latest != "" && Newer(st.Latest, c.current)
	if c.failed != nil {
		st.Error = i18n.Text(lang, c.failed)
	}
	return st
}
