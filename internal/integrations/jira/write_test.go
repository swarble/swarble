package jira

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// sent is a request the fake Jira got.
type sent struct {
	Method, Path string
	Query        url.Values
	Body         map[string]any
}

// writableJira answers the endpoints that create and change issues, and
// records the requests it got.
type writableJira struct {
	*httptest.Server
	mu   sync.Mutex
	got  []sent
	user map[string]string // assignable-user search: query → JSON
}

func newWritableJira(t *testing.T) *writableJira {
	t.Helper()
	f := &writableJira{user: map[string]string{
		"Grace Hopper": `[{"accountId":"acc-grace","displayName":"Grace Hopper","active":true},{"accountId":"acc-kelly","displayName":"Grace Kelly","active":true}]`,
		"grace":        `[{"accountId":"acc-grace","displayName":"Grace Hopper","active":true},{"accountId":"acc-kelly","displayName":"Grace Kelly","emailAddress":"kelly@acme.com","active":true}]`,
		"gra":          `[{"accountId":"acc-grace","displayName":"Grace Hopper","active":true},{"accountId":"acc-kelly","displayName":"Grace Kelly","active":true}]`,
		"ada@acme.com": `[{"accountId":"acc-ada","displayName":"Ada Lovelace","active":true}]`,
		"Old Timer":    `[{"accountId":"acc-old","displayName":"Old Timer","active":false}]`,
	}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); !ok || u != "me@acme.com" || p != "tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var body map[string]any
		if r.Body != nil {
			json.NewDecoder(r.Body).Decode(&body)
		}
		if body != nil && r.Header.Get("Content-Type") != "application/json" {
			w.WriteHeader(http.StatusUnsupportedMediaType)
			return
		}
		f.mu.Lock()
		f.got = append(f.got, sent{Method: r.Method, Path: r.URL.Path, Query: r.URL.Query(), Body: body})
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		issue := func(key string) string {
			return `{"key":"` + key + `","fields":{"summary":"Fix login","status":{"name":"In Progress","statusCategory":{"key":"indeterminate","name":"In Progress"}},
				"assignee":{"displayName":"Grace Hopper"},"issuetype":{"name":"Bug"}}}`
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /rest/api/3/myself":
			io.WriteString(w, `{"accountId":"acc-me","displayName":"Ada Lovelace","emailAddress":"me@acme.com"}`)
		case "GET /rest/api/3/user/assignable/search":
			found, ok := f.user[r.URL.Query().Get("query")]
			if !ok {
				found = `[]`
			}
			io.WriteString(w, found)
		case "POST /rest/api/3/issue":
			fields, _ := body["fields"].(map[string]any)
			if typ, _ := fields["issuetype"].(map[string]any); typ["name"] == "Saga" {
				w.WriteHeader(http.StatusBadRequest)
				io.WriteString(w, `{"errorMessages":[],"errors":{"issuetype":"Specify a valid issue type"}}`)
				return
			}
			w.WriteHeader(http.StatusCreated)
			io.WriteString(w, `{"id":"10024","key":"PROJ-24","self":"https://acme.atlassian.net/rest/api/3/issue/10024"}`)
		case "GET /rest/api/3/issue/PROJ-24", "GET /rest/api/3/issue/PROJ-1":
			io.WriteString(w, issue(strings.TrimPrefix(r.URL.Path, "/rest/api/3/issue/")))
		case "PUT /rest/api/3/issue/PROJ-1":
			w.WriteHeader(http.StatusNoContent)
		case "PUT /rest/api/3/issue/PROJ-403":
			w.WriteHeader(http.StatusForbidden)
			io.WriteString(w, `{"errorMessages":["You do not have permission to edit issues in this project."],"errors":{}}`)
		case "GET /rest/api/3/issue/PROJ-1/transitions":
			io.WriteString(w, `{"transitions":[{"id":"11","name":"Stop","to":{"name":"To Do"}},{"id":"21","name":"Start review","to":{"name":"In Review"}},
				{"id":"31","name":"Finish","to":{"name":"Done"}},{"id":"41","name":"Done","to":{"name":"Closed"}},
				{"id":"51","name":"Needs Analysis & Design","to":{"name":"Analysis & Design"}}]}`)
		case "POST /rest/api/3/issue/PROJ-1/transitions":
			w.WriteHeader(http.StatusNoContent)
		case "POST /rest/api/3/issue/PROJ-1/comment", "POST /rest/api/2/issue/PROJ-1/comment":
			w.WriteHeader(http.StatusCreated)
			io.WriteString(w, `{"id":"1"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, `{"errorMessages":["Issue does not exist or you do not have permission to see it."]}`)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

// count is how many requests the fake got.
func (f *writableJira) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.got)
}

// last returns the last request with method, and how many there were.
func (f *writableJira) last(method, path string) (sent, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out sent
	n := 0
	for _, s := range f.got {
		if s.Method == method && s.Path == path {
			out, n = s, n+1
		}
	}
	return out, n
}

func (f *writableJira) client() *Client {
	c := NewClient("acme.atlassian.net", "me@acme.com", "tok")
	c.BaseURL = f.URL
	return c
}

// asJSON is v as it goes over the wire, to compare with what was sent.
func asJSON(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	json.Unmarshal(b, &out)
	return out
}

func TestCreateIssue(t *testing.T) {
	ctx := context.Background()
	f := newWritableJira(t)
	c := f.client()

	is, err := c.CreateIssue(ctx, "proj", IssueFields{Summary: "Fix login\non Safari ", Description: "It **loops**.\n\n- Safari 17", Type: "Bug",
		Assignee: "Grace Hopper", Priority: "High", Labels: []string{"auth", " web ", "auth"}, Due: "2026-10-31", Parent: "proj-12"})
	if err != nil {
		t.Fatal(err)
	}
	if is.Key != "PROJ-24" || is.URL != f.URL+"/browse/PROJ-24" || is.Status != "In Progress" {
		t.Errorf("CreateIssue = %+v", is)
	}
	req, _ := f.last("POST", "/rest/api/3/issue")
	want := asJSON(t, map[string]any{"fields": map[string]any{
		"project": map[string]any{"key": "PROJ"}, "issuetype": map[string]any{"name": "Bug"}, "summary": "Fix login on Safari",
		"description": MarkdownADF("It **loops**.\n\n- Safari 17"), "assignee": map[string]any{"accountId": "acc-grace"},
		"priority": map[string]any{"name": "High"}, "labels": []string{"auth", "web"}, "duedate": "2026-10-31", "parent": map[string]any{"key": "PROJ-12"},
	}})
	if !reflect.DeepEqual(asJSON(t, req.Body), want) {
		t.Errorf("sent %v\nwant %v", req.Body, want)
	}
	search, _ := f.last("GET", "/rest/api/3/user/assignable/search")
	if search.Query.Get("project") != "PROJ" || search.Query.Get("issueKey") != "" {
		t.Errorf("assignee search = %v", search.Query)
	}

	// Only what is given is sent; the type is Task by default.
	if _, err := c.CreateIssue(ctx, "PROJ", IssueFields{Summary: "Write docs"}); err != nil {
		t.Fatal(err)
	}
	req, _ = f.last("POST", "/rest/api/3/issue")
	if want := asJSON(t, map[string]any{"fields": map[string]any{"project": map[string]any{"key": "PROJ"}, "issuetype": map[string]any{"name": "Task"},
		"summary": "Write docs"}}); !reflect.DeepEqual(asJSON(t, req.Body), want) {
		t.Errorf("sent %v\nwant %v", req.Body, want)
	}

	if _, err := c.CreateIssue(ctx, "PROJ", IssueFields{Summary: "x", Type: "Saga"}); err == nil || !strings.Contains(err.Error(), "issuetype: Specify a valid issue type") {
		t.Errorf("an invalid type: err = %v", err)
	}
	_, before := f.last("POST", "/rest/api/3/issue")
	for _, tc := range []struct {
		project string
		f       IssueFields
		want    string
	}{
		{"PROJ", IssueFields{Summary: " \n "}, "summary is required"},
		{"not a key", IssueFields{Summary: "x"}, "not a Jira project key"},
		{"PROJ", IssueFields{Summary: "x", Due: "31/10/2026"}, "like 2026-10-31"},
		{"PROJ", IssueFields{Summary: "x", Labels: []string{"two words"}}, "can't have spaces"},
		{"PROJ", IssueFields{Summary: "x", Parent: "epic"}, "not an issue key"},
		{"PROJ", IssueFields{Summary: "x", Assignee: "zed"}, `no one who can be assigned issues in PROJ matches "zed"`},
	} {
		if _, err := c.CreateIssue(ctx, tc.project, tc.f); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("CreateIssue(%q, %+v): err = %v, want %q", tc.project, tc.f, err, tc.want)
		}
	}
	if _, after := f.last("POST", "/rest/api/3/issue"); after != before {
		t.Errorf("refused issues reached Jira: %d", after-before)
	}
}

func TestUpdateIssue(t *testing.T) {
	ctx := context.Background()
	f := newWritableJira(t)
	c := f.client()

	for _, tc := range []struct {
		f    IssueFields
		want map[string]any
	}{
		{IssueFields{Summary: "New title"}, map[string]any{"summary": "New title"}},
		{IssueFields{Description: "Steps:\n1. open"}, map[string]any{"description": MarkdownADF("Steps:\n1. open")}},
		{IssueFields{Assignee: "me", Labels: []string{}}, map[string]any{"assignee": map[string]any{"accountId": "acc-me"}, "labels": []string{}}},
		{IssueFields{Assignee: "Unassigned", Due: "none"}, map[string]any{"assignee": nil, "duedate": nil}},
		{IssueFields{Assignee: "ada@acme.com", Priority: "Low"}, map[string]any{"assignee": map[string]any{"accountId": "acc-ada"}, "priority": map[string]any{"name": "Low"}}},
	} {
		is, err := c.UpdateIssue(ctx, "proj-1", tc.f)
		if err != nil || is.Key != "PROJ-1" || is.Summary != "Fix login" {
			t.Errorf("UpdateIssue(%+v) = %+v, %v", tc.f, is, err)
			continue
		}
		req, _ := f.last("PUT", "/rest/api/3/issue/PROJ-1")
		if want := asJSON(t, map[string]any{"fields": tc.want}); !reflect.DeepEqual(asJSON(t, req.Body), want) {
			t.Errorf("UpdateIssue(%+v) sent %v\nwant %v", tc.f, req.Body, want)
		}
	}
	search, _ := f.last("GET", "/rest/api/3/user/assignable/search")
	if search.Query.Get("issueKey") != "PROJ-1" || search.Query.Get("project") != "" || search.Query.Get("query") != "ada@acme.com" {
		t.Errorf("assignee search = %v", search.Query)
	}

	_, before := f.last("PUT", "/rest/api/3/issue/PROJ-1")
	for _, tc := range []struct {
		key  string
		f    IssueFields
		want string
	}{
		{"PROJ-1", IssueFields{}, "give what to change"},
		{"PROJ-1", IssueFields{Type: "Bug"}, "only when it is created"},
		{"../x", IssueFields{Summary: "x"}, "not an issue key"},
		{"PROJ-1", IssueFields{Assignee: "grace"}, `"grace" could be Grace Hopper, Grace Kelly <kelly@acme.com>: give their email`},
		{"PROJ-1", IssueFields{Assignee: "gra"}, `no one who can be assigned PROJ-1 is called "gra"; Jira found Grace Hopper, Grace Kelly.`},
		{"PROJ-1", IssueFields{Assignee: "Old Timer"}, `no one who can be assigned PROJ-1 matches "Old Timer"`},
	} {
		if _, err := c.UpdateIssue(ctx, tc.key, tc.f); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("UpdateIssue(%q, %+v): err = %v, want %q", tc.key, tc.f, err, tc.want)
		}
	}
	if _, after := f.last("PUT", "/rest/api/3/issue/PROJ-1"); after != before {
		t.Errorf("refused changes reached Jira: %d", after-before)
	}
	if _, err := c.UpdateIssue(ctx, "PROJ-403", IssueFields{Summary: "x"}); err == nil ||
		err.Error() != "Jira refused access (403): You do not have permission to edit issues in this project." {
		t.Errorf("403: err = %v", err)
	}
}

func TestTransitionIssue(t *testing.T) {
	ctx := context.Background()
	f := newWritableJira(t)
	c := f.client()

	// A transition's own name comes before a status of that name. Case and
	// spacing don't matter.
	for status, id := range map[string]string{"in review": "21", "Start Review": "21", "finish": "31", "done": "41", "Closed": "41",
		"Needs Analysis & Design": "51", "analysis  &  design": "51", " NEEDS analysis & design ": "51"} {
		is, err := c.TransitionIssue(ctx, "PROJ-1", status, "")
		if err != nil || is.Key != "PROJ-1" {
			t.Errorf("TransitionIssue(%q) = %+v, %v", status, is, err)
			continue
		}
		req, _ := f.last("POST", "/rest/api/3/issue/PROJ-1/transitions")
		if want := asJSON(t, map[string]any{"transition": map[string]any{"id": id}}); !reflect.DeepEqual(asJSON(t, req.Body), want) {
			t.Errorf("TransitionIssue(%q) sent %v, want %v", status, req.Body, want)
		}
	}
	if _, n := f.last("POST", "/rest/api/3/issue/PROJ-1/comment"); n != 0 {
		t.Errorf("%d comments without one asked for", n)
	}

	if _, err := c.TransitionIssue(ctx, "PROJ-1", "To Do", "Not ready: waiting on **OPS-9**."); err != nil {
		t.Fatal(err)
	}
	req, _ := f.last("POST", "/rest/api/3/issue/PROJ-1/transitions")
	cm, _ := f.last("POST", "/rest/api/3/issue/PROJ-1/comment")
	if req.Body["transition"].(map[string]any)["id"] != "11" ||
		!reflect.DeepEqual(asJSON(t, cm.Body), asJSON(t, map[string]any{"body": MarkdownADF("Not ready: waiting on **OPS-9**.")})) {
		t.Errorf("sent %v and the comment %v", req.Body, cm.Body)
	}

	_, moves := f.last("POST", "/rest/api/3/issue/PROJ-1/transitions")
	_, err := c.TransitionIssue(ctx, "PROJ-1", "Blocked", "")
	want := `PROJ-1 is in "In Progress" and can't move to "Blocked" from there; it can move to To Do (transition "Stop"), ` +
		`In Review (transition "Start review"), Done (transition "Finish"), Closed (transition "Done"), ` +
		`Analysis & Design (transition "Needs Analysis & Design")`
	if err == nil || err.Error() != want {
		t.Errorf("no such status: err = %v\nwant %s", err, want)
	}
	// An issue already in the status stays, without an error.
	if is, err := c.TransitionIssue(ctx, "PROJ-1", "in progress", ""); err != nil || is.Status != "In Progress" {
		t.Errorf("already there = %+v, %v", is, err)
	}
	if _, after := f.last("POST", "/rest/api/3/issue/PROJ-1/transitions"); after != moves {
		t.Errorf("%d moves that should not have been", after-moves)
	}
	for _, tc := range []struct{ key, status, want string }{
		{"PROJ-1", " ", "give the status"},
		{"nope", "Done", "not an issue key"},
		{"PROJ-9", "Done", "Issue does not exist"},
	} {
		if _, err := c.TransitionIssue(ctx, tc.key, tc.status, ""); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("TransitionIssue(%q, %q): err = %v, want %q", tc.key, tc.status, err, tc.want)
		}
	}
}

func TestWriteTools(t *testing.T) {
	ctx := context.Background()
	f := newWritableJira(t)
	cfg := ServerConfig{Client: f.client(), Site: "acme.atlassian.net", Projects: "PROJ"}

	out, err := cfg.call(ctx, "create_issue", json.RawMessage(`{"project":"PROJ","summary":"Fix login","issue_type":"Bug","labels":["auth"],"assignee":"me"}`))
	if is, ok := out.(Issue); err != nil || !ok || is.Key != "PROJ-24" {
		t.Errorf("create_issue = %+v, %v", out, err)
	}
	req, _ := f.last("POST", "/rest/api/3/issue")
	if want := asJSON(t, map[string]any{"fields": map[string]any{"project": map[string]any{"key": "PROJ"}, "issuetype": map[string]any{"name": "Bug"},
		"summary": "Fix login", "labels": []string{"auth"}, "assignee": map[string]any{"accountId": "acc-me"}}}); !reflect.DeepEqual(asJSON(t, req.Body), want) {
		t.Errorf("create_issue sent %v", req.Body)
	}
	// Labels left out don't change; an empty list removes them.
	if _, err := cfg.call(ctx, "update_issue", json.RawMessage(`{"key":"PROJ-1","due_date":"2026-11-01"}`)); err != nil {
		t.Fatal(err)
	}
	if req, _ := f.last("PUT", "/rest/api/3/issue/PROJ-1"); !reflect.DeepEqual(req.Body, map[string]any{"fields": map[string]any{"duedate": "2026-11-01"}}) {
		t.Errorf("update_issue sent %v", req.Body)
	}
	if _, err := cfg.call(ctx, "update_issue", json.RawMessage(`{"key":"PROJ-1","labels":[]}`)); err != nil {
		t.Fatal(err)
	}
	if req, _ := f.last("PUT", "/rest/api/3/issue/PROJ-1"); !reflect.DeepEqual(req.Body, map[string]any{"fields": map[string]any{"labels": []any{}}}) {
		t.Errorf("update_issue sent %v", req.Body)
	}
	if out, err := cfg.call(ctx, "transition_issue", json.RawMessage(`{"key":"PROJ-1","status":"In Review"}`)); err != nil || out.(Issue).Key != "PROJ-1" {
		t.Errorf("transition_issue = %+v, %v", out, err)
	}
	if out, err := cfg.call(ctx, "comment_on_issue", json.RawMessage(`{"key":"proj-1","body":"Done."}`)); err != nil ||
		out != (commented{Issue: "PROJ-1", URL: "https://acme.atlassian.net/browse/PROJ-1"}) {
		t.Errorf("comment_on_issue = %+v, %v", out, err)
	}
	if cm, _ := f.last("POST", "/rest/api/3/issue/PROJ-1/comment"); !reflect.DeepEqual(asJSON(t, cm.Body), asJSON(t, map[string]any{"body": MarkdownADF("Done.")})) {
		t.Errorf("comment_on_issue sent %v", cm.Body)
	}
	// Wiki markup goes as it is, through version 2 of the API.
	_, v3 := f.last("POST", "/rest/api/3/issue/PROJ-1/comment")
	wiki := "h2. Done\nThe form saves now:\n!shot.png|width=600!"
	if out, err := cfg.call(ctx, "comment_on_issue", json.RawMessage(`{"key":"PROJ-1","body":`+strconv.Quote(wiki)+`,"format":"Wiki"}`)); err != nil ||
		out != (commented{Issue: "PROJ-1", URL: "https://acme.atlassian.net/browse/PROJ-1"}) {
		t.Errorf("comment_on_issue in wiki markup = %+v, %v", out, err)
	}
	if cm, n := f.last("POST", "/rest/api/2/issue/PROJ-1/comment"); n != 1 || !reflect.DeepEqual(cm.Body, map[string]any{"body": wiki}) {
		t.Errorf("wiki comment sent %v (%d)", cm.Body, n)
	}
	if _, n := f.last("POST", "/rest/api/3/issue/PROJ-1/comment"); n != v3 {
		t.Error("a wiki comment went to version 3 of the API")
	}
	if err := f.client().AddWikiComment(ctx, "PROJ-1", "{code}x{code}"); err != nil {
		t.Error(err)
	}

	for _, tc := range []struct{ tool, args, want string }{
		{"create_issue", `{"summary":"x"}`, "project is required"},
		{"update_issue", `{"summary":"x"}`, "key is required"},
		{"update_issue", `{"key":"PROJ-1","issue_type":"Bug"}`, "give what to change"},
		{"comment_on_issue", `{"key":"PROJ-1","body":" "}`, "the comment is empty"},
		{"comment_on_issue", `{"key":"x","body":"hi"}`, "not an issue key"},
		{"comment_on_issue", `{"key":"PROJ-1","body":"hi","format":"html"}`, `the format is markdown or wiki, not "html"`},
		{"delete_issue", `{"key":"PROJ-1"}`, "unknown tool"},
	} {
		if _, err := cfg.call(ctx, tc.tool, json.RawMessage(tc.args)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s %s: err = %v, want %q", tc.tool, tc.args, err, tc.want)
		}
	}
}

// TestProjectLimit checks that the tools of an integration limited to some
// projects reach no other: searches find nothing else, and the tools refuse
// other projects' issues.
func TestProjectLimit(t *testing.T) {
	ctx := context.Background()
	limited := ServerConfig{Projects: "PROJ, OPS"}
	for jql, want := range map[string]string{
		"assignee = currentUser() AND resolution = Unresolved":         `project in ("PROJ", "OPS") AND (assignee = currentUser() AND resolution = Unresolved)`,
		"status = Done ORDER BY updated DESC":                          `project in ("PROJ", "OPS") AND (status = Done) ORDER BY updated DESC`,
		" order by rank":                                               `project in ("PROJ", "OPS") order by rank`,
		`summary ~ "order by x" AND labels = reorder order BY created`: `project in ("PROJ", "OPS") AND (summary ~ "order by x" AND labels = reorder) order BY created`,
		`summary ~ 'it\'s ORDER BY' OR project = FV`:                   `project in ("PROJ", "OPS") AND (summary ~ 'it\'s ORDER BY' OR project = FV)`,
	} {
		if got := limited.within(jql); got != want {
			t.Errorf("within(%q) = %q, want %q", jql, got, want)
		}
	}
	if got := (ServerConfig{}).within("project = FV"); got != "project = FV" {
		t.Errorf("within without projects = %q", got)
	}
	if _, err := NewConfig("acme.atlassian.net", "me@acme.com", "tok", "PROJ, not-a-key"); err == nil {
		t.Error("NewConfig took a project that isn't a key")
	}

	// PROJ-1, which the fake finds for any query, isn't OPS's.
	ops := ServerConfig{Client: testClient(t), Site: "acme.atlassian.net", Projects: "OPS"}
	out, err := ops.call(ctx, "search_issues", json.RawMessage(`{"jql":"assignee = currentUser()"}`))
	if res, ok := out.(SearchResult); err != nil || !ok || len(res.Issues) != 0 || res.JQL != `project in ("OPS") AND (assignee = currentUser())` {
		t.Errorf("search_issues = %+v, %v", out, err)
	}
	if out, err := ops.call(ctx, "list_projects", nil); err != nil || len(out.([]Project)) != 0 {
		t.Errorf("list_projects = %+v, %v", out, err)
	}
	// An issue moved to another project, by its old key, isn't shown either.
	if _, err := ops.call(ctx, "get_issue", json.RawMessage(`{"key":"OPS-70"}`)); err == nil || !strings.Contains(err.Error(), "PROJ-1: the project PROJ isn't one") {
		t.Errorf("get_issue of an issue moved to PROJ: err = %v", err)
	}

	f := newWritableJira(t)
	cfg := ServerConfig{Client: f.client(), Site: "acme.atlassian.net", Projects: "PROJ"}
	for _, tc := range []struct{ tool, args string }{
		{"get_issue", `{"key":"FV-12"}`},
		{"download_attachment", `{"key":"FV-12","attachment":"shot.png"}`},
		{"add_attachment", `{"key":"fv-12","path":"shot.png"}`},
		{"create_issue", `{"project":"fv","summary":"x"}`},
		{"create_issue", `{"project":"PROJ","summary":"x","parent":"FV-1"}`},
		{"update_issue", `{"key":"FV-12","summary":"x"}`},
		{"transition_issue", `{"key":"FV-12","status":"In Progress"}`},
		{"comment_on_issue", `{"key":"FV-12","body":"On it."}`},
	} {
		if _, err := cfg.call(ctx, tc.tool, json.RawMessage(tc.args)); err == nil || !strings.Contains(err.Error(), "the project FV isn't one this Jira integration may work on (only PROJ)") {
			t.Errorf("%s %s: err = %v", tc.tool, tc.args, err)
		}
	}
	if n := f.count(); n != 0 {
		t.Errorf("%d requests went to Jira for another project", n)
	}
}
