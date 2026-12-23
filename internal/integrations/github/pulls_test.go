package github

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
)

// fakePulls answers what following a branch's pull requests, reviewing and
// merging them asks GitHub, and records what was sent.
func fakePulls(t *testing.T) (*Client, *[]string) {
	t.Helper()
	var mu sync.Mutex
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		sent = append(sent, r.Method+" "+r.URL.Path+" "+string(body))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /repos/acme/web/pulls":
			if r.URL.Query().Get("head") != "acme:swarble/T-3-fix" || r.URL.Query().Get("state") != "all" {
				io.WriteString(w, `[]`)
				return
			}
			io.WriteString(w, `[{"number":7,"title":"Fix it","state":"open","draft":true,"user":{"login":"ada-bot"},"html_url":"https://github.com/acme/web/pull/7",
				"head":{"ref":"swarble/T-3-fix","sha":"abc"},"base":{"ref":"main"},"requested_reviewers":[{"login":"grace"}]},
				{"number":5,"title":"Old try","state":"closed","merged_at":null,"head":{"ref":"swarble/T-3-fix","sha":"def"},"base":{"ref":"main"}}]`)
		case "GET /repos/acme/web/pulls/7/reviews":
			io.WriteString(w, `[{"user":{"login":"bob"},"state":"CHANGES_REQUESTED"},{"user":{"login":"bob"},"state":"COMMENTED"},
				{"user":{"login":"eve"},"state":"APPROVED"},{"user":{"login":"eve"},"state":"DISMISSED"},{"user":{"login":"ann"},"state":"PENDING"}]`)
		case "GET /repos/acme/web/pulls/5/reviews":
			io.WriteString(w, `[]`)
		case "GET /repos/acme/web/commits/abc/check-runs":
			io.WriteString(w, `{"check_runs":[{"status":"completed","conclusion":"success"},{"status":"in_progress"}]}`)
		case "GET /repos/acme/web/commits/abc/status":
			io.WriteString(w, `{"state":"success","statuses":[{}]}`)
		case "POST /repos/acme/web/pulls/7/requested_reviewers":
			w.WriteHeader(http.StatusCreated)
			io.WriteString(w, `{}`)
		case "POST /repos/acme/web/pulls/7/reviews":
			io.WriteString(w, `{"user":{"login":"ada-bot"},"state":"APPROVED","body":"Looks good"}`)
		case "PUT /repos/acme/web/pulls/7/merge":
			var in struct {
				Method string `json:"merge_method"`
			}
			json.Unmarshal(body, &in)
			if in.Method == "squash" {
				w.WriteHeader(http.StatusMethodNotAllowed)
				io.WriteString(w, `{"message":"Squash merges are not allowed on this repository."}`)
				return
			}
			io.WriteString(w, `{"sha":"m1","merged":true}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, `{"message":"Not Found"}`)
		}
	}))
	t.Cleanup(srv.Close)
	c := NewClient("tok")
	c.BaseURL = srv.URL
	return c, &sent
}

func TestBranchPulls(t *testing.T) {
	c, _ := fakePulls(t)
	got, err := c.BranchPulls(context.Background(), "acme/web", "swarble/T-3-fix")
	if err != nil || len(got) != 2 {
		t.Fatalf("BranchPulls = %+v, %v", got, err)
	}
	pr := got[0]
	if pr.Number != 7 || !pr.Draft || pr.Head != "swarble/T-3-fix" || pr.User != "ada-bot" || !slices.Equal(pr.Requested, []string{"grace"}) || pr.Checks != "pending" {
		t.Errorf("pull request = %+v", pr)
	}
	// Bob's comment leaves his request for changes; Eve's approval was dismissed.
	if len(pr.Reviews) != 1 || pr.Reviews[0].Author != "bob" || pr.Reviews[0].State != "CHANGES_REQUESTED" {
		t.Errorf("reviews = %+v", pr.Reviews)
	}
	if got[1].State != "closed" || got[1].Merged || got[1].Checks != "" {
		t.Errorf("closed one = %+v", got[1])
	}
}

func TestReviewAndMerge(t *testing.T) {
	ctx := context.Background()
	c, sent := fakePulls(t)
	if err := c.RequestReviewers(ctx, "acme/web", 7, []string{"grace"}); err != nil {
		t.Errorf("RequestReviewers: %v", err)
	}
	if _, err := c.ReviewPullRequest(ctx, "acme/web", 7, "REQUEST_CHANGES", " ", nil); err == nil {
		t.Error("asking for changes without saying which worked")
	}
	if _, err := c.ReviewPullRequest(ctx, "acme/web", 7, "LGTM", "", nil); err == nil {
		t.Error("an unknown event worked")
	}
	rv, err := c.ReviewPullRequest(ctx, "acme/web", 7, "approve", "", []ReviewComment{{Path: "a.go", Line: 3, Body: "Nice"}})
	if err != nil || rv.State != "APPROVED" {
		t.Errorf("ReviewPullRequest = %+v, %v", rv, err)
	}
	// Squash isn't allowed there: it merges.
	m, err := c.MergePullRequest(ctx, "acme/web", 7, "")
	if err != nil || m.SHA != "m1" || m.Method != "merge" {
		t.Errorf("MergePullRequest = %+v, %v", m, err)
	}
	if _, err := c.MergePullRequest(ctx, "acme/web", 7, "squash"); err == nil {
		t.Error("a method the repository doesn't allow worked")
	}
	var merges int
	for _, s := range *sent {
		if len(s) > 3 && s[:3] == "PUT" {
			merges++
		}
	}
	if merges != 3 {
		t.Errorf("merge requests = %d, want 3", merges)
	}
}

func TestExtraTools(t *testing.T) {
	names := func(cfg ServerConfig) []string {
		var out []string
		for _, tool := range cfg.tools() {
			out = append(out, tool.Name)
		}
		return out
	}
	usual := names(ServerConfig{})
	if slices.Contains(usual, "review_pull_request") || slices.Contains(usual, "merge_pull_request") {
		t.Errorf("a run gets %v without leave", usual)
	}
	if got := names(ServerConfig{Allow: []string{AllowAsked}}); !slices.Contains(got, "review_pull_request") || !slices.Contains(got, "merge_pull_request") {
		t.Errorf("asked gets %v", got)
	}
	// Called without leave, a tool isn't there.
	c, _ := fakePulls(t)
	if _, err := (ServerConfig{Client: c}).call(context.Background(), "merge_pull_request", json.RawMessage(`{"repo":"acme/web","number":7}`)); err == nil {
		t.Error("merging without leave worked")
	}
	if got, err := (ServerConfig{Client: c, Allow: []string{AllowAsked}}).call(context.Background(), "merge_pull_request", json.RawMessage(`{"repo":"acme/web","number":7,"method":"merge"}`)); err != nil {
		t.Errorf("merging with leave = %+v, %v", got, err)
	}
}
