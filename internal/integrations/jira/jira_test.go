package jira

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestNormalizeSite(t *testing.T) {
	for in, want := range map[string]string{
		"acme.atlassian.net": "acme.atlassian.net", " https://Acme.atlassian.net/jira/software ": "acme.atlassian.net",
		"http://my-team.atlassian.net?x": "my-team.atlassian.net",
	} {
		if got, err := NormalizeSite(in); err != nil || got != want {
			t.Errorf("NormalizeSite(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "example.com", "atlassian.net", "acme.atlassian.net.evil.com", "169.254.169.254", "-x.atlassian.net"} {
		if got, err := NormalizeSite(bad); err == nil {
			t.Errorf("NormalizeSite(%q) = %q, want an error", bad, got)
		}
	}
}

func TestParseProjects(t *testing.T) {
	if got, err := ParseProjects(" proj, OPS ops;web2 "); err != nil || got != "PROJ, OPS, WEB2" {
		t.Errorf("ParseProjects = %q, %v", got, err)
	}
	if _, err := ParseProjects("PROJ, not-a-key"); err == nil {
		t.Error("invalid key accepted")
	}
}

// fakeJira answers the endpoints the client uses, checking basic auth.
func fakeJira(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); !ok || u != "me@acme.com" || p != "tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/rest/api/3/myself":
			io.WriteString(w, `{"displayName":"Ada Lovelace","emailAddress":"me@acme.com"}`)
		case "/rest/api/3/search/jql":
			if r.URL.Query().Get("jql") == "bad" {
				w.WriteHeader(http.StatusBadRequest)
				io.WriteString(w, `{"errorMessages":["Error in the JQL Query"]}`)
				return
			}
			if !strings.Contains(r.URL.Query().Get("fields"), "issuelinks") {
				io.WriteString(w, `{"issues":[]}`)
				return
			}
			io.WriteString(w, `{"issues":[{"key":"PROJ-1","fields":{"summary":"Fix login","status":{"name":"In Progress","statusCategory":{"name":"In Progress"}},
				"assignee":{"displayName":"Grace"},"priority":{"name":"High"},"issuetype":{"name":"Bug"},"updated":"2026-09-30T10:00:00.000+0200",
				"duedate":"2026-10-03","labels":["auth"],
				"issuelinks":[{"type":{"inward":"is blocked by","outward":"blocks"},"inwardIssue":{"key":"OPS-9","fields":{"summary":"Upgrade IdP","status":{"name":"Review","statusCategory":{"name":"In Progress"}}}}},
				  {"type":{"inward":"is blocked by","outward":"blocks"},"outwardIssue":{"key":"PROJ-7","fields":{"summary":"Sign up","status":{"name":"Backlog","statusCategory":{"name":"To Do"}}}}}]}}],"nextPageToken":"abc"}`)
		case "/rest/api/3/issue/PROJ-1", "/rest/api/3/issue/OPS-70": // OPS-70 is its old key, from before it moved to PROJ
			io.WriteString(w, `{"key":"PROJ-1","fields":{"summary":"Fix login","status":{"name":"Blocked"},
				"description":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Users cannot "},{"type":"text","text":"log in."}]},
				  {"type":"bulletList","content":[{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"Safari"}]}]},
				  {"type":"listItem","content":[{"type":"paragraph","content":[{"type":"mention","attrs":{"text":"@Grace"}}]}]}]}]},
				"issuelinks":[{"type":{"inward":"is blocked by","outward":"blocks"},"inwardIssue":{"key":"OPS-9","fields":{"summary":"Upgrade IdP","status":{"name":"To Do"}}}}],
				"comment":{"total":7,"comments":[{"author":{"displayName":"A"},"created":"2026-09-01T00:00:00.000+0000","body":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"old"}]}]}},
				  {"author":{"displayName":"B"},"created":"2026-09-29T00:00:00.000+0000","body":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"new"}]}]}}]}}}`)
		case "/rest/api/3/project/search":
			io.WriteString(w, `{"values":[{"key":"PROJ","name":"Project","projectTypeKey":"software"}]}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, `{"errorMessages":["Issue does not exist or you do not have permission to see it."]}`)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func testClient(t *testing.T) *Client {
	c := NewClient("acme.atlassian.net", "me@acme.com", "tok")
	c.BaseURL = fakeJira(t).URL
	return c
}

func TestClient(t *testing.T) {
	ctx := context.Background()
	c := testClient(t)

	if u, err := c.Myself(ctx); err != nil || u.DisplayName != "Ada Lovelace" {
		t.Errorf("Myself = %+v, %v", u, err)
	}
	bad := *c
	bad.Token = "wrong"
	if _, err := bad.Myself(ctx); err == nil || !strings.Contains(err.Error(), "rejected the email and API token") {
		t.Errorf("wrong token: err = %v", err)
	}

	res, err := c.Search(ctx, "project = PROJ", 10)
	if err != nil || len(res.Issues) != 1 || !res.More {
		t.Fatalf("Search = %+v, %v", res, err)
	}
	is := res.Issues[0]
	if is.Key != "PROJ-1" || is.Status != "In Progress" || is.Assignee != "Grace" || is.Updated != "2026-09-30" || is.URL != c.BaseURL+"/browse/PROJ-1" {
		t.Errorf("issue = %+v", is)
	}
	// Links come as seen from the issue, without their summaries.
	if b, _ := json.Marshal(is.Links); string(b) != `[{"relation":"is blocked by","key":"OPS-9","status":"Review","status_category":"In Progress"},`+
		`{"relation":"blocks","key":"PROJ-7","status":"Backlog","status_category":"To Do"}]` {
		t.Errorf("links = %s", b)
	}
	if _, err := c.Search(ctx, "bad", 10); err == nil || !strings.Contains(err.Error(), "Error in the JQL Query") {
		t.Errorf("bad JQL: err = %v", err)
	}

	d, err := c.Issue(ctx, "proj-1", 1)
	if err != nil {
		t.Fatal(err)
	}
	if d.Description != "Users cannot log in.\n\n- Safari\n- @Grace" {
		t.Errorf("description = %q", d.Description)
	}
	if len(d.Links) != 1 || d.Links[0].Relation != "is blocked by" || d.Links[0].Key != "OPS-9" {
		t.Errorf("links = %+v", d.Links)
	}
	if d.CommentCount != 7 || len(d.Comments) != 1 || d.Comments[0].Body != "new" {
		t.Errorf("comments = %d %+v", d.CommentCount, d.Comments)
	}
	// This fake can't give the latest comments: the note says so.
	if !strings.Contains(d.CommentsNote, "1 of its 7 comments, oldest first, but not the latest") {
		t.Errorf("note = %q", d.CommentsNote)
	}
	if _, err := c.Issue(ctx, "../../etc", 1); err == nil {
		t.Error("an invalid key reached Jira")
	}

	if ps, err := c.Projects(ctx, "pro"); err != nil || len(ps) != 1 || ps[0].Key != "PROJ" {
		t.Errorf("Projects = %+v, %v", ps, err)
	}
}

func TestADFText(t *testing.T) {
	if got := ADFText(json.RawMessage(`"plain text"`)); got != "plain text" {
		t.Errorf("string body = %q", got)
	}
	if got := ADFText(nil); got != "" {
		t.Errorf("empty = %q", got)
	}
	doc := `{"type":"doc","content":[{"type":"heading","content":[{"type":"text","text":"Steps"}]},
		{"type":"orderedList","content":[{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"Open"}]}]},
		{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"Click"},{"type":"hardBreak"},{"type":"text","text":"twice"}]}]}]},
		{"type":"codeBlock","content":[{"type":"text","text":"x := 1"}]}]}`
	want := "Steps\n\n1. Open\n2. Click\n  twice\n```\nx := 1\n```"
	if got := ADFText(json.RawMessage(doc)); got != want {
		t.Errorf("ADFText =\n%s\nwant\n%s", got, want)
	}

	// Images and files show by the names of their attachments.
	media := `{"type":"doc","content":[
		{"type":"paragraph","content":[{"type":"text","text":"See "},{"type":"mediaInline","attrs":{"id":"u1","type":"file","alt":"log.txt"}},{"type":"text","text":" too."}]},
		{"type":"mediaSingle","attrs":{"layout":"center"},"content":[{"type":"media","attrs":{"id":"u2","type":"file","collection":"c","alt":"screenshot.png"}},
		  {"type":"caption","content":[{"type":"text","text":"The error"}]}]},
		{"type":"mediaGroup","content":[{"type":"media","attrs":{"type":"file","__fileName":"spec.pdf"}},{"type":"media","attrs":{"type":"file","id":"u4"}}]},
		{"type":"mediaSingle","content":[{"type":"media","attrs":{"type":"external","url":"https://example.com/a.png"}}]},
		{"type":"bulletList","content":[{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"Video:"}]},
		  {"type":"mediaSingle","content":[{"type":"media","attrs":{"type":"file","alt":"demo.mov"}}]}]}]}]}`
	want = "See [attachment: log.txt] too.\n\n[attachment: screenshot.png]\nThe error\n\n[attachment: spec.pdf]\n[attachment]\n\n" +
		"[image: https://example.com/a.png]\n\n- Video:\n  [attachment: demo.mov]"
	if got := ADFText(json.RawMessage(media)); got != want {
		t.Errorf("ADFText with media =\n%s\nwant\n%s", got, want)
	}
}

func TestIssueComments(t *testing.T) {
	comment := func(i int) string {
		return fmt.Sprintf(`{"author":{"displayName":"P%d"},"created":"2026-09-01T10:%02d:%02d.000+0000",`+
			`"body":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"c%d"}]}]}}`, i, i/60, i%60, i)
	}
	var pages []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rest/api/3/issue/PROJ-2":
			// 150 comments, of which the issue comes with the first 5.
			var first []string
			for i := 1; i <= 5; i++ {
				first = append(first, comment(i))
			}
			fmt.Fprintf(w, `{"key":"PROJ-2","fields":{"summary":"Many","status":{"name":"To Do"},"comment":{"total":150,"maxResults":5,"comments":[%s]}}}`, strings.Join(first, ","))
		case "/rest/api/3/issue/PROJ-2/comment":
			q := r.URL.Query()
			pages = append(pages, q.Get("orderBy")+" "+q.Get("startAt")+" "+q.Get("maxResults"))
			start, _ := strconv.Atoi(q.Get("startAt"))
			n, _ := strconv.Atoi(q.Get("maxResults"))
			n = min(n, 40) // fewer than asked, as Jira may
			var page []string
			for i := 150 - start; i > 150-start-n && i > 0; i-- {
				page = append(page, comment(i))
			}
			fmt.Fprintf(w, `{"startAt":%d,"maxResults":%d,"total":150,"comments":[%s]}`, start, n, strings.Join(page, ","))
		case "/rest/api/3/issue/PROJ-3":
			// All its comments, though not in order, a long description, a
			// long comment, and attachments, whose IDs are strings or numbers.
			long := `{"author":{"displayName":"Ada"},"created":"2026-09-02T09:00:00.000+0200","body":"` + strings.Repeat("y", 9000) + `"}`
			fmt.Fprintf(w, `{"key":"PROJ-3","fields":{"summary":"Few","status":{"name":"To Do"},"description":"%s",
				"attachment":[{"id":"10001","filename":"screenshot.png","mimeType":"image/png","size":2048,"created":"2026-09-01T10:00:00.000+0000","author":{"displayName":"Grace"}},
				  {"id":10002,"filename":"spec.md","mimeType":"text/markdown","size":12,"created":"2026-09-03T10:00:00.000+0000"}],
				"comment":{"total":3,"comments":[%s,%s,%s]}}}`, strings.Repeat("x", 31000), comment(2), comment(1), long)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	c := NewClient("acme.atlassian.net", "me@acme.com", "tok")
	c.BaseURL = srv.URL
	ctx := context.Background()

	d, err := c.Issue(ctx, "PROJ-2", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Comments) != 100 || d.Comments[0].Body != "c51" || d.Comments[99].Body != "c150" || d.Comments[99].Author != "P150" || d.CommentCount != 150 {
		t.Fatalf("100 of 150 comments: %d, from %+v to %+v, count %d", len(d.Comments), d.Comments[0], d.Comments[len(d.Comments)-1], d.CommentCount)
	}
	if want := []string{"-created 0 100", "-created 40 60", "-created 80 20"}; !slices.Equal(pages, want) {
		t.Errorf("pages = %q, want %q", pages, want)
	}
	if d.CommentsNote != "These are the latest 100 of its 150 comments, oldest first." {
		t.Errorf("note = %q", d.CommentsNote)
	}
	if d, _ := c.Issue(ctx, "PROJ-2", 3); len(d.Comments) != 3 || d.Comments[0].Body != "c148" || !strings.Contains(d.CommentsNote, "Ask for up to 100") {
		t.Errorf("3 of 150 = %+v, %q", d.Comments, d.CommentsNote)
	}
	pages = nil
	if d, _ := c.Issue(ctx, "PROJ-2", 0); len(d.Comments) != 0 || d.CommentCount != 150 || d.CommentsNote != "" || pages != nil {
		t.Errorf("no comments = %+v, pages %q", d, pages)
	}

	d, err = c.Issue(ctx, "PROJ-3", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Comments) != 2 || d.Comments[0].Body != "c2" || len([]rune(d.Comments[1].Body)) != 8001 || d.CommentCount != 3 || pages != nil {
		t.Errorf("latest 2 of 3, oldest first = %d %+v; pages %q", d.CommentCount, d.Comments, pages)
	}
	if len([]rune(d.Description)) != 30001 {
		t.Errorf("description of %d characters", len([]rune(d.Description)))
	}
	want := []Attachment{{ID: "10001", Filename: "screenshot.png", MimeType: "image/png", Size: 2048, Created: "2026-09-01", Author: "Grace"},
		{ID: "10002", Filename: "spec.md", MimeType: "text/markdown", Size: 12, Created: "2026-09-03"}}
	if !slices.Equal(d.Attachments, want) {
		t.Errorf("attachments = %+v", d.Attachments)
	}
	if b, _ := json.Marshal(d); !strings.Contains(string(b), `"attachments":[{"id":"10001"`) || !strings.Contains(string(b), `"comments":[{"author":"P2"`) {
		t.Errorf("JSON = %.300s", b)
	}
}

func TestServe(t *testing.T) {
	cfg := ServerConfig{Client: testClient(t), Site: "acme.atlassian.net", Projects: "PROJ"}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- Serve(context.Background(), inR, outW, cfg) }()
	out := bufio.NewScanner(outR)
	out.Buffer(nil, 1<<20)

	send := func(msg string) {
		if _, err := io.WriteString(inW, msg+"\n"); err != nil {
			t.Fatal(err)
		}
	}
	recv := func() map[string]any {
		t.Helper()
		got := make(chan map[string]any, 1)
		go func() {
			var m map[string]any
			if out.Scan() {
				json.Unmarshal(out.Bytes(), &m)
			}
			got <- m
		}()
		select {
		case m := <-got:
			return m
		case <-time.After(5 * time.Second):
			t.Fatal("no response from the MCP server")
			return nil
		}
	}

	send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`)
	init := recv()
	result, _ := init["result"].(map[string]any)
	if result["protocolVersion"] != "2025-03-26" || result["capabilities"] == nil {
		t.Errorf("initialize = %v", init)
	}
	if in, _ := result["instructions"].(string); !strings.Contains(in, "as the API token's account") || !strings.Contains(in, "no tool to delete") ||
		strings.Contains(strings.ToLower(in), "read-only") {
		t.Errorf("instructions = %q", in)
	}
	send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`) // no answer expected

	send(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	list := recv()
	tools, _ := list["result"].(map[string]any)["tools"].([]any)
	var names []string
	for _, tool := range tools {
		tl := tool.(map[string]any)
		names = append(names, tl["name"].(string))
		// Only the first four read (download_attachment writes only to
		// the company's files folder); none deletes anything.
		ann, _ := tl["annotations"].(map[string]any)
		if readOnly := len(names) <= 4; ann["readOnlyHint"] != readOnly || ann["destructiveHint"] == true && tl["name"] != "update_issue" {
			t.Errorf("%s annotations = %v", tl["name"], ann)
		}
	}
	if strings.Join(names, " ") != "search_issues get_issue download_attachment list_projects create_issue update_issue transition_issue add_attachment comment_on_issue" {
		t.Fatalf("tools = %v", names)
	}
	desc, _ := tools[0].(map[string]any)["description"].(string)
	if !strings.Contains(desc, "https://acme.atlassian.net") || !strings.Contains(desc, "PROJ") {
		t.Errorf("search description = %q", desc)
	}

	send(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"search_issues","arguments":{"jql":"project = PROJ"}}}`)
	call := recv()
	cr, _ := call["result"].(map[string]any)
	content, _ := cr["content"].([]any)
	if cr["isError"] != false || len(content) != 1 || !strings.Contains(content[0].(map[string]any)["text"].(string), `"key":"PROJ-1"`) {
		t.Errorf("tools/call = %v", call)
	}

	send(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"get_issue","arguments":{}}}`)
	if r, _ := recv()["result"].(map[string]any); r["isError"] != true {
		t.Errorf("missing key: result = %v", r)
	}
	send(`{"jsonrpc":"2.0","id":"x","method":"resources/list"}`)
	if e, _ := recv()["error"].(map[string]any); e["code"] != float64(-32601) {
		t.Errorf("unknown method: error = %v", e)
	}

	inW.Close()
	if err := <-done; err != nil {
		t.Errorf("Serve = %v", err)
	}
}

func TestItems(t *testing.T) {
	var pages []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rest/api/3/search/jql":
			q := r.URL.Query()
			pages = append(pages, q.Get("nextPageToken")+"/"+q.Get("maxResults"))
			if q.Get("nextPageToken") == "" {
				io.WriteString(w, `{"issues":[{"key":"OPS-1","fields":{"summary":"One","status":{"name":"Doing","statusCategory":{"key":"indeterminate","name":"In Arbeit"}},
					"description":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Do it."}]}]}}}],"nextPageToken":"p2"}`)
				return
			}
			io.WriteString(w, `{"issues":[{"key":"OPS-2","fields":{"summary":"Two","status":{"name":"Done","statusCategory":{"key":"done"}}}}],"isLast":true}`)
		case "/rest/api/3/issue/OPS-3":
			io.WriteString(w, `{"key":"OPS-3","fields":{"summary":"Three","status":{"name":"To Do","statusCategory":{"key":"new"}}}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, `{"errorMessages":["Issue does not exist or you do not have permission to see it."]}`)
		}
	}))
	t.Cleanup(srv.Close)
	c := NewClient("acme.atlassian.net", "me@acme.com", "tok")
	c.BaseURL = srv.URL

	items, more, err := c.Items(context.Background(), "project = OPS", 150)
	if err != nil || more || len(items) != 2 || pages[0] != "/100" || pages[1] != "p2/100" {
		t.Fatalf("Items = %+v, %v, %v; pages %v", items, more, err, pages)
	}
	if one := items[0]; one.Key != "OPS-1" || one.CategoryKey != "indeterminate" || one.Status != "Doing" || one.Description != "Do it." || one.URL != srv.URL+"/browse/OPS-1" {
		t.Errorf("first item = %+v", one)
	}
	if items, more, _ := c.Items(context.Background(), "project = OPS", 1); len(items) != 1 || !more {
		t.Errorf("limited to one = %+v, more %v", items, more)
	}

	if it, err := c.ItemByKey(context.Background(), "OPS-3"); err != nil || it.Summary != "Three" || it.CategoryKey != "new" {
		t.Errorf("ItemByKey = %+v, %v", it, err)
	}
	_, err = c.ItemByKey(context.Background(), "OPS-4")
	if e, ok := err.(*APIError); !ok || e.Status != http.StatusNotFound {
		t.Errorf("missing issue: err = %v", err)
	}
}
