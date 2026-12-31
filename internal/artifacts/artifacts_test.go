package artifacts

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/text/encoding/charmap"

	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

// site is a web site for the tests, on this computer, which they let pages
// reach: an RSS feed in Turkish, written in ISO-8859-9; JSON that needs a
// token; and an address that says it isn't there.
func site(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	reachable = func(netip.Addr) bool { return true }
	t.Cleanup(func() { reachable = isPublic })
	var hits atomic.Int32
	feed, _ := charmap.ISO8859_9.NewEncoder().String(`<?xml version="1.0" encoding="ISO-8859-9"?><rss><item><title>Şubat haberleri</title></item></rss>`)
	failing := false
	mux := http.NewServeMux()
	mux.HandleFunc("/feed.xml", func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if failing {
			http.Error(w, "down for a while", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/rss+xml")
		w.Write([]byte(feed))
	})
	mux.HandleFunc("/fail", func(w http.ResponseWriter, r *http.Request) { failing = true })
	mux.HandleFunc("/visits", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer s3cret" && r.URL.Query().Get("key") != "s3cret" {
			http.Error(w, `{"error":"who are you?"}`, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"days":[{"day":"2026-12-21","visits":120}]}`))
	})
	mux.HandleFunc("/away", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/visits?key=s3cret", http.StatusFound)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &hits
}

// office opens a store for a test, with a secret, and its Fetcher.
func office(t *testing.T) (*store.Store, *Fetcher) {
	t.Helper()
	st, err := store.Open(t.TempDir(), "", os.DirFS("../../templates"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := context.Background()
	st.SaveSecret(ctx, models.Secret{Name: "API_TOKEN"}, "s3cret", 0)
	return st, New(st)
}

func TestWebSources(t *testing.T) {
	srv, _ := site(t)
	st, f := office(t)
	ctx := context.Background()
	fetch := func(src models.Source) (string, error) {
		t.Helper()
		src.Type = models.SourceWeb
		b, err := f.Fetch(ctx, src, models.Agent{Secrets: []string{"API_TOKEN"}})
		if err != nil && strings.Contains(err.Error(), "s3cret") {
			t.Errorf("an error with the secret's value: %v", err)
		}
		return string(b), err
	}

	if got, err := fetch(models.Source{URL: srv.URL + "/feed.xml"}); err != nil || !strings.Contains(got, "Şubat haberleri") {
		t.Errorf("the feed, in ISO-8859-9: %s, %v", got, err)
	}
	if got, err := fetch(models.Source{URL: srv.URL + "/visits", Headers: map[string]string{"Authorization": "Bearer ${API_TOKEN}"}}); err != nil ||
		got != `{"days":[{"day":"2026-12-21","visits":120}]}` {
		t.Errorf("JSON with a token: %s, %v", got, err)
	}
	if got, err := fetch(models.Source{URL: srv.URL + "/visits?key=${API_TOKEN}"}); err != nil || !strings.Contains(got, "visits") {
		t.Errorf("a token in the address: %s, %v", got, err)
	}
	if got, err := fetch(models.Source{URL: srv.URL + "/away"}); err != nil || !strings.Contains(got, "visits") {
		t.Errorf("sent on: %s, %v", got, err)
	}
	for _, c := range []struct {
		src  models.Source
		want string
	}{
		{models.Source{URL: srv.URL + "/visits"}, "401 Unauthorized: {\"error\":\"who are you?\"}"},
		{models.Source{URL: srv.URL + "/visits?key=${NOPE}"}, "the agent has no secret NOPE"},
		{models.Source{URL: srv.URL + "/nothing?key=${API_TOKEN}"}, "404 Not Found"},
		{models.Source{URL: "ftp://example.com/x"}, "only addresses from http"},
	} {
		if _, err := fetch(c.src); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.src.URL, err, c.want)
		}
	}

	// A secret that wasn't picked for the agent.
	if _, err := f.Fetch(ctx, models.Source{Type: models.SourceWeb, URL: srv.URL + "/visits?key=${API_TOKEN}"}, models.Agent{}); err == nil ||
		!strings.Contains(err.Error(), "the agent has no secret API_TOKEN") {
		t.Errorf("a secret of others: %v", err)
	}

	// Under the web rules of agents.
	access := models.DefaultAccess
	access.Sites = []string{"example.com"}
	st.SetAccess(ctx, access)
	if _, err := fetch(models.Source{URL: srv.URL + "/feed.xml"}); err == nil || !strings.Contains(err.Error(), "only these sites") {
		t.Errorf("a site agents may not read: %v", err)
	}
	access.Web = false
	st.SetAccess(ctx, access)
	if _, err := fetch(models.Source{URL: srv.URL + "/feed.xml"}); err == nil || !strings.Contains(err.Error(), "may not read the web") {
		t.Errorf("without the web: %v", err)
	}
	st.SetAccess(ctx, models.DefaultAccess)

	// Never this computer, or a private network.
	reachable = isPublic
	f.transport.CloseIdleConnections()
	if _, err := fetch(models.Source{URL: srv.URL + "/feed.xml"}); err == nil || !strings.Contains(err.Error(), "private network") {
		t.Errorf("this computer: %v", err)
	}
}

func TestIsPublic(t *testing.T) {
	for ip, public := range map[string]bool{
		"93.184.216.34":    true,
		"2606:4700::1111":  true,
		"127.0.0.1":        false,
		"10.1.2.3":         false,
		"172.16.0.9":       false,
		"192.168.1.10":     false,
		"169.254.169.254":  false, // a cloud's metadata
		"100.100.1.2":      false, // Tailscale
		"0.0.0.0":          false,
		"::1":              false,
		"fd00::1":          false,
		"fe80::1":          false,
		"::ffff:127.0.0.1": false,
		"224.0.0.1":        false,
	} {
		if got := isPublic(netip.MustParseAddr(ip)); got != public {
			t.Errorf("isPublic(%s) = %v", ip, got)
		}
	}
}

func TestFileSources(t *testing.T) {
	st, f := office(t)
	ctx := context.Background()
	st.SaveFile(ctx, "reports", "sales.csv", strings.NewReader("day,total\n2026-12-21,40\n"))
	st.SaveFile(ctx, "reports", "plan.json", strings.NewReader(`{"goal": 100}`))
	st.SaveFile(ctx, "", "logo.png", strings.NewReader("\x89PNG\x00\x00"))
	for path, want := range map[string]string{
		"reports/sales.csv": `"day,total\n2026-12-21,40\n"`,
		"reports/plan.json": `{"goal": 100}`,
		filepath.Join(st.FilesFolder(), "reports", "plan.json"): `{"goal": 100}`,
	} {
		if got, err := f.Fetch(ctx, models.Source{Type: models.SourceFile, Path: path}, models.Agent{}); err != nil || string(got) != want {
			t.Errorf("%s: %s, %v", path, got, err)
		}
	}
	for path, want := range map[string]string{"logo.png": "isn't text", "reports": "no file", "../swarble.db": "no file", "missing.csv": "no file"} {
		if _, err := f.Fetch(ctx, models.Source{Type: models.SourceFile, Path: path}, models.Agent{}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", path, err, want)
		}
	}
	if _, err := f.Fetch(ctx, models.Source{Type: models.SourceTool, Integration: "gone", Tool: "count"}, models.Agent{}); err == nil ||
		!strings.Contains(err.Error(), "no integration") {
		t.Errorf("an integration that isn't: %v", err)
	}
}

// An artifact's data is fetched again once it is old, or when asked, and a
// source that fails keeps what it gave before.
func TestData(t *testing.T) {
	srv, hits := site(t)
	st, f := office(t)
	ctx := context.Background()
	defer func(m time.Duration) { minRefresh = m }(minRefresh)
	minRefresh = 0
	if _, err := st.CreateAgent(ctx, models.Agent{Name: "Writer", Runner: models.RunnerClaude, Provider: models.ProviderAnthropic, Secrets: []string{"API_TOKEN"}}, ""); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("<p>"), 0o644)
	root, _ := os.OpenRoot(dir)
	defer root.Close()
	sources := []models.Source{
		{Name: "news", Type: models.SourceWeb, URL: srv.URL + "/feed.xml"},
		{Name: "visits", Type: models.SourceWeb, URL: srv.URL + "/visits?key=${API_TOKEN}"},
	}
	a, err := st.PublishArtifact(ctx, models.Artifact{Title: "News"}, models.ArtifactVersion{AgentID: "writer", Sources: sources, RefreshMinutes: 60}, root, ".")
	if err != nil {
		t.Fatal(err)
	}

	data, err := f.Data(ctx, a, false)
	if err != nil || data.Version != 1 || data.RefreshedAt == 0 || !strings.Contains(string(data.Sources["news"].Data), "Şubat") ||
		!strings.Contains(string(data.Sources["visits"].Data), "120") || hits.Load() != 1 {
		t.Fatalf("first: %+v, %v (hits %d)", data, err, hits.Load())
	}
	// Not old yet: as it was.
	if again, _ := f.Data(ctx, a, false); again.RefreshedAt != data.RefreshedAt || hits.Load() != 1 {
		t.Errorf("fetched again while fresh: hits %d", hits.Load())
	}
	// Asked for: fetched again; the feed fails, and keeps what it gave.
	http.Get(srv.URL + "/fail")
	time.Sleep(2 * time.Millisecond)
	fresh, err := f.Data(ctx, a, true)
	news := fresh.Sources["news"]
	if err != nil || hits.Load() != 2 || !strings.Contains(news.Error, "503") || !strings.Contains(string(news.Data), "Şubat") ||
		news.FetchedAt != data.RefreshedAt || fresh.Sources["visits"].Error != "" || fresh.RefreshedAt <= data.RefreshedAt {
		t.Errorf("fresh, with the feed down: %+v, %v (hits %d)", fresh, err, hits.Load())
	}
	if kept, _ := st.ArtifactData(ctx, a.ID); kept.RefreshedAt != fresh.RefreshedAt {
		t.Errorf("kept %+v", kept)
	}
	// A new version's sources are fetched at once.
	a.Version, a.Sources = 2, sources[1:]
	if v2, _ := f.Data(ctx, a, false); v2.Version != 2 || len(v2.Sources) != 1 {
		t.Errorf("version 2: %+v", v2)
	}
	// No sources, no data.
	if none, err := f.Data(ctx, models.Artifact{ID: a.ID, Version: 3}, false); err != nil || len(none.Sources) != 0 {
		t.Errorf("no sources: %+v, %v", none, err)
	}
}

func TestDecode(t *testing.T) {
	for _, c := range []struct{ body, ctype, name, want string }{
		{`{"a":1}`, "application/json; charset=utf-8", "", `{"a":1}`},
		{` [1,2] `, "text/plain", "", `[1,2]`},
		{`{"a":`, "application/json", "", `"{\"a\":"`},
		{"\uFEFF{\"a\":1}", "", "data.json", `{"a":1}`},
		{"42", "text/plain", "", `"42"`},
		{"<rss/>", "application/xml", "", `"\u003crss/\u003e"`},
	} {
		got, err := decode([]byte(c.body), c.ctype, c.name)
		if err != nil || string(got) != c.want {
			var v any
			if json.Unmarshal(got, &v) != nil || err != nil {
				t.Errorf("decode(%q) = %s, %v", c.body, got, err)
				continue
			}
			if w, _ := json.Marshal(v); string(w) != c.want {
				t.Errorf("decode(%q) = %s, want %s", c.body, got, c.want)
			}
		}
	}
}
