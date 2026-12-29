package server

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/runner"
	"github.com/swarble/swarble/internal/store"
)

// testUI stands in for the built web UI.
var testUI = fstest.MapFS{"index.html": {Data: []byte("<h1>Swarble</h1>")}}

const password = "correct horse battery"

// office is a Swarble for a test: Alex Morgan, an admin, and Sam Lee, a
// member, are signed in. Its queue never runs: runs stay queued.
type office struct {
	t             *testing.T
	h             http.Handler
	st            *store.Store
	admin, member string // their session tokens
	alex, sam     models.User
}

// newOffice returns a new office, with ui as the web UI.
func newOffice(t *testing.T, ui fs.FS) *office {
	t.Helper()
	o := newEmptyOffice(t, ui)
	ctx := context.Background()
	o.alex, _ = o.st.CreateUser(ctx, models.User{Name: "Alex Morgan", Email: "alex@example.com", Role: models.RoleOwner}, password)
	o.sam, _ = o.st.CreateUser(ctx, models.User{Name: "Sam Lee", Email: "sam@example.com", Role: models.RoleEditor}, password)
	o.admin, _ = o.st.CreateSession(ctx, o.alex.ID)
	o.member, _ = o.st.CreateSession(ctx, o.sam.ID)
	return o
}

// newEmptyOffice returns an office that nobody has set up yet.
func newEmptyOffice(t *testing.T, ui fs.FS) *office {
	t.Helper()
	st, err := store.Open(t.TempDir(), "", os.DirFS("../store/testdata/templates"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return &office{t: t, h: New(st, runner.NewQueue(st, nil, nil), ui, Host{}), st: st}
}

// do sends a request from the browser of whoever has the session token
// ("" for someone signed out), on a page of Swarble's own, and decodes the
// JSON answer into out, if given.
func (o *office) do(token, method, path, body string, out any) *httptest.ResponseRecorder {
	o.t.Helper()
	w := o.doWith(token, method, path, body, nil)
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			o.t.Fatalf("%s %s: %v: %s", method, path, err, w.Body)
		}
	}
	return w
}

// doWith sends a request as do does, with the headers given too.
func (o *office) doWith(token, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	o.t.Helper()
	req := httptest.NewRequest(method, "http://localhost:7700"+path, strings.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Origin", "http://localhost:7700")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	if token != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	}
	w := httptest.NewRecorder()
	o.h.ServeHTTP(w, req)
	return w
}

// cookie returns the session token the answer set, "" if none.
func cookie(w *httptest.ResponseRecorder) string {
	for _, c := range w.Result().Cookies() {
		if c.Name == sessionCookie {
			return c.Value
		}
	}
	return ""
}

func TestSetupAndSignIn(t *testing.T) {
	o := newEmptyOffice(t, testUI)
	var state struct {
		SetupNeeded bool              `json:"setup_needed"`
		Company     string            `json:"company"`
		Language    string            `json:"language"`
		Languages   []models.Language `json:"languages"`
		User        *models.User      `json:"user"`
	}
	o.do("", "GET", "/api/state", "", &state)
	if !state.SetupNeeded || state.User != nil || state.Language != "en" || len(state.Languages) == 0 || state.Languages[0].Native != "English" {
		t.Fatalf("state of a new Swarble: %+v", state)
	}

	admin := `{"company":"Acme","language":"en","name":"Alex Morgan","email":"alex@example.com","password":"` + password + `"}`
	if w := o.do("", "POST", "/api/setup", `{"company":"Acme","name":"Alex","email":"alex@example.com","password":"short"}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("setup with a short password: status %d", w.Code)
	}
	if w := o.do("", "POST", "/api/setup", `{"company":"Acme","language":"xx","name":"Alex","email":"alex@example.com","password":"`+password+`"}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("setup in a language Swarble doesn't have: status %d", w.Code)
	}
	var setup struct {
		User models.User `json:"user"`
	}
	w := o.do("", "POST", "/api/setup", admin, &setup)
	token := cookie(w)
	if w.Code != http.StatusCreated || token == "" || setup.User.Role != models.RoleOwner {
		t.Fatalf("setup: status %d, cookie %q: %s", w.Code, token, w.Body)
	}
	if c := w.Result().Cookies()[0]; !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("session cookie %+v", c)
	}
	o.do(token, "GET", "/api/state", "", &state)
	if state.SetupNeeded || state.Company != "Acme" || state.Language != "en" || state.User == nil || state.User.Role != models.RoleOwner {
		t.Fatalf("state after setup: %+v", state)
	}
	if w := o.do("", "POST", "/api/setup", admin, nil); w.Code != http.StatusConflict {
		t.Fatalf("second setup: status %d", w.Code)
	}

	if w := o.do(token, "POST", "/api/signout", "", nil); w.Code != http.StatusNoContent {
		t.Fatalf("sign out: status %d", w.Code)
	}
	if w := o.do(token, "GET", "/api/agents", "", nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("after signing out: status %d, want 401", w.Code)
	}
	if w := o.do("", "POST", "/api/signin", `{"email":"alex@example.com","password":"wrong password"}`, nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password: status %d", w.Code)
	}
	w = o.do("", "POST", "/api/signin", `{"email":"alex@example.com","password":"`+password+`"}`, nil)
	if w.Code != http.StatusOK || cookie(w) == "" {
		t.Fatalf("sign in: status %d", w.Code)
	}

	// Guessing has a limit.
	for range maxTries {
		o.do("", "POST", "/api/signin", `{"email":"alex@example.com","password":"guess"}`, nil)
	}
	if w := o.do("", "POST", "/api/signin", `{"email":"alex@example.com","password":"`+password+`"}`, nil); w.Code != http.StatusTooManyRequests {
		t.Fatalf("sign in after many wrong passwords: status %d, want 429", w.Code)
	}
}

func TestReset(t *testing.T) {
	o := newOffice(t, testUI)
	ctx := context.Background()
	o.st.SetCompany(ctx, "Acme")
	o.do(o.member, "POST", "/api/agents", `{"name":"Writer"}`, nil)

	o.st.SaveFile(ctx, "reports", "may.md", strings.NewReader("May"))

	reset := func(token, body string) int {
		return o.do(token, "POST", "/api/reset", body, nil).Code
	}
	if got := reset(o.member, `{"company":"Acme","delete_files":true}`); got != http.StatusForbidden {
		t.Fatalf("a member resets: status %d", got)
	}
	if got := reset(o.admin, `{"company":"Beta","delete_files":true}`); got != http.StatusBadRequest {
		t.Fatalf("reset with another company's name: status %d", got)
	}
	// The company's files go too: the admin accepts it, or nothing goes.
	if got := reset(o.admin, `{"company":"acme"}`); got != http.StatusBadRequest {
		t.Fatalf("reset without accepting that the files go: status %d", got)
	}
	if !o.st.IsFile(ctx, "reports/may.md") {
		t.Fatal("a reset that wasn't accepted deleted the company's files")
	}
	var data struct {
		Files struct {
			Folder string `json:"folder"`
			Count  int    `json:"count"`
		} `json:"files"`
	}
	if o.do(o.admin, "GET", "/api/data", "", &data); data.Files.Count != 1 || data.Files.Folder != o.st.FilesFolder() {
		t.Fatalf("data says of the files: %+v", data.Files)
	}
	if got := reset(o.admin, `{"company":"acme","delete_files":true}`); got != http.StatusNoContent {
		t.Fatalf("reset: status %d", got)
	}
	if entries, _ := os.ReadDir(o.st.FilesFolder()); len(entries) != 0 {
		t.Fatalf("the company's files after a reset: %v", entries)
	}
	var state struct {
		SetupNeeded bool `json:"setup_needed"`
	}
	if o.do("", "GET", "/api/state", "", &state); !state.SetupNeeded {
		t.Fatal("after a reset Swarble should need setting up")
	}
	if w := o.do(o.admin, "GET", "/api/agents", "", nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("the admin is still signed in after a reset: status %d", w.Code)
	}
}

func TestSettings(t *testing.T) {
	o := newOffice(t, testUI)
	if w := o.do(o.member, "PUT", "/api/company", `{"name":"Beta"}`, nil); w.Code != http.StatusForbidden {
		t.Fatalf("a member renames the company: status %d", w.Code)
	}
	if w := o.do(o.admin, "PUT", "/api/company", `{"name":" Beta "}`, nil); w.Code != http.StatusOK {
		t.Fatalf("rename the company: status %d", w.Code)
	}
	if company, _ := o.st.Company(context.Background()); company != "Beta" {
		t.Fatalf("company %q", company)
	}
	// The language, alone, or with the name; one Swarble has.
	var company struct {
		Company  string `json:"company"`
		Language string `json:"language"`
	}
	if w := o.do(o.admin, "PUT", "/api/company", `{"language":"en"}`, &company); w.Code != http.StatusOK || company.Company != "Beta" || company.Language != "en" {
		t.Fatalf("the company's language: status %d: %s", w.Code, w.Body)
	}
	for _, body := range []string{`{"language":"xx"}`, `{"language":""}`, `{"name":"Gamma","language":"xx"}`, `{}`} {
		if w := o.do(o.admin, "PUT", "/api/company", body, nil); w.Code != http.StatusBadRequest {
			t.Errorf("PUT /api/company %s: status %d", body, w.Code)
		}
	}
	if company, _ := o.st.Company(context.Background()); company != "Beta" {
		t.Fatalf("a refused change renamed the company: %q", company)
	}
	if w := o.do(o.member, "PUT", "/api/company", `{"language":"en"}`, nil); w.Code != http.StatusForbidden {
		t.Fatalf("a member changes the language: status %d", w.Code)
	}

	// Sam renames themselves, and changes their password.
	var me models.User
	if w := o.do(o.member, "PUT", "/api/me", `{"name":"Sam Lee-Park"}`, &me); w.Code != http.StatusOK || me.Name != "Sam Lee-Park" {
		t.Fatalf("rename: status %d: %s", w.Code, w.Body)
	}
	if w := o.do(o.member, "PUT", "/api/me", `{"password":"a new long password","current_password":"wrong password"}`, nil); w.Code != http.StatusForbidden {
		t.Fatalf("new password with a wrong one: status %d", w.Code)
	}
	w := o.do(o.member, "PUT", "/api/me", `{"password":"a new long password","current_password":"`+password+`"}`, nil)
	if w.Code != http.StatusOK || cookie(w) == "" {
		t.Fatalf("new password: status %d", w.Code)
	}
	if w := o.do(o.member, "GET", "/api/agents", "", nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("the session from before the new password: status %d, want 401", w.Code)
	}
	if w := o.do(cookie(w), "GET", "/api/agents", "", nil); w.Code != http.StatusOK {
		t.Fatalf("the new session: status %d", w.Code)
	}
}

func TestWhoMayDoWhat(t *testing.T) {
	o := newOffice(t, testUI)
	ctx := context.Background()
	kim, _ := o.st.CreateUser(ctx, models.User{Name: "Kim Park", Email: "kim@example.com", Role: models.RoleAdmin}, password)
	admin, _ := o.st.CreateSession(ctx, kim.ID)
	lee, _ := o.st.CreateUser(ctx, models.User{Name: "Lee Chan", Email: "lee@example.com", Role: models.RoleUser}, password)
	user, _ := o.st.CreateSession(ctx, lee.ID)
	o.st.CreateAgent(ctx, models.Agent{Name: "Writer", Runner: models.RunnerClaude, Provider: models.ProviderAnthropic}, "")
	if _, err := o.st.CreateSkill(ctx, "writer", models.Skill{Name: "tweet", Description: "Writes a tweet", Instructions: "Write a tweet."}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, token, method, path, body string
		want                            int
	}{
		{"signed out", "", "GET", "/api/agents", "", http.StatusUnauthorized},
		{"made-up session", "nobody", "GET", "/api/agents", "", http.StatusUnauthorized},
		{"another organization", o.member, "GET", "/api/agents", "org:0123456789ab", http.StatusNotFound},
		{"this organization, by its ID", o.member, "GET", "/api/agents", "org:" + o.st.OrgID(), http.StatusOK},
		{"user", user, "GET", "/api/agents", "", http.StatusOK},
		{"user, people", user, "GET", "/api/users", "", http.StatusOK},
		{"user, a task", user, "POST", "/api/agents/writer/runs", `{"prompt":"Write about May"}`, http.StatusCreated},
		{"user, a skill", user, "POST", "/api/agents/writer/runs", `{"skill":"tweet"}`, http.StatusForbidden},
		{"user, making an agent", user, "POST", "/api/agents", `{"name":"Editor"}`, http.StatusForbidden},
		{"user, a schedule", user, "POST", "/api/agents/writer/schedules", `{}`, http.StatusForbidden},
		{"user, the memory", user, "PUT", "/api/memory/about.md", `{"content":"x"}`, http.StatusForbidden},
		{"editor, a skill", o.member, "POST", "/api/agents/writer/runs", `{"skill":"tweet"}`, http.StatusCreated},
		{"editor, invites", o.member, "POST", "/api/invites", `{"role":"user"}`, http.StatusForbidden},
		{"editor, providers", o.member, "GET", "/api/providers", "", http.StatusForbidden},
		{"editor, deleting an agent", o.member, "DELETE", "/api/agents/writer", "", http.StatusForbidden},
		{"admin, inviting an owner", admin, "POST", "/api/invites", `{"role":"owner"}`, http.StatusForbidden},
		{"admin, invites", admin, "POST", "/api/invites", `{"role":"admin"}`, http.StatusCreated},
		{"admin, resetting", admin, "POST", "/api/reset", `{}`, http.StatusForbidden},
		{"owner, inviting an owner", o.admin, "POST", "/api/invites", `{"role":"owner"}`, http.StatusCreated},
	} {
		var w *httptest.ResponseRecorder
		if org, ok := strings.CutPrefix(tc.body, "org:"); ok {
			w = o.doWith(tc.token, tc.method, tc.path, "", map[string]string{"X-Swarble-Org": org})
		} else {
			w = o.do(tc.token, tc.method, tc.path, tc.body, nil)
		}
		if w.Code != tc.want {
			t.Errorf("%s: %s %s: status %d, want %d", tc.name, tc.method, tc.path, w.Code, tc.want)
		}
	}
}

func TestCrossOrigin(t *testing.T) {
	o := newOffice(t, testUI)
	for _, tc := range []struct {
		name, origin, site string
		want               int
	}{
		{"Swarble's own page", "http://localhost:7700", "same-origin", http.StatusCreated},
		{"no browser, like curl", "", "", http.StatusCreated},
		{"another site", "https://evil.example", "cross-site", http.StatusForbidden},
	} {
		req := httptest.NewRequest("POST", "http://localhost:7700/api/agents", strings.NewReader(`{"name":"`+tc.name+`"}`))
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: o.member})
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
			req.Header.Set("Sec-Fetch-Site", tc.site)
		}
		w := httptest.NewRecorder()
		o.h.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, w.Code, tc.want)
		}
	}
}

func TestUI(t *testing.T) {
	o := newOffice(t, testUI)
	w := o.do("", "GET", "/", "", nil)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Swarble") {
		t.Fatalf("UI: status %d: %s", w.Code, w.Body)
	}
	if w.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatal("the UI can be put in another site's frame")
	}

	var e struct{ Error string }
	if w := o.do(o.member, "GET", "/api/nothing", "", &e); w.Code != http.StatusNotFound || e.Error != "no such API" {
		t.Fatalf("unknown API: status %d, error %q", w.Code, e.Error)
	}

	// Built without the UI, it says how to build it.
	o = newOffice(t, fstest.MapFS{})
	if w := o.do("", "GET", "/", "", nil); w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "make") {
		t.Fatalf("no UI: status %d: %s", w.Code, w.Body)
	}
}

func TestInfoAndTemplates(t *testing.T) {
	o := newOffice(t, testUI)
	var info struct {
		Runners   []runnerJSON   `json:"runners"`
		Providers []providerJSON `json:"providers"`
		Tools     []models.Tool  `json:"tools"`
	}
	if w := o.do(o.member, "GET", "/api/info", "", &info); w.Code != http.StatusOK || len(info.Runners) != len(models.Runners) || len(info.Tools) != 5 {
		t.Fatalf("info: status %d: %s", w.Code, w.Body)
	}
	if strings.Contains(o.do(o.member, "GET", "/api/info", "", nil).Body.String(), "key_hint") {
		t.Fatal("info shows members the hints of the keys")
	}
	var templates []models.Template
	if o.do(o.member, "GET", "/api/templates", "", &templates); len(templates) != 2 || len(templates[0].Skills) != 2 {
		t.Fatalf("templates %+v", templates)
	}
}

// asks is what a run of a test asks the people: a question answered in
// words, if it is Asking.
func asks(r models.Run) []models.Question {
	if r.Asking {
		return []models.Question{{}}
	}
	return nil
}

// TestSetupCode: a new Swarble with a setup code asks for it, unless it is
// set up from the computer it runs on.
func TestSetupCode(t *testing.T) {
	o := newEmptyOffice(t, testUI)
	file := filepath.Join(t.TempDir(), "setup-code")
	os.WriteFile(file, []byte("ABCDE-FGHJK\n"), 0o600)
	o.h = New(o.st, runner.NewQueue(o.st, nil, nil), testUI, Host{Version: "v0.1.0", SetupCode: "ABCDE-FGHJK", SetupCodeFile: file})
	var state struct {
		SetupCode bool `json:"setup_code"`
	}
	if o.do("", "GET", "/api/state", "", &state); !state.SetupCode {
		t.Fatal("another computer isn't asked for the code")
	}
	body := func(code string) string {
		return `{"company":"Acme","name":"Alex","email":"alex@example.com","password":"a long password","setup_code":"` + code + `"}`
	}
	for _, code := range []string{"", "ABCDE-FGHJX"} {
		if w := o.do("", "POST", "/api/setup", body(code), nil); w.Code != http.StatusForbidden {
			t.Errorf("code %q: status %d", code, w.Code)
		}
	}
	// From this computer, for its local name: no code. Through a name that
	// points at it, or a proxy for a domain: the code.
	local := func(host string) int {
		r := httptest.NewRequest("GET", "/api/state", nil)
		r.RemoteAddr, r.Host = "127.0.0.1:50000", host
		w := httptest.NewRecorder()
		o.h.ServeHTTP(w, r)
		json.Unmarshal(w.Body.Bytes(), &state)
		return w.Code
	}
	for host, asks := range map[string]bool{"localhost:7700": false, "127.0.0.1:7700": false, "[::1]:7700": false, "evil.example:7700": true, "swarble.example.com": true} {
		if local(host); state.SetupCode != asks {
			t.Errorf("%s: asks %v", host, state.SetupCode)
		}
	}
	// The right code, typed loosely, sets it up, and its file goes.
	if w := o.do("", "POST", "/api/setup", body("abcde fghjk"), nil); w.Code != http.StatusCreated {
		t.Fatalf("the right code: status %d: %s", w.Code, w.Body)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("the code's file stays: %v", err)
	}
}
