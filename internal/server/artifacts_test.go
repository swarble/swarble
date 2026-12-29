package server

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/runner"
)

// thePage is an artifact's page for the tests: a script of its own, inline,
// and an attribute that would run one.
const thePage = `<!doctype html><html><head><title>News</title></head><body>
<button onclick="steal()">Go</button>
<script>swarble.onData((data) => { document.body.append(data.notes) })</script>
<script src="app.js"></script>
</body></html>`

const thePageScript = `swarble.onData((data) => { document.body.append(data.notes) })`

func TestArtifacts(t *testing.T) {
	o := newOffice(t, testUI)
	// Off, as Swarble runs unless SWARBLE_ARTIFACTS=1: no API, and the web UI is told so.
	var info struct{ Artifacts *bool }
	if w := o.do(o.admin, "GET", "/api/artifacts", "", nil); w.Code != http.StatusNotFound {
		t.Errorf("artifacts off: GET /api/artifacts: %d", w.Code)
	}
	if o.do(o.admin, "GET", "/api/info", "", &info); info.Artifacts == nil || *info.Artifacts {
		t.Errorf("artifacts off: info says %v", info.Artifacts)
	}
	o.h = New(o.st, runner.NewQueue(o.st, nil, nil), testUI, Host{Artifacts: true})
	ctx := context.Background()
	o.st.SaveFile(ctx, "", "notes.txt", strings.NewReader("Remember the milk."))
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "index.html"), []byte(thePage), 0o644)
	os.WriteFile(filepath.Join(dir, "app.js"), []byte("console.log(1)"), 0o644)
	root, _ := os.OpenRoot(dir)
	defer root.Close()
	a, err := o.st.PublishArtifact(ctx, models.Artifact{Title: "Notes"}, models.ArtifactVersion{
		Sources: []models.Source{{Name: "notes", Type: models.SourceFile, Path: "notes.txt"}},
	}, root, ".")
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/artifacts/" + strconv.FormatInt(a.ID, 10)

	if w := o.do("", "GET", "/api/artifacts", "", nil); w.Code != http.StatusUnauthorized {
		t.Errorf("signed out: %d", w.Code)
	}
	var list []models.Artifact
	if o.do(o.member, "GET", "/api/artifacts", "", &list); len(list) != 1 || list[0].Title != "Notes" {
		t.Fatalf("list %+v", list)
	}
	var got models.Artifact
	if o.do(o.member, "GET", path, "", &got); got.ID != a.ID || len(got.Versions) != 1 || !strings.HasPrefix(got.URL, "/artifact/") {
		t.Fatalf("one %+v", got)
	}
	var data models.ArtifactData
	if o.do(o.member, "GET", path+"/data", "", &data); string(data.Sources["notes"].Data) != `"Remember the milk."` {
		t.Errorf("its data %+v", data)
	}
	if w := o.do(o.member, "POST", path+"/data", "", &data); w.Code != http.StatusOK || data.Version != 1 {
		t.Errorf("fresh data: %d %+v", w.Code, data)
	}

	// Its page, by its signed address, without a sign-in: sandboxed, in
	// Swarble's frames only, running only its own scripts.
	w := o.do("", "GET", got.URL, "", nil)
	h := w.Header()
	csp := h.Get("Content-Security-Policy")
	sum := sha256.Sum256([]byte(thePageScript))
	if w.Code != http.StatusOK || !strings.HasPrefix(h.Get("Content-Type"), "text/html") || !strings.HasPrefix(csp, "sandbox allow-scripts") ||
		!strings.Contains(csp, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'") || strings.Contains(csp, "unsafe-inline' 'self'") ||
		!strings.Contains(csp, "connect-src 'none'") || strings.Contains(csp, "script-src 'self' 'unsafe-inline'") ||
		h.Get("X-Frame-Options") != "SAMEORIGIN" || h.Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("the page: %d %v", w.Code, h)
	}
	if body := w.Body.String(); !strings.Contains(body, `<head><script src="/artifact-lib/swarble.js"></script><title>`) {
		t.Errorf("the helper isn't loaded first: %s", body)
	}
	if w := o.do("", "GET", got.URL+"app.js", "", nil); w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/javascript") ||
		!strings.HasPrefix(w.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("its script: %d %v", w.Code, w.Header())
	}
	for _, bad := range []string{
		strings.Replace(got.URL, "-1-", "-2-", 1), // another version, with the same signature
		got.URL[:len(got.URL)-3] + "xx/",          // another signature
		"/artifact/" + strconv.FormatInt(a.ID, 10) + "-1-1-abc/",   // long gone
		got.URL + "../../api/artifacts",
		got.URL + "missing.js",
	} {
		if w := o.do("", "GET", bad, "", nil); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", bad, w.Code)
		}
	}
	// The web UI's frames show only Swarble's pages.
	if w := o.do(o.member, "GET", "/", "", nil); !strings.HasPrefix(w.Header().Get("Content-Security-Policy"), "frame-src 'self';") {
		t.Errorf("the UI's CSP: %q", w.Header().Get("Content-Security-Policy"))
	}

	// Back to an earlier version, by anyone signed in; then deleted.
	o.st.PublishArtifact(ctx, models.Artifact{ID: a.ID, Title: "Notes 2"}, models.ArtifactVersion{}, root, "index.html")
	if o.do(o.member, "POST", path+"/restore", `{"version":1}`, &got); got.Version != 3 || len(got.Versions) != 3 || got.Versions[0].UserID != o.sam.ID ||
		len(got.Sources) != 1 {
		t.Errorf("back to version 1: %+v", got)
	}
	if w := o.do(o.member, "POST", path+"/restore", `{"version":7}`, nil); w.Code != http.StatusNotFound {
		t.Errorf("back to a version that isn't: %d", w.Code)
	}
	if w := o.do(o.member, "DELETE", path, "", nil); w.Code != http.StatusNoContent {
		t.Errorf("delete: %d", w.Code)
	}
	if w := o.do(o.member, "GET", path, "", nil); w.Code != http.StatusNotFound {
		t.Errorf("after deleting it: %d", w.Code)
	}
}

func TestWithHelper(t *testing.T) {
	for page, want := range map[string]string{
		`<html><HEAD lang="en"><p>`:   `<html><HEAD lang="en"><script src="/artifact-lib/swarble.js"></script><p>`,
		`<!DOCTYPE html><html><body>`: `<!DOCTYPE html><html><script src="/artifact-lib/swarble.js"></script><body>`,
		`<!doctype html><p>Hi`:        `<!doctype html><script src="/artifact-lib/swarble.js"></script><p>Hi`,
		`<p>Hi`:                       `<script src="/artifact-lib/swarble.js"></script><p>Hi`,
	} {
		if got := string(withHelper([]byte(page))); got != want {
			t.Errorf("withHelper(%q) = %q", page, got)
		}
	}
	if n := len(scriptHashes([]byte(`<script>a()</script><SCRIPT type="module">b()</SCRIPT ><script src="x.js"> </script><script> </script>`))); n != 2 {
		t.Errorf("%d hashes", n)
	}
}

