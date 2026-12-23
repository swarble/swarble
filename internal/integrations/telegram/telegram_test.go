package telegram

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const goodToken = "123456789:AAH-abcdefghijklmnopqrstuvwxyz0123"

// fakeTelegram answers the Bot API for goodToken, and keeps what was sent.
type fakeTelegram struct {
	*httptest.Server
	mu   sync.Mutex
	sent []map[string]any
}

func newFakeTelegram(t *testing.T) *fakeTelegram {
	t.Helper()
	f := &fakeTelegram{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, ok := strings.CutPrefix(r.URL.Path, "/bot"+goodToken+"/")
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"ok":false,"error_code":401,"description":"Unauthorized"}`))
			return
		}
		var params map[string]any
		if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			json.NewDecoder(r.Body).Decode(&params)
		} else {
			r.ParseMultipartForm(1 << 20)
			params = map[string]any{"chat_id": r.FormValue("chat_id"), "caption": r.FormValue("caption"), "file": method,
				"reply_parameters": r.FormValue("reply_parameters")}
		}
		switch method {
		case "getMe":
			w.Write([]byte(`{"ok":true,"result":{"id":42,"is_bot":true,"first_name":"Acme office","username":"acme_office_bot","can_read_all_group_messages":false}}`))
		case "getChat":
			if id := params["chat_id"]; id != float64(-1001) && id != "@acmeteam" {
				w.WriteHeader(http.StatusBadRequest)
				w.Write([]byte(`{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`))
				return
			}
			w.Write([]byte(`{"ok":true,"result":{"id":-1001,"type":"supergroup","title":"Acme team","username":"acmeteam"}}`))
		case "sendMessage", "sendPhoto", "sendVideo", "sendDocument":
			if method == "sendPhoto" && r.MultipartForm.File["photo"][0].Filename == "tall.png" {
				w.WriteHeader(http.StatusBadRequest)
				w.Write([]byte(`{"ok":false,"error_code":400,"description":"Bad Request: PHOTO_INVALID_DIMENSIONS"}`))
				return
			}
			if params["parse_mode"] == "HTML" && strings.Contains(params["text"].(string), "<b>bad") {
				w.WriteHeader(http.StatusBadRequest)
				w.Write([]byte(`{"ok":false,"error_code":400,"description":"Bad Request: can't parse entities: unclosed tag"}`))
				return
			}
			f.mu.Lock()
			f.sent = append(f.sent, params)
			n := len(f.sent)
			f.mu.Unlock()
			w.Write([]byte(`{"ok":true,"result":{"message_id":` + string(rune('0'+n)) + `,"chat":{"id":-1001,"type":"supergroup"},"date":1761400000}}`))
		default:
			w.Write([]byte(`{"ok":false,"error_code":404,"description":"Not Found"}`))
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func TestCheck(t *testing.T) {
	f := newFakeTelegram(t)
	defer func(u string) { APIURL = u }(APIURL)
	APIURL = f.URL
	res, err := Check(context.Background(), NewClient(goodToken, nil), map[string]string{FieldChats: "-1001"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(res.Message, "Connected to Telegram as @acme_office_bot. It is in 1 linked chats: Acme team. In groups") ||
		res.Fill[FieldBot] != "@acme_office_bot" {
		t.Errorf("result = %+v", res)
	}
	if _, err := Check(context.Background(), NewClient(goodToken, nil), map[string]string{FieldChats: "-1001, -2002"}); err == nil ||
		!strings.Contains(err.Error(), "Add @acme_office_bot to it again") {
		t.Errorf("a chat the bot left: %v", err)
	}
	if _, err := Check(context.Background(), NewClient("1:bad", nil), nil); err == nil || !strings.Contains(err.Error(), "rejected the bot token") {
		t.Errorf("a bad token: %v", err)
	}
}

func TestSay(t *testing.T) {
	f := newFakeTelegram(t)
	defer func(u string) { APIURL = u }(APIURL)
	APIURL = f.URL
	c := NewClient(goodToken, nil)
	if ids, err := Say(context.Background(), c, "-1001", "**Launch** is live", 0); err != nil || len(ids) != 1 {
		t.Fatalf("said = %v, %v", ids, err)
	}
	if got := f.sent[0]; got["text"] != "<b>Launch</b> is live" || got["parse_mode"] != "HTML" {
		t.Errorf("sent = %v", got)
	}
	// What people write that looks like HTML goes as text.
	if _, err := Say(context.Background(), c, "-1001", "<b>bad", 0); err != nil || f.sent[1]["text"] != "&lt;b&gt;bad" {
		t.Errorf("sent = %v, %v", f.sent[1], err)
	}
	if _, err := SendFileSaying(context.Background(), c, "-1001", "chart.png", []byte("png"), "_Weekly_", 0); err != nil {
		t.Fatal(err)
	}
	if got := f.sent[len(f.sent)-1]; got["file"] != "sendPhoto" || got["caption"] != "<i>Weekly</i>" || got["reply_parameters"] != "" {
		t.Errorf("sent file = %v", got)
	}
	SendFileSaying(context.Background(), c, "-1001", "report.pdf", []byte("pdf"), "", 0)
	if got := f.sent[len(f.sent)-1]; got["file"] != "sendDocument" {
		t.Errorf("sent file = %v", got)
	}
	// A video plays in the chat; one in reply answers its message.
	SendFileSaying(context.Background(), c, "-1001", "Answer.MP4", []byte("mp4"), "", 7)
	if got := f.sent[len(f.sent)-1]; got["file"] != "sendVideo" || got["reply_parameters"] != `{"message_id":7,"allow_sending_without_reply":true}` {
		t.Errorf("sent file = %v", got)
	}
	// What Telegram won't show goes as a file.
	if _, err := SendFileSaying(context.Background(), c, "-1001", "tall.png", []byte("png"), "", 0); err != nil {
		t.Fatal(err)
	}
	if got := f.sent[len(f.sent)-1]; got["file"] != "sendDocument" {
		t.Errorf("sent file = %v", got)
	}
}

func TestNormalize(t *testing.T) {
	if _, err := NormalizeToken(goodToken); err != nil {
		t.Error(err)
	}
	if _, err := NormalizeToken("nope"); err == nil {
		t.Error("a bad token passed")
	}
	for in, want := range map[string]string{"-1001234567890": "-1001234567890", "@acmeteam": "@acmeteam", "https://t.me/acmeteam": "@acmeteam"} {
		if got, err := NormalizeChat(in); err != nil || got != want {
			t.Errorf("NormalizeChat(%q) = %q, %v", in, got, err)
		}
	}
	if got, _ := ParseChats("-1001, @acme_team -1001"); got != "-1001, @acme_team" {
		t.Errorf("ParseChats = %q", got)
	}
}

func TestMCP(t *testing.T) {
	f := newFakeTelegram(t)
	defer func(u string) { APIURL = u }(APIURL)
	APIURL = f.URL
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "chart.png"), []byte("png"), 0o644)
	var asked []string
	cfg := ServerConfig{Client: NewClient(goodToken, nil), Bot: "@acme_office_bot", Chats: []string{"-1001"}, Dir: dir,
		Said: func(ctx context.Context, chat string, limit int) ([]Said, error) {
			asked = append(asked, fmt.Sprintf("%s %d", chat, limit))
			return []Said{{ID: 7, Chat: "Acme team", ChatID: "-1001", From: "Ada Lovelace", Time: "2026-10-26T10:00:00Z", Text: "hello bot"}}, nil
		}}
	call := func(name, args string) (map[string]any, error) {
		out, err := cfg.call(context.Background(), name, json.RawMessage(args))
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(out)
		var m map[string]any
		json.Unmarshal(b, &m)
		return m, nil
	}
	if _, err := call("send_message", `{"chat":"-2002","text":"hi"}`); err == nil || !strings.Contains(err.Error(), "isn't a chat linked") {
		t.Errorf("a chat it may not send to: %v", err)
	}
	if out, err := call("send_message", `{"chat":"-1001","text":" **Launch** is live "}`); err != nil || len(out["message_ids"].([]any)) != 1 ||
		f.sent[0]["text"] != "<b>Launch</b> is live" {
		t.Fatalf("sent = %v, %v, %v", out, err, f.sent)
	}
	if out, err := call("send_file", `{"chat":"-1001","path":"chart.png","caption":"_Weekly_"}`); err != nil || out["message_id"] == nil ||
		f.sent[1]["file"] != "sendPhoto" || f.sent[1]["caption"] != "<i>Weekly</i>" {
		t.Errorf("send_file = %v, %v, %v", out, err, f.sent)
	}
	if _, err := call("send_file", `{"chat":"-1001","path":"/etc/hosts"}`); err == nil || !strings.Contains(err.Error(), "isn't in the company's files folder") {
		t.Errorf("sent a file outside the workspace: %v", err)
	}
	read, err := call("read_messages", `{"chat":"-1001"}`)
	if msgs := read["messages"].([]any); err != nil || len(msgs) != 1 || msgs[0].(map[string]any)["from"] != "Ada Lovelace" || asked[0] != "-1001 50" {
		t.Errorf("read = %v, %v, %v", read, err, asked)
	}
	chats, _ := call("list_chats", `{}`)
	if c := chats["chats"].([]any); len(c) != 1 || c[0].(map[string]any)["name"] != "Acme team" {
		t.Errorf("chats = %v", chats)
	}
}
