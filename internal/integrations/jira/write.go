package jira

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// IssueFields are what CreateIssue and UpdateIssue set on an issue. Those
// left empty, and Labels when nil, don't change.
type IssueFields struct {
	Summary     string
	Description string // Markdown
	// Assignee is a person who can be assigned the issue, by display name
	// or email; "me" is the token's account, and "none" or "unassigned" no
	// one.
	Assignee string
	// Priority is a priority of the site, by name, like High.
	Priority string
	// Labels replace the issue's labels; an empty list removes them all.
	Labels []string
	// Due is the due date, YYYY-MM-DD; "none" removes it.
	Due string
	// Type is the issue type, by name (Task if empty), and Parent the key
	// of its parent, such as an epic. Only CreateIssue sets them.
	Type   string
	Parent string
}

func (f IssueFields) empty() bool {
	return strings.TrimSpace(f.Summary+f.Description+f.Assignee+f.Priority+f.Due) == "" && f.Labels == nil
}

// maxSummary is the longest summary Jira takes.
const maxSummary = 255

// fields turns f into the fields of Jira's create or edit request. The
// assignee is looked up among the people who can be assigned the issue key
// or, without one, issues of project.
func (c *Client) fields(ctx context.Context, f IssueFields, key, project string) (map[string]any, error) {
	out := map[string]any{}
	if s := strings.Join(strings.Fields(f.Summary), " "); s != "" {
		out["summary"] = clip(s, maxSummary-1)
	}
	if strings.TrimSpace(f.Description) != "" {
		out["description"] = adf(f.Description)
	}
	if p := strings.TrimSpace(f.Priority); p != "" {
		out["priority"] = map[string]any{"name": p}
	}
	if f.Labels != nil {
		labels := []string{}
		for _, l := range f.Labels {
			l = strings.TrimSpace(l)
			if strings.ContainsAny(l, " \t\n") {
				return nil, fmt.Errorf("a Jira label can't have spaces: %q", l)
			}
			if l != "" && !contains(labels, l) {
				labels = append(labels, l)
			}
		}
		out["labels"] = labels
	}
	if d := strings.TrimSpace(f.Due); strings.EqualFold(d, "none") {
		out["duedate"] = nil
	} else if d != "" {
		if _, err := time.Parse(time.DateOnly, d); err != nil {
			return nil, fmt.Errorf("the due date must be a date like 2026-10-31, not %q", f.Due)
		}
		out["duedate"] = d
	}
	if strings.TrimSpace(f.Assignee) != "" {
		id, err := c.assignee(ctx, f.Assignee, key, project)
		if err != nil {
			return nil, err
		}
		if id == "" {
			out["assignee"] = nil // unassigned
		} else {
			out["assignee"] = map[string]any{"accountId": id}
		}
	}
	return out, nil
}

// assignableUser is a person Jira's assignable-user search finds. Jira
// hides most people's email.
type assignableUser struct {
	AccountID   string `json:"accountId"`
	DisplayName string `json:"displayName"`
	Email       string `json:"emailAddress"`
	Active      *bool  `json:"active"`
}

func (u assignableUser) String() string {
	if u.Email != "" {
		return u.DisplayName + " <" + u.Email + ">"
	}
	return u.DisplayName
}

// assignee finds the account ID of who among the people who can be assigned
// the issue key or, without one, issues of project: the one whose display
// name or email it is or, failing that, the only one whose first name it
// is. "me" is the token's account, and "none" or "unassigned" no one ("").
func (c *Client) assignee(ctx context.Context, who, key, project string) (string, error) {
	who = strings.TrimSpace(who)
	switch strings.ToLower(who) {
	case "none", "unassigned":
		return "", nil
	case "me":
		u, err := c.Myself(ctx)
		if err != nil {
			return "", err
		}
		if u.AccountID == "" {
			return "", errors.New("Jira did not say which account the API token belongs to")
		}
		return u.AccountID, nil
	}
	q, where := url.Values{"query": {who}, "maxResults": {"50"}}, key
	if key != "" {
		q.Set("issueKey", key)
	} else {
		q.Set("project", project)
		where = "issues in " + project
	}
	var found []assignableUser
	if err := c.get(ctx, "/rest/api/3/user/assignable/search", q, &found); err != nil {
		return "", err
	}
	var active, exact, first []assignableUser
	for _, u := range found {
		if u.Active != nil && !*u.Active {
			continue
		}
		active = append(active, u)
		firstName, _, _ := strings.Cut(u.DisplayName, " ")
		switch {
		case strings.EqualFold(u.DisplayName, who) || u.Email != "" && strings.EqualFold(u.Email, who):
			exact = append(exact, u)
		case strings.EqualFold(firstName, who):
			first = append(first, u)
		}
	}
	matches := exact
	if len(matches) == 0 {
		matches = first
	}
	// Jira finds people by an email it doesn't show: the one person it
	// finds by an email is theirs.
	if len(matches) == 0 && strings.Contains(who, "@") && len(active) == 1 {
		matches = active
	}
	switch {
	case len(matches) == 1:
		return matches[0].AccountID, nil
	case len(matches) > 1:
		return "", fmt.Errorf("%q could be %s: give their email or full display name", who, people(matches))
	case len(active) == 0:
		return "", fmt.Errorf("no one who can be assigned %s matches %q: check the name, and that they can work on the project", where, who)
	}
	return "", fmt.Errorf("no one who can be assigned %s is called %q; Jira found %s. Give a full display name or email", where, who, people(active))
}

// people names up to ten users for an error message.
func people(users []assignableUser) string {
	var names []string
	for i, u := range users {
		if i == 10 {
			names = append(names, fmt.Sprintf("and %d more", len(users)-10))
			break
		}
		names = append(names, u.String())
	}
	return strings.Join(names, ", ")
}

// CreateIssue creates an issue in project (by key, like PROJ) with the
// fields of f, of which the summary is required, as the user the client is
// authenticated as. It returns the new issue.
func (c *Client) CreateIssue(ctx context.Context, project string, f IssueFields) (Issue, error) {
	project, err := NormalizeProject(project)
	if err != nil {
		return Issue{}, err
	}
	if strings.TrimSpace(f.Summary) == "" {
		return Issue{}, errors.New("the summary is required")
	}
	parent := strings.ToUpper(strings.TrimSpace(f.Parent))
	if parent != "" && !keyPattern.MatchString(parent) {
		return Issue{}, fmt.Errorf("the parent %q is not an issue key like PROJ-12", f.Parent)
	}
	fields, err := c.fields(ctx, f, "", project)
	if err != nil {
		return Issue{}, err
	}
	fields["project"] = map[string]any{"key": project}
	fields["issuetype"] = map[string]any{"name": cmp.Or(strings.TrimSpace(f.Type), "Task")}
	if parent != "" {
		fields["parent"] = map[string]any{"key": parent}
	}
	var created struct {
		Key string `json:"key"`
	}
	if err := c.do(ctx, http.MethodPost, "/rest/api/3/issue", nil, map[string]any{"fields": fields}, &created); err != nil {
		return Issue{}, err
	}
	if created.Key == "" {
		return Issue{}, errors.New("Jira did not say which issue it created")
	}
	return c.changed(ctx, created.Key), nil
}

// UpdateIssue changes an issue, like PROJ-123: the fields of f that are
// set, as the user the client is authenticated as. It returns the issue as
// it is then.
func (c *Client) UpdateIssue(ctx context.Context, key string, f IssueFields) (Issue, error) {
	key = strings.ToUpper(strings.TrimSpace(key))
	if !keyPattern.MatchString(key) {
		return Issue{}, fmt.Errorf("%q is not an issue key like PROJ-123", key)
	}
	if f.Type != "" || f.Parent != "" {
		return Issue{}, errors.New("an issue's type and parent are set only when it is created")
	}
	if f.empty() {
		return Issue{}, errors.New("give what to change: summary, description, assignee, priority, labels or due date")
	}
	fields, err := c.fields(ctx, f, key, "")
	if err != nil {
		return Issue{}, err
	}
	if err := c.do(ctx, http.MethodPut, "/rest/api/3/issue/"+url.PathEscape(key), nil, map[string]any{"fields": fields}, nil); err != nil {
		return Issue{}, err
	}
	return c.changed(ctx, key), nil
}

// transition is a move an issue's workflow allows from where it is.
type transition struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	To   struct {
		Name string `json:"name"`
	} `json:"to"`
}

// TransitionIssue moves an issue, like PROJ-123, to status: the transition
// of its workflow with that name or, failing that, the one to the status of
// that name. A comment in Markdown, if any, is added after the move. It
// returns the issue as it is then; an issue already in status stays.
func (c *Client) TransitionIssue(ctx context.Context, key, status, comment string) (Issue, error) {
	key = strings.ToUpper(strings.TrimSpace(key))
	if !keyPattern.MatchString(key) {
		return Issue{}, fmt.Errorf("%q is not an issue key like PROJ-123", key)
	}
	status = strings.TrimSpace(status)
	if status == "" {
		return Issue{}, errors.New("give the status to move it to, like \"In Progress\" or \"Done\"")
	}
	path := "/rest/api/3/issue/" + url.PathEscape(key)
	var res struct {
		Transitions []transition `json:"transitions"`
	}
	if err := c.get(ctx, path+"/transitions", nil, &res); err != nil {
		return Issue{}, err
	}
	var to *transition
	for i, t := range res.Transitions {
		if sameName(t.Name, status) {
			to = &res.Transitions[i]
			break
		}
		if to == nil && sameName(t.To.Name, status) {
			to = &res.Transitions[i]
		}
	}
	if to == nil {
		var r rawIssue
		if err := c.get(ctx, path, url.Values{"fields": {"status"}}, &r); err != nil {
			return Issue{}, err
		}
		now := r.Fields.Status.Name
		if !sameName(now, status) {
			return Issue{}, noTransition(key, now, status, res.Transitions)
		}
	} else {
		body := map[string]any{"transition": map[string]any{"id": to.ID}}
		if err := c.do(ctx, http.MethodPost, path+"/transitions", nil, body, nil); err != nil {
			return Issue{}, err
		}
	}
	if strings.TrimSpace(comment) != "" {
		if err := c.AddComment(ctx, key, comment); err != nil {
			return Issue{}, fmt.Errorf("%s is in %s now, but the comment was not added: %w", key, status, err)
		}
	}
	return c.changed(ctx, key), nil
}

// sameName reports whether a and b name the same status or transition, in
// any case and spacing: "Analysis & Design" and "analysis  &  design".
func sameName(a, b string) bool {
	return strings.EqualFold(strings.Join(strings.Fields(a), " "), strings.Join(strings.Fields(b), " "))
}

// noTransition says that an issue in status now can't move to status, and
// where it can move.
func noTransition(key, now, status string, ts []transition) error {
	if len(ts) == 0 {
		return fmt.Errorf("%s is in %q and can't move anywhere from there; the account may lack the Transition issues permission", key, now)
	}
	var can []string
	for _, t := range ts {
		s := t.To.Name
		if !sameName(t.Name, t.To.Name) {
			s += fmt.Sprintf(" (transition %q)", t.Name)
		}
		can = append(can, s)
	}
	return fmt.Errorf("%s is in %q and can't move to %q from there; it can move to %s", key, now, status, strings.Join(can, ", "))
}

// changed reads an issue after a change. If that fails, the change still
// happened, so it is the key and link alone.
func (c *Client) changed(ctx context.Context, key string) Issue {
	var r rawIssue
	if err := c.get(ctx, "/rest/api/3/issue/"+url.PathEscape(key), url.Values{"fields": {issueFields}}, &r); err != nil || r.Key == "" {
		return Issue{Key: key, URL: strings.TrimRight(c.BaseURL, "/") + "/browse/" + key}
	}
	return c.summary(r)
}
