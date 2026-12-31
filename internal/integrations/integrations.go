// Package integrations connects agents to outside services: Jira, GitHub,
// Google Calendar, Apple Calendar (iCloud or any CalDAV server), Google
// Analytics, a mailbox, Slack and Telegram. An admin adds an integration
// once, for the company, and picks the agents that use it on each agent's
// page.
//
// What an integration lets an agent do is a set of tools: an MCP server of
// Swarble's own, in a package of its kind (jira/, github/, calendar/,
// googleanalytics/, email/, slack/, telegram/). Swarble serves them to the
// runs of the agents that use them itself, over HTTP on an address of this
// computer that only the run knows (Host, host.go), so that the
// integrations' tokens and passwords never leave Swarble: an agent uses
// the tools, and never sees what they sign in with.
//
// This file is what every kind shares: what a kind is, its settings, and
// how they are checked, shown and tested. Each kind is in a file of its own
// (jira.go, github.go, calendar.go, googleanalytics.go, email.go, slack.go,
// telegram.go), with what agents that use it are told; telegram.go also
// hears what the company's Telegram bot hears (Bots).
package integrations

import (
	"cmp"
	"context"
	"errors"
	"net/mail"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/integrations/calendar"
	"github.com/swarble/swarble/internal/integrations/connect"
	"github.com/swarble/swarble/internal/integrations/github"
	"github.com/swarble/swarble/internal/integrations/jira"
	"github.com/swarble/swarble/internal/integrations/mcp"
	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

// Kind is a kind of integration: the settings it takes, how to test them,
// and what it gives the agents that use it.
//
// What people read of a kind (its description, its settings' labels, help
// and placeholders, its options' labels) is written in English, marked with
// i18n.Mark, and said in the company's language by In.
type Kind struct {
	Type        string  `json:"type"`
	Name        string  `json:"name"`
	Description string  `json:"description"` // what agents can do with it, for the people adding it
	Fields      []Field `json:"fields"`

	// summary says what a configured integration reaches, in a few words,
	// in language lang.
	summary func(lang string, v map[string]string) string
	// defaultName names an integration added without a name.
	defaultName func(v map[string]string) string
	// fill gives the settings that follow from the others, such as a
	// service account's email from its key. They aren't secret.
	fill func(v map[string]string) map[string]string
	// test checks the settings v against the service.
	test func(ctx context.Context, v map[string]string) (TestResult, error)
	// tools is the MCP server of integration in for a run.
	tools func(in models.Integration, run Run) (mcp.Server, error)
	// note tells an agent what it can do with in, whose tools are those of
	// the MCP server named server.
	note func(in models.Integration, server string) string
}

// Field is a setting of a kind of integration.
type Field struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Kind is "" for a line of text, "textarea" for several lines (a key
	// file's), "select" for one of Options, or "checkbox" for a yes/no
	// setting ("true" or empty).
	Kind        string   `json:"kind,omitempty"`
	Options     []Option `json:"options,omitempty"`
	Default     string   `json:"default,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Help        string   `json:"help,omitempty"`
	HelpURL     string   `json:"help_url,omitempty"`
	// Secret marks a setting the web UI never gets back, such as a token.
	// It is kept encrypted, and only the integration's tools use it.
	Secret   bool `json:"secret"`
	Required bool `json:"required"`
	// List marks a list, kept as text, its items separated by commas.
	List bool `json:"list,omitempty"`
	// ByConnect marks a setting Swarble fills in by itself, as the chats a
	// Telegram bot is added to: what is sent for it is ignored.
	ByConnect bool `json:"by_connect,omitempty"`
	// normalize cleans and checks a value that isn't empty. What is wrong
	// is a message of i18n's (i18n.Errorf), which Merge says in the
	// admin's language.
	normalize func(string) (string, error)
}

// Option is a choice of a "select" field.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// In returns kind k as people read it in language lang (see Kind). Its
// name is a product's, but for a kind named in words (Email).
func (k *Kind) In(lang string) *Kind {
	out := *k
	out.Name, out.Description = i18n.Say(lang, k.Name), i18n.Say(lang, k.Description)
	out.Fields = make([]Field, len(k.Fields))
	for i, f := range k.Fields {
		f.Label, f.Help, f.Placeholder = i18n.Say(lang, f.Label), i18n.Say(lang, f.Help), i18n.Say(lang, f.Placeholder)
		options := make([]Option, len(f.Options))
		for j, o := range f.Options {
			options[j] = Option{Value: o.Value, Label: i18n.Say(lang, o.Label)}
		}
		if f.Options == nil {
			options = nil
		}
		f.Options = options
		out.Fields[i] = f
	}
	return &out
}

// KindsIn are the kinds, as people read them in language lang (see Kind),
// by name, as the web UI offers them.
func KindsIn(lang string) []*Kind {
	kinds := make([]*Kind, len(Kinds))
	for i, k := range Kinds {
		kinds[i] = k.In(lang)
	}
	slices.SortStableFunc(kinds, func(a, b *Kind) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return kinds
}

// Kinds are the kinds of integrations Swarble has.
var Kinds = []*Kind{&jiraKind, &githubKind, &googleCalendarKind, &caldavKind, &googleAnalyticsKind, &emailKind, &slackKind, &telegramKind}

// KindOf returns the kind of type t, or nil if Swarble has none.
func KindOf(t string) *Kind {
	for _, k := range Kinds {
		if k.Type == t {
			return k
		}
	}
	return nil
}

// View fills in what the web UI shows of integration in, in language
// lang: which secrets are set, whether it has every setting it needs, its
// summary, and its problem, if it has one (marked with i18n.Mark where it
// is found, as the store does).
func View(lang string, in models.Integration) models.Integration {
	in.SecretsSet = map[string]bool{}
	in.Problem = i18n.Say(lang, in.Problem)
	k := KindOf(in.Type)
	if k == nil {
		in.Problem = cmp.Or(in.Problem, i18n.Sprintf(lang, "This Swarble doesn't know %q integrations.", in.Type))
		return in
	}
	v := in.Settings()
	in.Configured = in.Problem == ""
	for _, f := range k.Fields {
		if f.Secret {
			in.SecretsSet[f.Key] = in.Secrets[f.Key] != ""
		}
		if f.Required && v[f.Key] == "" {
			in.Configured = false
		}
	}
	if in.Configured && k.summary != nil {
		in.Summary = k.summary(lang, v)
	}
	return in
}

// Merge checks the settings submitted for an integration of kind k and
// merges them with those of stored, the integration being changed (a
// blank one for a new one): a secret setting left out or empty keeps its
// value, and one Swarble fills in by itself (ByConnect) keeps its value
// whatever is sent. It returns the integration's settings and secrets, and
// what is wrong with them, written for the admin in language lang, if
// anything.
func Merge(lang string, k *Kind, stored models.Integration, submitted map[string]string) (values, secrets map[string]string, err error) {
	var problems []string
	for key := range submitted {
		if !slices.ContainsFunc(k.Fields, func(f Field) bool { return f.Key == key }) {
			problems = append(problems, i18n.Sprintf(lang, "%s has no setting %q.", k.Name, key))
		}
	}
	values, secrets = map[string]string{}, map[string]string{}
	keep := func(f Field) {
		if f.Secret {
			if old := stored.Secrets[f.Key]; old != "" {
				secrets[f.Key] = old
			}
		} else if old := stored.Values[f.Key]; old != "" {
			values[f.Key] = old
		}
	}
	for _, f := range k.Fields {
		v, sent := submitted[f.Key]
		v = strings.TrimSpace(v)
		switch {
		case f.ByConnect, f.Secret && (!sent || v == ""):
			keep(f)
		case v == "":
		default:
			if f.normalize != nil {
				n, err := f.normalize(v)
				if err != nil {
					problems = append(problems, i18n.Sprintf(lang, "%s: %s", i18n.Say(lang, f.Label), sentence(i18n.Text(lang, err))))
					continue
				}
				v = n
			}
			if f.Secret {
				secrets[f.Key] = v
			} else {
				values[f.Key] = v
			}
		}
		if f.Required && !f.ByConnect && values[f.Key] == "" && secrets[f.Key] == "" {
			problems = append(problems, i18n.Sprintf(lang, "%s is needed.", i18n.Say(lang, f.Label)))
		}
	}
	if k.fill != nil {
		all := models.Integration{Values: values, Secrets: secrets}.Settings()
		for key, v := range k.fill(all) {
			values[key] = v
		}
	}
	if len(problems) > 0 {
		return nil, nil, errors.New(strings.Join(problems, " "))
	}
	return values, secrets, nil
}

// DefaultName is the name of an integration of kind k with settings v
// added without one.
func DefaultName(k *Kind, v map[string]string) string {
	name := k.Name
	if k.defaultName != nil {
		name = cmp.Or(k.defaultName(v), name)
	}
	if r := []rune(name); len(r) > models.MaxIntegrationName {
		name = string(r[:models.MaxIntegrationName])
	}
	return name
}

// TestResult is what testing an integration's settings found: whether it
// connected and as whom (Message), and what the account can see, for
// picking what agents work on. Projects are Jira's, Account and
// Repositories GitHub's, Calendars and ServiceAccount the calendars'; the
// other kinds answer with Fill, the settings that follow from the
// connection, and Choices, what to pick for the list setting Field.
type TestResult struct {
	OK             bool                `json:"ok"`
	Message        string              `json:"message"`
	Projects       []jira.Project      `json:"projects,omitempty"`
	Account        *github.Account     `json:"account,omitempty"`
	Repositories   []github.Repo       `json:"repositories,omitempty"`
	Calendars      []calendar.Calendar `json:"calendars,omitempty"`
	ServiceAccount string              `json:"service_account,omitempty"`
	Fill           map[string]string   `json:"fill,omitempty"`
	Field          string              `json:"field,omitempty"`
	Choices        []connect.Choice    `json:"choices,omitempty"`
}

// testTimeout is how long a connection test may take.
const testTimeout = 20 * time.Second

// Test checks the settings v of an integration of kind k against the
// service. A test that fails is a result too: OK is false, and Message
// says why. What it says is in the language of ctx (see i18n.Language):
// a kind's test writes its messages so.
func Test(ctx context.Context, k *Kind, v map[string]string) TestResult {
	ctx, cancel := context.WithTimeout(ctx, testTimeout)
	defer cancel()
	res, err := k.test(ctx, v)
	if err != nil {
		return TestResult{Message: sentence(i18n.Text(i18n.Language(ctx), err))}
	}
	res.OK = true
	return res
}

// fromConnect is a connection test's result, of a kind whose package
// answers in connect's form.
func fromConnect(r connect.Result, err error) (TestResult, error) {
	if err != nil {
		return TestResult{}, err
	}
	return TestResult{Message: r.Message, Fill: r.Fill, Field: r.Field, Choices: r.Choices}, nil
}

// Run is what a run of an agent gives the tools of its integrations.
type Run struct {
	Agent models.Agent
	Dir   string       // the company's files folder, by its real path: where tools save files, and send them from
	Store *store.Store // for what Swarble keeps for the tools, like what was said in Telegram chats
}

// sentence is s as the web UI shows it: from a capital letter, with a
// full stop.
func sentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	r, n := utf8.DecodeRuneInString(s)
	s = string(unicode.ToUpper(r)) + s[n:]
	if !strings.HasSuffix(s, ".") && !strings.HasSuffix(s, "?") && !strings.HasSuffix(s, "!") && !strings.HasSuffix(s, ")") {
		s += "."
	}
	return s
}

// normalizeEmail checks an email address. What is wrong is a message of
// i18n's, said in the admin's language (see Merge).
func normalizeEmail(s string) (string, error) {
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || len(s) > 254 {
		return "", i18n.Errorf("enter a valid email address")
	}
	return s, nil
}

// normalizeToken checks a token or a key, as pasted: no spaces in it. What
// is wrong is a message of i18n's, as normalizeEmail's.
func normalizeToken(s string) (string, error) {
	if len(s) > 4096 || strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r == 0x7f }) {
		return "", i18n.Errorf("it looks wrong: paste it without spaces")
	}
	return s, nil
}

// capitalized is s with its first letter a capital: "acme" is "Acme".
func capitalized(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
