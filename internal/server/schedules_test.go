package server

import (
	"net/http"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

func TestSchedules(t *testing.T) {
	o := newOffice(t, testUI)
	o.do(o.member, "POST", "/api/agents", `{"name":"Writer"}`, nil)
	o.do(o.member, "POST", "/api/agents/writer/skills", `{"name":"page-audit","description":"Audits a page.","input":"the page's address","instructions":"Read it."}`, nil)

	for _, body := range []string{
		`{"prompt":"","cron":"0 9 * * *"}`,                            // no task
		`{"skill":"page-audit","cron":"0 9 * * *"}`,                   // the skill asks for a page
		`{"skill":"nope","prompt":"x","cron":"0 9 * * *"}`,            // no such skill
		`{"prompt":"x","cron":"every day"}`,                           // not a schedule
		`{"prompt":"x","cron":"@every 10s"}`,                          // too often
		`{"prompt":"x","cron":"0 9 * * *","timezone":"Mars/Olympus"}`, // no such time zone
	} {
		if w := o.do(o.member, "POST", "/api/agents/writer/schedules", body, nil); w.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d", body, w.Code)
		}
	}

	var sc models.Schedule
	w := o.do(o.member, "POST", "/api/agents/writer/schedules", `{"skill":"page-audit","prompt":"https://acme.com","cron":"0  9 * * 1-5","timezone":"Europe/Istanbul"}`, &sc)
	if w.Code != http.StatusCreated || sc.Cron != "0 9 * * 1-5" || !sc.Enabled || sc.NextRunAt == 0 || sc.CreatedByName != "Sam Lee" {
		t.Fatalf("create a schedule: status %d: %+v", w.Code, sc)
	}
	var agents []struct {
		ID        string `json:"id"`
		Schedules int    `json:"schedules"`
	}
	if o.do(o.member, "GET", "/api/agents", "", &agents); len(agents) != 1 || agents[0].Schedules != 1 {
		t.Fatalf("agents with their schedules: %+v", agents)
	}

	// Paused, it doesn't run next.
	o.do(o.member, "PUT", "/api/schedules/1", `{"skill":"page-audit","prompt":"https://acme.com","cron":"0 9 * * 1-5","timezone":"Europe/Istanbul","enabled":false}`, &sc)
	if sc.Enabled || sc.NextRunAt != 0 {
		t.Fatalf("pause a schedule: %+v", sc)
	}

	// Run now: a run of it, given by whoever clicked.
	var run models.Run
	if w := o.do(o.admin, "POST", "/api/schedules/1/run", "", &run); w.Code != http.StatusCreated || run.ScheduleID != 1 || run.Skill != "page-audit" || run.UserName != "Alex Morgan" {
		t.Fatalf("run a schedule now: status %d: %+v", w.Code, run)
	}
	var list []models.Schedule
	if o.do(o.member, "GET", "/api/schedules", "", &list); len(list) != 1 || list[0].LastRun == nil || list[0].LastRun.ID != run.ID {
		t.Fatalf("every schedule: %+v", list)
	}

	if w := o.do(o.member, "DELETE", "/api/schedules/1", "", nil); w.Code != http.StatusNoContent {
		t.Fatalf("delete a schedule: status %d", w.Code)
	}
	if o.do(o.member, "GET", "/api/agents/writer/schedules", "", &list); len(list) != 0 {
		t.Fatalf("schedules after deleting: %+v", list)
	}
}

func TestRunnerSwitch(t *testing.T) {
	o := newOffice(t, testUI)
	if w := o.do(o.member, "PUT", "/api/runners/claude", `{"enabled":false}`, nil); w.Code != http.StatusForbidden {
		t.Fatalf("a member turns a runner off: status %d", w.Code)
	}
	if w := o.do(o.admin, "PUT", "/api/runners/nope", `{"enabled":false}`, nil); w.Code != http.StatusNotFound {
		t.Fatalf("turn off a runner that doesn't exist: status %d", w.Code)
	}
	o.do(o.admin, "PUT", "/api/runners/claude", `{"enabled":false}`, nil)
	// The test's queue has no runners: none is installed, so none turns on.
	if w := o.do(o.admin, "PUT", "/api/runners/claude", `{"enabled":true}`, nil); w.Code != http.StatusConflict {
		t.Fatalf("turn on a runner that isn't installed: status %d", w.Code)
	}
	var info struct {
		Runners []struct {
			ID      string `json:"id"`
			Enabled bool   `json:"enabled"`
		} `json:"runners"`
	}
	o.do(o.member, "GET", "/api/info", "", &info)
	for _, r := range info.Runners {
		if r.Enabled != (r.ID != models.RunnerClaude) {
			t.Errorf("runner %s enabled: %v", r.ID, r.Enabled)
		}
	}
}

func TestRunnerPays(t *testing.T) {
	o := newOffice(t, testUI)
	type runner struct {
		ID   string `json:"id"`
		Pays string `json:"pays"`
	}
	pays := func() map[string]string {
		var info struct{ Runners []runner }
		o.do(o.member, "GET", "/api/info", "", &info)
		out := map[string]string{}
		for _, r := range info.Runners {
			out[r.ID] = r.Pays
		}
		return out
	}
	// Until an admin chooses, it pays with the key if there is one, else
	// with a plan; opencode has no plan.
	if p := pays(); p["claude"] != "plan" || p["codex"] != "plan" || p["opencode"] != "" {
		t.Fatalf("before: %v", p)
	}
	o.st.SetProviderKey(t.Context(), models.ProviderAnthropic, "sk-ant-test-0123456789abcdef", 0)
	if p := pays(); p["claude"] != "key" {
		t.Fatalf("with a key: %v", p)
	}
	if w := o.do(o.member, "PUT", "/api/runners/claude", `{"pays":"plan"}`, nil); w.Code != http.StatusForbidden {
		t.Fatalf("a member: status %d", w.Code)
	}
	for _, tc := range []struct {
		runner, body string
		want         int
	}{
		{"claude", `{}`, http.StatusBadRequest},
		{"claude", `{"pays":"card"}`, http.StatusBadRequest},
		{"opencode", `{"pays":"plan"}`, http.StatusBadRequest},
		{"claude", `{"pays":"plan"}`, http.StatusOK},
	} {
		if w := o.do(o.admin, "PUT", "/api/runners/"+tc.runner, tc.body, nil); w.Code != tc.want {
			t.Errorf("%s %s: status %d, want %d", tc.runner, tc.body, w.Code, tc.want)
		}
	}
	if p := pays(); p["claude"] != "plan" {
		t.Fatalf("after: %v", p)
	}
}
