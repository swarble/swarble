package jira

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/swarble/swarble/internal/integrations/companyfiles"
	"github.com/swarble/swarble/internal/integrations/mcp"
)

// ServerConfig is what the MCP server needs: a client for the site, and the
// projects the integration is limited to (none: every project the account
// sees).
type ServerConfig struct {
	Client   *Client
	Site     string
	Projects string // "PROJ, OPS"
	// Dir is the company's files folder, where attachments are
	// downloaded to and attached from.
	Dir string
}

// NewConfig is the server configuration for an integration's site, account
// and API token, and the projects it is limited to ("PROJ, OPS"; empty for
// every project the account sees).
func NewConfig(site, email, token, projects string) (ServerConfig, error) {
	site, err := NormalizeSite(site)
	if err != nil {
		return ServerConfig{}, err
	}
	projects, err = ParseProjects(projects)
	if err != nil {
		return ServerConfig{}, err
	}
	return ServerConfig{Client: NewClient(site, email, token), Site: site, Projects: projects}, nil
}

// projectKeys are the projects the integration is limited to; none for
// every project the account sees.
func (cfg ServerConfig) projectKeys() []string {
	var keys []string
	for _, k := range strings.Split(cfg.Projects, ",") {
		if k = strings.ToUpper(strings.TrimSpace(k)); k != "" {
			keys = append(keys, k)
		}
	}
	return keys
}

// project checks a project a tool was asked about, by its key: when the
// integration is limited to some projects, it must be one of them.
func (cfg ServerConfig) project(p string) error {
	keys := cfg.projectKeys()
	if p = strings.ToUpper(strings.TrimSpace(p)); len(keys) == 0 || slices.Contains(keys, p) {
		return nil
	}
	return fmt.Errorf("the project %s isn't one this Jira integration may work on (only %s). "+
		"If it should be, ask the user to add it in Swarble's Settings → Integrations.", p, strings.Join(keys, ", "))
}

// issue checks an issue key a tool was asked about: it must be a key like
// PROJ-123 of a project the integration may work on. It returns the key
// upper-cased.
func (cfg ServerConfig) issue(key string) (string, error) {
	k := strings.ToUpper(strings.TrimSpace(key))
	if !IsKey(k) {
		return "", fmt.Errorf("%q is not an issue key like PROJ-123", key)
	}
	p, _, _ := strings.Cut(k, "-")
	if err := cfg.project(p); err != nil {
		return "", fmt.Errorf("%s: %w", k, err)
	}
	return k, nil
}

// within limits a JQL query to the projects the integration may work on:
// what it asks for, in the order it asks, in those projects only.
func (cfg ServerConfig) within(jql string) string {
	keys := cfg.projectKeys()
	if len(keys) == 0 {
		return jql
	}
	where, order := orderBy(jql)
	out := `project in ("` + strings.Join(keys, `", "`) + `")`
	if where = strings.TrimSpace(where); where != "" {
		out += " AND (" + where + ")"
	}
	if order != "" {
		out += " " + order
	}
	return out
}

var orderPattern = regexp.MustCompile(`(?i)^order\s+by\b`)

// orderBy splits a JQL query into what it asks for and its ORDER BY clause,
// if it has one outside quotes.
func orderBy(jql string) (where, order string) {
	var quote byte
	for i := 0; i < len(jql); i++ {
		switch c := jql[i]; {
		case quote != 0 && c == '\\':
			i++
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case (c == 'o' || c == 'O') && (i == 0 || !isWord(jql[i-1])) && orderPattern.MatchString(jql[i:]):
			return jql[:i], jql[i:]
		}
	}
	return jql, ""
}

func isWord(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func (cfg ServerConfig) tools() []mcp.Tool {
	scope := ""
	if keys := cfg.projectKeys(); len(keys) > 0 {
		scope = fmt.Sprintf(" It may only work on the projects %s: searches find nothing else, and the tools refuse other projects' issues.", strings.Join(keys, ", "))
	}
	readOnly := map[string]any{"readOnlyHint": true, "openWorldHint": true}
	write := map[string]any{"readOnlyHint": false, "destructiveHint": false, "idempotentHint": false, "openWorldHint": true}
	// Changing an issue replaces what its fields were.
	update := map[string]any{"readOnlyHint": false, "destructiveHint": true, "idempotentHint": true, "openWorldHint": true}
	key := map[string]any{"type": "string", "description": "The issue key, like PROJ-123."}
	assignee := map[string]any{"type": "string", "description": "Who to assign it to: a person's display name or email; " +
		"\"me\" for the account these tools act as; \"none\" for no one."}
	priority := map[string]any{"type": "string", "description": "The priority, by name, like High or Low."}
	return []mcp.Tool{
		{
			Name:  "search_issues",
			Title: "Search Jira issues",
			Description: fmt.Sprintf("Search issues on the Jira site https://%s with JQL and return their key, summary, status, assignee, priority, dates, link "+
				"and linked issues (like \"is blocked by\" with their status), to weigh the dependencies of a whole column at once.%s "+
				"Examples: `project = PROJ AND statusCategory != Done ORDER BY updated DESC`, `assignee = currentUser() AND resolution = Unresolved`, "+
				"`project = PROJ AND duedate < now() AND statusCategory != Done`, `parent = PROJ-12` (issues of an epic).", cfg.Site, scope),
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"jql":         map[string]any{"type": "string", "description": "The JQL query. Bound it (for example by project); unbounded queries are rejected by Jira."},
					"max_results": map[string]any{"type": "integer", "minimum": 1, "maximum": 100, "description": "How many issues to return (default 30)."},
				},
				"required": []string{"jql"},
			},
			Annotations: readOnly,
		},
		{
			Name:  "get_issue",
			Title: "Get a Jira issue",
			Description: fmt.Sprintf("Get one issue from https://%s by key (like PROJ-123): status, people, dates, description, subtasks, linked issues (such as blockers), "+
				"attachments and the latest comments, oldest first. comment_count is how many comments it has; to read them all, ask for up to %d. "+
				"Images and files in the description and comments show as [attachment: name]; download_attachment saves them to look at.", cfg.Site, MaxComments),
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"key": map[string]any{"type": "string", "description": "The issue key, like PROJ-123."},
					"comments": map[string]any{"type": "integer", "minimum": 0, "maximum": MaxComments,
						"description": fmt.Sprintf("How many of the latest comments to include, oldest first (default %d, at most %d).", defaultComments, MaxComments)},
				},
				"required": []string{"key"},
			},
			Annotations: readOnly,
		},
		{
			Name:  "download_attachment",
			Title: "Download a Jira attachment",
			Description: fmt.Sprintf("Download a file attached to an issue on https://%s, like a screenshot, a video or a document, by its id or filename as get_issue lists them. "+
				"It is saved in the company's files folder as attachments/<KEY>/<filename>; read it from there, images too. "+
				"The content of a text file of up to 100 KB is returned as well. Files over 50 MB aren't downloaded.", cfg.Site),
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"key":        key,
					"attachment": map[string]any{"type": "string", "description": "The attachment's id, like 10001, or its filename, like screenshot.png."},
				},
				"required": []string{"key", "attachment"},
			},
			Annotations: readOnly,
		},
		{
			Name:        "list_projects",
			Title:       "List Jira projects",
			Description: fmt.Sprintf("List the projects on https://%s that the account can see, optionally filtered by a name or key.%s", cfg.Site, scope),
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"query": map[string]any{"type": "string", "description": "Part of a project name or key."}},
			},
			Annotations: readOnly,
		},
		{
			Name:        "create_issue",
			Title:       "Create a Jira issue",
			Description: fmt.Sprintf("Create an issue in a project on https://%s. Returns the new issue with its key and link.%s", cfg.Site, scope),
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project":     map[string]any{"type": "string", "description": "The project's key, like PROJ."},
					"issue_type":  map[string]any{"type": "string", "description": "The issue type, by name, like Task, Bug, Story or Epic (default Task)."},
					"summary":     map[string]any{"type": "string", "description": "The summary: one line."},
					"description": map[string]any{"type": "string", "description": "The description, in Markdown."},
					"assignee":    assignee,
					"priority":    priority,
					"labels":      map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Labels, without spaces."},
					"due_date":    map[string]any{"type": "string", "description": "The due date, like 2026-10-31."},
					"parent":      map[string]any{"type": "string", "description": "The key of its parent, like the epic PROJ-12, or the issue a subtask belongs to."},
				},
				"required": []string{"project", "summary"},
			},
			Annotations: write,
		},
		{
			Name:  "update_issue",
			Title: "Change a Jira issue",
			Description: fmt.Sprintf("Change an issue on https://%s by key (like PROJ-123): its summary, description, assignee, priority, labels or due date. "+
				"Only the fields you give change. To change its status, use transition_issue. Returns the changed issue.", cfg.Site),
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"key":     key,
					"summary": map[string]any{"type": "string", "description": "The new summary."},
					"description": map[string]any{"type": "string", "description": "The new description, in Markdown. It replaces the whole description, " +
						"so read it with get_issue first to keep what should stay."},
					"assignee": assignee,
					"priority": priority,
					"labels": map[string]any{"type": "array", "items": map[string]any{"type": "string"},
						"description": "The labels it should have, without spaces. They replace its labels; an empty list removes them all."},
					"due_date": map[string]any{"type": "string", "description": "The new due date, like 2026-10-31; \"none\" removes it."},
				},
				"required": []string{"key"},
			},
			Annotations: update,
		},
		{
			Name:  "transition_issue",
			Title: "Move a Jira issue",
			Description: fmt.Sprintf("Move an issue on https://%s through its workflow to a status, like \"In Progress\" or \"Done\", by the name of the status "+
				"or of the transition. If it can't move there, the error says where it can. Returns the issue with its new status.", cfg.Site),
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"key":     key,
					"status":  map[string]any{"type": "string", "description": "The status to move it to, or the name of the transition, like \"Start progress\"."},
					"comment": map[string]any{"type": "string", "description": "A comment to add with the move, in Markdown, like why."},
				},
				"required": []string{"key", "status"},
			},
			Annotations: write,
		},
		{
			Name:  "add_attachment",
			Title: "Attach a file to a Jira issue",
			Description: fmt.Sprintf("Attach a file to an issue on https://%s, like a screenshot that shows your change works. "+
				"The file must be in the company's files folder (screenshots you take with the browser are in its browser/ folder), and at most 25 MB. To show an attached image in a comment, use comment_on_issue with format \"wiki\" and !filename.png|width=600! where it goes.", cfg.Site),
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"key":  key,
					"path": map[string]any{"type": "string", "description": "The file's path in the company's files folder, or its full path."},
				},
				"required": []string{"key", "path"},
			},
			Annotations: write,
		},
		{
			Name:  "comment_on_issue",
			Title: "Comment on a Jira issue",
			Description: fmt.Sprintf("Add a comment to an issue on https://%s, in Markdown or in Jira wiki markup, for example to say what you found or what you changed. "+
				"Wiki markup is the way to show images attached with add_attachment: !screenshot.png|width=600!. "+
				"When your swarble task refers to this issue, swarble already posts your reply there as a comment, so don't post the same thing with this tool.", cfg.Site),
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"key":  key,
					"body": map[string]any{"type": "string", "description": "The comment, in Markdown or, with format wiki, in Jira wiki markup."},
					"format": map[string]any{"type": "string", "enum": []string{"markdown", "wiki"},
						"description": "How body is written: markdown (the default), or wiki for Jira wiki markup (h2. Title, *bold*, {code}…{code}, " +
							"[text|https://…], !screenshot.png|width=600! for an attached image)."},
				},
				"required": []string{"key", "body"},
			},
			Annotations: write,
		},
	}
}

// defaultComments is how many comments get_issue returns when not asked.
const defaultComments = 10

// commented is what comment_on_issue returns.
type commented struct {
	Issue string `json:"issue"`
	URL   string `json:"url"`
}

// call runs one tool and returns its JSON output.
func (cfg ServerConfig) call(ctx context.Context, name string, args json.RawMessage) (any, error) {
	switch name {
	case "search_issues":
		var a struct {
			JQL        string `json:"jql"`
			MaxResults int    `json:"max_results"`
		}
		if err := mcp.DecodeArgs(args, &a); err != nil || strings.TrimSpace(a.JQL) == "" {
			return nil, errors.New("jql is required")
		}
		if a.MaxResults == 0 {
			a.MaxResults = 30
		}
		res, err := cfg.Client.Search(ctx, cfg.within(a.JQL), a.MaxResults)
		if err != nil {
			return nil, err
		}
		// A query that gets out of the parentheses around it still finds
		// nothing of other projects.
		res.Issues = slices.DeleteFunc(res.Issues, func(is Issue) bool { _, err := cfg.issue(is.Key); return err != nil })
		return res, nil
	case "get_issue":
		var a struct {
			Key      string `json:"key"`
			Comments *int   `json:"comments"`
		}
		if err := mcp.DecodeArgs(args, &a); err != nil || a.Key == "" {
			return nil, errors.New("key is required")
		}
		key, err := cfg.issue(a.Key)
		if err != nil {
			return nil, err
		}
		n := defaultComments
		if a.Comments != nil {
			n = min(max(*a.Comments, 0), MaxComments)
		}
		d, err := cfg.Client.Issue(ctx, key, n)
		if err != nil {
			return nil, err
		}
		// An issue moved to another project answers to its old key too.
		if _, err := cfg.issue(d.Key); err != nil {
			return nil, err
		}
		return d, nil
	case "download_attachment", "add_attachment":
		var a struct {
			Key        string `json:"key"`
			Attachment string `json:"attachment"`
			Path       string `json:"path"`
		}
		if err := mcp.DecodeArgs(args, &a); err != nil {
			return nil, fmt.Errorf("invalid arguments: %v", err)
		}
		key, err := cfg.issue(a.Key)
		if err != nil {
			return nil, err
		}
		if name == "download_attachment" {
			return cfg.Client.DownloadAttachment(ctx, key, a.Attachment, cfg.Dir)
		}
		f, err := companyfiles.Open(cfg.Dir, a.Path, maxUpload)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return cfg.Client.AddAttachment(ctx, key, f)
	case "list_projects":
		var a struct {
			Query string `json:"query"`
		}
		mcp.DecodeArgs(args, &a)
		ps, err := cfg.Client.Projects(ctx, a.Query)
		if err != nil {
			return nil, err
		}
		return slices.DeleteFunc(ps, func(p Project) bool { return cfg.project(p.Key) != nil }), nil
	case "create_issue", "update_issue":
		var a struct {
			Key         string   `json:"key"`
			Project     string   `json:"project"`
			IssueType   string   `json:"issue_type"`
			Summary     string   `json:"summary"`
			Description string   `json:"description"`
			Assignee    string   `json:"assignee"`
			Priority    string   `json:"priority"`
			Labels      []string `json:"labels"`
			DueDate     string   `json:"due_date"`
			Parent      string   `json:"parent"`
		}
		if err := mcp.DecodeArgs(args, &a); err != nil {
			return nil, fmt.Errorf("invalid arguments: %v", err)
		}
		f := IssueFields{Summary: a.Summary, Description: a.Description, Assignee: a.Assignee, Priority: a.Priority, Labels: a.Labels, Due: a.DueDate}
		if name == "update_issue" {
			if strings.TrimSpace(a.Key) == "" {
				return nil, errors.New("key is required")
			}
			key, err := cfg.issue(a.Key)
			if err != nil {
				return nil, err
			}
			return cfg.Client.UpdateIssue(ctx, key, f)
		}
		if strings.TrimSpace(a.Project) == "" {
			return nil, errors.New("project is required, by its key, like PROJ")
		}
		if err := cfg.project(a.Project); err != nil {
			return nil, err
		}
		if strings.TrimSpace(a.Parent) != "" {
			if _, err := cfg.issue(a.Parent); err != nil {
				return nil, fmt.Errorf("the parent %w", err)
			}
		}
		f.Type, f.Parent = a.IssueType, a.Parent
		return cfg.Client.CreateIssue(ctx, a.Project, f)
	case "transition_issue":
		var a struct {
			Key     string `json:"key"`
			Status  string `json:"status"`
			Comment string `json:"comment"`
		}
		if err := mcp.DecodeArgs(args, &a); err != nil {
			return nil, fmt.Errorf("invalid arguments: %v", err)
		}
		key, err := cfg.issue(a.Key)
		if err != nil {
			return nil, err
		}
		return cfg.Client.TransitionIssue(ctx, key, a.Status, a.Comment)
	case "comment_on_issue":
		var a struct {
			Key    string `json:"key"`
			Body   string `json:"body"`
			Format string `json:"format"`
		}
		if err := mcp.DecodeArgs(args, &a); err != nil {
			return nil, fmt.Errorf("invalid arguments: %v", err)
		}
		key, err := cfg.issue(a.Key)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(a.Body) == "" {
			return nil, errors.New("the comment is empty")
		}
		switch strings.ToLower(strings.TrimSpace(a.Format)) {
		case "", "markdown":
			err = cfg.Client.AddComment(ctx, key, a.Body)
		case "wiki":
			err = cfg.Client.AddWikiComment(ctx, key, a.Body)
		default:
			return nil, fmt.Errorf("the format is markdown or wiki, not %q", a.Format)
		}
		if err != nil {
			return nil, err
		}
		return commented{Issue: key, URL: IssueURL(cfg.Site, key)}, nil
	}
	return nil, fmt.Errorf("unknown tool %q", name)
}

// NewServer is the Jira MCP server. Its tools read, create and update
// issues, move them through their workflow, comment on them and download
// and attach files, as the API token's account and as far as its Jira
// permissions allow and in the projects the integration is limited to;
// none deletes anything. Downloads go to cfg.Dir, the company's files folder.
func NewServer(cfg ServerConfig) mcp.Server {
	scope := "every project the account sees"
	if keys := cfg.projectKeys(); len(keys) > 0 {
		scope = "the projects " + strings.Join(keys, ", ") + " only"
	}
	return mcp.Server{
		Name:    "swarble-jira",
		Title:   "Jira (Swarble)",
		Version: "1.0.0",
		Instructions: fmt.Sprintf("Access to the Jira Cloud site https://%s as the API token's account, set up in Swarble's Settings → Integrations, for %s. "+
			"These tools search and read issues and their attachments, create and update issues, move them through their workflow, comment on them "+
			"and attach files to them, as far as the account's Jira permissions allow. There is no tool to delete anything. "+
			"Link issues as https://%s/browse/<KEY>.", cfg.Site, scope, cfg.Site),
		Tools: cfg.tools(),
		Call:  cfg.call,
	}
}

// Serve runs the Jira MCP server over newline-delimited JSON-RPC (the stdio
// transport) until in is closed or ctx is done.
func Serve(ctx context.Context, in io.Reader, out io.Writer, cfg ServerConfig) error {
	return mcp.Serve(ctx, in, out, NewServer(cfg))
}
