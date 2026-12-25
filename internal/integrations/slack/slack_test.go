package slack

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// fakeSlack answers Slack's Web API for the token "xoxb-good", and keeps
// what was posted.
type fakeSlack struct {
	*httptest.Server
	mu     sync.Mutex
	posted []map[string]string
}

func newFakeSlack(t *testing.T) *fakeSlack {
	t.Helper()
	f := &fakeSlack{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth.v2.access" {
			r.ParseForm()
			if r.Header.Get("Authorization") != "" || r.Form.Get("client_secret") != "shh" || r.Form.Get("code") != "c1" ||
				r.Form.Get("redirect_uri") != "https://app.swarble.com/api/hooks/slack/oauth" {
				w.Write([]byte(`{"ok":false,"error":"invalid_code"}`))
				return
			}
			w.Write([]byte(`{"ok":true,"access_token":"xoxb-good","token_type":"bot","bot_user_id":"U0BOT","team":{"id":"T1","name":"Acme"}}`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer xoxb-good" {
			w.Write([]byte(`{"ok":false,"error":"invalid_auth"}`))
			return
		}
		r.ParseForm()
		switch strings.TrimPrefix(r.URL.Path, "/") {
		case "auth.test":
			w.Write([]byte(`{"ok":true,"url":"https://acme.slack.com/","team":"Acme","team_id":"T1","user":"swarble","user_id":"U0BOT","bot_id":"B1"}`))
		case "conversations.list":
			w.Write([]byte(`{"ok":true,"channels":[{"id":"C111111","name":"office","is_member":true,"num_members":5},` +
				`{"id":"C222222","name":"random","is_member":false,"num_members":9},{"id":"G333333","name":"secret","is_private":true,"is_member":true,"num_members":2}]}`))
		case "conversations.history":
			w.Write([]byte(`{"ok":true,"messages":[{"type":"message","user":"U1","text":"second &lt;3 <@U2>","ts":"1761400000.000200"},` +
				`{"type":"message","user":"U2","text":"first <https://x.co|link>","ts":"1761390000.000100","reply_count":2}],"has_more":false}`))
		case "users.info":
			names := map[string]string{"U1": "Ada Lovelace", "U2": "Grace Hopper"}
			fmt.Fprintf(w, `{"ok":true,"user":{"id":%q,"name":"x","profile":{"real_name":%q,"email":"x@acme.com"}}}`, r.Form.Get("user"), names[r.Form.Get("user")])
		case "chat.postMessage":
			f.mu.Lock()
			f.posted = append(f.posted, map[string]string{"channel": r.Form.Get("channel"), "text": r.Form.Get("text"),
				"thread_ts": r.Form.Get("thread_ts"), "username": r.Form.Get("username")})
			f.mu.Unlock()
			w.Write([]byte(`{"ok":true,"ts":"1761400100.000300"}`))
		case "chat.getPermalink":
			w.Write([]byte(`{"ok":true,"permalink":"https://acme.slack.com/archives/C111111/p1761400100000300"}`))
		default:
			w.Write([]byte(`{"ok":false,"error":"unknown_method"}`))
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func TestCheck(t *testing.T) {
	f := newFakeSlack(t)
	defer func(u string) { APIURL = u }(APIURL)
	APIURL = f.URL

	res, err := Check(context.Background(), nil, map[string]string{FieldToken: "xoxb-good"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "Connected to the Slack workspace Acme as @swarble. It is in 2 channels: #office, #secret."; res.Message != want {
		t.Errorf("message = %q", res.Message)
	}
	if res.Fill[FieldWorkspace] != "acme.slack.com" || res.Fill[FieldTeam] != "T1" || res.Field != FieldChannels || len(res.Choices) != 2 {
		t.Errorf("result = %+v", res)
	}
	if _, err := Check(context.Background(), nil, map[string]string{FieldToken: "xoxb-bad"}); err == nil || !strings.Contains(err.Error(), "install it again") {
		t.Errorf("a bad token: %v", err)
	}
}

func TestNormalizeChannel(t *testing.T) {
	for in, want := range map[string]string{
		"#Office": "#office", "office": "#office", "C0123ABCD": "C0123ABCD",
		"https://acme.slack.com/archives/C0123ABCD": "C0123ABCD", "https://app.slack.com/client/T1/C0123ABCD": "C0123ABCD",
	} {
		if got, err := NormalizeChannel(in); err != nil || got != want {
			t.Errorf("NormalizeChannel(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := NormalizeChannel("no spaces please"); err == nil {
		t.Error("a name with spaces passed")
	}
	if got, _ := ParseChannels("#a, b C0123ABCD #a"); got != "#a, #b, C0123ABCD" {
		t.Errorf("ParseChannels = %q", got)
	}
}

func TestMarkdown(t *testing.T) {
	got := Markdown("Hi <@U1|ada>, see <#C1|office> &amp; <https://x.co|the doc> <https://y.co> <!here>", func(id string) string { return "Ada" })
	if want := "Hi @Ada, see #office & [the doc](https://x.co) https://y.co @here"; got != want {
		t.Errorf("Markdown = %q", got)
	}
}

func TestMCP(t *testing.T) {
	f := newFakeSlack(t)
	defer func(u string) { APIURL = u }(APIURL)
	APIURL = f.URL
	cfg, err := NewConfig("xoxb-good", "#office", "Sofia")
	if err != nil {
		t.Fatal(err)
	}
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
	chans, err := call("list_channels", `{}`)
	if err != nil || len(chans["channels"].([]any)) != 1 {
		t.Errorf("channels = %v, %v", chans, err)
	}
	if _, err := call("read_messages", `{"channel":"#secret"}`); err == nil || !strings.Contains(err.Error(), "isn't one of the channels") {
		t.Errorf("a channel it may not use: %v", err)
	}
	read, err := call("read_messages", `{"channel":"office"}`)
	msgs, _ := read["messages"].([]any)
	if err != nil || len(msgs) != 2 || msgs[0].(map[string]any)["text"] != "first [link](https://x.co)" ||
		msgs[1].(map[string]any)["text"] != "second <3 @Grace Hopper" || msgs[1].(map[string]any)["from"] != "Ada Lovelace" {
		t.Errorf("read = %v, %v", read, err)
	}
	posted, err := call("post_message", `{"channel":"C111111","text":"**Done**, <@U2>","thread_ts":"1761390000.000100"}`)
	if err != nil || posted["ts"] != "1761400100.000300" || !strings.HasPrefix(posted["link"].(string), "https://acme.slack.com/") {
		t.Errorf("posted = %v, %v", posted, err)
	}
	if p := f.posted[0]; p["text"] != "*Done*, <@U2>" || p["thread_ts"] != "1761390000.000100" || p["username"] != "Sofia" {
		t.Errorf("post = %v", p)
	}
}

func TestManifest(t *testing.T) {
	m := Manifest("en", "Acme office")
	for _, want := range []string{"  name: Acme office\n", "    display_name: Acme office\n", "      - chat:write.customize\n", "      - groups:history\n",
		"  description: The agents of our Swarble office, in Slack.\n"} {
		if !strings.Contains(m, want) {
			t.Errorf("manifest lacks %q:\n%s", want, m)
		}
	}
	// It names no address: Slack never calls Swarble.
	if strings.Contains(m, "http") || strings.Contains(m, "event_subscriptions") {
		t.Errorf("manifest names an address:\n%s", m)
	}
	if u, err := url.Parse(NewAppURL(m)); err != nil || u.Query().Get("manifest_yaml") != m {
		t.Errorf("new app URL = %v, %v", u, err)
	}
	// A description YAML can't read as it is, as a translation might be,
	// is quoted.
	if got := yamlText("Les agents de notre bureau : dans Slack."); got != `"Les agents de notre bureau : dans Slack."` {
		t.Errorf("yamlText = %s", got)
	}
}
