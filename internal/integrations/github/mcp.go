package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/swarble/swarble/internal/integrations/mcp"
)

// AllowAsked lets a run review and merge pull requests when what it is on
// asks for it (ServerConfig.Allow).
const AllowAsked = "asked"

// ServerConfig is what the MCP server needs: a client with the token, the
// repositories the integration is limited to (none: every repository the
// token can reach), and what it may do besides the usual (AllowAsked).
type ServerConfig struct {
	Client *Client
	Repos  []string // "acme/web", "acme/api"
	Allow  []string
}

// asked reports whether the server may review pull requests and merge
// them (AllowAsked).
func (cfg ServerConfig) asked() bool { return slices.Contains(cfg.Allow, AllowAsked) }

// NewConfig is the server configuration for an integration's token and
// repositories ("acme/web, acme/api"; empty for every one the token reaches).
func NewConfig(token, repos string) (ServerConfig, error) {
	list, err := parseRepos(repos)
	if err != nil {
		return ServerConfig{}, err
	}
	return ServerConfig{Client: NewClient(token), Repos: list}, nil
}

// repo checks a repository a tool was asked about: it must be owner/name
// (or a GitHub link) and, when the integration is limited to some
// repositories, one of them, which is returned as listed.
func (cfg ServerConfig) repo(s string) (string, error) {
	if strings.TrimSpace(s) == "" {
		return "", errors.New("repo is required, as owner/name")
	}
	r, err := ParseRepo(s)
	if err != nil {
		return "", err
	}
	if len(cfg.Repos) == 0 {
		return r, nil
	}
	for _, listed := range cfg.Repos {
		if strings.EqualFold(listed, r) {
			return listed, nil
		}
	}
	return "", fmt.Errorf("%s is not one of the repositories this GitHub integration may work on (%s). "+
		"If it should be, ask the user to add it in Swarble's Settings → Integrations.", r, strings.Join(cfg.Repos, ", "))
}

func (cfg ServerConfig) tools() []mcp.Tool {
	scope := " It can reach every repository the token can."
	if len(cfg.Repos) > 0 {
		scope = fmt.Sprintf(" It may only work on %s.", strings.Join(cfg.Repos, ", "))
	}
	repo := map[string]any{"type": "string", "description": "The repository as owner/name, like acme/web."}
	readOnly := map[string]any{"readOnlyHint": true, "openWorldHint": true}
	write := map[string]any{"readOnlyHint": false, "destructiveHint": false, "idempotentHint": false, "openWorldHint": true}
	return append(cfg.usual(repo, readOnly, write, scope), cfg.extra(repo, write, scope)...)
}

// extra are the tools a run gets besides the usual: reviewing pull
// requests, and merging them, when it may.
func (cfg ServerConfig) extra(repo, write map[string]any, scope string) []mcp.Tool {
	if !cfg.asked() {
		return nil
	}
	return []mcp.Tool{{
		Name:  "review_pull_request",
		Title: "Review a pull request",
		Description: "Review a pull request: APPROVE it, REQUEST_CHANGES with what to change, or COMMENT, with comments on lines of its changes." +
			" Read it first with get_pull_request, and its changes with git." + scope,
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"repo":   repo,
				"number": map[string]any{"type": "integer", "minimum": 1, "description": "The pull request number."},
				"event":  map[string]any{"type": "string", "enum": []string{"APPROVE", "REQUEST_CHANGES", "COMMENT"}, "description": "What the review decides."},
				"body":   map[string]any{"type": "string", "description": "What the review says, in Markdown; required unless it approves."},
				"comments": map[string]any{"type": "array", "description": "Comments on lines of its changes.", "items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"path": map[string]any{"type": "string", "description": "The file, as the pull request names it."},
						"line": map[string]any{"type": "integer", "minimum": 1, "description": "The line in the file as it is after the changes."},
						"body": map[string]any{"type": "string", "description": "The comment, in Markdown."},
					},
					"required": []string{"path", "line", "body"},
				}},
			},
			"required": []string{"repo", "number", "event"},
		},
		Annotations: write,
	}, {
		Name:  "merge_pull_request",
		Title: "Merge a pull request",
		Description: "Merge a pull request into its base branch. Merge only what is approved and whose checks passed, as your task says." +
			" Without a method, it squashes, or merges, or rebases, whichever the repository allows first." + scope,
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"repo":   repo,
				"number": map[string]any{"type": "integer", "minimum": 1, "description": "The pull request number."},
				"method": map[string]any{"type": "string", "enum": []string{"merge", "squash", "rebase"}, "description": "How to merge it."},
			},
			"required": []string{"repo", "number"},
		},
		Annotations: map[string]any{"readOnlyHint": false, "destructiveHint": true, "idempotentHint": false, "openWorldHint": true},
	}}
}

// usual are the tools every run gets.
func (cfg ServerConfig) usual(repo, readOnly, write map[string]any, scope string) []mcp.Tool {
	return []mcp.Tool{
		{
			Name:  "list_repositories",
			Title: "List GitHub repositories",
			Description: "List the GitHub repositories this integration works on, with their default branch, whether they are private, and their link." +
				" Without a list of repositories in the settings, these are the repositories the token can reach (the 100 most recently pushed)." + scope,
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
			Annotations: readOnly,
		},
		{
			Name:  "list_pull_requests",
			Title: "List pull requests",
			Description: "List a repository's pull requests, most recently updated first: number, title, state, draft, merged, author, head and base branch, link and the start of the description." +
				" Use head to check whether a branch or pull request for an issue already exists, for example head PROJ-12." + scope,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"repo":        repo,
					"state":       map[string]any{"type": "string", "enum": []string{"open", "closed", "all"}, "description": "Which pull requests (default open). Closed includes merged ones."},
					"head":        map[string]any{"type": "string", "description": "Only pull requests whose head branch name contains this text (ignoring case), like PROJ-12."},
					"max_results": map[string]any{"type": "integer", "minimum": 1, "maximum": 100, "description": "How many pull requests to return (default 30)."},
				},
				"required": []string{"repo"},
			},
			Annotations: readOnly,
		},
		{
			Name:  "get_pull_request",
			Title: "Get a pull request",
			Description: "Get one pull request: its description, branches, state, whether it can be merged, the size of the change, the latest reviews," +
				" and the latest comments on its conversation and on lines of its changes." + scope,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"repo":     repo,
					"number":   map[string]any{"type": "integer", "minimum": 1, "description": "The pull request number."},
					"comments": map[string]any{"type": "integer", "minimum": 0, "maximum": 30, "description": "How many of the latest reviews and comments of each kind to include (default 10)."},
				},
				"required": []string{"repo", "number"},
			},
			Annotations: readOnly,
		},
		{
			Name:  "create_pull_request",
			Title: "Open a pull request",
			Description: "Open a pull request from a branch you pushed (head) into base, the repository's default branch unless you name another." +
				" Push the branch with git first. It refuses to open one from the default branch. Returns the new pull request with its link." + scope,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"repo":  repo,
					"head":  map[string]any{"type": "string", "description": "The branch with your changes, like feature/proj-12-login."},
					"base":  map[string]any{"type": "string", "description": "The branch to merge into (default: the repository's default branch)."},
					"title": map[string]any{"type": "string", "description": "The title; start it with the issue key if there is one, like \"PROJ-12: Fix login on Safari\"."},
					"body": map[string]any{"type": "string", "description": "The description in Markdown: what changed, why, how it was tested, and a link to the issue; " +
						"for a GitHub issue of the same repository, a line \"Closes #12\", so merging it closes the issue."},
					"draft": map[string]any{"type": "boolean", "description": "Open it as a draft (default false)."},
				},
				"required": []string{"repo", "head", "title"},
			},
			Annotations: write,
		},
		{
			Name:        "comment_on_pull_request",
			Title:       "Comment on a pull request",
			Description: "Add a comment to a pull request's conversation, in Markdown, for example to answer a review or say what you changed." + scope,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"repo":   repo,
					"number": map[string]any{"type": "integer", "minimum": 1, "description": "The pull request number."},
					"body":   map[string]any{"type": "string", "description": "The comment in Markdown."},
				},
				"required": []string{"repo", "number", "body"},
			},
			Annotations: write,
		},
		{
			Name:  "search_issues",
			Title: "Search issues",
			Description: "Find issues (not pull requests) in the repositories this integration works on, or in one of them: by words, state, labels, " +
				"assignee and author, most recently updated first. Each comes with its key, like acme/web#12, number, title, state, author, assignees, " +
				"labels, link and the start of the description. Use it to pick issues to work on (assignee \"me\" for those assigned to this " +
				"integration's account, \"none\" for unassigned ones) and to look for duplicates. text takes GitHub's search syntax too, like " +
				"milestone:\"v2\" or no:label." + scope,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"text":        map[string]any{"type": "string", "description": "Words to look for in titles, descriptions and comments, or GitHub's search syntax."},
					"repo":        map[string]any{"type": "string", "description": "Only this repository, as owner/name (default: all of them)."},
					"state":       map[string]any{"type": "string", "enum": []string{"open", "closed", "all"}, "description": "Which issues (default open)."},
					"labels":      map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Only issues with all of these labels."},
					"assignee":    map[string]any{"type": "string", "description": "Only issues assigned to this username, \"me\" (this integration's account) or \"none\" (nobody)."},
					"author":      map[string]any{"type": "string", "description": "Only issues opened by this username, or \"me\"."},
					"sort":        map[string]any{"type": "string", "enum": []string{"updated", "created", "comments"}, "description": "Most recently updated first (default), newest first, or most commented first."},
					"max_results": map[string]any{"type": "integer", "minimum": 1, "maximum": 100, "description": "How many issues to return (default 30)."},
				},
			},
			Annotations: readOnly,
		},
		{
			Name:  "list_issues",
			Title: "List issues",
			Description: "List a repository's issues (not its pull requests), most recently updated first: number, title, state, author, assignees, labels, link " +
				"and the start of the description. Issues are named like acme/web#12. To find issues by words, or across repositories, use search_issues." + scope,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"repo":        repo,
					"state":       map[string]any{"type": "string", "enum": []string{"open", "closed", "all"}, "description": "Which issues (default open)."},
					"labels":      map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Only issues with all of these labels."},
					"assignee":    map[string]any{"type": "string", "description": "Only issues assigned to this username, \"me\" (this integration's account) or \"none\" (nobody)."},
					"author":      map[string]any{"type": "string", "description": "Only issues opened by this username, or \"me\"."},
					"sort":        map[string]any{"type": "string", "enum": []string{"updated", "created", "comments"}, "description": "Most recently updated first (default), newest first, or most commented first."},
					"max_results": map[string]any{"type": "integer", "minimum": 1, "maximum": 100, "description": "How many issues to return (default 30)."},
				},
				"required": []string{"repo"},
			},
			Annotations: readOnly,
		},
		{
			Name:        "get_issue",
			Title:       "Get an issue",
			Description: "Get one issue: its description, state (and why it was closed), author, assignees, labels and the latest comments. A pull request's number works too." + scope,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"repo":     repo,
					"number":   map[string]any{"type": "integer", "minimum": 1, "description": "The issue number."},
					"comments": map[string]any{"type": "integer", "minimum": 0, "maximum": 100, "description": "How many of the latest comments to include (default 10)."},
				},
				"required": []string{"repo", "number"},
			},
			Annotations: readOnly,
		},
		{
			Name:        "list_labels",
			Title:       "List labels",
			Description: "List a repository's labels, with what each is for: the names create_issue and update_issue take." + scope,
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{"repo": repo}, "required": []string{"repo"}},
			Annotations: readOnly,
		},
		{
			Name:        "list_assignees",
			Title:       "List assignees",
			Description: "List the usernames a repository's issues can be assigned to: the ones create_issue and update_issue take." + scope,
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{"repo": repo}, "required": []string{"repo"}},
			Annotations: readOnly,
		},
		{
			Name:  "comment_on_issue",
			Title: "Comment on an issue",
			Description: "Add a comment to an issue, in Markdown, for example to say what you found or what you changed." + scope,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"repo":   repo,
					"number": map[string]any{"type": "integer", "minimum": 1, "description": "The issue number."},
					"body":   map[string]any{"type": "string", "description": "The comment in Markdown."},
				},
				"required": []string{"repo", "number", "body"},
			},
			Annotations: write,
		},
		{
			Name:  "create_issue",
			Title: "Open an issue",
			Description: "Open an issue in a repository. Labels and assignees stick only if the account can triage the repository's issues." +
				" Returns the new issue with its number and link." + scope,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"repo":      repo,
					"title":     map[string]any{"type": "string", "description": "The title."},
					"body":      map[string]any{"type": "string", "description": "The description, in Markdown."},
					"labels":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Labels of the repository, by name."},
					"assignees": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "GitHub usernames to assign it to, like octocat."},
				},
				"required": []string{"repo", "title"},
			},
			Annotations: write,
		},
		{
			Name:  "update_issue",
			Title: "Change an issue",
			Description: "Change an issue: its title, body, labels or assignees, or close it (saying why) or reopen it. Only the fields you give change." +
				" It changes issues only, not pull requests. Returns the changed issue." + scope,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"repo":   repo,
					"number": map[string]any{"type": "integer", "minimum": 1, "description": "The issue number."},
					"title":  map[string]any{"type": "string", "description": "The new title."},
					"body": map[string]any{"type": "string", "description": "The new description, in Markdown. It replaces the whole description, " +
						"so read it with get_issue first to keep what should stay."},
					"state": map[string]any{"type": "string", "enum": []string{"open", "closed"}, "description": "closed closes it, open reopens it."},
					"state_reason": map[string]any{"type": "string", "enum": []string{"completed", "not_planned"},
						"description": "Why it is closed, which closes it: completed (done, the default) or not_planned (won't do, a duplicate, or no longer relevant)."},
					"labels": map[string]any{"type": "array", "items": map[string]any{"type": "string"},
						"description": "The labels it should have. They replace its labels; an empty list removes them all."},
					"assignees": map[string]any{"type": "array", "items": map[string]any{"type": "string"},
						"description": "The usernames it should be assigned to. They replace its assignees; an empty list removes them all."},
				},
				"required": []string{"repo", "number"},
			},
			// Changing an issue replaces what its fields were.
			Annotations: map[string]any{"readOnlyHint": false, "destructiveHint": true, "idempotentHint": true, "openWorldHint": true},
		},
	}
}

// repoEntry is a repository as list_repositories shows it, or why it could
// not be read.
type repoEntry struct {
	Repo
	Error string `json:"error,omitempty"`
}

// call runs one tool and returns its JSON output.
func (cfg ServerConfig) call(ctx context.Context, name string, args json.RawMessage) (any, error) {
	if name == "review_pull_request" || name == "merge_pull_request" {
		return cfg.callExtra(ctx, name, args)
	}
	var a struct {
		Repo        string   `json:"repo"`
		State       string   `json:"state"`
		Head        string   `json:"head"`
		Base        string   `json:"base"`
		Title       string   `json:"title"`
		Body        string   `json:"body"`
		Draft       bool     `json:"draft"`
		Number      int      `json:"number"`
		Comments    *int     `json:"comments"`
		MaxResults  int      `json:"max_results"`
		Labels      []string `json:"labels"`
		Assignees   []string `json:"assignees"`
		Text        string   `json:"text"`
		Assignee    string   `json:"assignee"`
		Author      string   `json:"author"`
		Sort        string   `json:"sort"`
		StateReason string   `json:"state_reason"`
	}
	if err := mcp.DecodeArgs(args, &a); err != nil {
		return nil, fmt.Errorf("invalid arguments: %v", err)
	}
	if name == "list_repositories" {
		if len(cfg.Repos) == 0 {
			return cfg.Client.Repos(ctx)
		}
		out := []repoEntry{}
		for _, r := range cfg.Repos {
			repo, err := cfg.Client.Repo(ctx, r)
			if err != nil {
				out = append(out, repoEntry{Repo: Repo{FullName: r}, Error: err.Error()})
				continue
			}
			out = append(out, repoEntry{Repo: repo})
		}
		return out, nil
	}
	filter := IssueFilter{State: a.State, Labels: a.Labels, Assignee: a.Assignee, Author: a.Author, Sort: a.Sort, Text: a.Text, Limit: a.MaxResults}
	if name == "search_issues" {
		return cfg.searchIssues(ctx, a.Repo, filter)
	}
	switch name {
	case "list_pull_requests", "get_pull_request", "create_pull_request", "comment_on_pull_request", "list_issues", "get_issue", "comment_on_issue",
		"create_issue", "update_issue", "list_labels", "list_assignees":
	default:
		return nil, fmt.Errorf("unknown tool %q", name)
	}
	repo, err := cfg.repo(a.Repo)
	if err != nil {
		return nil, err
	}
	switch name {
	case "list_pull_requests":
		if a.MaxResults == 0 {
			a.MaxResults = 30
		}
		return cfg.Client.PullRequests(ctx, repo, a.State, a.Head, a.MaxResults)
	case "get_pull_request":
		n := 10
		if a.Comments != nil {
			n = min(max(*a.Comments, 0), 30)
		}
		return cfg.Client.PullRequest(ctx, repo, a.Number, n)
	case "create_pull_request":
		return cfg.Client.CreatePullRequest(ctx, repo, a.Head, a.Base, a.Title, a.Body, a.Draft)
	case "comment_on_pull_request":
		return cfg.Client.CommentOnPullRequest(ctx, repo, a.Number, a.Body)
	case "list_issues":
		return cfg.Client.Issues(ctx, repo, filter)
	case "get_issue":
		n := 10
		if a.Comments != nil {
			n = min(max(*a.Comments, 0), 100)
		}
		return cfg.Client.GetIssue(ctx, repo, a.Number, n)
	case "list_labels":
		return cfg.Client.Labels(ctx, repo)
	case "list_assignees":
		return cfg.Client.Assignees(ctx, repo)
	case "create_issue":
		return cfg.Client.CreateIssue(ctx, repo, IssueChange{Title: a.Title, Body: a.Body, Labels: a.Labels, Assignees: a.Assignees})
	case "update_issue":
		return cfg.Client.UpdateIssue(ctx, repo, a.Number, IssueChange{Title: a.Title, Body: a.Body, State: a.State, StateReason: a.StateReason,
			Labels: a.Labels, Assignees: a.Assignees})
	default: // comment_on_issue
		return cfg.Client.CommentOnIssue(ctx, repo, a.Number, a.Body)
	}
}

// searchIssues runs search_issues: in repo, else in the repositories the
// integration is limited to, else in those of the accounts that own the
// repositories its token reaches.
func (cfg ServerConfig) searchIssues(ctx context.Context, repo string, f IssueFilter) ([]Issue, error) {
	repos := cfg.Repos
	if strings.TrimSpace(repo) != "" {
		r, err := cfg.repo(repo)
		if err != nil {
			return nil, err
		}
		repos = []string{r}
	}
	var owners []string
	if len(repos) == 0 {
		reached, err := cfg.Client.Repos(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range reached {
			if owner, _, ok := strings.Cut(r.FullName, "/"); ok && !containsFold(owners, owner) {
				owners = append(owners, owner)
			}
		}
		if len(owners) == 0 {
			return []Issue{}, nil
		}
	}
	return cfg.Client.SearchIssues(ctx, repos, owners, f)
}

// callExtra runs review_pull_request or merge_pull_request, if the run may.
func (cfg ServerConfig) callExtra(ctx context.Context, name string, args json.RawMessage) (any, error) {
	var a struct {
		Repo     string          `json:"repo"`
		Number   int             `json:"number"`
		Event    string          `json:"event"`
		Body     string          `json:"body"`
		Comments []ReviewComment `json:"comments"`
		Method   string          `json:"method"`
	}
	if err := mcp.DecodeArgs(args, &a); err != nil {
		return nil, fmt.Errorf("invalid arguments: %v", err)
	}
	if (name == "review_pull_request" || name == "merge_pull_request") && !cfg.asked() {
		return nil, fmt.Errorf("unknown tool %q", name)
	}
	repo, err := cfg.repo(a.Repo)
	if err != nil {
		return nil, err
	}
	if name == "review_pull_request" {
		return cfg.Client.ReviewPullRequest(ctx, repo, a.Number, a.Event, a.Body, a.Comments)
	}
	return cfg.Client.MergePullRequest(ctx, repo, a.Number, a.Method)
}

// extraText says what the server does besides the usual, ending the
// sentence that lists what it does.
func (cfg ServerConfig) extraText() string {
	if cfg.asked() {
		return ", review pull requests and merge them. They cannot close a pull request or delete anything."
	}
	return ". They cannot merge or close a pull request, or delete anything."
}

// Serve runs the GitHub MCP server over newline-delimited JSON-RPC (the stdio
// transport) until in is closed or ctx is done. Its tools read repositories,
// issues and pull requests, open, change and close issues, open pull requests
// and comment on issues and pull requests, and review and merge pull requests
// when cfg.Allow says so; none closes a pull request, deletes or pushes.
func Serve(ctx context.Context, in io.Reader, out io.Writer, cfg ServerConfig) error {
	return mcp.Serve(ctx, in, out, NewServer(cfg))
}

// NewServer is the GitHub MCP server, which Swarble serves to agents.
func NewServer(cfg ServerConfig) mcp.Server {
	scope := "every repository the token can reach"
	if len(cfg.Repos) > 0 {
		scope = "the repositories " + strings.Join(cfg.Repos, ", ")
	}
	return mcp.Server{
		Name:    "swarble-github",
		Title:   "GitHub (Swarble)",
		Version: "1.0.0",
		Instructions: "GitHub access with the token set up in Swarble's Settings → Integrations, for " + scope + ". " +
			"These tools read and search repositories, issues and pull requests, open, change and close issues, open pull requests and comment on issues and pull requests" + cfg.extraText() +
			" They don't push: push branches with git, then open a pull request here. Link issues and pull requests by their html_url.",
		Tools: cfg.tools(),
		Call:  cfg.call,
	}
}
