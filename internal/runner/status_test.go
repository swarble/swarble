package runner

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/swarble/swarble/internal/models"
)

// checkRunner stands in for a runner whose check is slow: each check says
// its number as the version. It tells started as it begins, if set, and
// then waits for gate to close, if set.
type checkRunner struct {
	id, path string
	started  chan string
	gate     chan struct{}

	mu     sync.Mutex
	checks int
}

func (r *checkRunner) ID() string   { return r.id }
func (r *checkRunner) Path() string { return r.path }
func (r *checkRunner) Run(context.Context, Job, func(string, string)) (*Result, error) {
	return nil, errors.New("it only checks")
}

func (r *checkRunner) Check(context.Context, *Account) Status {
	if r.started != nil {
		r.started <- r.id
	}
	if r.gate != nil {
		<-r.gate
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.checks++
	return Status{Version: strconv.Itoa(r.checks)}
}

func (r *checkRunner) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.checks
}

// statusOf returns runner id's status in all.
func statusOf(t *testing.T, all []Status, id string) Status {
	t.Helper()
	for _, st := range all {
		if st.ID == id {
			return st
		}
	}
	t.Fatalf("no status for %s in %+v", id, all)
	return Status{}
}

// Known answers at once, with what it knows: a runner being checked says
// so, one that isn't installed doesn't need checking.
func TestKnownAnswersAtOnce(t *testing.T) {
	claude := &checkRunner{id: models.RunnerClaude, path: "/bin/claude", gate: make(chan struct{})}
	q := NewQueue(nil, []Runner{claude, &checkRunner{id: models.RunnerOpenCode}}, nil)

	start := time.Now()
	all := q.Known(context.Background())
	if took := time.Since(start); took > time.Second {
		t.Fatalf("Known took %s, waiting for a check", took)
	}
	if st := statusOf(t, all, models.RunnerClaude); !st.Checking || st.Path != "/bin/claude" || st.Version != "" || st.SignedIn == nil {
		t.Errorf("while it is checked, Claude Code is %+v", st)
	}
	if st := statusOf(t, all, models.RunnerOpenCode); st.Checking || st.Path != "" {
		t.Errorf("opencode, not installed, is %+v", st)
	}

	close(claude.gate)
	deadline := time.Now().Add(5 * time.Second)
	for {
		st := statusOf(t, q.Known(context.Background()), models.RunnerClaude)
		if !st.Checking {
			if st.Version != "1" {
				t.Errorf("once checked, Claude Code is %+v", st)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the check never ended")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if n := claude.count(); n != 1 {
		t.Errorf("checked %d times, want once", n)
	}
}

// A check goes on when whoever asked for it stops waiting, as a page that
// is closed does, and the next to ask finds what it found.
func TestCheckOutlivesItsAsker(t *testing.T) {
	claude := &checkRunner{id: models.RunnerClaude, path: "/bin/claude", gate: make(chan struct{})}
	q := NewQueue(nil, []Runner{claude}, nil)

	ctx, cancel := context.WithCancel(context.Background())
	answered := make(chan Status)
	go func() { answered <- q.Status(ctx, models.RunnerClaude, true) }()
	time.Sleep(20 * time.Millisecond)
	cancel()
	if st := <-answered; !st.Checking || st.Version != "" {
		t.Errorf("cut short, the status is %+v", st)
	}

	close(claude.gate)
	if st := q.Status(context.Background(), models.RunnerClaude, false); st.Version != "1" {
		t.Errorf("after, the status is %+v", st)
	}
	if n := claude.count(); n != 1 {
		t.Errorf("checked %d times, want once", n)
	}
}

// Statuses checks the runners side by side: each check here waits until
// all three have begun.
func TestStatusesSideBySide(t *testing.T) {
	started, gate := make(chan string, 3), make(chan struct{})
	var runners []Runner
	for _, id := range []string{models.RunnerClaude, models.RunnerOpenCode, models.RunnerCodex} {
		runners = append(runners, &checkRunner{id: id, path: "/bin/" + id, started: started, gate: gate})
	}
	q := NewQueue(nil, runners, nil)

	done := make(chan []Status)
	go func() { done <- q.Statuses(context.Background(), true) }()
	for range 3 {
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatal("the runners are checked one after another")
		}
	}
	close(gate)
	for _, st := range <-done {
		if st.Version != "1" || st.Checking {
			t.Errorf("%s is %+v", st.ID, st)
		}
	}
}

// A fresh status comes from a check that began after it was asked for: one
// under way already may have begun before a sign-in ended.
func TestFreshWaitsForANewCheck(t *testing.T) {
	claude := &checkRunner{id: models.RunnerClaude, path: "/bin/claude", started: make(chan string, 4), gate: make(chan struct{})}
	q := NewQueue(nil, []Runner{claude}, nil)

	q.Known(context.Background()) // check 1 begins
	<-claude.started
	answered := make(chan Status)
	go func() { answered <- q.Status(context.Background(), models.RunnerClaude, true) }()
	time.Sleep(20 * time.Millisecond)
	close(claude.gate)
	if st := <-answered; st.Version != "2" {
		t.Errorf("fresh, the status is %+v, want check 2's", st)
	}
	if st := q.Status(context.Background(), models.RunnerClaude, false); st.Version != "2" {
		t.Errorf("after, the status is %+v", st)
	}
}
