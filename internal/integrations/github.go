package integrations

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/integrations/github"
	"github.com/swarble/swarble/internal/integrations/mcp"
	"github.com/swarble/swarble/internal/models"
)

// githubKind lets agents work on GitHub's issues and pull requests with an
// access token. Pushing code is the code repositories' (Settings → Code
// repositories): the token stays in Swarble, out of git's reach.
var githubKind = Kind{
	Type: "github",
	Name: "GitHub",
	Description: i18n.Mark("Lets agents read and search repositories, issues and pull requests, open, change, label, assign and close issues, open pull " +
		"requests and comment on issues and pull requests on GitHub, as the token's account. They can't merge or close pull requests, or delete " +
		"anything. To push code, give them a code repository too."),
	Fields: []Field{
		{Key: github.FieldToken, Label: i18n.Mark("Access token"), Secret: true, Required: true,
			Help: i18n.Mark("A fine-grained personal access token with Contents, Issues and Pull requests set to Read and write, for the repositories " +
				"agents may work on."),
			HelpURL: "https://github.com/settings/personal-access-tokens/new", normalize: normalizeToken},
		{Key: github.FieldAccount, Label: i18n.Mark("Account"), Placeholder: "octocat",
			Help: i18n.Mark("The GitHub account the token belongs to. Filled in when you connect."), normalize: github.NormalizeLogin},
		{Key: github.FieldRepos, Label: i18n.Mark("Repositories to work on"), Placeholder: "acme/web, acme/api", List: true,
			Help: i18n.Mark("Owner/name, separated by commas. Agents' GitHub tools reach only these; empty means every repository the " +
				"token reaches."),
			normalize: github.ParseRepos},
	},
	// "@octocat · acme/web, acme/api"
	summary: func(lang string, v map[string]string) string {
		account, repos := v[github.FieldAccount], v[github.FieldRepos]
		switch {
		case account != "" && repos != "":
			return "@" + account + " · " + repos
		case account != "":
			return "@" + account
		case repos != "":
			return repos
		}
		return "GitHub"
	},
	// acme/web → "Acme GitHub"; without repositories, after the account.
	defaultName: func(v map[string]string) string {
		owner, _, _ := strings.Cut(v[github.FieldRepos], "/")
		if owner == "" {
			owner = v[github.FieldAccount]
		}
		if owner == "" {
			return "GitHub"
		}
		return capitalized(owner) + " GitHub"
	},
	test: func(ctx context.Context, v map[string]string) (TestResult, error) {
		c := github.NewClient(v[github.FieldToken])
		a, err := c.User(ctx)
		if err != nil {
			return TestResult{}, github.Translatable(err)
		}
		who := a.Login
		if a.Name != "" {
			who += " (" + a.Name + ")"
		}
		res := TestResult{Message: i18n.Sprintf(i18n.Language(ctx), "Connected to GitHub as %s.", who), Account: &a,
			Fill: map[string]string{github.FieldAccount: a.Login}}
		// The repositories are for picking; the connection works without them.
		if repos, err := c.Repos(ctx); err == nil {
			res.Repositories = repos
		} else {
			slog.Warn("listing GitHub repositories failed", "err", err)
		}
		return res, nil
	},
	tools: func(in models.Integration, run Run) (mcp.Server, error) {
		cfg, err := github.NewConfig(in.Setting(github.FieldToken), in.Setting(github.FieldRepos))
		if err != nil {
			return mcp.Server{}, err
		}
		return github.NewServer(cfg), nil
	},
	note: func(in models.Integration, server string) string {
		who := "the token's account"
		if a := in.Setting(github.FieldAccount); a != "" {
			who = "@" + a
		}
		where := "every repository the token can reach"
		if r := in.Setting(github.FieldRepos); r != "" {
			where = "the repositories " + r
		}
		note := fmt.Sprintf("GitHub (%s): you work on GitHub as %s, in %s. With the %s tools (list_repositories, list_pull_requests, get_pull_request, "+
			"create_pull_request, comment_on_pull_request, search_issues, list_issues, get_issue, list_labels, list_assignees, comment_on_issue, "+
			"create_issue, update_issue) you can read repositories, issues and pull requests, search issues by words, state, labels, assignee and "+
			"author, open issues, change their title, description, labels and assignees, close and reopen them, open pull requests and comment on "+
			"issues and pull requests; you can't merge or close pull requests, or delete anything. GitHub issues are named like acme/web#12. These "+
			"tools don't push code: push your branch with git in a code repository of yours, then open its pull request here.", in.Name, who, where, server)
		if r := in.Setting(github.FieldRepos); r != "" {
			note += " You work only on the repositories " + r + ": the tools refuse others, and searches leave them out."
		}
		return note
	},
}
