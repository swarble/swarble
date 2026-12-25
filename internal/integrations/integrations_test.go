package integrations

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/integrations/mcp"
	"github.com/swarble/swarble/internal/integrations/companyfiles"
	"github.com/swarble/swarble/internal/models"
)

func TestMerge(t *testing.T) {
	stored := models.Integration{
		Values:  map[string]string{"site": "acme.atlassian.net", "email": "ada@acme.com", "projects": "PROJ"},
		Secrets: map[string]string{"api_token": "old-token"},
	}
	// A secret left empty keeps its value; a list is written one way.
	values, secrets, err := Merge("en", &jiraKind, stored, map[string]string{"site": "https://Acme.atlassian.net/browse/X-1", "email": "ada@acme.com",
		"api_token": "", "projects": "ops proj"})
	if err != nil || values["site"] != "acme.atlassian.net" || secrets["api_token"] != "old-token" || values["projects"] != "OPS, PROJ" {
		t.Fatalf("merged = %v %v, %v", values, secrets, err)
	}
	// A new secret replaces it; an empty setting takes the old one out.
	values, secrets, err = Merge("en", &jiraKind, stored, map[string]string{"site": "acme.atlassian.net", "email": "ada@acme.com", "api_token": "new-token"})
	if err != nil || secrets["api_token"] != "new-token" || values["projects"] != "" {
		t.Fatalf("merged = %v %v, %v", values, secrets, err)
	}
	// What is wrong is said, all of it.
	_, _, err = Merge("en", &jiraKind, models.Integration{}, map[string]string{"site": "jira.example.com", "nope": "x"})
	for _, want := range []string{`no setting "nope"`, "Jira site:", "Account email is needed", "API token is needed"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("merge error = %v, want %q", err, want)
		}
	}
	// What Swarble fills in by itself keeps its value, whatever is sent.
	tg := models.Integration{Values: map[string]string{"chats": "-1001"}, Secrets: map[string]string{"bot_token": "123456789:AAH-abcdefghijklmnopqrstuvwxyz0123"}}
	values, secrets, err = Merge("en", &telegramKind, tg, map[string]string{"chats": "-2002"})
	if err != nil || values["chats"] != "-1001" || secrets["bot_token"] == "" {
		t.Errorf("merged = %v %v, %v", values, secrets, err)
	}
	// A setting that follows from another is filled in.
	key := `{"type":"service_account","client_email":"swarble@acme.iam.gserviceaccount.com","private_key":"-----BEGIN PRIVATE KEY-----\nx\n-----END PRIVATE KEY-----\n"}`
	values, _, err = Merge("en", &googleCalendarKind, models.Integration{}, map[string]string{"service_account_key": key, "calendars": "ada@gmail.com"})
	if err != nil || values["account"] != "swarble@acme.iam.gserviceaccount.com" {
		t.Errorf("filled = %v, %v", values, err)
	}
}

func TestView(t *testing.T) {
	in := View("en", models.Integration{Type: "jira", Name: "Acme Jira", Values: map[string]string{"site": "acme.atlassian.net", "email": "ada@acme.com"},
		Secrets: map[string]string{"api_token": "tok-secret"}})
	if !in.Configured || !in.SecretsSet["api_token"] || in.Summary != "acme.atlassian.net" {
		t.Errorf("view = %+v", in)
	}
	if in := View("en", models.Integration{Type: "jira", Values: map[string]string{"site": "acme.atlassian.net"}}); in.Configured || in.SecretsSet["api_token"] {
		t.Errorf("without a token = %+v", in)
	}
	// The JSON has no secrets.
	b, _ := json.Marshal(in)
	if bytes.Contains(b, []byte("tok-secret")) || bytes.Contains(b, []byte(`"secrets"`)) {
		t.Errorf("JSON = %s", b)
	}
	if in := View("en", models.Integration{Type: "fax"}); in.Configured || in.Problem == "" {
		t.Errorf("an unknown kind = %+v", in)
	}
}

func TestDefaultName(t *testing.T) {
	for _, tc := range []struct {
		kind *Kind
		v    map[string]string
		want string
	}{
		{&jiraKind, map[string]string{"site": "acme.atlassian.net"}, "Acme Jira"},
		{&githubKind, map[string]string{"repos": "acme/web, acme/api"}, "Acme GitHub"},
		{&githubKind, map[string]string{"account": "octocat"}, "Octocat GitHub"},
		{&caldavKind, map[string]string{}, "iCloud Calendar"},
		{&slackKind, map[string]string{"workspace": "acme.slack.com"}, "Acme Slack"},
		{&emailKind, map[string]string{"address": "ada@acme.com"}, "ada@acme.com"},
	} {
		if got := DefaultName(tc.kind, tc.v); got != tc.want {
			t.Errorf("DefaultName(%s, %v) = %q, want %q", tc.kind.Type, tc.v, got, tc.want)
		}
	}
}

// echoKind is a kind for the tests: its one tool saves what it is given in
// the run's workspace, as an integration's download does.
var echoKind = Kind{
	Type:   "echo",
	Name:   "Echo",
	Fields: []Field{{Key: "token", Label: "Token", Secret: true, Required: true}},
	tools: func(in models.Integration, run Run) (mcp.Server, error) {
		if in.Setting("token") == "bad" {
			return mcp.Server{}, errors.New("the token is bad")
		}
		closed := false
		return mcp.Server{
			Name: "echo",
			Tools: []mcp.Tool{{Name: "save", Description: "Saves text in a file.", InputSchema: map[string]any{"type": "object"}}},
			Call: func(ctx context.Context, name string, args json.RawMessage) (any, error) {
				var a struct{ Path, Text string }
				mcp.DecodeArgs(args, &a)
				n, err := companyfiles.Save(run.Dir, a.Path, strings.NewReader(a.Text), 100)
				return map[string]any{"saved": n, "as": run.Agent.Name, "closed": closed}, err
			},
			Close: func() { closed = true },
		}, nil
	},
	note: func(in models.Integration, server string) string { return "Echo (" + in.Name + ") with the " + server + " tools." },
}

func TestHost(t *testing.T) {
	Kinds = append(Kinds, &echoKind)
	defer func() { Kinds = Kinds[:len(Kinds)-1] }()
	h, err := Listen()
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	dir := t.TempDir()
	run := Run{Agent: models.Agent{Name: "Writer"}, Dir: dir}
	list := []models.Integration{
		{ID: "echo", Type: "echo", Name: "Echo", Secrets: map[string]string{"token": "good"}},
		{ID: "broken", Type: "echo", Name: "Broken", Secrets: map[string]string{"token": "bad"}},
		{ID: "unset", Type: "echo", Name: "Unset"},
	}
	tools := h.Open(list, run, func(name string) bool { return name == "echo" }) // the agent has an MCP server called echo
	url := tools.Servers["echo-2"]
	if len(tools.Servers) != 1 || !strings.HasPrefix(url, "http://127.0.0.1:") {
		t.Fatalf("servers = %v", tools.Servers)
	}
	if len(tools.Notes) != 3 || tools.Notes[0] != "Echo (Echo) with the echo-2 tools." || !strings.Contains(tools.Notes[1], "the token is bad") ||
		!strings.Contains(tools.Notes[2], "isn't working") {
		t.Errorf("notes = %q", tools.Notes)
	}

	post := func(body string) (int, map[string]any) {
		t.Helper()
		res, err := http.Post(url, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		b, _ := io.ReadAll(res.Body)
		json.Unmarshal(b, &out)
		return res.StatusCode, out
	}
	if code, out := post(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`); code != 200 ||
		out["result"].(map[string]any)["protocolVersion"] != "2025-06-18" {
		t.Errorf("initialize = %d %v", code, out)
	}
	if code, _ := post(`{"jsonrpc":"2.0","method":"notifications/initialized"}`); code != http.StatusAccepted {
		t.Errorf("a notification = %d", code)
	}
	if _, out := post(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`); len(out["result"].(map[string]any)["tools"].([]any)) != 1 {
		t.Errorf("tools/list = %v", out)
	}
	_, out := post(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"save","arguments":{"path":"notes/a.txt","text":"hello"}}}`)
	if text := out["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"]; text != `{"as":"Writer","closed":false,"saved":5}` {
		t.Errorf("tools/call = %v", out)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "notes", "a.txt")); string(b) != "hello" {
		t.Errorf("saved %q", b)
	}
	// A path out of the workspace is refused.
	_, out = post(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"save","arguments":{"path":"../out.txt","text":"x"}}}`)
	if r := out["result"].(map[string]any); r["isError"] != true {
		t.Errorf("saving out of the workspace = %v", out)
	}
	if res, _ := http.Get(url); res.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET = %d", res.StatusCode)
	}

	// Once the run has ended, nothing answers at its address.
	tools.Close()
	if res, _ := http.Post(url, "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":5,"method":"tools/list"}`)); res.StatusCode != http.StatusNotFound {
		t.Errorf("after the run = %d", res.StatusCode)
	}
	if res, _ := http.Post(strings.TrimSuffix(url, "/echo-2")+"x/echo-2", "application/json", nil); res.StatusCode != http.StatusNotFound {
		t.Errorf("another key = %d", res.StatusCode)
	}
}

func TestKindsHaveWhatTheyNeed(t *testing.T) {
	for _, k := range Kinds {
		if k.test == nil || k.tools == nil || k.note == nil || k.Description == "" {
			t.Errorf("%s lacks something", k.Type)
		}
		for _, f := range k.Fields {
			if f.Secret && f.List {
				t.Errorf("%s.%s is a secret list", k.Type, f.Key)
			}
		}
	}
}
