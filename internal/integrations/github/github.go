// Package github works with GitHub's REST API as the owner of an access
// token. It backs the GitHub integration: Swarble uses it to test the
// settings, and serves its MCP server (NewServer) to the agents that use
// GitHub. It can read repositories, issues and pull requests, open, change
// and close issues, open pull requests and comment on issues and pull
// requests, and review and merge pull requests (pulls.go); it has no way to
// close a pull request or delete anything.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/swarble/swarble/internal/i18n"
)

// Keys of the integration's values.
const (
	FieldToken       = "token"
	FieldAccount     = "account"
	FieldRepos       = "repos"
	FieldCommitEmail = "commit_email"
)

// APIURL is GitHub's REST API. Swarble only ever talks to it, never to a
// host from the settings.
const APIURL = "https://api.github.com"

var (
	loginPattern = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`)
	namePattern  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
)

// NormalizeLogin checks a GitHub account name, without a leading @.
func NormalizeLogin(s string) (string, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "@")
	if !loginPattern.MatchString(s) {
		return "", i18n.Errorf("enter a GitHub username, like octocat")
	}
	return s, nil
}

// ParseRepo reads one repository as owner/name. GitHub links work too:
// "https://github.com/acme/web.git", "github.com/acme/web/pull/3" and
// "git@github.com:acme/web.git" all give "acme/web". The case is kept as
// typed.
func ParseRepo(s string) (string, error) {
	in := strings.TrimSpace(s)
	bad := i18n.Errorf("%q is not a GitHub repository like acme/web", in)
	r, link := cutPrefixFold(in, "git@github.com:")
	if !link {
		rest, scheme := cutPrefixFold(in, "https://")
		if !scheme {
			rest, scheme = cutPrefixFold(in, "http://")
		}
		rest, _ = cutPrefixFold(rest, "www.")
		if after, ok := cutPrefixFold(rest, "github.com/"); ok {
			r, link = after, true
		} else if scheme {
			return "", bad // a link to another site
		}
	}
	if i := strings.IndexAny(r, "?#"); i >= 0 && link {
		r = r[:i]
	}
	parts := strings.Split(strings.TrimSuffix(r, "/"), "/")
	if link && len(parts) > 2 {
		parts = parts[:2] // …/acme/web/pull/3
	}
	if len(parts) != 2 {
		return "", bad
	}
	owner, name := parts[0], strings.TrimSuffix(parts[1], ".git")
	if !loginPattern.MatchString(owner) || !namePattern.MatchString(name) || name == "." || name == ".." {
		return "", bad
	}
	return owner + "/" + name, nil
}

// cutPrefixFold is strings.CutPrefix, ignoring case.
func cutPrefixFold(s, prefix string) (string, bool) {
	if len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix) {
		return s[len(prefix):], true
	}
	return s, false
}

// parseRepos reads repositories separated by commas, semicolons, spaces or
// new lines, without duplicates (GitHub names are case-insensitive).
func parseRepos(s string) ([]string, error) {
	var out []string
	for _, item := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n' }) {
		r, err := ParseRepo(item)
		if err != nil {
			return nil, err
		}
		if !containsFold(out, r) {
			out = append(out, r)
		}
	}
	if len(out) > 100 {
		return nil, i18n.Errorf("at most 100 repositories")
	}
	return out, nil
}

// ParseRepos reads repositories (owner/name or GitHub links) and returns them
// comma-separated: "acme/web https://github.com/acme/api.git" →
// "acme/web, acme/api".
func ParseRepos(s string) (string, error) {
	repos, err := parseRepos(s)
	return strings.Join(repos, ", "), err
}

func containsFold(list []string, s string) bool {
	for _, v := range list {
		if strings.EqualFold(v, s) {
			return true
		}
	}
	return false
}

// Client calls GitHub's REST API with an access token.
type Client struct {
	// BaseURL is APIURL; tests point it elsewhere.
	BaseURL string
	Token   string
	HTTP    *http.Client
}

func NewClient(token string) *Client {
	return &Client{BaseURL: APIURL, Token: token, HTTP: &http.Client{Timeout: 30 * time.Second}}
}

// APIError is a non-success response from GitHub.
type APIError struct {
	Status int
	// Message is GitHub's message, with the first of its detailed errors.
	Message string
}

// Error says e in English, for the agents.
func (e *APIError) Error() string { return e.said().Error() }

// said is e as people read it, in their language (see i18n.Errorf).
func (e *APIError) said() error {
	msg := e.Message
	if msg == "" {
		msg = http.StatusText(e.Status)
	}
	switch {
	case e.Status == http.StatusUnauthorized:
		return i18n.Errorf("GitHub rejected the token (401). It may have expired or been revoked: check it in Swarble's Settings → Integrations.")
	case e.Status == http.StatusTooManyRequests || e.Status == http.StatusForbidden && strings.Contains(strings.ToLower(msg), "rate limit"):
		return i18n.Errorf("GitHub's rate limit was reached (%d): %s. Try again later.", e.Status, msg)
	case e.Status == http.StatusForbidden:
		return i18n.Errorf("GitHub refused access (403): %s. The token may lack a permission this needs (Contents, Issues or Pull requests: "+
			"Read and write) or access to this repository.", msg)
	case e.Status == http.StatusNotFound:
		return i18n.Errorf("GitHub found nothing there (404): %s. Either it doesn't exist or the token can't see it; a fine-grained token "+
			"only reaches the repositories it was given.", msg)
	case e.Status == http.StatusUnprocessableEntity:
		return i18n.Errorf("GitHub could not do that (422): %s.", msg)
	}
	return i18n.Errorf("GitHub returned %d: %s", e.Status, msg)
}

// Translatable is err as people read it in their language (see i18n.Text),
// for the connection test: an *APIError as the message it says, and any
// other error as it is.
func Translatable(err error) error {
	if e, ok := err.(*APIError); ok {
		return e.said()
	}
	return err
}

// do sends a request to path (with query) and decodes the JSON response into
// out. A non-nil body is sent as JSON.
func (c *Client) do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	u := strings.TrimRight(c.BaseURL, "/") + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reqBody = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, reqBody)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "swarble")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	res, err := hc.Do(req)
	if err != nil {
		return i18n.Errorf("could not reach GitHub: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return &APIError{Status: res.StatusCode, Message: errorMessage(res.Body)}
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(out)
}

// errorMessage extracts GitHub's error text: {"message": "...", "errors":
// [{"message": "..."} or {"field": "...", "code": "..."}]}.
func errorMessage(body io.Reader) string {
	var e struct {
		Message string `json:"message"`
		Errors  []struct {
			Message string `json:"message"`
			Field   string `json:"field"`
			Code    string `json:"code"`
		} `json:"errors"`
	}
	raw, _ := io.ReadAll(io.LimitReader(body, 64<<10))
	if json.Unmarshal(raw, &e) != nil {
		return strings.TrimSpace(string(raw[:min(len(raw), 300)]))
	}
	msg := e.Message
	if len(e.Errors) > 0 {
		detail := e.Errors[0].Message
		if detail == "" {
			detail = strings.TrimSpace(e.Errors[0].Field + " " + e.Errors[0].Code)
		}
		if detail != "" {
			msg = strings.TrimSuffix(msg, ".") + ": " + detail
		}
	}
	return strings.TrimSuffix(msg, ".")
}

// Account is the GitHub account a token belongs to.
type Account struct {
	Login string `json:"login"`
	Name  string `json:"name"`
	ID    int64  `json:"id"`
	// NoreplyEmail is the account's GitHub no-reply address, for commits
	// that shouldn't show a personal email.
	NoreplyEmail string `json:"noreply_email"`
}

// User returns the account the token belongs to.
func (c *Client) User(ctx context.Context) (Account, error) {
	var u struct {
		Login string `json:"login"`
		Name  string `json:"name"`
		ID    int64  `json:"id"`
	}
	if err := c.do(ctx, http.MethodGet, "/user", nil, nil, &u); err != nil {
		return Account{}, err
	}
	return Account{Login: u.Login, Name: u.Name, ID: u.ID, NoreplyEmail: fmt.Sprintf("%d+%s@users.noreply.github.com", u.ID, u.Login)}, nil
}

// Repo is a repository.
type Repo struct {
	FullName      string `json:"full_name"`
	Private       bool   `json:"private"`
	Description   string `json:"description"`
	DefaultBranch string `json:"default_branch"`
	HTMLURL       string `json:"html_url"`
}

// rawRepo is the part of GitHub's repository JSON that is read.
type rawRepo struct {
	FullName      string  `json:"full_name"`
	Private       bool    `json:"private"`
	Description   *string `json:"description"`
	DefaultBranch string  `json:"default_branch"`
	HTMLURL       string  `json:"html_url"`
}

func (r rawRepo) repo() Repo {
	d := ""
	if r.Description != nil {
		d = clip(*r.Description, 300)
	}
	return Repo{FullName: r.FullName, Private: r.Private, Description: d, DefaultBranch: r.DefaultBranch, HTMLURL: r.HTMLURL}
}

// Repos lists the repositories the token can reach, most recently pushed
// first (at most 100).
func (c *Client) Repos(ctx context.Context) ([]Repo, error) {
	var raw []rawRepo
	if err := c.do(ctx, http.MethodGet, "/user/repos", url.Values{"per_page": {"100"}, "sort": {"pushed"}}, nil, &raw); err != nil {
		return nil, err
	}
	out := []Repo{}
	for _, r := range raw {
		out = append(out, r.repo())
	}
	return out, nil
}

// repoPath checks repo (owner/name) and returns its API path.
func repoPath(repo string) (string, error) {
	r, err := ParseRepo(repo)
	if err != nil {
		return "", err
	}
	owner, name, _ := strings.Cut(r, "/")
	return "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name), nil
}

// Repo returns one repository (owner/name).
func (c *Client) Repo(ctx context.Context, repo string) (Repo, error) {
	path, err := repoPath(repo)
	if err != nil {
		return Repo{}, err
	}
	var raw rawRepo
	if err := c.do(ctx, http.MethodGet, path, nil, nil, &raw); err != nil {
		return Repo{}, err
	}
	return raw.repo(), nil
}

// PullRequest is the summary of a pull request that tools return.
type PullRequest struct {
	Number  int    `json:"number"`
	Title   string `json:"title"`
	State   string `json:"state"` // open or closed
	Draft   bool   `json:"draft"`
	Merged  bool   `json:"merged"`
	User    string `json:"user"`
	Head    string `json:"head"` // the branch with the changes
	Base    string `json:"base"` // the branch they would go into
	HTMLURL string `json:"html_url"`
	Body    string `json:"body,omitempty"`
	Created string `json:"created_at"`
	Updated string `json:"updated_at"`
}

// PullRequestDetail adds what get_pull_request shows on top of the summary.
type PullRequestDetail struct {
	PullRequest
	Mergeable          *bool     `json:"mergeable,omitempty"` // unknown while GitHub computes it
	Commits            int       `json:"commits"`
	ChangedFiles       int       `json:"changed_files"`
	Additions          int       `json:"additions"`
	Deletions          int       `json:"deletions"`
	CommentCount       int       `json:"comment_count"`
	ReviewCommentCount int       `json:"review_comment_count"`
	Reviews            []Review  `json:"latest_reviews,omitempty"`
	Comments           []Comment `json:"latest_comments,omitempty"`
	ReviewComments     []Comment `json:"latest_review_comments,omitempty"`
}

// Review is a review of a pull request: approved, changes requested or
// commented.
type Review struct {
	Author    string `json:"author"`
	State     string `json:"state"`
	Body      string `json:"body,omitempty"`
	Submitted string `json:"submitted_at,omitempty"`
}

// Comment is a comment on a pull request's conversation or, with Path, on a
// line of its changes.
type Comment struct {
	Author  string `json:"author"`
	Created string `json:"created_at"`
	Body    string `json:"body"`
	Path    string `json:"path,omitempty"`
	Line    int    `json:"line,omitempty"`
	HTMLURL string `json:"html_url,omitempty"`
}

type rawUser struct {
	Login string `json:"login"`
}

func (u *rawUser) login() string {
	if u == nil {
		return ""
	}
	return u.Login
}

// rawPull is the part of GitHub's pull request JSON that is read.
type rawPull struct {
	Number   int      `json:"number"`
	Title    string   `json:"title"`
	State    string   `json:"state"`
	Draft    bool     `json:"draft"`
	MergedAt *string  `json:"merged_at"`
	User     *rawUser `json:"user"`
	Head     struct {
		Ref string `json:"ref"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
	HTMLURL        string  `json:"html_url"`
	Body           *string `json:"body"`
	CreatedAt      string  `json:"created_at"`
	UpdatedAt      string  `json:"updated_at"`
	Mergeable      *bool   `json:"mergeable"`
	Commits        int     `json:"commits"`
	ChangedFiles   int     `json:"changed_files"`
	Additions      int     `json:"additions"`
	Deletions      int     `json:"deletions"`
	Comments       int     `json:"comments"`
	ReviewComments int     `json:"review_comments"`
}

// summary turns GitHub's JSON into a PullRequest with the body clipped to
// bodyLen characters.
func (r rawPull) summary(bodyLen int) PullRequest {
	body := ""
	if r.Body != nil {
		body = clip(strings.TrimSpace(*r.Body), bodyLen)
	}
	return PullRequest{Number: r.Number, Title: r.Title, State: r.State, Draft: r.Draft, Merged: r.MergedAt != nil,
		User: r.User.login(), Head: r.Head.Ref, Base: r.Base.Ref, HTMLURL: r.HTMLURL, Body: body, Created: r.CreatedAt, Updated: r.UpdatedAt}
}

// PullRequests lists a repository's pull requests in state (open, closed or
// all), most recently updated first, up to limit (at most 100). If head is
// set, only those whose head branch contains it (ignoring case) are listed,
// so "PROJ-12" finds the branch feature/proj-12-login.
func (c *Client) PullRequests(ctx context.Context, repo, state, head string, limit int) ([]PullRequest, error) {
	path, err := repoPath(repo)
	if err != nil {
		return nil, err
	}
	switch state {
	case "":
		state = "open"
	case "open", "closed", "all":
	default:
		return nil, fmt.Errorf("state must be open, closed or all, not %q", state)
	}
	limit = min(max(limit, 1), 100)
	head = strings.ToLower(strings.TrimSpace(head))
	perPage, pages := limit, 1
	if head != "" {
		perPage, pages = 100, 5 // filtered here, so look further
	}
	out := []PullRequest{}
	for page := 1; page <= pages && len(out) < limit; page++ {
		var raw []rawPull
		q := url.Values{"state": {state}, "sort": {"updated"}, "direction": {"desc"}, "per_page": {strconv.Itoa(perPage)}, "page": {strconv.Itoa(page)}}
		if err := c.do(ctx, http.MethodGet, path+"/pulls", q, nil, &raw); err != nil {
			return nil, err
		}
		for _, r := range raw {
			if (head == "" || strings.Contains(strings.ToLower(r.Head.Ref), head)) && len(out) < limit {
				out = append(out, r.summary(300))
			}
		}
		if len(raw) < perPage {
			break
		}
	}
	return out, nil
}

// PullRequest returns one pull request with its latest reviews and its
// latest comments (up to comments of each kind).
func (c *Client) PullRequest(ctx context.Context, repo string, number, comments int) (PullRequestDetail, error) {
	path, err := repoPath(repo)
	if err != nil {
		return PullRequestDetail{}, err
	}
	if number <= 0 {
		return PullRequestDetail{}, errors.New("number must be a pull request number, like 12")
	}
	pr := fmt.Sprintf("%s/pulls/%d", path, number)
	var r rawPull
	if err := c.do(ctx, http.MethodGet, pr, nil, nil, &r); err != nil {
		return PullRequestDetail{}, err
	}
	d := PullRequestDetail{PullRequest: r.summary(6000), Mergeable: r.Mergeable, Commits: r.Commits, ChangedFiles: r.ChangedFiles,
		Additions: r.Additions, Deletions: r.Deletions, CommentCount: r.Comments, ReviewCommentCount: r.ReviewComments}
	if comments <= 0 {
		return d, nil
	}

	var reviews []struct {
		User        *rawUser `json:"user"`
		State       string   `json:"state"`
		Body        string   `json:"body"`
		SubmittedAt string   `json:"submitted_at"`
	}
	if err := c.do(ctx, http.MethodGet, pr+"/reviews", url.Values{"per_page": {"100"}}, nil, &reviews); err != nil {
		return d, err
	}
	for _, rv := range reviews {
		// A review with comments only on lines has no body; its comments
		// are among the review comments.
		if rv.State == "COMMENTED" && strings.TrimSpace(rv.Body) == "" || rv.State == "PENDING" {
			continue
		}
		d.Reviews = append(d.Reviews, Review{Author: rv.User.login(), State: rv.State, Body: clip(strings.TrimSpace(rv.Body), 1500), Submitted: rv.SubmittedAt})
	}
	d.Reviews = last(d.Reviews, comments)

	if d.Comments, err = c.latestComments(ctx, path, number, r.Comments, comments); err != nil {
		return d, err
	}
	if r.ReviewComments > 0 {
		var got []rawComment
		q := url.Values{"sort": {"created"}, "direction": {"desc"}, "per_page": {strconv.Itoa(comments)}}
		if err := c.do(ctx, http.MethodGet, pr+"/comments", q, nil, &got); err != nil {
			return d, err
		}
		for i := len(got) - 1; i >= 0; i-- { // oldest first, like the others
			d.ReviewComments = append(d.ReviewComments, got[i].comment())
		}
	}
	return d, nil
}

// rawComment is the part of GitHub's comment JSON that is read.
type rawComment struct {
	User      *rawUser `json:"user"`
	CreatedAt string   `json:"created_at"`
	Body      string   `json:"body"`
	Path      string   `json:"path"`
	Line      int      `json:"line"`
	HTMLURL   string   `json:"html_url"`
}

func (cm rawComment) comment() Comment {
	return Comment{Author: cm.User.login(), Created: cm.CreatedAt, Body: clip(strings.TrimSpace(cm.Body), 1500), Path: cm.Path, Line: cm.Line, HTMLURL: cm.HTMLURL}
}

// latestComments reads the last n comments of the conversation of issue or
// pull request number in the repository at path, which has total comments.
func (c *Client) latestComments(ctx context.Context, path string, number, total, n int) ([]Comment, error) {
	if total <= 0 || n <= 0 {
		return nil, nil
	}
	// The comments come oldest first, 100 to a page: read the last page, and
	// the one before it if that holds too few.
	var conv []rawComment
	lastPage := (total + 99) / 100
	for page := lastPage; page >= 1 && page >= lastPage-1 && len(conv) < n; page-- {
		var got []rawComment
		q := url.Values{"per_page": {"100"}, "page": {strconv.Itoa(page)}}
		if err := c.do(ctx, http.MethodGet, fmt.Sprintf("%s/issues/%d/comments", path, number), q, nil, &got); err != nil {
			return nil, err
		}
		conv = append(got, conv...)
	}
	var out []Comment
	for _, cm := range last(conv, n) {
		out = append(out, cm.comment())
	}
	return out, nil
}

// last returns the last n elements of list.
func last[T any](list []T, n int) []T {
	if len(list) > n {
		return list[len(list)-n:]
	}
	return list
}

// CreatePullRequest opens a pull request in repo from the branch head into
// base (the repository's default branch if empty). It refuses a pull request
// from the default branch, or from a branch into itself.
func (c *Client) CreatePullRequest(ctx context.Context, repo, head, base, title, body string, draft bool) (PullRequest, error) {
	path, err := repoPath(repo)
	if err != nil {
		return PullRequest{}, err
	}
	head, base, title = strings.TrimSpace(head), strings.TrimSpace(base), strings.TrimSpace(title)
	if head == "" || title == "" {
		return PullRequest{}, errors.New("head (the branch with your changes) and title are required")
	}
	r, err := c.Repo(ctx, repo)
	if err != nil {
		return PullRequest{}, err
	}
	if base == "" {
		base = r.DefaultBranch
	}
	// head may be owner:branch for a branch in a fork.
	branch := head
	if owner, b, ok := strings.Cut(head, ":"); ok {
		repoOwner, _, _ := strings.Cut(r.FullName, "/")
		if !strings.EqualFold(owner, repoOwner) {
			branch = "" // a fork's branch can't be this repository's base
		} else {
			branch = b
		}
	}
	switch {
	case branch != "" && branch == r.DefaultBranch:
		return PullRequest{}, fmt.Errorf("%s is the default branch of %s; push your changes to a new branch and open the pull request from it", branch, r.FullName)
	case branch == base:
		return PullRequest{}, fmt.Errorf("head and base are the same branch (%s); push your changes to a new branch and open the pull request from it", base)
	}
	in := map[string]any{"title": title, "head": head, "base": base, "body": body, "draft": draft}
	var raw rawPull
	if err := c.do(ctx, http.MethodPost, path+"/pulls", nil, in, &raw); err != nil {
		return PullRequest{}, err
	}
	return raw.summary(6000), nil
}

// CommentOnPullRequest adds a comment to a pull request's conversation.
func (c *Client) CommentOnPullRequest(ctx context.Context, repo string, number int, body string) (Comment, error) {
	if number <= 0 {
		return Comment{}, errors.New("number must be a pull request number, like 12")
	}
	return c.comment(ctx, repo, number, body)
}

// CommentOnIssue adds a comment to an issue (or a pull request's
// conversation: GitHub keeps both the same way).
func (c *Client) CommentOnIssue(ctx context.Context, repo string, number int, body string) (Comment, error) {
	if number <= 0 {
		return Comment{}, errors.New("number must be an issue number, like 12")
	}
	return c.comment(ctx, repo, number, body)
}

// maxCommentText caps what a comment, a review or an issue's body carries;
// GitHub takes at most 65536 characters.
const maxCommentText = 60000

// comment adds a comment to the conversation of issue or pull request
// number.
func (c *Client) comment(ctx context.Context, repo string, number int, body string) (Comment, error) {
	path, err := repoPath(repo)
	if err != nil {
		return Comment{}, err
	}
	if strings.TrimSpace(body) == "" {
		return Comment{}, errors.New("the comment is empty")
	}
	body = clip(body, maxCommentText)
	var raw struct {
		User      *rawUser `json:"user"`
		CreatedAt string   `json:"created_at"`
		Body      string   `json:"body"`
		HTMLURL   string   `json:"html_url"`
	}
	if err := c.do(ctx, http.MethodPost, fmt.Sprintf("%s/issues/%d/comments", path, number), nil, map[string]string{"body": body}, &raw); err != nil {
		return Comment{}, err
	}
	return Comment{Author: raw.User.login(), Created: raw.CreatedAt, Body: clip(raw.Body, 1500), HTMLURL: raw.HTMLURL}, nil
}

// Issue is the summary of an issue that tools return. GitHub counts pull
// requests as issues too; PullRequest marks those.
type Issue struct {
	Number      int      `json:"number"`
	Title       string   `json:"title"`
	State       string   `json:"state"` // open or closed
	User        string   `json:"user"`
	Assignees   []string `json:"assignees,omitempty"`
	Labels      []string `json:"labels,omitempty"`
	HTMLURL     string   `json:"html_url"`
	Body        string   `json:"body,omitempty"`
	PullRequest bool     `json:"pull_request,omitempty"`
	Created     string   `json:"created_at"`
	Updated     string   `json:"updated_at"`
	// StateReason is why a closed one was closed: completed or not_planned.
	StateReason string `json:"state_reason,omitempty"`
	// Key names it with its repository, like acme/web#12, where issues of
	// several repositories are listed together (SearchIssues).
	Key string `json:"key,omitempty"`
}

// IssueDetail adds what get_issue shows on top of the summary.
type IssueDetail struct {
	Issue
	CommentCount int       `json:"comment_count"`
	Comments     []Comment `json:"latest_comments,omitempty"`
}

// rawIssue is the part of GitHub's issue JSON that is read.
type rawIssue struct {
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	State     string    `json:"state"`
	User      *rawUser  `json:"user"`
	Assignees []rawUser `json:"assignees"`
	Labels    []struct {
		Name string `json:"name"`
	} `json:"labels"`
	HTMLURL     string  `json:"html_url"`
	Body        *string `json:"body"`
	Comments    int     `json:"comments"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
	StateReason *string `json:"state_reason"`
	// RepositoryURL is the API link of its repository, which search
	// results are read with.
	RepositoryURL string `json:"repository_url"`
	// PullRequest is set on the pull requests among issues.
	PullRequest *struct{} `json:"pull_request"`
}

// summary turns GitHub's JSON into an Issue with the body clipped to bodyLen
// characters.
func (r rawIssue) summary(bodyLen int) Issue {
	is := Issue{Number: r.Number, Title: r.Title, State: r.State, User: r.User.login(), HTMLURL: r.HTMLURL, PullRequest: r.PullRequest != nil,
		Created: r.CreatedAt, Updated: r.UpdatedAt}
	if r.Body != nil {
		is.Body = clip(strings.TrimSpace(*r.Body), bodyLen)
	}
	if r.StateReason != nil && r.State == "closed" {
		is.StateReason = *r.StateReason
	}
	for _, a := range r.Assignees {
		is.Assignees = append(is.Assignees, a.Login)
	}
	for _, l := range r.Labels {
		is.Labels = append(is.Labels, l.Name)
	}
	return is
}

// IssueFilter picks the issues Issues lists and SearchIssues finds.
type IssueFilter struct {
	// State is open (the default), closed or all.
	State string
	// Labels are labels each issue has: all of them.
	Labels []string
	// Assignee is a login, "none" for issues assigned to nobody, or "me"
	// for the token's account; Author a login, or "me".
	Assignee, Author string
	// Sort is updated (the default), created or comments, the most first.
	Sort string
	// Text is what SearchIssues looks for: words, or GitHub's search
	// syntax.
	Text string
	// Limit is how many to return, at most 100 (default 30).
	Limit int
}

// check normalizes f, which Issues and SearchIssues read alike.
func (f *IssueFilter) check() error {
	switch f.State = strings.ToLower(strings.TrimSpace(f.State)); f.State {
	case "":
		f.State = "open"
	case "open", "closed", "all":
	default:
		return fmt.Errorf("state must be open, closed or all, not %q", f.State)
	}
	switch f.Sort = strings.ToLower(strings.TrimSpace(f.Sort)); f.Sort {
	case "":
		f.Sort = "updated"
	case "updated", "created", "comments":
	default:
		return fmt.Errorf("sort must be updated, created or comments, not %q", f.Sort)
	}
	for _, who := range []*string{&f.Assignee, &f.Author} {
		switch v := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(*who), "@")); strings.ToLower(v) {
		case "", "me", "none":
			*who = strings.ToLower(v)
		default:
			login, err := NormalizeLogin(v)
			if err != nil {
				return fmt.Errorf("%q is not a GitHub username", v)
			}
			*who = login
		}
	}
	if f.Author == "none" {
		return errors.New(`author must be a username or "me"`)
	}
	labels := []string{}
	for _, l := range f.Labels {
		if l = strings.TrimSpace(l); l != "" && !containsFold(labels, l) {
			labels = append(labels, l)
		}
	}
	f.Labels = labels
	if f.Limit == 0 {
		f.Limit = 30
	}
	f.Limit = min(max(f.Limit, 1), 100)
	return nil
}

// Issues lists a repository's issues that f picks (its Text aside), sorted
// as it says. Pull requests, which GitHub lists among issues, are left out.
func (c *Client) Issues(ctx context.Context, repo string, f IssueFilter) ([]Issue, error) {
	path, err := repoPath(repo)
	if err != nil {
		return nil, err
	}
	if err := f.check(); err != nil {
		return nil, err
	}
	q := url.Values{"state": {f.State}, "sort": {f.Sort}, "direction": {"desc"}, "per_page": {"100"}}
	if len(f.Labels) > 0 {
		q.Set("labels", strings.Join(f.Labels, ","))
	}
	for key, who := range map[string]string{"assignee": f.Assignee, "creator": f.Author} {
		if who == "me" {
			me, err := c.User(ctx)
			if err != nil {
				return nil, err
			}
			who = me.Login
		}
		if who != "" {
			q.Set(key, who)
		}
	}
	out := []Issue{}
	// Pull requests are filtered out here, so look a few pages further.
	for page := 1; page <= 3 && len(out) < f.Limit; page++ {
		var raw []rawIssue
		q.Set("page", strconv.Itoa(page))
		if err := c.do(ctx, http.MethodGet, path+"/issues", q, nil, &raw); err != nil {
			return nil, err
		}
		for _, r := range raw {
			if r.PullRequest == nil && len(out) < f.Limit {
				out = append(out, r.summary(300))
			}
		}
		if len(raw) < 100 {
			break
		}
	}
	return out, nil
}

// SearchIssues finds the issues f picks in repos (owner/name), or with no
// repos, in those of owners (accounts and organizations), with GitHub's
// search: its Text, in GitHub's search syntax, besides the rest of f. Each
// comes with its Key. Pull requests are left out.
func (c *Client) SearchIssues(ctx context.Context, repos, owners []string, f IssueFilter) ([]Issue, error) {
	if err := f.check(); err != nil {
		return nil, err
	}
	if len(repos) == 0 && len(owners) == 0 {
		return nil, errors.New("give the repositories, or the accounts, to search")
	}
	terms := []string{"is:issue"}
	if text := strings.Join(strings.Fields(f.Text), " "); text != "" {
		terms = append(terms, text)
	}
	if f.State != "all" {
		terms = append(terms, "is:"+f.State)
	}
	for _, l := range f.Labels {
		terms = append(terms, fmt.Sprintf("label:%q", l))
	}
	switch f.Assignee {
	case "":
	case "none":
		terms = append(terms, "no:assignee")
	case "me":
		terms = append(terms, "assignee:@me")
	default:
		terms = append(terms, "assignee:"+f.Assignee)
	}
	switch f.Author {
	case "":
	case "me":
		terms = append(terms, "author:@me")
	default:
		terms = append(terms, "author:"+f.Author)
	}
	for _, r := range repos {
		terms = append(terms, "repo:"+r)
	}
	for _, o := range owners {
		terms = append(terms, "user:"+o)
	}
	var res struct {
		Items []rawIssue `json:"items"`
	}
	q := url.Values{"q": {strings.Join(terms, " ")}, "sort": {f.Sort}, "order": {"desc"}, "per_page": {strconv.Itoa(f.Limit)}}
	if err := c.do(ctx, http.MethodGet, "/search/issues", q, nil, &res); err != nil {
		return nil, err
	}
	out := []Issue{}
	for _, r := range res.Items {
		if r.PullRequest != nil {
			continue
		}
		is := r.summary(300)
		if i := strings.LastIndex(r.RepositoryURL, "/repos/"); i >= 0 {
			is.Key = IssueKey(r.RepositoryURL[i+len("/repos/"):], r.Number)
		}
		out = append(out, is)
	}
	return out, nil
}

// Label is one of a repository's labels.
type Label struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// Labels lists a repository's labels (at most 100).
func (c *Client) Labels(ctx context.Context, repo string) ([]Label, error) {
	path, err := repoPath(repo)
	if err != nil {
		return nil, err
	}
	var raw []struct {
		Name        string  `json:"name"`
		Description *string `json:"description"`
	}
	if err := c.do(ctx, http.MethodGet, path+"/labels", url.Values{"per_page": {"100"}}, nil, &raw); err != nil {
		return nil, err
	}
	out := []Label{}
	for _, l := range raw {
		label := Label{Name: l.Name}
		if l.Description != nil {
			label.Description = clip(*l.Description, 200)
		}
		out = append(out, label)
	}
	return out, nil
}

// Assignees lists the logins a repository's issues can be assigned to (at
// most 100).
func (c *Client) Assignees(ctx context.Context, repo string) ([]string, error) {
	path, err := repoPath(repo)
	if err != nil {
		return nil, err
	}
	var raw []rawUser
	if err := c.do(ctx, http.MethodGet, path+"/assignees", url.Values{"per_page": {"100"}}, nil, &raw); err != nil {
		return nil, err
	}
	out := []string{}
	for _, u := range raw {
		out = append(out, u.Login)
	}
	return out, nil
}

// GetIssue returns one issue (or pull request, as an issue) with up to
// comments of its latest comments.
func (c *Client) GetIssue(ctx context.Context, repo string, number, comments int) (IssueDetail, error) {
	path, err := repoPath(repo)
	if err != nil {
		return IssueDetail{}, err
	}
	if number <= 0 {
		return IssueDetail{}, errors.New("number must be an issue number, like 12")
	}
	var r rawIssue
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("%s/issues/%d", path, number), nil, nil, &r); err != nil {
		return IssueDetail{}, err
	}
	d := IssueDetail{Issue: r.summary(8000), CommentCount: r.Comments}
	d.Comments, err = c.latestComments(ctx, path, number, r.Comments, comments)
	return d, err
}

// IssueChange is what CreateIssue and UpdateIssue set on an issue. Those
// left empty, and Labels and Assignees when nil, don't change.
type IssueChange struct {
	Title string
	Body  string // Markdown
	// State is open or closed; only UpdateIssue sets it. StateReason is
	// why it is closed: completed or not_planned, which closes it.
	State, StateReason string
	// Labels and Assignees (logins) replace the issue's; an empty list
	// removes them all.
	Labels    []string
	Assignees []string
}

// input turns ch into GitHub's request body.
func (ch IssueChange) input() (map[string]any, error) {
	in := map[string]any{}
	if t := strings.Join(strings.Fields(ch.Title), " "); t != "" {
		in["title"] = t
	}
	if strings.TrimSpace(ch.Body) != "" {
		in["body"] = clip(ch.Body, maxCommentText)
	}
	switch s := strings.ToLower(strings.TrimSpace(ch.State)); s {
	case "":
	case "open", "closed":
		in["state"] = s
	default:
		return nil, fmt.Errorf("state must be open or closed, not %q", ch.State)
	}
	switch r := strings.ToLower(strings.TrimSpace(ch.StateReason)); r {
	case "":
	case "completed", "not_planned":
		if in["state"] == "open" {
			return nil, errors.New("state_reason is why it is closed; leave it out to reopen it")
		}
		in["state"], in["state_reason"] = "closed", r
	default:
		return nil, fmt.Errorf("state_reason must be completed or not_planned, not %q", ch.StateReason)
	}
	if ch.Labels != nil {
		labels := []string{}
		for _, l := range ch.Labels {
			if l = strings.TrimSpace(l); l != "" && !containsFold(labels, l) {
				labels = append(labels, l)
			}
		}
		in["labels"] = labels
	}
	if ch.Assignees != nil {
		logins := []string{}
		for _, a := range ch.Assignees {
			if strings.TrimSpace(a) == "" {
				continue
			}
			login, err := NormalizeLogin(a)
			if err != nil {
				return nil, fmt.Errorf("%q is not a GitHub username", a)
			}
			if !containsFold(logins, login) {
				logins = append(logins, login)
			}
		}
		in["assignees"] = logins
	}
	return in, nil
}

// CreateIssue opens an issue in repo with the title (required), body,
// labels and assignees of ch. GitHub drops the labels and assignees of an
// account that can't triage the repository's issues.
func (c *Client) CreateIssue(ctx context.Context, repo string, ch IssueChange) (Issue, error) {
	path, err := repoPath(repo)
	if err != nil {
		return Issue{}, err
	}
	if strings.TrimSpace(ch.Title) == "" {
		return Issue{}, errors.New("the title is required")
	}
	if ch.State != "" || ch.StateReason != "" {
		return Issue{}, errors.New("a new issue is open; close it with update_issue")
	}
	in, err := ch.input()
	if err != nil {
		return Issue{}, err
	}
	var r rawIssue
	if err := c.do(ctx, http.MethodPost, path+"/issues", nil, in, &r); err != nil {
		return Issue{}, err
	}
	return r.summary(300), nil
}

// UpdateIssue changes issue number of repo: the fields of ch that are set.
// It refuses pull requests, which GitHub keeps as issues too, so that it
// can't close one.
func (c *Client) UpdateIssue(ctx context.Context, repo string, number int, ch IssueChange) (Issue, error) {
	path, err := repoPath(repo)
	if err != nil {
		return Issue{}, err
	}
	if number <= 0 {
		return Issue{}, errors.New("number must be an issue number, like 12")
	}
	in, err := ch.input()
	if err != nil {
		return Issue{}, err
	}
	if len(in) == 0 {
		return Issue{}, errors.New("give what to change: title, body, state, state_reason, labels or assignees")
	}
	issue := fmt.Sprintf("%s/issues/%d", path, number)
	var r rawIssue
	if err := c.do(ctx, http.MethodGet, issue, nil, nil, &r); err != nil {
		return Issue{}, err
	}
	if r.PullRequest != nil {
		return Issue{}, fmt.Errorf("%s is a pull request; update_issue changes only issues", IssueKey(repo, number))
	}
	var changed rawIssue
	if err := c.do(ctx, http.MethodPatch, issue, nil, in, &changed); err != nil {
		return Issue{}, err
	}
	return changed.summary(300), nil
}

var (
	issueKeyPattern  = regexp.MustCompile(`^(?:([^\s/#]+/[^\s/#]+))?#([0-9]{1,9})$`)
	issuePathPattern = regexp.MustCompile(`^/([^/]+/[^/]+)/(issues|pull)/([0-9]{1,9})(?:/.*)?$`)
)

// ParseIssueKey reads an issue key: "acme/web#12" gives "acme/web", 12;
// "#12" gives "", 12, an issue of a repository the reader knows.
func ParseIssueKey(s string) (repo string, number int, ok bool) {
	m := issueKeyPattern.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return "", 0, false
	}
	if m[1] != "" {
		r, err := ParseRepo(m[1])
		if err != nil {
			return "", 0, false
		}
		repo = r
	}
	number, err := strconv.Atoi(m[2])
	if err != nil || number <= 0 {
		return "", 0, false
	}
	return repo, number, true
}

// IsIssueKey reports whether s is an issue key: acme/web#12 or #12.
func IsIssueKey(s string) bool {
	_, _, ok := ParseIssueKey(s)
	return ok
}

// IssueKey names issue number of repo: "acme/web#12".
func IssueKey(repo string, number int) string { return repo + "#" + strconv.Itoa(number) }

// IssueURL is the address of issue number of repo. GitHub sends the address
// of a pull request on to the pull request.
func IssueURL(repo string, number int) string {
	return "https://github.com/" + repo + "/issues/" + strconv.Itoa(number)
}

// ParseIssueURL reads a link to an issue or a pull request, like
// https://github.com/acme/web/issues/12, and returns its repository and
// number. pull marks a link to a pull request.
func ParseIssueURL(u *url.URL) (repo string, number int, pull, ok bool) {
	if host := strings.ToLower(u.Hostname()); host != "github.com" && host != "www.github.com" {
		return "", 0, false, false
	}
	m := issuePathPattern.FindStringSubmatch(u.Path)
	if m == nil {
		return "", 0, false, false
	}
	r, err := ParseRepo(m[1])
	n, _ := strconv.Atoi(m[3])
	if err != nil || n <= 0 {
		return "", 0, false, false
	}
	return r, n, m[2] == "pull", true
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
