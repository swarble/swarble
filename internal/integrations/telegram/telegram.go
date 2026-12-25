// Package telegram reaches Telegram as a bot the company makes with
// @BotFather, whose token it gives Swarble. It backs the Telegram
// integration: Swarble uses it to test the token, to hear what the bot
// hears (GetUpdates), which links the chats people add it to with a link of
// the integration's and keeps what is said there for a day, and serves its
// MCP server (NewServer) to the agents that use it, which send messages and
// files to the linked chats and read what was said there.
package telegram

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/integrations/chattext"
	"github.com/swarble/swarble/internal/integrations/connect"
)

// Keys of the integration's values.
const (
	// FieldToken is the bot's token, as @BotFather gives it.
	FieldToken = "bot_token"
	// FieldBot is the bot's @username, filled in when it connects.
	FieldBot = "bot"
	// FieldChats are the chats linked to the integration, by ID: people
	// added the bot to them with a link of the integration's. Agents send
	// to them only.
	FieldChats = "chats"
)

// APIURL is Telegram's Bot API. Swarble only ever talks to it; tests point
// it elsewhere.
var APIURL = "https://api.telegram.org"

// MaxText is the longest message Telegram takes, in characters (UTF-16
// code units; bytes here, which is never more).
const MaxText = 4096

// Client calls the Bot API with a bot's token.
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

// APIError is an answer of Telegram's that isn't ok.
type APIError struct {
	Code        int
	Description string
	RetryAfter  time.Duration
}

// Error is what e says, in English, as the tools tell agents.
func (e *APIError) Error() string { return e.Message().Error() }

// Message is what e says, as a message of i18n's: in the language of
// whoever reads it (see i18n.Text).
func (e *APIError) Message() error {
	switch {
	case e.Code == http.StatusUnauthorized || e.Code == http.StatusNotFound:
		return i18n.Errorf("Telegram rejected the bot token. Copy it again from @BotFather (/mybots → the bot → API Token).")
	case e.Code == http.StatusTooManyRequests:
		return i18n.Errorf("Telegram's rate limit was reached; try again in %s", cmp.Or(e.RetryAfter, time.Minute))
	case e.Code == http.StatusConflict:
		return i18n.Errorf("another program reads this bot's messages (Telegram allows one at a time): give Swarble a bot of its own, made with @BotFather")
	case strings.Contains(e.Description, "chat not found"):
		return i18n.Errorf("Telegram knows no such chat, or the bot isn't in it: add the bot to the group first")
	case strings.Contains(e.Description, "bot was blocked"), strings.Contains(e.Description, "bot was kicked"):
		return i18n.Errorf("the bot was removed from that chat, or blocked: add it again")
	}
	return i18n.Errorf("Telegram: %s", cmp.Or(e.Description, strconv.Itoa(e.Code)))
}

// ForPeople is err, an error of the Client's, as people read it: an
// *APIError as its Message, which i18n.Text says in their language, and
// any other error as it is.
func ForPeople(err error) error {
	if e, ok := err.(*APIError); ok {
		return e.Message()
	}
	return err
}

// IsParseError reports whether err is Telegram refusing a message's
// formatting, which then goes as plain text.
func IsParseError(err error) bool {
	e, ok := asAPIError(err)
	return ok && e.Code == http.StatusBadRequest && strings.Contains(e.Description, "can't parse entities")
}

// call posts params, JSON, to the Bot API's method and decodes its result
// into out.
func (c *Client) call(ctx context.Context, method string, params any, out any) error {
	b, err := json.Marshal(params)
	if err != nil {
		return err
	}
	return c.send(ctx, method, "application/json", bytes.NewReader(b), out)
}

func (c *Client) send(ctx context.Context, method, contentType string, body io.Reader, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/bot"+c.Token+"/"+method, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	res, err := c.HTTP.Do(req)
	if err != nil {
		// The URL has the token in it: say only where.
		return i18n.Errorf("could not reach Telegram (%s)", strings.ReplaceAll(err.Error(), c.Token, "…"))
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return i18n.Errorf("could not read Telegram's answer: %w", err)
	}
	var r struct {
		OK          bool            `json:"ok"`
		Result      json.RawMessage `json:"result"`
		Description string          `json:"description"`
		ErrorCode   int             `json:"error_code"`
		Parameters  struct {
			RetryAfter int `json:"retry_after"`
		} `json:"parameters"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return i18n.Errorf("Telegram answered %s with something that isn't its API's JSON", res.Status)
	}
	if !r.OK {
		return &APIError{Code: cmp.Or(r.ErrorCode, res.StatusCode), Description: r.Description, RetryAfter: time.Duration(r.Parameters.RetryAfter) * time.Second}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(r.Result, out)
}

// User is a Telegram user, or the bot itself.
type User struct {
	ID        int64  `json:"id"`
	Bot       bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name,omitempty"`
	Username  string `json:"username,omitempty"`
	// ReadsGroups says whether the bot gets every message of the groups
	// it is in: its privacy mode is off (getMe only).
	ReadsGroups bool `json:"can_read_all_group_messages,omitempty"`
}

// Name is how people know u.
func (u User) Name() string {
	return cmp.Or(strings.TrimSpace(u.FirstName+" "+u.LastName), u.Username, strconv.FormatInt(u.ID, 10))
}

// Chat is a chat: a group, a supergroup, a channel or a private chat.
type Chat struct {
	ID        int64  `json:"id"`
	Type      string `json:"type"`
	Title     string `json:"title,omitempty"`
	Username  string `json:"username,omitempty"`
	FirstName string `json:"first_name,omitempty"`
	LastName  string `json:"last_name,omitempty"`
}

// Name is how people know c.
func (c Chat) Name() string {
	return cmp.Or(c.Title, strings.TrimSpace(c.FirstName+" "+c.LastName), "@"+c.Username)
}

// Message is a message of a chat.
type Message struct {
	ID      int64    `json:"message_id"`
	From    *User    `json:"from,omitempty"`
	Chat    Chat     `json:"chat"`
	Date    int64    `json:"date"`
	Text    string   `json:"text,omitempty"`
	Caption string   `json:"caption,omitempty"`
	ReplyTo *Message `json:"reply_to_message,omitempty"`
	// Document, Photo (in each of its sizes, the largest last), Video,
	// Audio and Voice are files sent with it, if any.
	Document *File  `json:"document,omitempty"`
	Photo    []File `json:"photo,omitempty"`
	Video    *File  `json:"video,omitempty"`
	Audio    *File  `json:"audio,omitempty"`
	Voice    *File  `json:"voice,omitempty"`
}

// File is a file sent in a chat. Photos and voice messages have no name.
type File struct {
	ID   string `json:"file_id"`
	Name string `json:"file_name,omitempty"`
	Type string `json:"mime_type,omitempty"`
	Size int    `json:"file_size,omitempty"`
	// Path is where the Bot API has it to download (getFile only).
	Path string `json:"file_path,omitempty"`
}

// Said is what m says: its text, or its caption.
func (m Message) Said() string { return cmp.Or(m.Text, m.Caption) }

// Attached is the file sent with m, if any, with a name: a photo in its
// largest size.
func (m Message) Attached() (File, bool) {
	var f File
	switch {
	case m.Document != nil:
		f = *m.Document
	case len(m.Photo) > 0:
		f = m.Photo[len(m.Photo)-1]
		f.Name, f.Type = "photo.jpg", "image/jpeg"
	case m.Video != nil:
		f = *m.Video
		f.Name = cmp.Or(f.Name, "video.mp4")
	case m.Audio != nil:
		f = *m.Audio
		f.Name = cmp.Or(f.Name, "audio.mp3")
	case m.Voice != nil:
		f = *m.Voice
		f.Name = cmp.Or(f.Name, "voice.ogg")
	default:
		return File{}, false
	}
	f.Name = cmp.Or(f.Name, "file")
	return f, true
}

// Update is something that happened to the bot: a message in a chat it is
// in, or it was added to a chat or left one (MyChatMember).
type Update struct {
	ID           int64         `json:"update_id"`
	Message      *Message      `json:"message,omitempty"`
	ChannelPost  *Message      `json:"channel_post,omitempty"`
	MyChatMember *MemberUpdate `json:"my_chat_member,omitempty"`
}

// MemberUpdate is the bot's membership of a chat changing: who changed it,
// and what it is now (its Status: "member", "administrator", "left",
// "kicked", …).
type MemberUpdate struct {
	Chat Chat `json:"chat"`
	From User `json:"from"`
	New  struct {
		Status string `json:"status"`
	} `json:"new_chat_member"`
}

// Gone reports whether the bot is out of the chat now.
func (u MemberUpdate) Gone() bool { return u.New.Status == "left" || u.New.Status == "kicked" }

// Me returns the bot.
func (c *Client) Me(ctx context.Context) (User, error) {
	var u User
	err := c.call(ctx, "getMe", map[string]any{}, &u)
	return u, err
}

// Send is a message to send.
type Send struct {
	// Chat is the chat's ID, or a public channel's or group's @username.
	Chat string
	// Text is the HTML Telegram takes (chattext.Telegram writes Markdown
	// so), or plain text when Plain.
	Text  string
	Plain bool
	// ReplyTo is the message it answers, in the same chat; 0 for none.
	ReplyTo int64
}

// chatID is a chat as the Bot API takes it: a number, or an @username.
func chatID(s string) any {
	if n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil {
		return n
	}
	return strings.TrimSpace(s)
}

// SendMessage sends s, and returns the message sent.
func (c *Client) SendMessage(ctx context.Context, s Send) (Message, error) {
	params := map[string]any{"chat_id": chatID(s.Chat), "text": s.Text, "link_preview_options": map[string]any{"is_disabled": true}}
	if !s.Plain {
		params["parse_mode"] = "HTML"
	}
	if s.ReplyTo != 0 {
		params["reply_parameters"] = map[string]any{"message_id": s.ReplyTo, "allow_sending_without_reply": true}
	}
	var m Message
	err := c.call(ctx, "sendMessage", params, &m)
	return m, err
}

// Upload is a file to send.
type Upload struct {
	// Chat is the chat's ID, or a public channel's or group's @username.
	Chat string
	// Name and Data are the file's name and content.
	Name string
	Data []byte
	// Caption is what is said under it: HTML, as Send's Text, or plain
	// text when Plain.
	Caption string
	Plain   bool
	// ReplyTo is the message it answers, in the same chat; 0 for none.
	ReplyTo int64
}

// SendFile sends u, and returns the message sent: an image (PNG, JPEG,
// WebP) of up to 10 MB as a photo and an MP4 as a video, which Telegram
// shows in the chat, anything else, or what Telegram won't show, as a
// document (up to 50 MB).
func (c *Client) SendFile(ctx context.Context, u Upload) (Message, error) {
	kind := shownAs(u.Name, len(u.Data))
	m, err := c.sendFile(ctx, u, kind)
	if e, ok := asAPIError(err); ok && kind != "document" && e.Code == http.StatusBadRequest && !IsParseError(err) {
		// Telegram won't show it, a photo too long, say: it goes as a file.
		m, err = c.sendFile(ctx, u, "document")
	}
	return m, err
}

// shownAs is how Telegram shows the file name, of size bytes: as a
// "photo", a "video", or a "document".
func shownAs(name string, size int) string {
	switch ext := strings.ToLower(filepath.Ext(name)); {
	case (ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".webp") && size <= maxPhoto:
		return "photo"
	case ext == ".mp4":
		return "video"
	}
	return "document"
}

// sendFile sends u as kind, as shownAs gives it.
func (c *Client) sendFile(ctx context.Context, u Upload, kind string) (Message, error) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	w.WriteField("chat_id", fmt.Sprint(chatID(u.Chat)))
	if u.Caption != "" {
		w.WriteField("caption", u.Caption)
		if !u.Plain {
			w.WriteField("parse_mode", "HTML")
		}
	}
	if u.ReplyTo != 0 {
		w.WriteField("reply_parameters", fmt.Sprintf(`{"message_id":%d,"allow_sending_without_reply":true}`, u.ReplyTo))
	}
	if kind == "video" {
		w.WriteField("supports_streaming", "true")
	}
	part, err := w.CreateFormFile(kind, u.Name)
	if err != nil {
		return Message{}, err
	}
	part.Write(u.Data)
	if err := w.Close(); err != nil {
		return Message{}, err
	}
	method := map[string]string{"photo": "sendPhoto", "video": "sendVideo", "document": "sendDocument"}[kind]
	var m Message
	err = c.send(ctx, method, w.FormDataContentType(), &body, &m)
	return m, err
}

// ErrTooBig is a file larger than a download takes.
var ErrTooBig = errors.New("the file is too big")

// Download returns the content of the file id, sent in a chat the bot is
// in, or ErrTooBig if it is more than max bytes (Telegram lets a bot
// download up to 20 MB).
func (c *Client) Download(ctx context.Context, id string, max int) ([]byte, error) {
	var f File
	if err := c.call(ctx, "getFile", map[string]any{"file_id": id}, &f); err != nil {
		if e, ok := asAPIError(err); ok && strings.Contains(e.Description, "file is too big") {
			return nil, ErrTooBig
		}
		return nil, err
	}
	if f.Size > max {
		return nil, ErrTooBig
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/file/bot"+c.Token+"/"+f.Path, nil)
	if err != nil {
		return nil, err
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach Telegram (%s)", strings.ReplaceAll(err.Error(), c.Token, "…"))
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Telegram answered %s to the download", res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, int64(max)+1))
	if err != nil {
		return nil, fmt.Errorf("could not download the file: %w", err)
	}
	if len(data) > max {
		return nil, ErrTooBig
	}
	return data, nil
}

// React sets the bot's reaction to the message id of chat: emoji, one
// Telegram offers as a reaction, like 👀.
func (c *Client) React(ctx context.Context, chat string, id int64, emoji string) error {
	return c.call(ctx, "setMessageReaction", map[string]any{"chat_id": chatID(chat), "message_id": id,
		"reaction": []map[string]string{{"type": "emoji", "emoji": emoji}}}, nil)
}

// GetChat returns the chat chat: its ID, or an @username.
func (c *Client) GetChat(ctx context.Context, chat string) (Chat, error) {
	var ch Chat
	err := c.call(ctx, "getChat", map[string]any{"chat_id": chatID(chat)}, &ch)
	return ch, err
}

// DeleteWebhook stops the bot's updates from going to a webhook, if one was
// set, so that GetUpdates gets them. It keeps those waiting.
func (c *Client) DeleteWebhook(ctx context.Context) error {
	return c.call(ctx, "deleteWebhook", map[string]any{"drop_pending_updates": false}, nil)
}

// GetUpdates waits up to wait seconds for what happened to the bot since
// the update before offset (every message of a chat it is in that it may
// read, and its being added to chats and taken out), and returns it.
func (c *Client) GetUpdates(ctx context.Context, offset int64, wait int) ([]Update, error) {
	var out []Update
	err := c.call(ctx, "getUpdates", map[string]any{"offset": offset, "timeout": wait,
		"allowed_updates": []string{"message", "channel_post", "my_chat_member"}}, &out)
	return out, err
}

// LeaveChat takes the bot out of chat.
func (c *Client) LeaveChat(ctx context.Context, chat string) error {
	return c.call(ctx, "leaveChat", map[string]any{"chat_id": chatID(chat)}, nil)
}

// Say sends text, Markdown, to chat in as many messages as it takes, as
// HTML, or plain where Telegram can't read that, the first as a reply to
// replyTo (0 for none), and returns their IDs.
func Say(ctx context.Context, c *Client, chat, text string, replyTo int64) ([]int64, error) {
	var ids []int64
	for _, part := range chattext.Chunks(text, MaxText-200) {
		m, err := c.SendMessage(ctx, Send{Chat: chat, Text: chattext.Telegram(part), ReplyTo: replyTo})
		if IsParseError(err) {
			m, err = c.SendMessage(ctx, Send{Chat: chat, Text: chattext.Plain(part), Plain: true, ReplyTo: replyTo})
		}
		if err != nil {
			return ids, err
		}
		ids = append(ids, m.ID)
	}
	return ids, nil
}

// Largest files: Telegram takes documents and videos up to 50 MB from
// bots, and photos up to 10 MB; and captions of up to 1024 characters
// (UTF-16 code units).
const (
	MaxFile    = 50 << 20
	maxPhoto   = 10 << 20
	MaxCaption = 1024
)

// SendFileSaying sends the file name, its content data, to chat, as
// SendFile does, in reply to replyTo (0 for none), with caption, Markdown,
// under it, as HTML, or plain where Telegram can't read that.
func SendFileSaying(ctx context.Context, c *Client, chat, name string, data []byte, caption string, replyTo int64) (Message, error) {
	u := Upload{Chat: chat, Name: name, Data: data, Caption: chattext.Telegram(caption), ReplyTo: replyTo}
	m, err := c.SendFile(ctx, u)
	if IsParseError(err) {
		u.Caption, u.Plain = chattext.Plain(caption), true
		m, err = c.SendFile(ctx, u)
	}
	return m, err
}

var (
	tokenPattern = regexp.MustCompile(`^\d{5,}:[A-Za-z0-9_-]{30,}$`)
	chatPattern  = regexp.MustCompile(`^(-?\d{1,20}|@[A-Za-z][A-Za-z0-9_]{3,31})$`)
)

// NormalizeToken checks a bot token as @BotFather gives it. What is wrong
// is a message of i18n's, said in the language of whoever reads it.
func NormalizeToken(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !tokenPattern.MatchString(s) {
		return "", i18n.Errorf("that isn't a bot token: @BotFather gives one like 123456789:AAH…")
	}
	return s, nil
}

// NormalizeChat checks a chat as people give it: its ID (-1001234567890),
// or a public group's or channel's @username or t.me link. What is wrong
// is a message of i18n's, as NormalizeToken's.
func NormalizeChat(s string) (string, error) {
	s = strings.TrimSpace(s)
	if rest, ok := strings.CutPrefix(strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://"), "t.me/"); ok {
		s = "@" + strings.Trim(rest, "/")
	}
	if !chatPattern.MatchString(s) {
		return "", i18n.Errorf("%q isn't a Telegram chat: give its ID (-1001234567890) or a public one's @username", s)
	}
	return s, nil
}

// ParseChats checks a list of chats, separated by commas or spaces (see
// NormalizeChat), and returns it written one way.
func ParseChats(s string) (string, error) {
	var out []string
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' }) {
		ch, err := NormalizeChat(f)
		if err != nil {
			return "", err
		}
		if !slices.Contains(out, ch) {
			out = append(out, ch)
		}
	}
	return strings.Join(out, ", "), nil
}

// ChatList is the chats of a list ParseChats wrote.
func ChatList(s string) []string {
	return slices.DeleteFunc(strings.Split(s, ", "), func(x string) bool { return strings.TrimSpace(x) == "" })
}

// Check tests the bot c of an integration with values: who it is, whether
// it reads all of a group's messages, and the chats linked to it, which it
// must still be in. What it says, and its errors, are for the people
// testing it, in the language of ctx (see i18n.Language).
func Check(ctx context.Context, c *Client, values map[string]string) (connect.Result, error) {
	lang := i18n.Language(ctx)
	me, err := c.Me(ctx)
	if err != nil {
		return connect.Result{}, ForPeople(err)
	}
	var names []string
	for _, chat := range ChatList(values[FieldChats]) {
		ch, err := c.GetChat(ctx, chat)
		if err != nil {
			return connect.Result{}, i18n.Errorf("the chat %s: %w. Add @%s to it again, or unlink it", chat, ForPeople(err), me.Username)
		}
		names = append(names, ch.Name())
	}
	msg := i18n.Sprintf(lang, "Connected to Telegram as @%s.", me.Username)
	switch len(names) {
	case 0:
		msg += " " + i18n.Sprintf(lang, "No chat is linked yet: save it, then add the bot to a group with the link Swarble gives.")
	case 1:
		msg += " " + i18n.Sprintf(lang, "It is in 1 linked chat: %s.", names[0])
	default:
		msg += " " + i18n.Sprintf(lang, "It is in %d linked chats: %s.", len(names), strings.Join(names, ", "))
	}
	if !me.ReadsGroups {
		msg += " " + i18n.Sprintf(lang, "In groups it gets only commands, replies to it and mentions of it, until its privacy mode is off (@BotFather, /setprivacy).")
	}
	return connect.Result{Message: msg, Fill: map[string]string{FieldBot: "@" + me.Username}}, nil
}

// asAPIError returns the *APIError in err's chain, if there is one.
func asAPIError(err error) (*APIError, bool) {
	var e *APIError
	ok := errors.As(err, &e)
	return e, ok
}
