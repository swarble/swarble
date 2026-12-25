package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/runner"
	"github.com/swarble/swarble/internal/update"
)

// fakeRelease makes the test binary a swarble of that version, for swarble
// version: the update test serves it as a release.
const fakeRelease = "SWARBLE_TEST_RELEASE"

func TestMain(m *testing.M) {
	if v := os.Getenv(fakeRelease); v != "" && len(os.Args) == 2 && os.Args[1] == "version" {
		fmt.Printf("swarble %s (%s/%s)\n", v, runtime.GOOS, runtime.GOARCH)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestUpdates(t *testing.T) {
	o := newOffice(t, testUI)
	// The releases: v0.2.0 is the latest, and its swarble is this test.
	exe, _ := os.Executable()
	program, _ := os.ReadFile(exe)
	asset := "swarble-" + update.Platform()
	checks := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/latest/download/"+asset, func(w http.ResponseWriter, r *http.Request) {
		checks++
		http.Redirect(w, r, "/download/v0.2.0/"+asset, http.StatusFound)
	})
	mux.HandleFunc("/download/v0.2.0/"+asset, func(w http.ResponseWriter, r *http.Request) { w.Write(program) })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	old := update.Releases
	update.Releases = srv.URL
	defer func() { update.Releases = old }()
	t.Setenv(fakeRelease, "v0.2.0")

	bin := filepath.Join(t.TempDir(), "swarble")
	os.WriteFile(bin, []byte("the swarble before"), 0o755)
	restarts := 0
	host := Host{Version: "v0.1.0", Program: bin, Restart: func() { restarts++ }}
	o.h = New(o.st, runner.NewQueue(o.st, nil, nil), testUI, host)

	// Only admins see it.
	if w := o.do(o.member, "GET", "/api/update", "", nil); w.Code != http.StatusForbidden {
		t.Fatalf("a member: status %d", w.Code)
	}
	var st updateStatus
	if w := o.do(o.admin, "GET", "/api/update", "", &st); w.Code != http.StatusOK || !st.Available || st.Latest != "v0.2.0" || st.Current != "v0.1.0" || !st.CanInstall || !st.Check {
		t.Fatalf("an admin: status %d, %+v", w.Code, st)
	}
	if o.do(o.admin, "GET", "/api/update", "", &st); checks != 1 {
		t.Errorf("asked GitHub %d times, want once a day", checks)
	}

	// Turned off, it asks nothing, but still says what it knew.
	if w := o.do(o.admin, "PUT", "/api/update", `{"check":false}`, &st); w.Code != http.StatusOK || st.Check {
		t.Fatalf("turning it off: status %d, %+v", w.Code, st)
	}
	if on, _ := o.st.UpdateCheck(context.Background()); on {
		t.Fatal("the check is still on")
	}

	// Install: the program is replaced, and Swarble restarts.
	var answer struct {
		From, To string
		Restart  bool
		Boot     int64
	}
	if w := o.do(o.admin, "POST", "/api/update", "", &answer); w.Code != http.StatusAccepted || answer.To != "v0.2.0" || answer.From != "v0.1.0" || !answer.Restart || answer.Boot == 0 {
		t.Fatalf("install: status %d, %+v", w.Code, answer)
	}
	if got, _ := os.ReadFile(bin); len(got) != len(program) || restarts != 1 {
		t.Fatalf("install: %d bytes in place (want %d), %d restarts", len(got), len(program), restarts)
	}

	// The latest already: nothing to install.
	host.Version = "v0.2.0"
	o.h = New(o.st, runner.NewQueue(o.st, nil, nil), testUI, host)
	if w := o.do(o.admin, "POST", "/api/update", "", nil); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "is the latest") {
		t.Fatalf("the latest: status %d: %s", w.Code, w.Body)
	}

	// Docker and development builds say how instead, and install nothing.
	for _, h := range []Host{{Version: "v0.1.0", Docker: true}, {Version: "dev", Program: bin}} {
		o.h = New(o.st, runner.NewQueue(o.st, nil, nil), testUI, h)
		o.do(o.admin, "GET", "/api/update?check=1", "", &st)
		if st.CanInstall || st.Command == "" || st.Latest != "v0.2.0" {
			t.Errorf("%+v: %+v", h, st)
		}
		if w := o.do(o.admin, "POST", "/api/update", "", nil); w.Code != http.StatusConflict {
			t.Errorf("%+v: install: status %d", h, w.Code)
		}
	}

	var info struct {
		Version string `json:"version"`
	}
	if o.do(o.member, "GET", "/api/info", "", &info); info.Version != "dev" {
		t.Errorf("info's version %q", info.Version)
	}
}

// TestMacAppUpdates: where Swarble for Mac runs Swarble, GET /api/update
// says whether the app that goes with this Swarble is newer than it.
func TestMacAppUpdates(t *testing.T) {
	o := newOffice(t, testUI)
	dir := t.TempDir()
	file := filepath.Join(dir, "app.json")
	app := filepath.Join(dir, "Applications", "Swarble.app")
	os.WriteFile(file, []byte(`{"path": "`+app+`", "pid": 0}`), 0o644)
	makeApp := func(version, release string) {
		os.MkdirAll(filepath.Join(app, "Contents"), 0o755)
		os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(`<plist version="1.0"><dict>
	<key>CFBundleIdentifier</key><string>com.swarble</string>
	<key>CFBundleShortVersionString</key><string>`+version+`</string>
	<key>SwarbleRelease</key><string>`+release+`</string>
</dict></plist>`), 0o644)
	}
	o.h = New(o.st, runner.NewQueue(o.st, nil, nil), testUI, Host{Version: "v0.1.0", MacApp: file})
	get := func() *appStatus {
		var st updateStatus
		if w := o.do(o.admin, "GET", "/api/update", "", &st); w.Code != http.StatusOK {
			t.Fatalf("status %d: %s", w.Code, w.Body)
		}
		return st.App
	}

	// No app: nothing about it, and nothing to install.
	if a := get(); a != nil {
		t.Fatalf("no app: %+v", a)
	}
	if w := o.do(o.admin, "POST", "/api/update/app", "", nil); w.Code != http.StatusNotFound {
		t.Errorf("no app: install: status %d", w.Code)
	}

	// An older app's release: the one that goes with this Swarble is out.
	makeApp("0.0.1", "YES")
	if a := get(); a == nil || a.Version != "v0.0.1" || a.Latest != update.MacApp || !a.Available || !a.CanInstall || a.Notes == "" {
		t.Fatalf("an older app: %+v", a)
	}
	// Members don't see it, nor install it.
	if w := o.do(o.member, "POST", "/api/update/app", "", nil); w.Code != http.StatusForbidden {
		t.Errorf("a member: status %d", w.Code)
	}

	// The app that goes with it, or one built in Xcode: nothing to install.
	for _, v := range [][2]string{{strings.TrimPrefix(update.MacApp, "v"), "YES"}, {"0.0.1", "NO"}} {
		makeApp(v[0], v[1])
		if a := get(); a == nil || a.Available || a.CanInstall {
			t.Errorf("%v: %+v", v, a)
		}
		if w := o.do(o.admin, "POST", "/api/update/app", "", nil); w.Code != http.StatusConflict {
			t.Errorf("%v: install: status %d", v, w.Code)
		}
	}
}
