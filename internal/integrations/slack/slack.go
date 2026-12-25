// Package slack reaches Slack with the bot token of a Slack app that the
// company makes for its workspace, from Manifest, and installs there. It
// backs the Slack integration: Check tests the token, and agents read
// channels and post in them through the tools of its MCP server (mcp.go).
package slack

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/integrations/connect"
)

// Keys of the integration's values.
const (
	// FieldToken is the bot token of the app, installed in the workspace.
	FieldToken = "bot_token"
	// FieldWorkspace and FieldTeam are the workspace's address and its ID,
	// filled in when it connects.
	FieldWorkspace = "workspace"
	FieldTeam      = "team"
	// FieldChannels are the channels agents may read and post in; none
	// for every channel the app is in.
	FieldChannels = "channels"
)

// APIURL is Slack's Web API; tests point it elsewhere.
var APIURL = "https://slack.com/api"

// Scopes are what the app's bot token needs: reading the channels it is in
// and what is said there, posting (in the names of agents, with customize),
// reacting, and knowing who is who.
var Scopes = []string{"channels:history", "channels:read", "groups:history", "groups:read", "chat:write", "chat:write.customize",
	"reactions:write", "users:read", "users:read.email"}

// Manifest is the manifest of the Slack app a company makes for Swarble
// (api.slack.com/apps → Create New App → From a manifest), named name, as
// people see it in Slack, with its description in language lang. The app
// needs no address of Swarble's: agents call Slack, and Slack never calls
// Swarble.
func Manifest(lang, name string) string {
	name = cmp.Or(strings.TrimSpace(name), "Swarble")
	scopes := make([]string, len(Scopes))
	for i, s := range Scopes {
		scopes[i] = "      - " + s
	}
	description := yamlText(i18n.Sprintf(lang, "The agents of our Swarble office, in Slack."))
	return fmt.Sprintf(`display_information:
  name: %[1]s
  description: %[3]s
  background_color: "#1d1d2b"
features:
  bot_user:
    display_name: %[1]s
    always_online: true
oauth_config:
  scopes:
    bot:
%[2]s
settings:
  org_deploy_enabled: false
  socket_mode_enabled: false
  token_rotation_enabled: false
`, name, strings.Join(scopes, "\n"), description)
}

// yamlText is s as a value in YAML: as it is where YAML reads it so, and
// quoted where it doesn't, as a translation with a colon in it.
func yamlText(s string) string {
	plain := s != "" && strings.TrimSpace(s) == s && !strings.ContainsAny(s, ":#\"'{}[]&*!|>%@`\\\n\t") &&
		!strings.ContainsAny(s[:1], "-?,")
	if plain {
		return s
	}
	b, _ := json.Marshal(s)
	return string(b)
}

// NewAppURL is the page of Slack's that makes a new app from manifest m,
// filled in, for someone to pick their workspace and create it.
func NewAppURL(m string) string {
	return "https://api.slack.com/apps?new_app=1&manifest_yaml=" + url.QueryEscape(m)
}

// Client calls Slack's Web API with a bot token.
type Client struct {
	// URL is APIURL; tests point it elsewhere.
	URL   string
	Token string
	HTTP  *http.Client
}

func NewClient(token string, hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	return &Client{URL: APIURL, Token: token, HTTP: hc}
}

// APIError is an answer of Slack's that isn't ok: its error code.
type APIError struct {
	Code   string
	Needed string // the scope a missing_scope error needs
	// RetryAfter is how long Slack's rate limit asks to wait.
	RetryAfter time.Duration
}

// Error is what e says, in English, as the tools tell agents.
func (e *APIError) Error() string { return e.Message().Error() }

// Message is what e says, as a message of i18n's: in the language of
// whoever reads it (see i18n.Text).
func (e *APIError) Message() error {
	switch e.Code {
	case "invalid_auth", "not_authed", "token_revoked", "token_expired", "account_inactive":
		return i18n.Errorf("Slack rejected the app's bot token (%s). The app may have been removed from the workspace: install it again, "+
			"and paste its new bot token in Swarble's Settings → Integrations.", e.Code)
	case "missing_scope":
		if e.Needed == "" {
			return i18n.Errorf("The Slack app lacks the scope it needs: add it under the app's OAuth & Permissions, reinstall " +
				"the app, and paste its bot token again in Swarble's Settings → Integrations")
		}
		return i18n.Errorf("The Slack app lacks the scope %s: add it under the app's OAuth & Permissions, reinstall "+
			"the app, and paste its bot token again in Swarble's Settings → Integrations", e.Needed)
	case "not_in_channel":
		return i18n.Errorf("the app isn't in that channel: invite it there (/invite and the app's name)")
	case "channel_not_found":
		return i18n.Errorf("there is no such channel, or the app can't see it: invite it to a private channel first")
	case "ratelimited":
		return i18n.Errorf("Slack's rate limit was reached; try again in %s", cmp.Or(e.RetryAfter, time.Minute))
	}
	return i18n.Errorf("Slack: %s", e.Code)
}

// forPeople is err, an error of the Client's, as people read it: an
// *APIError as its Message, which i18n.Text says in their language, and
// any other error as it is.
func forPeople(err error) error {
	if e, ok := err.(*APIError); ok {
		return e.Message()
	}
	return err
}

// call posts form to the Web API's method and decodes its answer into out.
func (c *Client) call(ctx context.Context, method string, form url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/"+method, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return i18n.Errorf("could not reach Slack: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		after, _ := strconv.Atoi(res.Header.Get("Retry-After"))
		return &APIError{Code: "ratelimited", RetryAfter: time.Duration(after) * time.Second}
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return i18n.Errorf("could not read Slack's answer: %w", err)
	}
	var r struct {
		OK     bool   `json:"ok"`
		Error  string `json:"error"`
		Needed string `json:"needed"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return i18n.Errorf("Slack answered %s with something that isn't its API's JSON", res.Status)
	}
	if !r.OK {
		return &APIError{Code: cmp.Or(r.Error, res.Status), Needed: r.Needed}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(b, out)
}

// Auth is who the token is: the app's bot user in a workspace.
type Auth struct {
	URL    string `json:"url"`
	Team   string `json:"team"`
	TeamID string `json:"team_id"`
	User   string `json:"user"`
	UserID string `json:"user_id"`
	BotID  string `json:"bot_id"`
}

// AuthTest returns who the token is.
func (c *Client) AuthTest(ctx context.Context) (Auth, error) {
	var a Auth
	err := c.call(ctx, "auth.test", url.Values{}, &a)
	return a, err
}

// Channel is a channel of the workspace.
type Channel struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Private  bool   `json:"is_private"`
	Member   bool   `json:"is_member"`
	Archived bool   `json:"is_archived"`
	Members  int    `json:"num_members"`
	Topic    struct {
		Value string `json:"value"`
	} `json:"topic"`
	Purpose struct {
		Value string `json:"value"`
	} `json:"purpose"`
}

// maxChannels caps the channels listed.
const maxChannels = 2000

// Channels lists the workspace's channels that aren't archived, those the
// app is in only if member: public ones, and the private ones it is in.
func (c *Client) Channels(ctx context.Context, member bool) ([]Channel, error) {
	var out []Channel
	cursor := ""
	for len(out) < maxChannels {
		var r struct {
			Channels []Channel `json:"channels"`
			Meta     struct {
				Next string `json:"next_cursor"`
			} `json:"response_metadata"`
		}
		form := url.Values{"types": {"public_channel,private_channel"}, "exclude_archived": {"true"}, "limit": {"500"}}
		if cursor != "" {
			form.Set("cursor", cursor)
		}
		if err := c.call(ctx, "conversations.list", form, &r); err != nil {
			return nil, err
		}
		for _, ch := range r.Channels {
			if !member || ch.Member {
				out = append(out, ch)
			}
		}
		if cursor = r.Meta.Next; cursor == "" {
			break
		}
	}
	return out, nil
}

// Message is a message of a channel.
type Message struct {
	Type       string `json:"type"`
	Subtype    string `json:"subtype,omitempty"`
	User       string `json:"user,omitempty"`
	BotID      string `json:"bot_id,omitempty"`
	Username   string `json:"username,omitempty"`
	Text       string `json:"text"`
	TS         string `json:"ts"`
	ThreadTS   string `json:"thread_ts,omitempty"`
	ReplyCount int    `json:"reply_count,omitempty"`
	Files      []struct {
		Name      string `json:"name"`
		Permalink string `json:"permalink"`
	} `json:"files,omitempty"`
}

// History returns up to limit messages of channel, the newest first,
// between oldest and latest (Slack timestamps; empty for no bound), and
// whether there are more.
func (c *Client) History(ctx context.Context, channel string, limit int, oldest, latest string) ([]Message, bool, error) {
	var r struct {
		Messages []Message `json:"messages"`
		HasMore  bool      `json:"has_more"`
	}
	form := url.Values{"channel": {channel}, "limit": {strconv.Itoa(limit)}}
	if oldest != "" {
		form.Set("oldest", oldest)
	}
	if latest != "" {
		form.Set("latest", latest)
	}
	err := c.call(ctx, "conversations.history", form, &r)
	return r.Messages, r.HasMore, err
}

// Replies returns the thread of the message ts in channel, it first, and
// up to limit messages in all.
func (c *Client) Replies(ctx context.Context, channel, ts string, limit int) ([]Message, error) {
	var r struct {
		Messages []Message `json:"messages"`
	}
	err := c.call(ctx, "conversations.replies", url.Values{"channel": {channel}, "ts": {ts}, "limit": {strconv.Itoa(limit)}}, &r)
	return r.Messages, err
}

// Post is a message to post.
type Post struct {
	Channel string
	// Text is mrkdwn (chattext.Slack writes Markdown so).
	Text string
	// Thread is the timestamp of the message whose thread it goes in; empty
	// for the channel.
	Thread string
	// Username shows as who posted it, with chat:write.customize; empty for
	// the app's name.
	Username string
}

// PostMessage posts p, and returns its timestamp.
func (c *Client) PostMessage(ctx context.Context, p Post) (string, error) {
	form := url.Values{"channel": {p.Channel}, "text": {p.Text}, "unfurl_links": {"false"}}
	if p.Thread != "" {
		form.Set("thread_ts", p.Thread)
	}
	if p.Username != "" {
		form.Set("username", p.Username)
	}
	var r struct {
		TS string `json:"ts"`
	}
	err := c.call(ctx, "chat.postMessage", form, &r)
	return r.TS, err
}

// Permalink returns the link to the message ts of channel.
func (c *Client) Permalink(ctx context.Context, channel, ts string) (string, error) {
	var r struct {
		Permalink string `json:"permalink"`
	}
	err := c.call(ctx, "chat.getPermalink", url.Values{"channel": {channel}, "message_ts": {ts}}, &r)
	return r.Permalink, err
}

// React adds the reaction name (an emoji's name, like eyes) to the message
// ts of channel; one it has already is no error.
func (c *Client) React(ctx context.Context, channel, ts, name string) error {
	err := c.call(ctx, "reactions.add", url.Values{"channel": {channel}, "timestamp": {ts}, "name": {strings.Trim(name, ":")}}, nil)
	if e, ok := asAPIError(err); ok && e.Code == "already_reacted" {
		return nil
	}
	return err
}

// User is someone in the workspace.
type User struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	RealName string `json:"real_name"`
	Deleted  bool   `json:"deleted"`
	Bot      bool   `json:"is_bot"`
	Profile  struct {
		DisplayName string `json:"display_name"`
		RealName    string `json:"real_name"`
		Email       string `json:"email"`
		Title       string `json:"title"`
	} `json:"profile"`
}

// Shown is how people know u: the name they go by in Slack.
func (u User) Shown() string {
	return cmp.Or(u.Profile.RealName, u.RealName, u.Profile.DisplayName, u.Name, u.ID)
}

// UserInfo returns the user id.
func (c *Client) UserInfo(ctx context.Context, id string) (User, error) {
	var r struct {
		User User `json:"user"`
	}
	err := c.call(ctx, "users.info", url.Values{"user": {id}}, &r)
	return r.User, err
}

// maxUsers caps the people listed.
const maxUsers = 5000

// Users lists the workspace's people, not those deleted.
func (c *Client) Users(ctx context.Context) ([]User, error) {
	var out []User
	cursor := ""
	for len(out) < maxUsers {
		var r struct {
			Members []User `json:"members"`
			Meta    struct {
				Next string `json:"next_cursor"`
			} `json:"response_metadata"`
		}
		form := url.Values{"limit": {"500"}}
		if cursor != "" {
			form.Set("cursor", cursor)
		}
		if err := c.call(ctx, "users.list", form, &r); err != nil {
			return nil, err
		}
		for _, u := range r.Members {
			if !u.Deleted && u.ID != "USLACKBOT" {
				out = append(out, u)
			}
		}
		if cursor = r.Meta.Next; cursor == "" {
			break
		}
	}
	return out, nil
}

var (
	channelID   = regexp.MustCompile(`^[CG][A-Z0-9]{6,}$`)
	channelLink = regexp.MustCompile(`/(?:archives|client/[A-Z0-9]+)/([CG][A-Z0-9]{6,})`)
	channelName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,79}$`)
)

// NormalizeChannel checks a channel as people give it: its ID (C0123ABCD),
// a link to it, or its name (#general, general). It returns the ID, or the
// name with #. What is wrong is a message of i18n's, said in the language
// of whoever reads it.
func NormalizeChannel(s string) (string, error) {
	s = strings.TrimSpace(s)
	if m := channelLink.FindStringSubmatch(s); m != nil {
		return m[1], nil
	}
	if channelID.MatchString(s) {
		return s, nil
	}
	name := strings.ToLower(strings.TrimPrefix(s, "#"))
	if !channelName.MatchString(name) {
		return "", i18n.Errorf("%q isn't a Slack channel: give its name (#general), or a link to it", s)
	}
	return "#" + name, nil
}

// ParseChannels checks a list of channels, separated by commas or spaces
// (see NormalizeChannel), and returns it written one way.
func ParseChannels(s string) (string, error) {
	var out []string
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' }) {
		ch, err := NormalizeChannel(f)
		if err != nil {
			return "", err
		}
		if !slices.Contains(out, ch) {
			out = append(out, ch)
		}
	}
	return strings.Join(out, ", "), nil
}

// ChannelList is the channels of a list ParseChannels wrote.
func ChannelList(s string) []string {
	return slices.DeleteFunc(strings.Split(s, ", "), func(x string) bool { return strings.TrimSpace(x) == "" })
}

// Find returns the channel of channels that ch (an ID or #name) is.
func Find(channels []Channel, ch string) (Channel, bool) {
	name, byName := strings.CutPrefix(ch, "#")
	i := slices.IndexFunc(channels, func(c Channel) bool { return byName && c.Name == name || !byName && c.ID == ch })
	if i < 0 {
		return Channel{}, false
	}
	return channels[i], true
}

// Check tests an integration's values: who the token is, in which
// workspace, and the channels the app is in, for picking those agents use.
// What it says, and its errors, are for the people testing it, in the
// language of ctx (see i18n.Language).
func Check(ctx context.Context, hc *http.Client, values map[string]string) (connect.Result, error) {
	lang := i18n.Language(ctx)
	c := NewClient(values[FieldToken], hc)
	a, err := c.AuthTest(ctx)
	if err != nil {
		return connect.Result{}, forPeople(err)
	}
	all, err := c.Channels(ctx, false)
	if err != nil {
		return connect.Result{}, forPeople(err)
	}
	var in []string
	var choices []connect.Choice
	for _, ch := range all {
		if !ch.Member {
			continue
		}
		in = append(in, "#"+ch.Name)
		var detail string
		switch {
		case ch.Private && ch.Members == 1:
			detail = i18n.Sprintf(lang, "private · 1 member")
		case ch.Private:
			detail = i18n.Sprintf(lang, "private · %d members", ch.Members)
		case ch.Members == 1:
			detail = i18n.Sprintf(lang, "1 member")
		default:
			detail = i18n.Sprintf(lang, "%d members", ch.Members)
		}
		choices = append(choices, connect.Choice{ID: "#" + ch.Name, Name: "#" + ch.Name, Detail: detail})
	}
	msg := i18n.Sprintf(lang, "Connected to the Slack workspace %s as @%s.", a.Team, a.User)
	switch len(in) {
	case 0:
		msg += " " + i18n.Sprintf(lang, "It isn't in any channel yet: invite it to those agents work in (/invite @%s).", a.User)
	case 1:
		msg += " " + i18n.Sprintf(lang, "It is in 1 channel: %s.", in[0])
	default:
		msg += " " + i18n.Sprintf(lang, "It is in %d channels: %s.", len(in), strings.Join(in[:min(len(in), 8)], ", "))
	}
	fill := map[string]string{FieldWorkspace: strings.TrimSuffix(strings.TrimPrefix(a.URL, "https://"), "/"), FieldTeam: a.TeamID}
	return connect.Result{Message: msg, Fill: fill, Field: FieldChannels, Choices: choices}, nil
}

var (
	userMention    = regexp.MustCompile(`<@([UW][A-Z0-9]+)(?:\|[^>]*)?>`)
	channelMention = regexp.MustCompile(`<#[CG][A-Z0-9]+\|([^>]*)>`)
	special        = regexp.MustCompile(`<!(here|channel|everyone)(?:\|[^>]*)?>`)
	linkText       = regexp.MustCompile(`<((?:https?|mailto):[^|>]+)(?:\|([^>]*))?>`)
	unescape       = strings.NewReplacer("&lt;", "<", "&gt;", ">", "&amp;", "&")
)

// Markdown writes text, a message's in Slack, as the office writes it: a
// person's mention with @ and their name (names gives it by user ID), a
// channel's with #, links in Markdown, and the rest as it is.
func Markdown(text string, names func(id string) string) string {
	text = userMention.ReplaceAllStringFunc(text, func(m string) string { return "@" + names(userMention.FindStringSubmatch(m)[1]) })
	text = channelMention.ReplaceAllString(text, "#$1")
	text = special.ReplaceAllString(text, "@$1")
	text = linkText.ReplaceAllStringFunc(text, func(m string) string {
		g := linkText.FindStringSubmatch(m)
		if g[2] == "" || g[2] == g[1] {
			return g[1]
		}
		return "[" + g[2] + "](" + g[1] + ")"
	})
	return unescape.Replace(text)
}

// asAPIError returns the *APIError in err's chain, if there is one.
func asAPIError(err error) (*APIError, bool) {
	var e *APIError
	ok := errors.As(err, &e)
	return e, ok
}
