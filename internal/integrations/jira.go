package integrations

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/integrations/jira"
	"github.com/swarble/swarble/internal/integrations/mcp"
	"github.com/swarble/swarble/internal/models"
)

// jiraKind lets agents work on a Jira Cloud site with an API token.
var jiraKind = Kind{
	Type: "jira",
	Name: "Jira",
	Description: i18n.Mark("Lets agents search and read issues, epics and projects on a Jira Cloud site, create and update issues, move them to another status " +
		"and comment on them, as the API token's account and as far as its Jira permissions allow. They can't delete anything."),
	Fields: []Field{
		{Key: jira.FieldSite, Label: i18n.Mark("Jira site"), Placeholder: "your-company.atlassian.net", Required: true,
			Help: i18n.Mark("The address you open Jira at. Pasting any Jira link works too."), normalize: jira.NormalizeSite},
		{Key: jira.FieldEmail, Label: i18n.Mark("Account email"), Placeholder: "you@company.com", Required: true,
			Help: i18n.Mark("The Atlassian account the API token belongs to. Agents see what this account sees."), normalize: normalizeEmail},
		{Key: jira.FieldAPIToken, Label: i18n.Mark("API token"), Secret: true, Required: true,
			Help: i18n.Mark("Create one under Atlassian account → Security → API tokens."), HelpURL: "https://id.atlassian.com/manage-profile/security/api-tokens",
			normalize: normalizeToken},
		{Key: jira.FieldProjects, Label: i18n.Mark("Projects to work on"), Placeholder: "PROJ, OPS", List: true,
			Help: i18n.Mark("Project keys. Agents reach only these; empty means every project the account sees."), normalize: jira.ParseProjects},
	},
	summary: func(lang string, v map[string]string) string { return v[jira.FieldSite] },
	// acme.atlassian.net → "Acme Jira"
	defaultName: func(v map[string]string) string {
		label, _, _ := strings.Cut(v[jira.FieldSite], ".")
		if label == "" {
			return "Jira"
		}
		return capitalized(label) + " Jira"
	},
	test: func(ctx context.Context, v map[string]string) (TestResult, error) {
		c := jira.NewClient(v[jira.FieldSite], v[jira.FieldEmail], v[jira.FieldAPIToken])
		u, err := c.Myself(ctx)
		if err != nil {
			return TestResult{}, jira.Translatable(err)
		}
		who := u.DisplayName
		if u.EmailAddress != "" {
			who += " (" + u.EmailAddress + ")"
		}
		res := TestResult{Message: i18n.Sprintf(i18n.Language(ctx), "Connected to %s as %s.", v[jira.FieldSite], who)}
		// The projects are for picking; the connection works without them.
		if projects, err := c.Projects(ctx, ""); err == nil {
			res.Projects = projects
		} else {
			slog.Warn("listing Jira projects failed", "err", err)
		}
		return res, nil
	},
	tools: func(in models.Integration, run Run) (mcp.Server, error) {
		cfg, err := jira.NewConfig(in.Setting(jira.FieldSite), in.Setting(jira.FieldEmail), in.Setting(jira.FieldAPIToken), in.Setting(jira.FieldProjects))
		if err != nil {
			return mcp.Server{}, err
		}
		cfg.Dir = run.Dir
		return jira.NewServer(cfg), nil
	},
	note: func(in models.Integration, server string) string {
		note := fmt.Sprintf("Jira (%s): you work on the Jira Cloud site https://%s as the API token's account. With the %s tools (search_issues, "+
			"get_issue, download_attachment, add_attachment, list_projects, create_issue, update_issue, transition_issue, comment_on_issue) you can "+
			"search and read issues with their links, attachments and comments (up to their last 100, oldest first), download their files into "+
			"the company's files to look at them, attach files of the company's files, create issues, change their summary, description, assignee, priority, "+
			"labels and due date, move them to another status, and comment on them (in Jira wiki markup to show an attached image), as far as the "+
			"account's Jira permissions allow; they can't delete anything.", in.Name, in.Setting(jira.FieldSite), server)
		if p := in.Setting(jira.FieldProjects); p != "" {
			note += " On this site you work only on the projects " + p + ": the tools refuse issues of other projects, and searches leave them out."
		}
		return note
	},
}
