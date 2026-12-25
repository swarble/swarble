package runner

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

// An agent publishes a page from its workspace with the tools of Swarble's
// MCP server, looks at its sources first, and opens it again to change it.
func TestArtifactTools(t *testing.T) {
	ctx := context.Background()
	st, q, agents := office(t, "Writer")
	w := agents[0]
	st.SaveFile(ctx, "reports", "sales.csv", strings.NewReader("day,total\n2026-12-21,40\n"))
	os.MkdirAll(filepath.Join(w.Workspace, "page"), 0o755)
	os.WriteFile(filepath.Join(w.Workspace, "page", "index.html"), []byte("<h1>Sales</h1>"), 0o644)
	os.WriteFile(filepath.Join(w.Workspace, "page", "app.js"), []byte("swarble.onData(draw)"), 0o644)
	run, _ := st.CreateRun(ctx, models.Run{AgentID: w.ID, UserID: 7, Prompt: "a page of our sales"})
	j := Job{Agent: w, Dir: w.Workspace, Files: st.FilesFolder()}
	// Off, as Swarble runs unless SWARBLE_ARTIFACTS=1: none of their tools.
	if srv := q.officeTools(ctx, run, j, false, false); len(srv.Tools) != len(memoryTools) || strings.Contains(srv.Instructions, "artifact") {
		t.Fatalf("with artifacts off, an agent has %d tools: %s", len(srv.Tools), srv.Instructions)
	}
	q.UseArtifacts(true)
	srv := q.officeTools(ctx, run, j, false, false)
	if len(srv.Tools) != len(memoryTools)+len(artifactTools) {
		t.Fatalf("an agent without colleagues has %d tools", len(srv.Tools))
	}
	call := func(name, args string) (string, error) {
		t.Helper()
		got, err := srv.Call(ctx, name, json.RawMessage(args))
		if s, ok := got.(string); ok {
			return s, err
		}
		b, _ := json.Marshal(got)
		return string(b), err
	}
	sales := `[{"name":"sales","type":"file","path":"reports/sales.csv"}]`

	if got, err := call("preview_sources", `{"sources":`+sales+`}`); err != nil || !strings.Contains(got, "## sales: text, 24 bytes") ||
		!strings.Contains(got, "2026-12-21,40") {
		t.Errorf("preview: %s, %v", got, err)
	}
	for args, want := range map[string]string{
		`{"title":"Sales","path":"page","sources":[{"name":"x","type":"file","path":"nope.csv"}]}`:                    "Nothing was published",
		`{"title":"Sales","path":"page","sources":[{"name":"x","type":"tool","integration":"jira","tool":"search"}]}`: "The integration jira isn't one of yours",
		`{"title":"Sales","path":"page","sources":[{"name":"x y","type":"file","path":"a"}]}`:                         "Source x y: name it",
		`{"title":"","path":"page"}`:                         "Give the artifact a title",
		`{"title":"Sales","path":"/etc"}`:                    "is in neither",
		`{"title":"Sales","path":"../../swarble.db"}`:        "is in neither",
		`{"title":"Sales","path":"page/app.js"}`:             "an HTML file",
		`{"title":"Sales","path":"page","artifact":99}`:      "There is no artifact 99",
		`{"title":"Sales","path":"page","sources":"a list"}`: "aren't what publish_artifact takes",
	} {
		if _, err := call("publish_artifact", args); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("publish %s: %v, want %q", args, err, want)
		}
	}

	got, err := call("publish_artifact", `{"title":"Sales","description":"Sales by day.","path":"page","sources":`+sales+`,"refresh_minutes":60}`)
	if err != nil || !strings.Contains(got, `as artifact 1, version 1`) || !strings.Contains(got, "[Sales](#/artifacts/1)") ||
		!strings.Contains(got, "sales (text, 24 bytes)") || !strings.Contains(got, "older than 60 minutes") {
		t.Fatalf("publish: %s, %v", got, err)
	}
	a, _ := st.Artifact(ctx, 1)
	if a.AgentID != w.ID || a.RunID != run.ID || a.PostID != run.ID || a.RefreshMinutes != 60 || a.RefreshedAt == 0 {
		t.Errorf("published %+v", a)
	}
	if data, _ := st.ArtifactData(ctx, 1); data.Version != 1 || !strings.Contains(string(data.Sources["sales"].Data), "40") {
		t.Errorf("its first data: %+v", data)
	}
	// From the company's files too, by its full path.
	os.WriteFile(filepath.Join(st.FilesFolder(), "board.html"), []byte("<p>Board</p>"), 0o644)
	if got, err := call("publish_artifact", `{"title":"Board","path":"`+filepath.Join(st.FilesFolder(), "board.html")+`"}`); err != nil ||
		!strings.Contains(got, "artifact 2") || !strings.Contains(got, "no sources") {
		t.Errorf("publish from the company's files: %s, %v", got, err)
	}

	if got, err := call("list_artifacts", `{}`); err != nil || !strings.Contains(got, `"title":"Sales"`) || !strings.Contains(got, `"published_by":"Writer"`) ||
		!strings.Contains(got, `{"name":"sales","type":"file"}`) {
		t.Errorf("list: %s, %v", got, err)
	}
	got, err = call("open_artifact", `{"artifact":1}`)
	folder := filepath.Join(w.Workspace, "artifacts", "1")
	if err != nil || !strings.Contains(got, `"version":1`) || !strings.Contains(got, `"path":"reports/sales.csv"`) || !strings.Contains(got, "version 2") {
		t.Fatalf("open: %s, %v", got, err)
	}
	if b, _ := os.ReadFile(filepath.Join(folder, "app.js")); string(b) != "swarble.onData(draw)" {
		t.Errorf("opened into the workspace: %q", b)
	}
	os.WriteFile(filepath.Join(folder, "index.html"), []byte("<h1>Sales, by week</h1>"), 0o644)
	if got, err := call("publish_artifact", `{"title":"Sales","path":"artifacts/1","artifact":1,"note":"By week.","sources":`+sales+`}`); err != nil ||
		!strings.Contains(got, "version 2") {
		t.Errorf("publish again: %s, %v", got, err)
	}
	// Each version it published, of each artifact.
	if r, _ := st.Run(ctx, run.ID); len(r.Artifacts) != 3 || r.Artifacts[1].Version != 2 {
		t.Errorf("the run's artifacts: %+v", r.Artifacts)
	}

	// With colleagues, the office's tools are there too; told how to use them.
	if srv := q.officeTools(ctx, run, j, true, false); len(srv.Tools) != len(artifactTools)+len(memoryTools)+3 {
		t.Errorf("with colleagues: %d tools", len(srv.Tools))
	}
	if p := systemPrompt(w, briefing{artifacts: true}); !strings.Contains(p, "# Artifacts") || !strings.Contains(p, "swarble.onData") {
		t.Errorf("the system prompt:\n%s", p)
	}
}
