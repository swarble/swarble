package slack

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/swarble/swarble/internal/integrations/chattext"
	"github.com/swarble/swarble/internal/integrations/mcp"
)

// ServerConfig is what the MCP server needs: a client with the bot token,
// the channels agents may use (none: every one the app is in), and the
// name of the agent it posts as.
type ServerConfig struct {
	Client   *Client
	Channels []string
	As       string
	// names keeps the names of the workspace's people, by user ID.
	names *sync.Map
	// list keeps the channels, listed once a run.
	list struct {
		sync.Mutex
		channels []Channel
	}
}

// NewConfig is the server configuration for an integration's token, the
// channels agents may use (a list ParseChannels takes; empty for every one
// the app is in), and the agent's name.
func NewConfig(token, channels, as string) (*ServerConfig, error) {
	list, err := ParseChannels(channels)
	if err != nil {
		return nil, err
	}
	return &ServerConfig{Client: NewClient(token, nil), Channels: ChannelList(list), As: as, names: &sync.Map{}}, nil
}

// channels lists the channels the app is in, once.
func (cfg *ServerConfig) channels(ctx context.Context) ([]Channel, error) {
	cfg.list.Lock()
	defer cfg.list.Unlock()
	if cfg.list.channels != nil {
		return cfg.list.channels, nil
	}
	all, err := cfg.Client.Channels(ctx, true)
	if err != nil {
		return nil, err
	}
	cfg.list.channels = all
	return all, nil
}

// allowed reports whether agents may use ch.
func (cfg *ServerConfig) allowed(ch Channel) bool {
	return len(cfg.Channels) == 0 || slices.ContainsFunc(cfg.Channels, func(c string) bool { return c == ch.ID || c == "#"+ch.Name })
}

// channel finds the channel a tool was asked about, by its ID, name or
// link: one the app is in, which agents may use.
func (cfg *ServerConfig) channel(ctx context.Context, s string) (Channel, error) {
	if strings.TrimSpace(s) == "" {
		return Channel{}, errors.New("channel is required: its name (#general) or ID")
	}
	want, err := NormalizeChannel(s)
	if err != nil {
		return Channel{}, err
	}
	all, err := cfg.channels(ctx)
	if err != nil {
		return Channel{}, err
	}
	ch, ok := Find(all, want)
	switch {
	case !ok:
		return Channel{}, fmt.Errorf("the app isn't in %s, or there is no such channel: list_channels lists those it is in. Someone invites it "+
			"with /invite in that channel", want)
	case !cfg.allowed(ch):
		return Channel{}, fmt.Errorf("#%s isn't one of the channels this integration may use (%s). If it should be, ask the user to add it in "+
			"Swarble's Settings → Integrations", ch.Name, strings.Join(cfg.Channels, ", "))
	}
	return ch, nil
}

// name is how people know the user id.
func (cfg *ServerConfig) name(ctx context.Context, id string) string {
	if n, ok := cfg.names.Load(id); ok {
		return n.(string)
	}
	n := id
	if u, err := cfg.Client.UserInfo(ctx, id); err == nil {
		n = u.Shown()
	}
	cfg.names.Store(id, n)
	return n
}

// message is a message as the tools give it: who said it, when, and what,
// in Markdown.
type message struct {
	TS      string   `json:"ts"`
	Time    string   `json:"time"`
	From    string   `json:"from"`
	Text    string   `json:"text"`
	Thread  string   `json:"thread_ts,omitempty"`
	Replies int      `json:"replies,omitempty"`
	Files   []string `json:"files,omitempty"`
}

func (cfg *ServerConfig) messages(ctx context.Context, list []Message) []message {
	out := make([]message, 0, len(list))
	for _, m := range list {
		if m.Subtype == "channel_join" || m.Subtype == "channel_leave" {
			continue
		}
		from := cmp.Or(m.Username, "a bot")
		if m.User != "" {
			from = cfg.name(ctx, m.User)
		}
		mm := message{TS: m.TS, Time: tsTime(m.TS), From: from, Text: Markdown(m.Text, func(id string) string { return cfg.name(ctx, id) })}
		if m.ThreadTS != "" && m.ThreadTS != m.TS {
			mm.Thread = m.ThreadTS
		}
		mm.Replies = m.ReplyCount
		for _, f := range m.Files {
			mm.Files = append(mm.Files, f.Name+" "+f.Permalink)
		}
		out = append(out, mm)
	}
	return out
}

// tsTime is the time of a Slack timestamp, in RFC 3339.
func tsTime(ts string) string {
	secs, _, _ := strings.Cut(ts, ".")
	n, err := strconv.ParseInt(secs, 10, 64)
	if err != nil {
		return ""
	}
	return time.Unix(n, 0).UTC().Format(time.RFC3339)
}

// since reads a bound a tool was given: a Slack timestamp, or a date or
// time (2026-10-25, 2026-10-25T09:00:00Z).
func since(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	if _, err := strconv.ParseFloat(s, 64); err == nil {
		return s, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return strconv.FormatInt(t.Unix(), 10), nil
		}
	}
	return "", fmt.Errorf("%q isn't a time: give a date (2026-10-25), a time in RFC 3339, or a message's ts", s)
}

// slackTokens are what Slack itself reads in a message: mentions of
// people, channels and everyone, which posting keeps as they are.
var slackTokens = regexp.MustCompile(`<@[UW][A-Z0-9]+>|<#[CG][A-Z0-9]+(?:\|[^>]*)?>|<!(?:here|channel|everyone)>`)

// mrkdwn writes text, Markdown with Slack's mentions in it, as Slack's
// mrkdwn.
func mrkdwn(text string) string {
	var kept []string
	text = slackTokens.ReplaceAllStringFunc(text, func(m string) string {
		kept = append(kept, m)
		return fmt.Sprintf("\x05%d\x05", len(kept)-1)
	})
	out := chattext.Slack(text)
	for i, k := range kept {
		out = strings.Replace(out, fmt.Sprintf("\x05%d\x05", i), k, 1)
	}
	return out
}

const (
	maxRead   = 200
	maxPostMD = 30000
)

func (cfg *ServerConfig) tools() []mcp.Tool {
	readOnly := map[string]any{"readOnlyHint": true, "openWorldHint": true}
	write := map[string]any{"readOnlyHint": false, "destructiveHint": false, "idempotentHint": false, "openWorldHint": true}
	channel := map[string]any{"type": "string", "description": "The channel: its name (#marketing), ID (C0123ABCD) or a link to it."}
	scope := " Any channel the app is in may be used."
	if len(cfg.Channels) > 0 {
		scope = " Only these channels may be used: " + strings.Join(cfg.Channels, ", ") + "."
	}
	return []mcp.Tool{
		{
			Name:        "list_channels",
			Title:       "List Slack channels",
			Description: "List the Slack channels you can use: those the app is in, with each one's ID, name, topic, purpose and how many are in it." + scope,
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
			Annotations: readOnly,
		},
		{
			Name:  "read_messages",
			Title: "Read a Slack channel",
			Description: "Read the latest messages of a channel, oldest first: each one's ts, time, who wrote it, its text (in Markdown, mentions " +
				"as @Name), how many replies its thread has, and its files. Read a thread with read_thread.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"channel": channel,
					"limit":   map[string]any{"type": "integer", "minimum": 1, "maximum": maxRead, "description": "How many, at most (default 30)."},
					"since":   map[string]any{"type": "string", "description": "Only messages after this: a date (2026-10-25), a time (RFC 3339) or a message's ts."},
					"before":  map[string]any{"type": "string", "description": "Only messages before this, as since."},
				},
				"required": []string{"channel"},
			},
			Annotations: readOnly,
		},
		{
			Name:        "read_thread",
			Title:       "Read a Slack thread",
			Description: "Read the thread of a message, by its ts: the message first, then its replies.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"channel": channel,
					"ts":      map[string]any{"type": "string", "description": "The ts of the thread's first message."},
				},
				"required": []string{"channel", "ts"},
			},
			Annotations: readOnly,
		},
		{
			Name:  "post_message",
			Title: "Post in Slack",
			Description: "Post a message in a channel, or in a message's thread (thread_ts), as you" + orNone(" ("+cfg.As+")", cfg.As) + ". Write it in " +
				"Markdown; mention someone with <@their user ID> (find_people gives it). It returns the message's ts and a link to it.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"channel":   channel,
					"text":      map[string]any{"type": "string", "description": "What to say, in Markdown."},
					"thread_ts": map[string]any{"type": "string", "description": "The ts of the message to reply to in its thread; empty for the channel."},
				},
				"required": []string{"channel", "text"},
			},
			Annotations: write,
		},
		{
			Name:        "add_reaction",
			Title:       "React in Slack",
			Description: "Add an emoji reaction to a message, by its ts: the emoji's name, like eyes, white_check_mark or tada.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"channel": channel,
					"ts":      map[string]any{"type": "string", "description": "The message's ts."},
					"emoji":   map[string]any{"type": "string", "description": "The emoji's name, without colons."},
				},
				"required": []string{"channel", "ts", "emoji"},
			},
			Annotations: write,
		},
		{
			Name:  "find_people",
			Title: "Find people in Slack",
			Description: "Find people of the Slack workspace by name or email: each one's user ID (to mention them: <@ID>), name, display " +
				"name, title and email.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "Words of their name or email; empty lists the first 50."},
				},
			},
			Annotations: readOnly,
		},
	}
}

func orNone(s, cond string) string {
	if cond == "" {
		return ""
	}
	return s
}

func (cfg *ServerConfig) call(ctx context.Context, name string, raw json.RawMessage) (any, error) {
	var a struct {
		Channel  string `json:"channel"`
		Limit    int    `json:"limit"`
		Since    string `json:"since"`
		Before   string `json:"before"`
		TS       string `json:"ts"`
		Text     string `json:"text"`
		ThreadTS string `json:"thread_ts"`
		Emoji    string `json:"emoji"`
		Query    string `json:"query"`
	}
	if err := mcp.DecodeArgs(raw, &a); err != nil {
		return nil, fmt.Errorf("bad arguments: %w", err)
	}
	switch name {
	case "list_channels":
		all, err := cfg.channels(ctx)
		if err != nil {
			return nil, err
		}
		type view struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Private bool   `json:"private,omitempty"`
			Members int    `json:"members"`
			Topic   string `json:"topic,omitempty"`
			Purpose string `json:"purpose,omitempty"`
		}
		out := []view{}
		for _, ch := range all {
			if cfg.allowed(ch) {
				out = append(out, view{ch.ID, "#" + ch.Name, ch.Private, ch.Members, ch.Topic.Value, ch.Purpose.Value})
			}
		}
		return map[string]any{"channels": out}, nil
	case "read_messages":
		ch, err := cfg.channel(ctx, a.Channel)
		if err != nil {
			return nil, err
		}
		oldest, err := since(a.Since)
		if err != nil {
			return nil, err
		}
		latest, err := since(a.Before)
		if err != nil {
			return nil, err
		}
		list, more, err := cfg.Client.History(ctx, ch.ID, min(max(cmp.Or(a.Limit, 30), 1), maxRead), oldest, latest)
		if err != nil {
			return nil, err
		}
		slices.Reverse(list)
		return map[string]any{"channel": "#" + ch.Name, "messages": cfg.messages(ctx, list), "more": more}, nil
	case "read_thread":
		ch, err := cfg.channel(ctx, a.Channel)
		if err != nil {
			return nil, err
		}
		if a.TS == "" {
			return nil, errors.New("ts is required: the thread's first message's")
		}
		list, err := cfg.Client.Replies(ctx, ch.ID, a.TS, maxRead)
		if err != nil {
			return nil, err
		}
		return map[string]any{"channel": "#" + ch.Name, "messages": cfg.messages(ctx, list)}, nil
	case "post_message":
		ch, err := cfg.channel(ctx, a.Channel)
		if err != nil {
			return nil, err
		}
		text := strings.TrimSpace(a.Text)
		switch {
		case text == "":
			return nil, errors.New("text is required")
		case len(text) > maxPostMD:
			return nil, fmt.Errorf("text is too long: at most %d bytes", maxPostMD)
		}
		ts, err := cfg.Client.PostMessage(ctx, Post{Channel: ch.ID, Text: mrkdwn(text), Thread: a.ThreadTS, Username: cfg.As})
		if err != nil {
			return nil, err
		}
		link, _ := cfg.Client.Permalink(ctx, ch.ID, ts)
		return map[string]any{"ts": ts, "link": link}, nil
	case "add_reaction":
		ch, err := cfg.channel(ctx, a.Channel)
		if err != nil {
			return nil, err
		}
		if a.TS == "" || a.Emoji == "" {
			return nil, errors.New("ts and emoji are required")
		}
		if err := cfg.Client.React(ctx, ch.ID, a.TS, a.Emoji); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	case "find_people":
		all, err := cfg.Client.Users(ctx)
		if err != nil {
			return nil, err
		}
		type person struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			DisplayName string `json:"display_name,omitempty"`
			Title       string `json:"title,omitempty"`
			Email       string `json:"email,omitempty"`
		}
		q := strings.ToLower(strings.TrimSpace(a.Query))
		out := []person{}
		for _, u := range all {
			if u.Bot {
				continue
			}
			p := person{u.ID, u.Shown(), u.Profile.DisplayName, u.Profile.Title, u.Profile.Email}
			if q == "" || strings.Contains(strings.ToLower(p.Name+" "+p.DisplayName+" "+u.Name+" "+p.Email), q) {
				out = append(out, p)
			}
			if len(out) == 50 {
				break
			}
		}
		return map[string]any{"people": out}, nil
	}
	return nil, fmt.Errorf("unknown tool %q", name)
}

// NewServer is the Slack MCP server: its tools list the channels the app is
// in, read them and their threads, post in them and react, and find people;
// none deletes or changes what anyone said.
func NewServer(cfg *ServerConfig) mcp.Server {
	scope := "the channels the Slack app is in"
	if len(cfg.Channels) > 0 {
		scope = "these channels only: " + strings.Join(cfg.Channels, ", ")
	}
	return mcp.Server{
		Name:    "swarble-slack",
		Title:   "Slack (Swarble)",
		Version: "1.0.0",
		Instructions: "Access to a Slack workspace as the company's Slack app, set up in Swarble's Settings → Integrations, in " + scope + ". " +
			"These tools read channels and threads, post messages and replies, react, and find people. Nothing deletes or edits a message. " +
			"What you post is seen by everyone in the channel: post only what your work calls for.",
		Tools: cfg.tools(),
		Call:  cfg.call,
	}
}

// Serve runs the Slack MCP server over newline-delimited JSON-RPC (the
// stdio transport) until in is closed or ctx is done.
func Serve(ctx context.Context, in io.Reader, out io.Writer, cfg *ServerConfig) error {
	return mcp.Serve(ctx, in, out, NewServer(cfg))
}
