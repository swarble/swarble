package github

import (
	"bufio"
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
	"time"
)

func TestParseRepos(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"acme/web", "acme/web"},
		{" Acme/Web , acme/api ", "Acme/Web, acme/api"},
		{"https://github.com/acme/web.git", "acme/web"},
		{"github.com/acme/web", "acme/web"},
		{"https://www.github.com/acme/web/pull/3?x=1", "acme/web"},
		{"git@github.com:acme/my.repo_1.git", "acme/my.repo_1"},
		{"acme/web acme/WEB; ACME/web\nacme/api", "acme/web, acme/api"}, // duplicates ignoring case
		{"", ""},
	} {
		if got, err := ParseRepos(tc.in); err != nil || got != tc.want {
			t.Errorf("ParseRepos(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
	for _, bad := range []string{
		"acme", "acme/web/extra", "acme/..", "acme/.", "-acme/web", "ac_me/web", "acme/we b", "acme/" + strings.Repeat("x", 101),
		strings.Repeat("a", 40) + "/web", "https://gitlab.com/acme/web", "https://evil.example/acme/web", "acme/web, bad",
	} {
		if got, err := ParseRepos(bad); err == nil {
			t.Errorf("ParseRepos(%q) = %q, want an error", bad, got)
		}
	}
}

func TestNormalizeLogin(t *testing.T) {
	if got, err := NormalizeLogin("@Octo-Cat"); err != nil || got != "Octo-Cat" {
		t.Errorf("NormalizeLogin = %q, %v", got, err)
	}
	for _, bad := range []string{"", "-octo", "octo cat", "octo_cat", strings.Repeat("a", 40)} {
		if _, err := NormalizeLogin(bad); err == nil {
			t.Errorf("NormalizeLogin(%q) accepted", bad)
		}
	}
}

// fakeGitHub answers the endpoints the client uses, checking the token and
// headers. It records the pull requests and comments created, and the
// requests that open or change issues.
type fakeGitHub struct {
	*httptest.Server
	mu      sync.Mutex
	created []map[string]any
	issues  []issueWrite
	// queries are the queries of the requests that list or search issues.
	queries []url.Values
}

// issueWrite is a request that opened or changed an issue.
type issueWrite struct {
	Method, Path string
	Body         map[string]any
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	t.Helper()
	f := &fakeGitHub{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			io.WriteString(w, `{"message":"Bad credentials","documentation_url":"https://docs.github.com/rest"}`)
			return
		}
		if r.Header.Get("Accept") != "application/vnd.github+json" || r.Header.Get("X-GitHub-Api-Version") != "2022-11-28" || r.Header.Get("User-Agent") == "" {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"message":"missing headers"}`)
			return
		}
		q := r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /user":
			io.WriteString(w, `{"login":"octo","name":"Octo Cat","id":42}`)
		case "GET /user/repos":
			if q.Get("per_page") != "100" || q.Get("sort") != "pushed" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			io.WriteString(w, `[{"full_name":"acme/web","private":true,"description":null,"default_branch":"main","html_url":"https://github.com/acme/web"},
				{"full_name":"acme/api","private":false,"description":"The API","default_branch":"trunk","html_url":"https://github.com/acme/api"}]`)
		case "GET /repos/acme/web":
			io.WriteString(w, `{"full_name":"acme/web","private":true,"description":"Web app","default_branch":"main","html_url":"https://github.com/acme/web"}`)
		case "GET /repos/acme/forbidden":
			w.WriteHeader(http.StatusForbidden)
			io.WriteString(w, `{"message":"Resource not accessible by personal access token"}`)
		case "GET /repos/acme/web/pulls":
			if q.Get("state") != "all" && q.Get("state") != "open" || q.Get("sort") != "updated" || q.Get("direction") != "desc" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			io.WriteString(w, `[
				{"number":3,"title":"PROJ-12: Fix login","state":"open","draft":false,"merged_at":null,"user":{"login":"octo"},
				 "head":{"ref":"feature/PROJ-12-login"},"base":{"ref":"main"},"html_url":"https://github.com/acme/web/pull/3","body":"Fixes PROJ-12","created_at":"2026-09-30T10:00:00Z","updated_at":"2026-10-01T08:00:00Z"},
				{"number":2,"title":"Typo","state":"closed","merged_at":"2026-09-29T10:00:00Z","user":{"login":"grace"},"head":{"ref":"fix/typo"},"base":{"ref":"main"},"body":null},
				{"number":1,"title":"Follow-up","state":"open","draft":true,"user":null,"head":{"ref":"proj-12-followup"},"base":{"ref":"main"}}]`)
		case "GET /repos/acme/web/pulls/7":
			io.WriteString(w, `{"number":7,"title":"Add search","state":"open","user":{"login":"octo"},"head":{"ref":"feature/search"},"base":{"ref":"main"},
				"body":"`+strings.Repeat("x", 7000)+`","mergeable":true,"commits":2,"changed_files":3,"additions":40,"deletions":5,"comments":3,"review_comments":1}`)
		case "GET /repos/acme/web/pulls/7/reviews":
			io.WriteString(w, `[{"user":{"login":"rev"},"state":"CHANGES_REQUESTED","body":"Please add tests"},{"user":{"login":"rev"},"state":"COMMENTED","body":""}]`)
		case "GET /repos/acme/web/issues/7/comments":
			io.WriteString(w, `[{"user":{"login":"a"},"body":"first","created_at":"2026-09-01T00:00:00Z"},{"user":{"login":"b"},"body":"second"},{"user":{"login":"c"},"body":"third"}]`)
		case "GET /repos/acme/web/pulls/7/comments":
			if q.Get("direction") != "desc" || q.Get("per_page") != "2" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			io.WriteString(w, `[{"user":{"login":"rev"},"body":"Rename this","path":"search.go","line":12}]`)
		case "POST /repos/acme/web/pulls":
			var in map[string]any
			json.NewDecoder(r.Body).Decode(&in)
			if in["head"] == "exists" {
				w.WriteHeader(http.StatusUnprocessableEntity)
				io.WriteString(w, `{"message":"Validation Failed","errors":[{"resource":"PullRequest","code":"custom","message":"A pull request already exists for acme:exists."}]}`)
				return
			}
			f.mu.Lock()
			f.created = append(f.created, in)
			f.mu.Unlock()
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(map[string]any{"number": 8, "title": in["title"], "state": "open", "draft": in["draft"], "user": map[string]string{"login": "octo"},
				"head": map[string]any{"ref": in["head"]}, "base": map[string]any{"ref": in["base"]}, "html_url": "https://github.com/acme/web/pull/8", "body": in["body"]})
		case "GET /search/issues":
			f.mu.Lock()
			f.queries = append(f.queries, q)
			f.mu.Unlock()
			io.WriteString(w, `{"total_count":2,"items":[
				{"number":12,"title":"Login loops","state":"open","user":{"login":"grace"},"repository_url":"`+f.URL+`/repos/acme/web","html_url":"https://github.com/acme/web/issues/12"},
				{"number":4,"title":"A pull request","state":"open","pull_request":{"url":"x"},"repository_url":"`+f.URL+`/repos/acme/web"},
				{"number":5,"title":"Done","state":"closed","state_reason":"not_planned","repository_url":"`+f.URL+`/repos/acme/api"}]}`)
		case "GET /repos/acme/web/labels":
			io.WriteString(w, `[{"name":"bug","description":"Something is broken"},{"name":"good first issue","description":null}]`)
		case "GET /repos/acme/web/assignees":
			io.WriteString(w, `[{"login":"octo"},{"login":"grace"}]`)
		case "GET /repos/acme/web/issues":
			f.mu.Lock()
			f.queries = append(f.queries, q)
			f.mu.Unlock()
			if q.Get("state") != "all" && q.Get("state") != "open" || q.Get("direction") != "desc" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			io.WriteString(w, `[
				{"number":12,"title":"Login loops","state":"open","user":{"login":"grace"},"assignees":[{"login":"octo"}],"labels":[{"name":"bug"}],
				 "html_url":"https://github.com/acme/web/issues/12","body":"It loops on Safari","comments":0,"created_at":"2026-09-30T10:00:00Z","updated_at":"2026-10-01T08:00:00Z"},
				{"number":3,"title":"PROJ-12: Fix login","state":"open","user":{"login":"octo"},"pull_request":{"url":"x"}},
				{"number":9,"title":"Old","state":"closed","user":null,"body":null}]`)
		case "GET /repos/acme/web/issues/12":
			io.WriteString(w, `{"number":12,"title":"Login loops","state":"open","user":{"login":"grace"},"html_url":"https://github.com/acme/web/issues/12",
				"body":"It loops on Safari","comments":3}`)
		case "GET /repos/acme/web/issues/12/comments":
			io.WriteString(w, `[{"user":{"login":"a"},"body":"first"},{"user":{"login":"b"},"body":"second"},{"user":{"login":"c"},"body":"third"}]`)
		case "GET /repos/acme/web/issues/3":
			io.WriteString(w, `{"number":3,"title":"PROJ-12: Fix login","state":"open","user":{"login":"octo"},"pull_request":{"url":"x"}}`)
		case "POST /repos/acme/web/issues", "PATCH /repos/acme/web/issues/12", "PATCH /repos/acme/web/issues/3":
			var in map[string]any
			json.NewDecoder(r.Body).Decode(&in)
			f.mu.Lock()
			f.issues = append(f.issues, issueWrite{Method: r.Method, Path: r.URL.Path, Body: in})
			f.mu.Unlock()
			if as, _ := in["assignees"].([]any); len(as) > 0 && as[0] == "nobody" {
				w.WriteHeader(http.StatusUnprocessableEntity)
				io.WriteString(w, `{"message":"Validation Failed","errors":[{"value":"nobody","resource":"Issue","field":"assignees","code":"invalid"}]}`)
				return
			}
			out := map[string]any{"number": 12, "title": "Login loops", "state": "open", "user": map[string]string{"login": "grace"},
				"html_url": "https://github.com/acme/web/issues/12"}
			if r.Method == http.MethodPost {
				out["number"], out["html_url"], out["user"] = 13, "https://github.com/acme/web/issues/13", map[string]string{"login": "octo"}
				w.WriteHeader(http.StatusCreated)
			}
			for k, v := range in {
				switch k {
				case "labels":
					var labels []map[string]any
					for _, l := range v.([]any) {
						labels = append(labels, map[string]any{"name": l})
					}
					out[k] = labels
				case "assignees":
					var users []map[string]any
					for _, a := range v.([]any) {
						users = append(users, map[string]any{"login": a})
					}
					out[k] = users
				default:
					out[k] = v
				}
			}
			json.NewEncoder(w).Encode(out)
		case "POST /repos/acme/web/issues/7/comments", "POST /repos/acme/web/issues/12/comments":
			var in map[string]any
			json.NewDecoder(r.Body).Decode(&in)
			f.mu.Lock()
			f.created = append(f.created, in)
			f.mu.Unlock()
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(map[string]any{"user": map[string]string{"login": "octo"}, "body": in["body"], "html_url": "https://github.com/acme/web/pull/7#issuecomment-1"})
		default:
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, `{"message":"Not Found"}`)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func testClient(t *testing.T) (*Client, *fakeGitHub) {
	f := newFakeGitHub(t)
	c := NewClient("tok")
	c.BaseURL = f.URL
	return c, f
}

func TestClient(t *testing.T) {
	ctx := context.Background()
	c, fake := testClient(t)

	if a, err := c.User(ctx); err != nil || a.Login != "octo" || a.Name != "Octo Cat" || a.ID != 42 || a.NoreplyEmail != "42+octo@users.noreply.github.com" {
		t.Errorf("User = %+v, %v", a, err)
	}
	repos, err := c.Repos(ctx)
	if err != nil || len(repos) != 2 || repos[0] != (Repo{FullName: "acme/web", Private: true, DefaultBranch: "main", HTMLURL: "https://github.com/acme/web"}) ||
		repos[1].Description != "The API" {
		t.Errorf("Repos = %+v, %v", repos, err)
	}
	if r, err := c.Repo(ctx, "https://github.com/acme/web"); err != nil || r.DefaultBranch != "main" {
		t.Errorf("Repo = %+v, %v", r, err)
	}

	prs, err := c.PullRequests(ctx, "acme/web", "all", "proj-12", 10)
	if err != nil || len(prs) != 2 || prs[0].Number != 3 || prs[1].Number != 1 {
		t.Fatalf("PullRequests with head = %+v, %v", prs, err)
	}
	if p := prs[0]; p.Head != "feature/PROJ-12-login" || p.Base != "main" || p.User != "octo" || p.Merged || p.Body != "Fixes PROJ-12" ||
		p.HTMLURL != "https://github.com/acme/web/pull/3" || p.Updated != "2026-10-01T08:00:00Z" {
		t.Errorf("pull request = %+v", p)
	}
	if prs, err := c.PullRequests(ctx, "acme/web", "", "", 2); err != nil || len(prs) != 2 || !prs[1].Merged || prs[1].User != "grace" {
		t.Errorf("PullRequests = %+v, %v", prs, err)
	}
	if _, err := c.PullRequests(ctx, "acme/web", "merged", "", 2); err == nil {
		t.Error("an invalid state was accepted")
	}

	d, err := c.PullRequest(ctx, "acme/web", 7, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len([]rune(d.Body)) != 6001 || d.Mergeable == nil || !*d.Mergeable || d.ChangedFiles != 3 || d.CommentCount != 3 || d.ReviewCommentCount != 1 {
		t.Errorf("pull request 7 = %+v", d.PullRequest)
	}
	if len(d.Reviews) != 1 || d.Reviews[0].State != "CHANGES_REQUESTED" || d.Reviews[0].Body != "Please add tests" {
		t.Errorf("reviews = %+v", d.Reviews)
	}
	if len(d.Comments) != 2 || d.Comments[0].Body != "second" || d.Comments[1].Author != "c" {
		t.Errorf("comments = %+v", d.Comments)
	}
	if len(d.ReviewComments) != 1 || d.ReviewComments[0].Path != "search.go" || d.ReviewComments[0].Line != 12 {
		t.Errorf("review comments = %+v", d.ReviewComments)
	}

	pr, err := c.CreatePullRequest(ctx, "acme/web", "feature/proj-12", "", "PROJ-12: Fix login", "Fixes it", true)
	if err != nil || pr.Number != 8 || pr.Base != "main" || !pr.Draft || pr.HTMLURL == "" {
		t.Errorf("CreatePullRequest = %+v, %v", pr, err)
	}
	if got := fake.created[0]; got["base"] != "main" || got["head"] != "feature/proj-12" || got["draft"] != true || got["body"] != "Fixes it" {
		t.Errorf("sent %v", got)
	}
	for _, tc := range []struct{ head, base, want string }{
		{"main", "", "default branch"},
		{"acme:main", "develop", "default branch"},
		{"develop", "develop", "same branch"},
		{"", "", "required"},
		{"exists", "", "A pull request already exists for acme:exists."},
	} {
		if _, err := c.CreatePullRequest(ctx, "acme/web", tc.head, tc.base, "Title", "", false); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("CreatePullRequest(head %q, base %q): err = %v, want %q", tc.head, tc.base, err, tc.want)
		}
	}
	if len(fake.created) != 1 {
		t.Errorf("refused pull requests reached GitHub: %v", fake.created)
	}

	cm, err := c.CommentOnPullRequest(ctx, "acme/web", 7, "Done, thanks!")
	if err != nil || cm.Body != "Done, thanks!" || cm.Author != "octo" || !strings.Contains(cm.HTMLURL, "issuecomment") || fake.created[1]["body"] != "Done, thanks!" {
		t.Errorf("CommentOnPullRequest = %+v, %v", cm, err)
	}
	if _, err := c.CommentOnPullRequest(ctx, "acme/web", 7, "  "); err == nil {
		t.Error("an empty comment was sent")
	}
	if _, err := c.Repo(ctx, "../../user"); err == nil {
		t.Error("an invalid repository reached GitHub")
	}

	// Issues leave out the pull requests GitHub lists among them.
	issues, err := c.Issues(ctx, "acme/web", IssueFilter{State: "all", Limit: 10})
	if err != nil || len(issues) != 2 || issues[0].Number != 12 || issues[1].Number != 9 {
		t.Fatalf("Issues = %+v, %v", issues, err)
	}
	if is := issues[0]; is.Title != "Login loops" || is.User != "grace" || len(is.Assignees) != 1 || is.Assignees[0] != "octo" || len(is.Labels) != 1 ||
		is.Labels[0] != "bug" || is.Body != "It loops on Safari" || is.HTMLURL != "https://github.com/acme/web/issues/12" || is.PullRequest {
		t.Errorf("issue = %+v", is)
	}
	if _, err := c.Issues(ctx, "acme/web", IssueFilter{State: "merged"}); err == nil {
		t.Error("an invalid state was accepted")
	}
	// Filters: the token's own account for "me".
	if _, err := c.Issues(ctx, "acme/web", IssueFilter{Labels: []string{"bug", " Bug", "ui"}, Assignee: "me", Author: "@grace", Sort: "created"}); err != nil {
		t.Fatal(err)
	}
	if q := fake.queries[len(fake.queries)-1]; q.Get("labels") != "bug,ui" || q.Get("assignee") != "octo" || q.Get("creator") != "grace" ||
		q.Get("sort") != "created" || q.Get("state") != "open" {
		t.Errorf("filtered = %v", q)
	}
	for _, f := range []IssueFilter{{Sort: "votes"}, {Assignee: "not a login!"}, {Author: "none"}} {
		if _, err := c.Issues(ctx, "acme/web", f); err == nil {
			t.Errorf("%+v was accepted", f)
		}
	}
	// Search: in the repositories given, or those of the owners; without
	// the pull requests, each with its key.
	found, err := c.SearchIssues(ctx, []string{"acme/web", "acme/api"}, nil, IssueFilter{Text: " login   loop ", State: "all", Labels: []string{"good first issue"},
		Assignee: "none", Author: "me", Limit: 5})
	if err != nil || len(found) != 2 || found[0].Key != "acme/web#12" || found[1].Key != "acme/api#5" || found[1].StateReason != "not_planned" {
		t.Fatalf("SearchIssues = %+v, %v", found, err)
	}
	if q := fake.queries[len(fake.queries)-1]; q.Get("q") != `is:issue login loop label:"good first issue" no:assignee author:@me repo:acme/web repo:acme/api` ||
		q.Get("per_page") != "5" || q.Get("sort") != "updated" {
		t.Errorf("search = %v", q)
	}
	if _, err := c.SearchIssues(ctx, nil, []string{"acme"}, IssueFilter{Assignee: "octo"}); err != nil {
		t.Fatal(err)
	}
	if q := fake.queries[len(fake.queries)-1].Get("q"); q != "is:issue is:open assignee:octo user:acme" {
		t.Errorf("search = %q", q)
	}
	if _, err := c.SearchIssues(ctx, nil, nil, IssueFilter{}); err == nil {
		t.Error("a search of all of GitHub was sent")
	}
	if labels, err := c.Labels(ctx, "acme/web"); err != nil || len(labels) != 2 || labels[0].Description != "Something is broken" || labels[1].Name != "good first issue" {
		t.Errorf("Labels = %+v, %v", labels, err)
	}
	if logins, err := c.Assignees(ctx, "acme/web"); err != nil || len(logins) != 2 || logins[1] != "grace" {
		t.Errorf("Assignees = %v, %v", logins, err)
	}
	is, err := c.GetIssue(ctx, "acme/web", 12, 2)
	if err != nil || is.Title != "Login loops" || is.Body != "It loops on Safari" || is.State != "open" || is.CommentCount != 3 ||
		len(is.Comments) != 2 || is.Comments[0].Body != "second" {
		t.Errorf("GetIssue = %+v, %v", is, err)
	}
	if is, err := c.GetIssue(ctx, "acme/web", 12, 0); err != nil || is.Comments != nil {
		t.Errorf("GetIssue without comments = %+v, %v", is, err)
	}
	if _, err := c.GetIssue(ctx, "acme/web", 0, 0); err == nil {
		t.Error("issue 0 was read")
	}
	if cm, err := c.CommentOnIssue(ctx, "acme/web", 12, "**Fixed**"); err != nil || cm.Body != "**Fixed**" || fake.created[2]["body"] != "**Fixed**" {
		t.Errorf("CommentOnIssue = %+v, %v", cm, err)
	}
}

func TestIssueWrites(t *testing.T) {
	ctx := context.Background()
	c, fake := testClient(t)
	lastSent := func() issueWrite {
		t.Helper()
		if len(fake.issues) == 0 {
			t.Fatal("nothing reached GitHub")
		}
		return fake.issues[len(fake.issues)-1]
	}

	is, err := c.CreateIssue(ctx, "acme/web", IssueChange{Title: " Login\nloops ", Body: "It loops on **Safari**", Labels: []string{"bug", " Bug ", ""},
		Assignees: []string{"@octo", "Octo"}})
	if err != nil || is.Number != 13 || is.HTMLURL != "https://github.com/acme/web/issues/13" || is.State != "open" || len(is.Labels) != 1 || is.Assignees[0] != "octo" {
		t.Errorf("CreateIssue = %+v, %v", is, err)
	}
	if got := lastSent(); got.Method != "POST" || got.Path != "/repos/acme/web/issues" || !reflect.DeepEqual(got.Body, map[string]any{
		"title": "Login loops", "body": "It loops on **Safari**", "labels": []any{"bug"}, "assignees": []any{"octo"}}) {
		t.Errorf("sent %+v", got)
	}
	if _, err := c.CreateIssue(ctx, "acme/web", IssueChange{Title: "Docs"}); err != nil || !reflect.DeepEqual(lastSent().Body, map[string]any{"title": "Docs"}) {
		t.Errorf("only the title: sent %v, %v", lastSent().Body, err)
	}
	if _, err := c.CreateIssue(ctx, "acme/web", IssueChange{Title: "x", Assignees: []string{"nobody"}}); err == nil ||
		err.Error() != "GitHub could not do that (422): Validation Failed: assignees invalid." {
		t.Errorf("422: err = %v", err)
	}

	// Only what is given is sent; empty lists remove them all.
	for _, tc := range []struct {
		ch   IssueChange
		want map[string]any
	}{
		{IssueChange{State: "Closed"}, map[string]any{"state": "closed"}},
		{IssueChange{State: "open", Title: "Login loops on Safari"}, map[string]any{"state": "open", "title": "Login loops on Safari"}},
		{IssueChange{Labels: []string{}, Assignees: []string{}}, map[string]any{"labels": []any{}, "assignees": []any{}}},
		{IssueChange{Body: "New body"}, map[string]any{"body": "New body"}},
		{IssueChange{StateReason: "not_planned"}, map[string]any{"state": "closed", "state_reason": "not_planned"}},
		{IssueChange{State: "closed", StateReason: "Completed"}, map[string]any{"state": "closed", "state_reason": "completed"}},
	} {
		is, err := c.UpdateIssue(ctx, "acme/web", 12, tc.ch)
		if err != nil || is.Number != 12 {
			t.Errorf("UpdateIssue(%+v) = %+v, %v", tc.ch, is, err)
			continue
		}
		if got := lastSent(); got.Method != "PATCH" || got.Path != "/repos/acme/web/issues/12" || !reflect.DeepEqual(got.Body, tc.want) {
			t.Errorf("UpdateIssue(%+v) sent %+v, want %v", tc.ch, got, tc.want)
		}
	}
	if is, _ := c.UpdateIssue(ctx, "acme/web", 12, IssueChange{State: "closed"}); is.State != "closed" {
		t.Errorf("closed issue = %+v", is)
	}

	sent := len(fake.issues)
	for _, tc := range []struct {
		number int
		ch     IssueChange
		want   string
	}{
		{12, IssueChange{}, "give what to change"},
		{12, IssueChange{State: "merged"}, "open or closed"},
		{12, IssueChange{StateReason: "duplicate"}, "completed or not_planned"},
		{12, IssueChange{State: "open", StateReason: "completed"}, "leave it out to reopen it"},
		{12, IssueChange{Assignees: []string{"not a user"}}, "not a GitHub username"},
		{0, IssueChange{Title: "x"}, "issue number"},
		{3, IssueChange{State: "closed"}, "acme/web#3 is a pull request"},
	} {
		if _, err := c.UpdateIssue(ctx, "acme/web", tc.number, tc.ch); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("UpdateIssue(%d, %+v): err = %v, want %q", tc.number, tc.ch, err, tc.want)
		}
	}
	for _, tc := range []struct {
		ch   IssueChange
		want string
	}{
		{IssueChange{Title: " "}, "title is required"},
		{IssueChange{Title: "x", State: "closed"}, "a new issue is open"},
	} {
		if _, err := c.CreateIssue(ctx, "acme/web", tc.ch); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("CreateIssue(%+v): err = %v, want %q", tc.ch, err, tc.want)
		}
	}
	if len(fake.issues) != sent {
		t.Errorf("refused changes reached GitHub: %+v", fake.issues[sent:])
	}
}

func TestIssueKeys(t *testing.T) {
	for in, want := range map[string]string{"acme/web#12": "acme/web 12", "Acme/Web#3": "Acme/Web 3", "#7": " 7", " acme/api#1 ": "acme/api 1"} {
		repo, n, ok := ParseIssueKey(in)
		if got := repo + " " + strconv.Itoa(n); !ok || got != want {
			t.Errorf("ParseIssueKey(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "#", "#0", "#x", "acme#1", "acme/web/x#1", "acme/web# 1", "OPS-1", "https://github.com/acme/web#1"} {
		if IsIssueKey(bad) {
			t.Errorf("IsIssueKey(%q) = true", bad)
		}
	}
	for in, want := range map[string]string{"https://github.com/acme/web/issues/12": "acme/web 12 issue", "https://www.github.com/acme/web/pull/3/files": "acme/web 3 pull",
		"https://github.com/acme/web": "", "https://gitlab.com/acme/web/issues/1": "", "https://github.com/acme/web/issues/x": ""} {
		u, _ := url.Parse(in)
		repo, n, pull, ok := ParseIssueURL(u)
		kind := "issue"
		if pull {
			kind = "pull"
		}
		if got := repo + " " + strconv.Itoa(n) + " " + kind; ok != (want != "") || ok && got != want {
			t.Errorf("ParseIssueURL(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	if IssueKey("acme/web", 12) != "acme/web#12" || IssueURL("acme/web", 12) != "https://github.com/acme/web/issues/12" {
		t.Errorf("IssueKey, IssueURL = %q, %q", IssueKey("acme/web", 12), IssueURL("acme/web", 12))
	}
}

func TestErrors(t *testing.T) {
	ctx := context.Background()
	c, _ := testClient(t)
	bad := *c
	bad.Token = "wrong"
	if _, err := bad.User(ctx); err == nil || !strings.HasPrefix(err.Error(), "GitHub rejected the token (401)") {
		t.Errorf("wrong token: err = %v", err)
	}
	if _, err := c.Repo(ctx, "acme/forbidden"); err == nil || !strings.Contains(err.Error(), "(403): Resource not accessible by personal access token") {
		t.Errorf("403: err = %v", err)
	}
	if _, err := c.Repo(ctx, "acme/missing"); err == nil || !strings.Contains(err.Error(), "(404): Not Found") || !strings.Contains(err.Error(), "can't see it") {
		t.Errorf("404: err = %v", err)
	}
	if _, err := c.CreatePullRequest(ctx, "acme/web", "exists", "", "t", "", false); err == nil ||
		err.Error() != "GitHub could not do that (422): Validation Failed: A pull request already exists for acme:exists." {
		t.Errorf("422: err = %v", err)
	}
	limited := &APIError{Status: http.StatusForbidden, Message: "API rate limit exceeded for user ID 42"}
	if !strings.Contains(limited.Error(), "rate limit was reached") {
		t.Errorf("rate limit: %v", limited)
	}
}

func TestServe(t *testing.T) {
	c, fake := testClient(t)
	cfg := ServerConfig{Client: c, Repos: []string{"acme/web", "acme/forbidden"}}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- Serve(context.Background(), inR, outW, cfg) }()
	out := bufio.NewScanner(outR)
	out.Buffer(nil, 1<<20)

	send := func(msg string) {
		if _, err := io.WriteString(inW, msg+"\n"); err != nil {
			t.Fatal(err)
		}
	}
	recv := func() map[string]any {
		t.Helper()
		got := make(chan map[string]any, 1)
		go func() {
			var m map[string]any
			if out.Scan() {
				json.Unmarshal(out.Bytes(), &m)
			}
			got <- m
		}()
		select {
		case m := <-got:
			return m
		case <-time.After(5 * time.Second):
			t.Fatal("no response from the MCP server")
			return nil
		}
	}
	// call runs a tool and returns its text and whether it is an error.
	call := func(id int, tool, args string) (string, bool) {
		t.Helper()
		send(`{"jsonrpc":"2.0","id":` + strconv.Itoa(id) + `,"method":"tools/call","params":{"name":"` + tool + `","arguments":` + args + `}}`)
		r, _ := recv()["result"].(map[string]any)
		content, _ := r["content"].([]any)
		if len(content) != 1 {
			t.Fatalf("tools/call %s = %v", tool, r)
		}
		return content[0].(map[string]any)["text"].(string), r["isError"] == true
	}

	send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`)
	result, _ := recv()["result"].(map[string]any)
	info, _ := result["serverInfo"].(map[string]any)
	if result["protocolVersion"] != "2025-06-18" || info["name"] != "swarble-github" || !strings.Contains(result["instructions"].(string), "cannot merge") {
		t.Errorf("initialize = %v", result)
	}
	send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`) // no answer expected

	send(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	tools, _ := recv()["result"].(map[string]any)["tools"].([]any)
	var names []string
	for _, tool := range tools {
		tl := tool.(map[string]any)
		names = append(names, tl["name"].(string))
		if !strings.Contains(tl["description"].(string), "acme/web, acme/forbidden") {
			t.Errorf("%s description = %q", tl["name"], tl["description"])
		}
	}
	if strings.Join(names, " ") != "list_repositories list_pull_requests get_pull_request create_pull_request comment_on_pull_request search_issues list_issues get_issue "+
		"list_labels list_assignees comment_on_issue create_issue update_issue" {
		t.Errorf("tools = %v", names)
	}

	if text, isErr := call(3, "list_pull_requests", `{"repo":"Acme/Web","state":"all","head":"PROJ-12"}`); isErr ||
		!strings.Contains(text, `"number":3`) || !strings.Contains(text, `"number":1`) || strings.Contains(text, `"number":2`) {
		t.Errorf("list_pull_requests = %s", text)
	}
	if text, isErr := call(4, "list_pull_requests", `{"repo":"acme/api"}`); !isErr || !strings.Contains(text, "not one of the repositories") {
		t.Errorf("a repository outside the list: %s", text)
	}
	if text, isErr := call(5, "create_pull_request", `{"repo":"other/web","head":"x","title":"t"}`); !isErr || !strings.Contains(text, "not one of the repositories") {
		t.Errorf("create outside the list: %s", text)
	}
	if text, isErr := call(6, "create_pull_request", `{"repo":"acme/web","head":"main","title":"t"}`); !isErr || !strings.Contains(text, "default branch") {
		t.Errorf("create from the default branch: %s", text)
	}
	if text, isErr := call(7, "list_repositories", `{}`); isErr || !strings.Contains(text, `"full_name":"acme/web"`) ||
		!strings.Contains(text, `"default_branch":"main"`) || !strings.Contains(text, `"error":"GitHub refused access (403)`) {
		t.Errorf("list_repositories = %s", text)
	}
	if text, isErr := call(8, "merge_pull_request", `{"repo":"acme/web","number":7}`); !isErr || !strings.Contains(text, "unknown tool") {
		t.Errorf("merge = %s", text)
	}
	if text, isErr := call(9, "list_issues", `{"repo":"acme/web"}`); isErr || !strings.Contains(text, `"number":12`) || strings.Contains(text, `"number":3`) {
		t.Errorf("list_issues = %s", text)
	}
	if text, isErr := call(10, "get_issue", `{"repo":"acme/web","number":12,"comments":1}`); isErr || !strings.Contains(text, `"body":"third"`) {
		t.Errorf("get_issue = %s", text)
	}
	if text, isErr := call(11, "comment_on_issue", `{"repo":"acme/api","number":12,"body":"x"}`); !isErr || !strings.Contains(text, "not one of the repositories") {
		t.Errorf("comment outside the list: %s", text)
	}
	if text, isErr := call(12, "create_issue", `{"repo":"acme/web","title":"Login loops","labels":["bug"]}`); isErr ||
		!strings.Contains(text, `"number":13`) || !strings.Contains(text, `"labels":["bug"]`) {
		t.Errorf("create_issue = %s", text)
	}
	for id, args := range map[int]string{13: `{"repo":"acme/api","title":"x"}`, 14: `{"repo":"other/web","number":12,"state":"closed"}`} {
		tool := map[int]string{13: "create_issue", 14: "update_issue"}[id]
		if text, isErr := call(id, tool, args); !isErr || !strings.Contains(text, "not one of the repositories") {
			t.Errorf("%s outside the list: %s", tool, text)
		}
	}
	if text, isErr := call(15, "update_issue", `{"repo":"acme/web","number":12,"state":"closed","assignees":[]}`); isErr ||
		!strings.Contains(text, `"state":"closed"`) || strings.Contains(text, `"assignees"`) {
		t.Errorf("update_issue = %s", text)
	}
	if text, isErr := call(16, "update_issue", `{"repo":"acme/web","number":3,"state":"closed"}`); !isErr || !strings.Contains(text, "is a pull request") {
		t.Errorf("closing a pull request: %s", text)
	}
	// Search looks in the repositories it may work on, or in the one named.
	if text, isErr := call(17, "search_issues", `{"text":"login","assignee":"none"}`); isErr || !strings.Contains(text, `"key":"acme/web#12"`) {
		t.Errorf("search_issues = %s", text)
	}
	if q := fake.queries[len(fake.queries)-1].Get("q"); q != "is:issue login is:open no:assignee repo:acme/web repo:acme/forbidden" {
		t.Errorf("search = %q", q)
	}
	if text, isErr := call(18, "search_issues", `{"repo":"acme/api"}`); !isErr || !strings.Contains(text, "not one of the repositories") {
		t.Errorf("search outside the list: %s", text)
	}
	if text, isErr := call(19, "list_labels", `{"repo":"acme/web"}`); isErr || !strings.Contains(text, `"name":"bug"`) {
		t.Errorf("list_labels = %s", text)
	}
	if text, isErr := call(20, "update_issue", `{"repo":"acme/web","number":12,"state_reason":"not_planned"}`); isErr || !strings.Contains(text, `"state_reason":"not_planned"`) {
		t.Errorf("closing as not planned: %s", text)
	}

	inW.Close()
	if err := <-done; err != nil {
		t.Errorf("Serve = %v", err)
	}
}

