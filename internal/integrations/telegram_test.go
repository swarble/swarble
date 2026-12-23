package integrations

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/swarble/swarble/internal/integrations/telegram"
	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

const botToken = "123456789:AAH-abcdefghijklmnopqrstuvwxyz0123"

// fakeBot answers the Bot API for botToken, and keeps what the bot said and
// the chats it left.
type fakeBot struct {
	mu   sync.Mutex
	said []string
	left []string
}

func newFakeBot(t *testing.T) *fakeBot {
	t.Helper()
	f := &fakeBot{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, ok := strings.CutPrefix(r.URL.Path, "/bot"+botToken+"/")
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"ok":false,"error_code":401,"description":"Unauthorized"}`))
			return
		}
		var params map[string]any
		json.NewDecoder(r.Body).Decode(&params)
		f.mu.Lock()
		defer f.mu.Unlock()
		switch method {
		case "getMe":
			w.Write([]byte(`{"ok":true,"result":{"id":42,"is_bot":true,"first_name":"Acme office","username":"acme_office_bot","can_read_all_group_messages":true}}`))
		case "sendMessage":
			f.said = append(f.said, params["text"].(string))
			w.Write([]byte(`{"ok":true,"result":{"message_id":99,"chat":{"id":-1001,"type":"supergroup"},"date":1761400000}}`))
		case "leaveChat":
			f.left = append(f.left, fmt.Sprint(params["chat_id"]))
			w.Write([]byte(`{"ok":true,"result":true}`))
		default:
			w.Write([]byte(`{"ok":true,"result":true}`))
		}
	}))
	t.Cleanup(srv.Close)
	old := telegram.APIURL
	telegram.APIURL = srv.URL
	t.Cleanup(func() { telegram.APIURL = old })
	return f
}

func TestBots(t *testing.T) {
	f := newFakeBot(t)
	st, err := store.Open(t.TempDir(), "", os.DirFS("../../templates"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	in, err := st.AddIntegration(ctx, models.Integration{Type: "telegram", Name: "Telegram", Values: map[string]string{},
		Secrets: map[string]string{"bot_token": botToken}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	b := NewBots(st)
	c := telegram.NewClient(botToken, nil)
	message := func(chat int64, id int64, text string) telegram.Update {
		return telegram.Update{Message: &telegram.Message{ID: id, Chat: telegram.Chat{ID: chat, Type: "supergroup", Title: "Acme team"}, Date: time.Now().Unix(),
			From: &telegram.User{ID: 7, FirstName: "Ada"}, Text: text}}
	}

	link, err := b.Link(ctx, in)
	if err != nil || link.Bot != "@acme_office_bot" || !strings.HasPrefix(link.GroupLink, "https://t.me/acme_office_bot?startgroup=") {
		t.Fatalf("link = %+v, %v", link, err)
	}
	code := strings.TrimPrefix(link.GroupLink, "https://t.me/acme_office_bot?startgroup=")

	// What is said in a chat that isn't linked is kept nowhere.
	if err := b.take(ctx, in.ID, c, message(-1001, 1, "hello?")); err != nil {
		t.Fatal(err)
	}
	// A code that isn't the integration's links nothing.
	if err := b.take(ctx, in.ID, c, message(-1001, 2, "/start@acme_office_bot not-a-code")); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.Integration(ctx, in.ID); got.Values["chats"] != "" || len(f.said) != 1 || !strings.Contains(f.said[0], "an admin opens") {
		t.Fatalf("after a wrong code: %v, said %q", got.Values, f.said)
	}
	// The link's code links the chat, once.
	if err := b.take(ctx, in.ID, c, message(-1001, 3, "/start@acme_office_bot "+code)); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.Integration(ctx, in.ID); got.Values["chats"] != "-1001" || got.Values["bot"] != "@acme_office_bot" || !strings.Contains(f.said[1], "is linked") {
		t.Fatalf("after the code: %v, said %q", got.Values, f.said)
	}
	if err := b.take(ctx, in.ID, c, message(-2002, 4, "/start "+code)); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.Integration(ctx, in.ID); got.Values["chats"] != "-1001" {
		t.Fatalf("a code used twice linked %v", got.Values)
	}
	// What is said in a linked chat is kept, for its agents to read.
	if err := b.take(ctx, in.ID, c, message(-1001, 5, "The launch is on Friday")); err != nil {
		t.Fatal(err)
	}
	said, _ := st.TelegramMessages(ctx, in.ID, "", 10)
	if len(said) != 1 || said[0].Text != "The launch is on Friday" || said[0].From != "Ada" || said[0].ChatName != "Acme team" {
		t.Fatalf("kept = %+v", said)
	}
	// The tools read it.
	in, _ = st.Integration(ctx, in.ID)
	srv, err := telegramKind.tools(in, Run{Store: st, Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	out, err := srv.Call(ctx, "read_messages", json.RawMessage(`{}`))
	if b, _ := json.Marshal(out); err != nil || !strings.Contains(string(b), `"text":"The launch is on Friday"`) {
		t.Errorf("read_messages = %s, %v", b, err)
	}

	// The bot taken out of the chat unlinks it, and what was said there is forgotten.
	gone := telegram.Update{MyChatMember: &telegram.MemberUpdate{Chat: telegram.Chat{ID: -1001}}}
	gone.MyChatMember.New.Status = "kicked"
	if err := b.take(ctx, in.ID, c, gone); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.Integration(ctx, in.ID); got.Values["chats"] != "" {
		t.Errorf("after the bot left: %v", got.Values)
	}
	if said, _ := st.TelegramMessages(ctx, in.ID, "", 10); len(said) != 0 {
		t.Errorf("kept after the bot left: %+v", said)
	}

	// Unlinking a chat has the bot leave it.
	st.SetIntegrationValue(ctx, in.ID, "chats", "-1001, -3003")
	in, _ = st.Integration(ctx, in.ID)
	if err := b.Unlink(ctx, in, "-3003"); err != nil || len(f.left) != 1 || f.left[0] != "-3003" {
		t.Errorf("unlink = %v, left %v", err, f.left)
	}
	if got, _ := st.Integration(ctx, in.ID); got.Values["chats"] != "-1001" {
		t.Errorf("after unlinking: %v", got.Values)
	}
	if err := b.Unlink(ctx, in, "-4004"); err == nil {
		t.Error("unlinked a chat that isn't linked")
	}
}

func TestStartCommand(t *testing.T) {
	for text, code := range map[string]string{"/start abc": "abc", "/start@acme_bot abc": "abc", "/start": "", "/start@acme_bot": ""} {
		m := startCommand.FindStringSubmatch(text)
		if m == nil || m[1] != code {
			t.Errorf("%q = %v", text, m)
		}
	}
	if startCommand.MatchString("/starting abc") || startCommand.MatchString("hi /start abc") {
		t.Error("matched what isn't /start")
	}
}
