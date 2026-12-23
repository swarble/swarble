package store

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

// page makes a page's folder in dir: files by name, with their contents.
func page(t *testing.T, dir string, files map[string]string) *os.Root {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return root
}

// readArtifactFile reads file name of version of artifact id.
func readArtifactFile(t *testing.T, s *Store, id int64, version int, name string) string {
	t.Helper()
	f, _, err := s.OpenArtifactFile(context.Background(), id, version, name)
	if err != nil {
		t.Fatalf("open %s of version %d: %v", name, version, err)
	}
	defer f.Close()
	b, _ := io.ReadAll(f)
	return string(b)
}

func TestPublishArtifact(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	a, _ := s.CreateAgent(ctx, writer, "")
	run, _ := s.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "a page of the news"})
	reply, _ := s.CreateRun(ctx, models.Run{AgentID: a.ID, ParentID: run.ID, Prompt: "make it blue"})
	dir := t.TempDir()
	root := page(t, dir, map[string]string{
		"news/index.html":    "<h1>News</h1>",
		"news/app.js":        "swarble.onData(() => {})",
		"news/css/site.css":  "h1 { color: red }",
		"news/.notes.md":     "mine",
		"news/.git/HEAD":     "ref",
		"other/secret.txt":   "not the page's",
		"single/report.html": "<p>Report</p>",
	})
	os.Symlink(filepath.Join(dir, "other/secret.txt"), filepath.Join(dir, "news/link.txt"))

	feed := []models.Source{{Name: "posts", Type: models.SourceWeb, URL: "https://example.com/feed.xml"}}
	got, err := s.PublishArtifact(ctx, models.Artifact{Title: "News", Description: "The industry's news."},
		models.ArtifactVersion{AgentID: a.ID, RunID: run.ID, UserID: 7, Sources: feed}, root, "news")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID == 0 || got.Version != 1 || got.AgentID != a.ID || got.PostID != run.ID || got.RefreshMinutes != models.DefaultRefreshMinutes ||
		len(got.Sources) != 1 || got.Sources[0].URL != feed[0].URL {
		t.Fatalf("published %+v", got)
	}
	if body := readArtifactFile(t, s, got.ID, 1, ""); body != "<h1>News</h1>" {
		t.Errorf("its index: %q", body)
	}
	if body := readArtifactFile(t, s, got.ID, 1, "css/site.css"); !strings.Contains(body, "red") {
		t.Errorf("its styles: %q", body)
	}
	for _, name := range []string{".notes.md", ".git/HEAD", "link.txt", "../other/secret.txt", "../../swarble.db"} {
		if _, _, err := s.OpenArtifactFile(ctx, got.ID, 1, name); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s was published: %v", name, err)
		}
	}

	// A new version, from one HTML file, by a reply: the first stays.
	again, err := s.PublishArtifact(ctx, models.Artifact{ID: got.ID, Title: "News, in blue"},
		models.ArtifactVersion{AgentID: a.ID, RunID: reply.ID, Note: "Blue.", RefreshMinutes: 60}, root, "single/report.html")
	if err != nil {
		t.Fatal(err)
	}
	if again.ID != got.ID || again.Version != 2 || again.Title != "News, in blue" || again.PostID != run.ID || len(again.Sources) != 0 || again.RefreshMinutes != 60 {
		t.Fatalf("version 2: %+v", again)
	}
	if body := readArtifactFile(t, s, got.ID, 2, "index.html"); body != "<p>Report</p>" {
		t.Errorf("version 2's index: %q", body)
	}
	if body := readArtifactFile(t, s, got.ID, 1, "index.html"); body != "<h1>News</h1>" {
		t.Errorf("version 1's index after version 2: %q", body)
	}

	// The runs that published it say so.
	if r, _ := s.Run(ctx, reply.ID); len(r.Artifacts) != 1 || r.Artifacts[0] != (models.ArtifactRef{ID: got.ID, Version: 2, Title: "News, in blue"}) {
		t.Errorf("the reply's artifacts: %+v", r.Artifacts)
	}
	if conv, _ := s.Conversation(ctx, run.ID); len(conv.Artifacts) != 1 || conv.Artifacts[0].Version != 1 || len(conv.Replies[0].Artifacts) != 1 {
		t.Errorf("the conversation's artifacts: %+v, %+v", conv.Artifacts, conv.Replies)
	}

	// Going back to version 1 makes version 3, with its files and sources.
	back, err := s.RestoreArtifact(ctx, got.ID, 1, 7)
	if err != nil {
		t.Fatal(err)
	}
	if back.Version != 3 || back.AgentID != "" || back.RunID != 0 || len(back.Sources) != 1 || back.RefreshMinutes != models.DefaultRefreshMinutes {
		t.Fatalf("back to version 1: %+v", back)
	}
	if body := readArtifactFile(t, s, got.ID, 3, "app.js"); !strings.Contains(body, "onData") {
		t.Errorf("version 3's script: %q", body)
	}
	versions, _ := s.ArtifactVersions(ctx, got.ID)
	if len(versions) != 3 || versions[0].Version != 3 || versions[0].Note != "Back to version 1." || versions[1].Note != "Blue." ||
		versions[2].PostID != run.ID {
		t.Errorf("versions: %+v", versions)
	}
	if _, err := s.RestoreArtifact(ctx, got.ID, 9, 7); !errors.Is(err, ErrNotFound) {
		t.Errorf("back to a version that isn't: %v", err)
	}

	// Its data, kept and read back.
	data := models.ArtifactData{Version: 3, RefreshedAt: 1234, Sources: map[string]models.SourceData{
		"posts": {Data: json.RawMessage(`"<rss/>"`), FetchedAt: 1234},
	}}
	if err := s.SaveArtifactData(ctx, got.ID, data); err != nil {
		t.Fatal(err)
	}
	if read, _ := s.ArtifactData(ctx, got.ID); read.Version != 3 || string(read.Sources["posts"].Data) != `"<rss/>"` {
		t.Errorf("its data: %+v", read)
	}
	if a, _ := s.Artifact(ctx, got.ID); a.RefreshedAt != 1234 {
		t.Errorf("refreshed at %d", a.RefreshedAt)
	}

	// Copied into a workspace, to change.
	ws, _ := os.OpenRoot(t.TempDir())
	defer ws.Close()
	ws.MkdirAll("artifacts/1/old", 0o755)
	if err := s.CopyArtifact(ctx, got.ID, 3, ws, "artifacts/1"); err != nil {
		t.Fatal(err)
	}
	if b, err := ws.ReadFile("artifacts/1/css/site.css"); err != nil || !strings.Contains(string(b), "red") {
		t.Errorf("the copy: %q, %v", b, err)
	}
	if _, err := ws.Stat("artifacts/1/old"); err == nil {
		t.Error("the copy kept what was in its folder")
	}

	list, _ := s.Artifacts(ctx)
	if len(list) != 1 || list[0].Version != 3 {
		t.Errorf("the list: %+v", list)
	}
	if err := s.DeleteArtifact(ctx, got.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Artifact(ctx, got.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("after deleting it: %v", err)
	}
	if _, err := os.Stat(s.artifactFolder(got.ID)); !os.IsNotExist(err) {
		t.Errorf("its folder stayed: %v", err)
	}
	if r, _ := s.Run(ctx, reply.ID); len(r.Artifacts) != 0 {
		t.Errorf("a deleted artifact on its run: %+v", r.Artifacts)
	}
}

// What can't be published: no page, too many files, an artifact that isn't.
func TestPublishArtifactRefuses(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	files := map[string]string{"nopage/readme.md": "hi", "notes.txt": "hi"}
	for i := range models.MaxArtifactFiles + 1 {
		files["many/f"+strings.Repeat("x", i%7)+string(rune('a'+i%26))+string(rune('a'+i/26))+".txt"] = "x"
	}
	files["many/index.html"] = "<p>"
	root := page(t, t.TempDir(), files)
	for src, want := range map[string]string{
		"nopage":    "no index.html",
		"notes.txt": "HTML file",
		"many":      "more than",
		"missing":   "no file or folder",
	} {
		_, err := s.PublishArtifact(ctx, models.Artifact{Title: "x"}, models.ArtifactVersion{}, root, src)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("publish %s: %v, want %q", src, err, want)
		}
	}
	root = page(t, t.TempDir(), map[string]string{"index.html": "<p>"})
	if _, err := s.PublishArtifact(ctx, models.Artifact{ID: 42, Title: "x"}, models.ArtifactVersion{}, root, "."); !errors.Is(err, ErrNotFound) {
		t.Errorf("a version of an artifact that isn't: %v", err)
	}
	if list, _ := s.Artifacts(ctx); len(list) != 0 {
		t.Errorf("published anyway: %+v", list)
	}
	// The workspace itself is a page's folder too.
	if a, err := s.PublishArtifact(ctx, models.Artifact{Title: "x"}, models.ArtifactVersion{}, root, "."); err != nil || a.Version != 1 {
		t.Errorf("publish the folder itself: %+v, %v", a, err)
	}
}
