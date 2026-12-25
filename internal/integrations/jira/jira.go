// Package jira reads and changes Jira Cloud with an API token. It backs the
// Jira integration: Swarble uses it to test the settings, and serves its MCP
// server (NewServer) to the agents that use Jira, which read, create and
// update issues, move them through their workflow, comment on them and
// download and attach files, as the token's account. Nothing in it deletes
// anything.
package jira

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/swarble/swarble/internal/i18n"
)

// Keys of the integration's values.
const (
	FieldSite     = "site"
	FieldEmail    = "email"
	FieldAPIToken = "api_token"
	FieldProjects = "projects"
)

var sitePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?\.atlassian\.net$`)

// NormalizeSite turns "https://Acme.atlassian.net/jira/" into
// "acme.atlassian.net". Only Jira Cloud sites are accepted, which also keeps
// the server from being pointed at arbitrary hosts.
func NormalizeSite(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	if !sitePattern.MatchString(s) {
		return "", i18n.Errorf("the Jira site must look like your-company.atlassian.net")
	}
	return s, nil
}

var (
	projectPattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,19}$`)
	keyPattern     = regexp.MustCompile(`^[A-Z][A-Z0-9_]*-[0-9]+$`)
)

// NormalizeProject checks one project key and returns it upper-cased: "proj"
// → "PROJ".
func NormalizeProject(s string) (string, error) {
	k := strings.ToUpper(strings.TrimSpace(s))
	if !projectPattern.MatchString(k) {
		return "", i18n.Errorf("%q is not a Jira project key (like PROJ)", k)
	}
	return k, nil
}

// ParseProjects reads project keys separated by commas or spaces and returns
// them upper-cased and comma-separated: "proj ops" → "PROJ, OPS".
func ParseProjects(s string) (string, error) {
	var keys []string
	for _, k := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == ';' || r == '\n' }) {
		k, err := NormalizeProject(k)
		if err != nil {
			return "", err
		}
		if !contains(keys, k) {
			keys = append(keys, k)
		}
	}
	return strings.Join(keys, ", "), nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// Client calls the Jira Cloud REST API as one user.
type Client struct {
	// BaseURL is https://<site>; tests point it elsewhere.
	BaseURL string
	Email   string
	Token   string
	HTTP    *http.Client
}

func NewClient(site, email, token string) *Client {
	return &Client{BaseURL: "https://" + site, Email: email, Token: token, HTTP: &http.Client{Timeout: 30 * time.Second}}
}

// APIError is a non-success response from Jira.
type APIError struct {
	Status  int
	Message string
}

// Error says e in English, for the agents.
func (e *APIError) Error() string { return e.said().Error() }

// said is e as people read it, in their language (see i18n.Errorf).
func (e *APIError) said() error {
	switch e.Status {
	case http.StatusUnauthorized:
		return i18n.Errorf("Jira rejected the email and API token (401). Check them in Swarble's Settings → Integrations.")
	case http.StatusForbidden:
		return i18n.Errorf("Jira refused access (403): %s", e.Message)
	}
	if e.Message == "" {
		return i18n.Errorf("Jira returned %d", e.Status)
	}
	return i18n.Errorf("Jira returned %d: %s", e.Status, e.Message)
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

func (c *Client) get(ctx context.Context, path string, query url.Values, out any) error {
	return c.do(ctx, http.MethodGet, path, query, nil, out)
}

// do sends a request to path (with query) and decodes the JSON response into
// out, if any. A non-nil body is sent as JSON.
func (c *Client) do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reqBody = bytes.NewReader(b)
	}
	req, err := c.request(ctx, method, path, query, reqBody)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.send(req, c.HTTP)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if out == nil || res.StatusCode == http.StatusNoContent {
		io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
		return nil
	}
	return json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(out)
}

// request is a request to path (with query) on the site.
func (c *Client) request(ctx context.Context, method, path string, query url.Values, body io.Reader) (*http.Request, error) {
	u := strings.TrimRight(c.BaseURL, "/") + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	return http.NewRequestWithContext(ctx, method, u, body)
}

// send sends req as the client's user with hc (http.DefaultClient if nil).
// A response that isn't a success is an *APIError; the caller closes the
// body of one that is.
func (c *Client) send(req *http.Request, hc *http.Client) (*http.Response, error) {
	req.SetBasicAuth(c.Email, c.Token)
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "application/json")
	}
	if hc == nil {
		hc = http.DefaultClient
	}
	res, err := hc.Do(req)
	if err != nil {
		return nil, i18n.Errorf("could not reach Jira at %s: %w", c.BaseURL, err)
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		defer res.Body.Close()
		return nil, &APIError{Status: res.StatusCode, Message: errorMessage(res.Body)}
	}
	return res, nil
}

// transferTimeout bounds a download or an upload, which can take longer
// than other calls.
const transferTimeout = 10 * time.Minute

// transfers is the client's HTTP client with the time a file can take. It
// follows redirects as Go does, which sends the credentials only to the
// same site.
func (c *Client) transfers() *http.Client {
	var hc http.Client
	if c.HTTP != nil {
		hc = *c.HTTP
	}
	hc.Timeout = transferTimeout
	return &hc
}

// errorMessage extracts Jira's error text: {"errorMessages": [...], "errors": {...}}.
func errorMessage(body io.Reader) string {
	var e struct {
		ErrorMessages []string          `json:"errorMessages"`
		Errors        map[string]string `json:"errors"`
		Message       string            `json:"message"`
	}
	raw, _ := io.ReadAll(io.LimitReader(body, 64<<10))
	if json.Unmarshal(raw, &e) != nil {
		return strings.TrimSpace(string(raw[:min(len(raw), 300)]))
	}
	msgs := e.ErrorMessages
	for k, v := range e.Errors {
		msgs = append(msgs, k+": "+v)
	}
	if e.Message != "" {
		msgs = append(msgs, e.Message)
	}
	return strings.Join(msgs, "; ")
}

// User is the account the API token belongs to.
type User struct {
	AccountID    string `json:"accountId"`
	DisplayName  string `json:"displayName"`
	EmailAddress string `json:"emailAddress"`
}

// Myself returns the user the client is authenticated as.
func (c *Client) Myself(ctx context.Context) (User, error) {
	var u User
	return u, c.get(ctx, "/rest/api/3/myself", nil, &u)
}

// Issue is the summary of an issue that tools return.
type Issue struct {
	Key       string   `json:"key"`
	URL       string   `json:"url"`
	Type      string   `json:"type,omitempty"`
	Summary   string   `json:"summary"`
	Status    string   `json:"status,omitempty"`
	Category  string   `json:"status_category,omitempty"` // To Do, In Progress, Done
	Assignee  string   `json:"assignee,omitempty"`
	Priority  string   `json:"priority,omitempty"`
	Labels    []string `json:"labels,omitempty"`
	Parent    string   `json:"parent,omitempty"`
	Created   string   `json:"created,omitempty"`
	Updated   string   `json:"updated,omitempty"`
	Due       string   `json:"due,omitempty"`
	Resolved  string   `json:"resolved,omitempty"`
	FixVers   []string `json:"fix_versions,omitempty"`
	Component []string `json:"components,omitempty"`
	// Links are the issues it is linked to. Search and Issue fill them.
	Links []Link `json:"links,omitempty"`
}

// IssueDetail adds what get_issue shows on top of the summary.
type IssueDetail struct {
	Issue
	Reporter    string       `json:"reporter,omitempty"`
	Resolution  string       `json:"resolution,omitempty"`
	Description string       `json:"description,omitempty"`
	Subtasks    []Issue      `json:"subtasks,omitempty"`
	Attachments []Attachment `json:"attachments,omitempty"`
	// CommentCount is how many comments the issue has, and CommentsNote
	// says so when Comments are only the latest of them.
	CommentCount int    `json:"comment_count"`
	CommentsNote string `json:"comments_note,omitempty"`
	// Comments are oldest first.
	Comments []Comment `json:"comments,omitempty"`
}

// Link is an issue linked to another, and how, as seen from the other.
type Link struct {
	Relation string `json:"relation"` // e.g. "is blocked by"
	Key      string `json:"key"`
	Summary  string `json:"summary,omitempty"`
	Status   string `json:"status,omitempty"`
	Category string `json:"status_category,omitempty"`
}

type Comment struct {
	Author  string `json:"author"`
	Created string `json:"created"`
	Body    string `json:"body"`
}

const issueFields = "summary,status,assignee,priority,issuetype,labels,parent,created,updated,duedate,resolutiondate,fixVersions,components"

// Limits of what get_issue returns: the most comments, and the characters
// of the description and of each comment.
const (
	MaxComments    = 100
	maxDescription = 30000
	maxComment     = 8000
)

// rawIssue is the part of Jira's issue JSON that is read.
type rawIssue struct {
	Key    string `json:"key"`
	Fields struct {
		Summary string `json:"summary"`
		Status  struct {
			Name     string `json:"name"`
			Category struct {
				Key  string `json:"key"` // new, indeterminate or done, in every language
				Name string `json:"name"`
			} `json:"statusCategory"`
		} `json:"status"`
		Assignee   *person  `json:"assignee"`
		Reporter   *person  `json:"reporter"`
		Priority   *named   `json:"priority"`
		IssueType  *named   `json:"issuetype"`
		Resolution *named   `json:"resolution"`
		Labels     []string `json:"labels"`
		Parent     *struct {
			Key    string `json:"key"`
			Fields struct {
				Summary string `json:"summary"`
			} `json:"fields"`
		} `json:"parent"`
		Created     string          `json:"created"`
		Updated     string          `json:"updated"`
		Due         string          `json:"duedate"`
		Resolved    string          `json:"resolutiondate"`
		FixVersions []named         `json:"fixVersions"`
		Components  []named         `json:"components"`
		Description json.RawMessage `json:"description"`
		Subtasks    []rawIssue      `json:"subtasks"`
		IssueLinks  []struct {
			Type struct {
				Inward  string `json:"inward"`
				Outward string `json:"outward"`
			} `json:"type"`
			InwardIssue  *rawIssue `json:"inwardIssue"`
			OutwardIssue *rawIssue `json:"outwardIssue"`
		} `json:"issuelinks"`
		Attachments []rawAttachment `json:"attachment"`
		Comment     struct {
			Total    int          `json:"total"`
			Comments []rawComment `json:"comments"`
		} `json:"comment"`
	} `json:"fields"`
}

type rawComment struct {
	Author  *person         `json:"author"`
	Created string          `json:"created"`
	Body    json.RawMessage `json:"body"`
}

type person struct {
	DisplayName string `json:"displayName"`
}

type named struct {
	Name string `json:"name"`
}

func (p *person) name() string {
	if p == nil {
		return ""
	}
	return p.DisplayName
}

func (n *named) name() string {
	if n == nil {
		return ""
	}
	return n.Name
}

func names(list []named) []string {
	var out []string
	for _, n := range list {
		out = append(out, n.Name)
	}
	return out
}

// day shortens Jira's timestamps ("2026-09-30T10:15:00.000+0200") to the date.
func day(ts string) string {
	if len(ts) >= 10 {
		return ts[:10]
	}
	return ts
}

func (c *Client) summary(r rawIssue) Issue {
	f := r.Fields
	is := Issue{
		Key: r.Key, URL: strings.TrimRight(c.BaseURL, "/") + "/browse/" + r.Key, Summary: f.Summary,
		Type: f.IssueType.name(), Status: f.Status.Name, Category: f.Status.Category.Name,
		Assignee: f.Assignee.name(), Priority: f.Priority.name(), Labels: f.Labels,
		Created: day(f.Created), Updated: day(f.Updated), Due: f.Due, Resolved: day(f.Resolved),
		FixVers: names(f.FixVersions), Component: names(f.Components),
	}
	if f.Parent != nil {
		is.Parent = f.Parent.Key + " " + f.Parent.Fields.Summary
	}
	return is
}

// SearchResult is one page of a JQL search.
type SearchResult struct {
	JQL    string  `json:"jql"`
	Issues []Issue `json:"issues"`
	// More is true when Jira has more matches than were returned.
	More bool `json:"more"`
}

// Search runs a JQL query and returns up to limit issues (at most 100).
func (c *Client) Search(ctx context.Context, jql string, limit int) (SearchResult, error) {
	limit = min(max(limit, 1), 100)
	var res struct {
		Issues        []rawIssue `json:"issues"`
		NextPageToken string     `json:"nextPageToken"`
		IsLast        *bool      `json:"isLast"`
	}
	q := url.Values{"jql": {jql}, "maxResults": {fmt.Sprint(limit)}, "fields": {issueFields + ",issuelinks"}}
	if err := c.get(ctx, "/rest/api/3/search/jql", q, &res); err != nil {
		return SearchResult{}, err
	}
	out := SearchResult{JQL: jql, Issues: []Issue{}}
	for _, r := range res.Issues {
		is := c.summary(r)
		is.Links = links(r, false)
		out.Issues = append(out.Issues, is)
	}
	out.More = res.NextPageToken != "" || res.IsLast != nil && !*res.IsLast
	return out, nil
}

// links lists the issues r is linked to, and how, as seen from r: "is
// blocked by OPS-9". With summaries, theirs too.
func links(r rawIssue, summaries bool) []Link {
	var out []Link
	for _, l := range r.Fields.IssueLinks {
		rel, other := l.Type.Outward, l.OutwardIssue
		if l.InwardIssue != nil {
			rel, other = l.Type.Inward, l.InwardIssue
		}
		if other == nil {
			continue
		}
		s := other.Fields.Status
		lk := Link{Relation: rel, Key: other.Key, Status: s.Name, Category: s.Category.Name}
		if summaries {
			lk.Summary = other.Fields.Summary
		}
		out = append(out, lk)
	}
	return out
}

// Issue returns one issue with its description, links, subtasks,
// attachments and its latest comments, up to comments of them (at most
// MaxComments), oldest first.
func (c *Client) Issue(ctx context.Context, key string, comments int) (IssueDetail, error) {
	key = strings.ToUpper(strings.TrimSpace(key))
	if !keyPattern.MatchString(key) {
		return IssueDetail{}, fmt.Errorf("%q is not an issue key like PROJ-123", key)
	}
	comments = min(max(comments, 0), MaxComments)
	var r rawIssue
	q := url.Values{"fields": {issueFields + ",reporter,resolution,description,subtasks,issuelinks,attachment,comment"}}
	if err := c.get(ctx, "/rest/api/3/issue/"+url.PathEscape(key), q, &r); err != nil {
		return IssueDetail{}, err
	}
	f := r.Fields
	d := IssueDetail{Issue: c.summary(r), Reporter: f.Reporter.name(), Resolution: f.Resolution.name(),
		Description: clip(ADFText(f.Description), maxDescription)}
	d.Links = links(r, true)
	for _, s := range f.Subtasks {
		d.Subtasks = append(d.Subtasks, c.summary(s))
	}
	for _, a := range f.Attachments {
		d.Attachments = append(d.Attachments, a.attachment())
	}
	all, total := f.Comment.Comments, max(f.Comment.Total, len(f.Comment.Comments))
	// The issue comes with only its first comments when it has many: read
	// the latest on their own.
	var missed error
	if comments > 0 && len(all) < total {
		latest, n, err := c.latestComments(ctx, key, comments)
		if err != nil {
			missed = err
		} else {
			all, total = latest, max(n, len(latest))
		}
	}
	slices.SortStableFunc(all, func(a, b rawComment) int { return parseTime(a.Created).Compare(parseTime(b.Created)) })
	if len(all) > comments {
		all = all[len(all)-comments:]
	}
	for _, cm := range all {
		d.Comments = append(d.Comments, Comment{Author: cm.Author.name(), Created: day(cm.Created), Body: clip(ADFText(cm.Body), maxComment)})
	}
	d.CommentCount = total
	switch n := len(d.Comments); {
	case missed != nil:
		d.CommentsNote = fmt.Sprintf("These are %d of its %d comments, oldest first, but not the latest, which could not be read: %v", n, total, missed)
	case comments > 0 && n < total:
		d.CommentsNote = fmt.Sprintf("These are the latest %d of its %d comments, oldest first.", n, total)
		if n < MaxComments {
			d.CommentsNote += fmt.Sprintf(" Ask for up to %d with comments.", MaxComments)
		}
	}
	return d, nil
}

// latestComments reads the latest n comments of an issue, newest first, and
// how many it has.
func (c *Client) latestComments(ctx context.Context, key string, n int) ([]rawComment, int, error) {
	var out []rawComment
	total := 0
	for len(out) < n {
		var page struct {
			Total    int          `json:"total"`
			Comments []rawComment `json:"comments"`
		}
		q := url.Values{"orderBy": {"-created"}, "startAt": {fmt.Sprint(len(out))}, "maxResults": {fmt.Sprint(n - len(out))}}
		if err := c.get(ctx, "/rest/api/3/issue/"+url.PathEscape(key)+"/comment", q, &page); err != nil {
			return nil, 0, err
		}
		out, total = append(out, page.Comments...), page.Total
		if len(page.Comments) == 0 || len(out) >= total {
			break
		}
	}
	return out[:min(len(out), n)], total, nil
}

// parseTime reads Jira's timestamp ("2026-09-30T10:15:00.000+0200"); the
// zero time if it can't.
func parseTime(ts string) time.Time {
	t, _ := time.Parse("2006-01-02T15:04:05.000-0700", ts)
	return t
}

// Item is an issue as swarble reads it.
type Item struct {
	Issue
	// CategoryKey is the key of its status category: "new",
	// "indeterminate" or "done", whatever the site's language.
	CategoryKey string `json:"-"`
	Description string `json:"description,omitempty"`
}

const itemFields = "summary,status,assignee,priority,issuetype,updated,description"

// maxItemDescription caps an item's description.
const maxItemDescription = 8000

func (c *Client) item(r rawIssue) Item {
	return Item{Issue: c.summary(r), CategoryKey: r.Fields.Status.Category.Key, Description: clip(ADFText(r.Fields.Description), maxItemDescription)}
}

// Items runs a JQL query and returns up to limit issues with their
// descriptions, reading as many pages as that takes. More reports that
// Jira has more matches.
func (c *Client) Items(ctx context.Context, jql string, limit int) (items []Item, more bool, err error) {
	items = []Item{}
	token := ""
	for len(items) < limit {
		var res struct {
			Issues        []rawIssue `json:"issues"`
			NextPageToken string     `json:"nextPageToken"`
			IsLast        *bool      `json:"isLast"`
		}
		q := url.Values{"jql": {jql}, "maxResults": {fmt.Sprint(min(limit-len(items), 100))}, "fields": {itemFields}}
		if token != "" {
			q.Set("nextPageToken", token)
		}
		if err := c.get(ctx, "/rest/api/3/search/jql", q, &res); err != nil {
			return nil, false, err
		}
		for _, r := range res.Issues {
			if len(items) < limit {
				items = append(items, c.item(r))
			}
		}
		token = res.NextPageToken
		last := token == "" || res.IsLast != nil && *res.IsLast || len(res.Issues) == 0
		if last {
			return items, false, nil
		}
	}
	return items, true, nil
}

// ItemByKey returns one issue as Items does. An issue that doesn't exist,
// or that the account can't see, is an *APIError with Status 404.
func (c *Client) ItemByKey(ctx context.Context, key string) (Item, error) {
	if !keyPattern.MatchString(key) {
		return Item{}, fmt.Errorf("%q is not an issue key like PROJ-123", key)
	}
	var r rawIssue
	if err := c.get(ctx, "/rest/api/3/issue/"+url.PathEscape(key), url.Values{"fields": {itemFields}}, &r); err != nil {
		return Item{}, err
	}
	return c.item(r), nil
}

// Project is a Jira project.
type Project struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Type string `json:"type,omitempty"`
}

// Projects lists projects whose key or name matches query (all if empty).
func (c *Client) Projects(ctx context.Context, query string) ([]Project, error) {
	var res struct {
		Values []struct {
			Key  string `json:"key"`
			Name string `json:"name"`
			Type string `json:"projectTypeKey"`
		} `json:"values"`
	}
	q := url.Values{"maxResults": {"50"}, "orderBy": {"key"}}
	if query != "" {
		q.Set("query", query)
	}
	if err := c.get(ctx, "/rest/api/3/project/search", q, &res); err != nil {
		return nil, err
	}
	out := []Project{}
	for _, v := range res.Values {
		out = append(out, Project{Key: v.Key, Name: v.Name, Type: v.Type})
	}
	return out, nil
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
