package server

import (
	"net/http"
	"testing"

	"github.com/swarble/swarble/internal/runner"
)

func TestRestart(t *testing.T) {
	o := newOffice(t, testUI)
	// Without a way to restart, it says so.
	if w := o.do(o.admin, "POST", "/api/restart", "", nil); w.Code != http.StatusNotImplemented {
		t.Fatalf("restart without a way to: status %d", w.Code)
	}

	restarts := 0
	o.h = New(o.st, runner.NewQueue(o.st, nil, nil), testUI, Host{Restart: func() { restarts++ }})
	if w := o.do(o.member, "POST", "/api/restart", "", nil); w.Code != http.StatusForbidden || restarts != 0 {
		t.Fatalf("a member restarts: status %d, %d restarts", w.Code, restarts)
	}
	var state struct {
		Boot int64 `json:"boot"`
	}
	o.do(o.member, "GET", "/api/state", "", &state)
	var answer struct {
		Boot int64 `json:"boot"`
	}
	if w := o.do(o.admin, "POST", "/api/restart", "", &answer); w.Code != http.StatusAccepted || restarts != 1 {
		t.Fatalf("an admin restarts: status %d, %d restarts", w.Code, restarts)
	}
	if answer.Boot == 0 || answer.Boot != state.Boot {
		t.Fatalf("boot %d, state's %d", answer.Boot, state.Boot)
	}
	var info struct {
		CanRestart bool   `json:"can_restart"`
		AgentUser  string `json:"agent_user"`
		Docker     bool   `json:"docker"`
	}
	if o.do(o.member, "GET", "/api/info", "", &info); !info.CanRestart || info.AgentUser != "" || info.Docker {
		t.Fatalf("info %+v", info)
	}
}
