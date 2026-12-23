package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// PullStatus is where a pull request stands, as swarble follows the pull
// requests of a task's branch: its summary, the latest review of each
// reviewer, who is asked to review it and hasn't yet, and how its checks
// went.
type PullStatus struct {
	PullRequest
	// Reviews are each reviewer's latest review that decided something, or
	// commented; States are APPROVED, CHANGES_REQUESTED and COMMENTED.
	Reviews []Review `json:"reviews,omitempty"`
	// Requested are the logins asked to review it.
	Requested []string `json:"requested,omitempty"`
	// Checks is success, failure, pending, or "" when it has none.
	Checks string `json:"checks,omitempty"`
}

// BranchPulls returns the pull requests of branch, a branch of repo itself,
// most recently updated first (at most 10), with their reviews and checks.
func (c *Client) BranchPulls(ctx context.Context, repo, branch string) ([]PullStatus, error) {
	path, err := repoPath(repo)
	if err != nil {
		return nil, err
	}
	owner, _, _ := strings.Cut(repo, "/")
	var raw []struct {
		rawPull
		Head struct {
			Ref string `json:"ref"`
			SHA string `json:"sha"`
		} `json:"head"`
		RequestedReviewers []rawUser `json:"requested_reviewers"`
	}
	q := url.Values{"head": {owner + ":" + branch}, "state": {"all"}, "sort": {"updated"}, "direction": {"desc"}, "per_page": {"10"}}
	if err := c.do(ctx, http.MethodGet, path+"/pulls", q, nil, &raw); err != nil {
		return nil, err
	}
	out := []PullStatus{}
	for _, r := range raw {
		r.rawPull.Head.Ref = r.Head.Ref
		p := PullStatus{PullRequest: r.summary(0)}
		for _, u := range r.RequestedReviewers {
			p.Requested = append(p.Requested, u.Login)
		}
		if p.Reviews, err = c.latestReviews(ctx, path, r.Number); err != nil {
			return nil, err
		}
		if r.Head.SHA != "" && p.State == "open" {
			if p.Checks, err = c.checks(ctx, path, r.Head.SHA); err != nil {
				return nil, err
			}
		}
		out = append(out, p)
	}
	return out, nil
}

// latestReviews returns the latest review of each reviewer of pull request
// number that approved it, asked for changes or commented, in the order
// they came.
func (c *Client) latestReviews(ctx context.Context, path string, number int) ([]Review, error) {
	var raw []struct {
		User        *rawUser `json:"user"`
		State       string   `json:"state"`
		SubmittedAt string   `json:"submitted_at"`
	}
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("%s/pulls/%d/reviews", path, number), url.Values{"per_page": {"100"}}, nil, &raw); err != nil {
		return nil, err
	}
	var out []Review
	for _, rv := range raw {
		if rv.State != "APPROVED" && rv.State != "CHANGES_REQUESTED" && rv.State != "COMMENTED" && rv.State != "DISMISSED" {
			continue
		}
		login := rv.User.login()
		i := slices.IndexFunc(out, func(o Review) bool { return o.Author == login })
		if i >= 0 && rv.State == "COMMENTED" && out[i].State != "COMMENTED" {
			continue // a comment after a decision leaves the decision standing
		}
		if i >= 0 {
			out = slices.Delete(out, i, i+1)
		}
		out = append(out, Review{Author: login, State: rv.State, Submitted: rv.SubmittedAt})
	}
	// A dismissed review decides nothing.
	return slices.DeleteFunc(out, func(r Review) bool { return r.State == "DISMISSED" }), nil
}

// checks sums up the check runs and commit statuses of commit sha: failure
// if any failed, pending while any runs, success if all passed, "" for none.
func (c *Client) checks(ctx context.Context, path, sha string) (string, error) {
	var runs struct {
		CheckRuns []struct {
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
		} `json:"check_runs"`
	}
	if err := c.do(ctx, http.MethodGet, path+"/commits/"+url.PathEscape(sha)+"/check-runs", url.Values{"per_page": {"100"}}, nil, &runs); err != nil {
		return "", err
	}
	var status struct {
		State    string `json:"state"`
		Statuses []any  `json:"statuses"`
	}
	if err := c.do(ctx, http.MethodGet, path+"/commits/"+url.PathEscape(sha)+"/status", nil, nil, &status); err != nil {
		return "", err
	}
	failed, pending, found := false, false, false
	for _, r := range runs.CheckRuns {
		found = true
		switch {
		case r.Status != "completed":
			pending = true
		case r.Conclusion == "failure" || r.Conclusion == "timed_out" || r.Conclusion == "cancelled" || r.Conclusion == "action_required":
			failed = true
		}
	}
	if len(status.Statuses) > 0 {
		found = true
		switch status.State {
		case "failure", "error":
			failed = true
		case "pending":
			pending = true
		}
	}
	switch {
	case failed:
		return "failure", nil
	case pending:
		return "pending", nil
	case found:
		return "success", nil
	}
	return "", nil
}

// RequestReviewers asks the people with logins to review pull request
// number.
func (c *Client) RequestReviewers(ctx context.Context, repo string, number int, logins []string) error {
	path, err := repoPath(repo)
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodPost, fmt.Sprintf("%s/pulls/%d/requested_reviewers", path, number), nil, map[string]any{"reviewers": logins}, nil)
}

// ReviewComment is a comment of a review on a line of a pull request's
// changes: Line in the file Path as it is after them.
type ReviewComment struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Body string `json:"body"`
}

// ReviewPullRequest reviews pull request number: event is APPROVE,
// REQUEST_CHANGES or COMMENT, body what the review says, and comments its
// comments on lines.
func (c *Client) ReviewPullRequest(ctx context.Context, repo string, number int, event, body string, comments []ReviewComment) (Review, error) {
	path, err := repoPath(repo)
	if err != nil {
		return Review{}, err
	}
	event = strings.ToUpper(strings.TrimSpace(event))
	switch {
	case number <= 0:
		return Review{}, errors.New("number must be a pull request number, like 12")
	case event != "APPROVE" && event != "REQUEST_CHANGES" && event != "COMMENT":
		return Review{}, errors.New("event must be APPROVE, REQUEST_CHANGES or COMMENT")
	case event != "APPROVE" && strings.TrimSpace(body) == "":
		return Review{}, errors.New("say in body what the review asks for")
	}
	in := map[string]any{"event": event, "body": clip(body, maxCommentText)}
	if len(comments) > 0 {
		in["comments"] = comments
	}
	var raw struct {
		User        *rawUser `json:"user"`
		State       string   `json:"state"`
		Body        string   `json:"body"`
		SubmittedAt string   `json:"submitted_at"`
	}
	if err := c.do(ctx, http.MethodPost, fmt.Sprintf("%s/pulls/%d/reviews", path, number), nil, in, &raw); err != nil {
		return Review{}, err
	}
	return Review{Author: raw.User.login(), State: raw.State, Body: clip(raw.Body, 1500), Submitted: raw.SubmittedAt}, nil
}

// Merged is a pull request merged: the commit it made.
type Merged struct {
	SHA    string `json:"sha"`
	Method string `json:"method"`
}

// MergePullRequest merges pull request number with method (merge, squash
// or rebase); without one, the first of squash, merge and rebase that the
// repository allows.
func (c *Client) MergePullRequest(ctx context.Context, repo string, number int, method string) (Merged, error) {
	path, err := repoPath(repo)
	if err != nil {
		return Merged{}, err
	}
	if number <= 0 {
		return Merged{}, errors.New("number must be a pull request number, like 12")
	}
	methods := []string{"squash", "merge", "rebase"}
	if method = strings.ToLower(strings.TrimSpace(method)); method != "" {
		if !slices.Contains(methods, method) {
			return Merged{}, errors.New("method must be merge, squash or rebase")
		}
		methods = []string{method}
	}
	for i, m := range methods {
		var out struct {
			SHA string `json:"sha"`
		}
		err = c.do(ctx, http.MethodPut, fmt.Sprintf("%s/pulls/%d/merge", path, number), nil, map[string]any{"merge_method": m}, &out)
		var ae *APIError
		// 405 is a method the repository doesn't allow: try the next one.
		if errors.As(err, &ae) && ae.Status == http.StatusMethodNotAllowed && strings.Contains(strings.ToLower(ae.Message), "not allowed") && i < len(methods)-1 {
			continue
		}
		if err != nil {
			return Merged{}, err
		}
		return Merged{SHA: out.SHA, Method: m}, nil
	}
	return Merged{}, err
}
