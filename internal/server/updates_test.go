package server

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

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
	sum := sha256.Sum256(program)
	mux.HandleFunc("/download/v0.2.0/SHA256SUMS", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%x  %s\n", sum, asset)
	})
	// This test isn't signed by Swarble's Developer ID, as a release's
	// swarble for macOS is.
	oldSignature := update.VerifySignature
	update.VerifySignature = func(context.Context, string, string) error { return nil }
	defer func() { update.VerifySignature = oldSignature }()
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

	// Docker, with the clone's folder known: the command goes there first.
	o.h = New(o.st, runner.NewQueue(o.st, nil, nil), testUI, Host{Version: "v0.1.0", Docker: true, Clone: "/home/ada/my swarble"})
	if st = (updateStatus{}); o.do(o.admin, "GET", "/api/update?check=1", "", &st) != nil && st.Command != `cd '/home/ada/my swarble' && docker compose build --pull && docker compose up -d` || !st.Available {
		t.Errorf("docker, with its clone: %+v", st)
	}
	// The published image: pulling a newer one updates it.
	o.h = New(o.st, runner.NewQueue(o.st, nil, nil), testUI, Host{Version: "v0.1.0", Docker: true, Clone: "/home/ada/swarble", Image: "swarblehq/swarble"})
	if st = (updateStatus{}); o.do(o.admin, "GET", "/api/update?check=1", "", &st) != nil && st.Command != `cd /home/ada/swarble && docker compose pull && docker compose up -d` || st.CanInstall || !strings.Contains(st.HowTo, "swarblehq/swarble") {
		t.Errorf("docker, the published image: %+v", st)
	}
	// A build from the code after a release candidate of the latest.
	o.h = New(o.st, runner.NewQueue(o.st, nil, nil), testUI, Host{Version: "v0.2.0-rc.1-3-g429c24e", Docker: true})
	if st = (updateStatus{}); o.do(o.admin, "GET", "/api/update?check=1", "", &st) != nil && (!st.Available || st.Release || st.Base != "v0.2.0-rc.1" || st.Ahead != 3) {
		t.Errorf("a build after v0.2.0-rc.1: %+v", st)
	}

	// On a server, the swarble-update service installs it, as root: Swarble
	// asks through a folder, and restarts once the service says it's done.
	updater := t.TempDir()
	serve := func(res update.Result) chan bool {
		took := make(chan bool, 1)
		go func() {
			for range 100 {
				if _, err := os.Stat(filepath.Join(updater, "request")); err == nil {
					update.Take(updater)
					update.WriteResult(updater, res)
					took <- true
					return
				}
				time.Sleep(50 * time.Millisecond)
			}
			took <- false
		}()
		return took
	}
	restarts = 0
	host = Host{Version: "v0.1.0", Program: "/nowhere/swarble", Updater: updater, Restart: func() { restarts++ }}
	o.h = New(o.st, runner.NewQueue(o.st, nil, nil), testUI, host)
	if st = (updateStatus{}); o.do(o.admin, "GET", "/api/update?check=1", "", &st) != nil && (!st.CanInstall || st.Command != "") {
		t.Fatalf("a server with the service: %+v", st)
	}
	took := serve(update.Result{Version: "v0.2.0"})
	if w := o.do(o.admin, "POST", "/api/update", "", &answer); w.Code != http.StatusAccepted || answer.To != "v0.2.0" || !<-took || restarts != 1 {
		t.Fatalf("install through the service: status %d, %+v, %d restarts: %s", w.Code, answer, restarts, w.Body)
	}
	took = serve(update.Result{Error: "couldn't download it"})
	if w := o.do(o.admin, "POST", "/api/update", "", nil); w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), "couldn't download it") || !<-took || restarts != 1 {
		t.Fatalf("a failed install through the service: status %d, %d restarts: %s", w.Code, restarts, w.Body)
	}

	var info struct {
		Version string `json:"version"`
	}
	if o.do(o.member, "GET", "/api/info", "", &info); info.Version != "v0.1.0" {
		t.Errorf("info's version %q", info.Version)
	}
}

// TestMacAppUpdates: where Swarble for Mac runs Swarble, GET /api/update
// says whether the newest app is newer than it: the one the latest
// release's manifest names, or update.MacApp.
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
	newest := "" // the Mac app the latest release's manifest names
	checker := update.NewCheckerWith("v0.1.0", func(context.Context, string) (string, error) { return "v0.1.0", nil }).
		WithManifest(func(context.Context) (update.Manifest, error) {
			return update.Manifest{Version: "v0.1.0", MacApp: newest}, nil
		})
	o.h = New(o.st, runner.NewQueue(o.st, nil, nil), testUI, Host{Version: "v0.1.0", MacApp: file, Updates: checker})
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

	// An older app's release: the newest is out.
	makeApp("0.0.1", "YES")
	if a := get(); a == nil || a.Version != "v0.0.1" || a.Latest != update.MacApp || !a.Available || !a.CanInstall || a.Notes == "" {
		t.Fatalf("an older app: %+v", a)
	}
	// Members don't see it, nor install it.
	if w := o.do(o.member, "POST", "/api/update/app", "", nil); w.Code != http.StatusForbidden {
		t.Errorf("a member: status %d", w.Code)
	}

	// The newest app, or one built in Xcode: nothing to install.
	for _, v := range [][2]string{{strings.TrimPrefix(update.MacApp, "v"), "YES"}, {"0.0.1", "NO"}} {
		makeApp(v[0], v[1])
		if a := get(); a == nil || a.Available || a.CanInstall {
			t.Errorf("%v: %+v", v, a)
		}
		if w := o.do(o.admin, "POST", "/api/update/app", "", nil); w.Code != http.StatusConflict {
			t.Errorf("%v: install: status %d", v, w.Code)
		}
	}

	// The latest release carries a newer app than this swarble knows of: it
	// is the newest, once a check reads its manifest.
	newest = "v0.3.0"
	checker = update.NewCheckerWith("v0.1.0", func(context.Context, string) (string, error) { return "v0.1.0", nil }).
		WithManifest(func(context.Context) (update.Manifest, error) {
			return update.Manifest{Version: "v0.1.0", MacApp: newest}, nil
		})
	o.h = New(o.st, runner.NewQueue(o.st, nil, nil), testUI, Host{Version: "v0.1.0", MacApp: file, Updates: checker})
	makeApp(strings.TrimPrefix(update.MacApp, "v"), "YES")
	var st updateStatus
	if w := o.do(o.admin, "GET", "/api/update", "", &st); w.Code != http.StatusOK || st.MacApp != "v0.3.0" {
		t.Fatalf("check: status %d, %+v", w.Code, st.State)
	}
	if a := get(); a == nil || a.Latest != "v0.3.0" || !a.Available || !a.CanInstall {
		t.Errorf("a newer app in the latest release: %+v", a)
	}
}
