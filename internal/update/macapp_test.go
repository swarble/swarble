package update

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// makeApp makes an app at path, as Xcode would, of version (0.1.0) and
// release (YES or NO): its Info.plist, and a program, a copy of sleep, for
// a process to run as the app.
func makeApp(t *testing.T, path, version, release string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(path, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0">
<dict>
	<key>CFBundleIdentifier</key>
	<string>` + AppID + `</string>
	<key>CFBundleShortVersionString</key>
	<string>` + version + `</string>
	<key>SwarbleRelease</key>
	<string>` + release + `</string>
</dict>
</plist>
`
	if err := os.WriteFile(filepath.Join(path, "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}
	// Its program is a stand-in that never runs: a test that has it run
	// starts /bin/sleep under its name (see runApp). macOS checks a program
	// that runs from an app, and takes this one, signed as /bin/sleep, for
	// a damaged Swarble.app, which it says in a dialog.
	if err := os.WriteFile(filepath.Join(path, "Contents", "MacOS", "Swarble"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// runApp runs the app at path for a minute, as ps sees it: /bin/sleep,
// under the name of the app's program, which is all Running checks.
func runApp(t *testing.T, path string) *exec.Cmd {
	t.Helper()
	cmd := &exec.Cmd{Path: "/bin/sleep", Args: []string{filepath.Join(path, "Contents", "MacOS", "Swarble"), "60"}}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return cmd
}

// writeAppFile says, as the app does when it opens, that it is at path and
// runs as pid.
func writeAppFile(t *testing.T, file, path string, pid int) {
	t.Helper()
	data := `{"path": "` + path + `", "pid": ` + strconv.Itoa(pid) + `}`
	if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFindApp(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "app.json")
	if FindApp(file) != nil {
		t.Fatal("found an app without its file")
	}
	app := filepath.Join(dir, "Applications", "Swarble.app")
	makeApp(t, app, "0.0.9", "YES")
	writeAppFile(t, file, app, 0)
	a := FindApp(file)
	if a == nil || a.Path != app || a.Version != "v0.0.9" || !a.Release || !a.OutdatedFor(MacApp) || a.Running() {
		t.Fatalf("found %+v", a)
	}
	if err := a.CanReplace(); err != nil {
		t.Errorf("can't replace it: %v", err)
	}

	// The newest version, or one built in Xcode, is
	// up to date.
	makeApp(t, app, strings.TrimPrefix(MacApp, "v"), "YES")
	if a := FindApp(file); a == nil || a.OutdatedFor(MacApp) {
		t.Errorf("the app of %s: %+v", MacApp, a)
	}
	makeApp(t, app, "0.0.1", "NO")
	if a := FindApp(file); a == nil || a.Release || a.OutdatedFor(MacApp) {
		t.Errorf("a development build: %+v", a)
	}

	// Another app, or none, at the path.
	os.RemoveAll(app)
	if a := FindApp(file); a != nil {
		t.Errorf("found a deleted app: %+v", a)
	}
	translocated := &App{Path: "/private/var/folders/x/AppTranslocation/1234/d/Swarble.app"}
	if err := translocated.CanReplace(); err == nil || !strings.Contains(err.Error(), "Applications") {
		t.Errorf("a translocated app: %v", err)
	}
}

// TestAppUpdate puts a new app in place of one that runs: it quits, the new
// one is in its place and opens. On a Mac: ditto unpacks the release's zip.
func TestAppUpdate(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the Mac app updates on a Mac")
	}
	dir := t.TempDir()
	// The release v9.0.0, whose app is 9.0.0.
	build := filepath.Join(dir, "build", "Swarble.app")
	makeApp(t, build, "9.0.0", "YES")
	zip := filepath.Join(dir, "Swarble.zip")
	if out, err := exec.Command("ditto", "-c", "-k", "--keepParent", build, zip).CombinedOutput(); err != nil {
		t.Fatalf("ditto: %v: %s", err, out)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/download/v9.0.0/Swarble.zip", func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, zip) })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	old := Releases
	Releases = srv.URL
	defer func() { Releases = old }()
	verified, opened := "", ""
	defer func(v func(string) error, o func(string) error) { verifyApp, openApp = v, o }(verifyApp, openApp)
	verifyApp = func(path string) error { verified = path; return nil }
	openApp = func(path string) error { opened = path; return nil }

	// The app, 0.1.0, runs.
	app := filepath.Join(dir, "Applications", "Swarble.app")
	makeApp(t, app, "0.1.0", "YES")
	cmd := runApp(t, app)
	exited := make(chan struct{})
	go func() { cmd.Wait(); close(exited) }()
	defer cmd.Process.Kill()
	file := filepath.Join(dir, "app.json")
	writeAppFile(t, file, app, cmd.Process.Pid)
	a := FindApp(file)
	if a == nil || !a.Running() {
		t.Fatalf("the app that runs: %+v", a)
	}

	u, err := PrepareApp(context.Background(), "v9.0.0", a)
	if err != nil {
		t.Fatal(err)
	}
	if u.Version != "v9.0.0" || !strings.HasPrefix(verified, filepath.Dir(app)) {
		t.Fatalf("prepared %+v, verified %q", u, verified)
	}
	// Nothing changed yet.
	if a := FindApp(file); a == nil || a.Version != "v0.1.0" {
		t.Fatalf("before Finish: %+v", a)
	}
	if err := u.Finish(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatal("the old app still runs")
	}
	if a := FindApp(file); a == nil || a.Version != "v9.0.0" || opened != app {
		t.Fatalf("after Finish: %+v, opened %q", a, opened)
	}
	// Nothing is left beside it.
	entries, _ := os.ReadDir(filepath.Dir(app))
	if len(entries) != 1 {
		t.Errorf("left in Applications: %v", entries)
	}

	// The same release again: no newer, so nothing to put in place.
	if _, err := PrepareApp(context.Background(), "v9.0.0", FindApp(file)); err == nil || !strings.Contains(err.Error(), "no newer") {
		t.Errorf("the same app again: %v", err)
	}
	// What isn't a zip, it refuses.
	mux.HandleFunc("/download/v9.0.1/Swarble.zip", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "<html>") })
	if _, err := PrepareApp(context.Background(), "v9.0.1", &App{Path: app, Version: "v0.1.0"}); err == nil || !strings.Contains(err.Error(), "zip") {
		t.Errorf("a web page: %v", err)
	}
	// A release without its app yet.
	if _, err := PrepareApp(context.Background(), "v9.0.2", &App{Path: app, Version: "v0.1.0"}); err == nil || !strings.Contains(err.Error(), "doesn't have Swarble for Mac yet") {
		t.Errorf("no app in the release: %v", err)
	}
	entries, _ = os.ReadDir(filepath.Dir(app))
	if len(entries) != 1 {
		t.Errorf("left in Applications after failures: %v", entries)
	}
}

// TestNewestApp: the latest release's app is the newest if it is newer
// than the one this swarble knows of.
func TestNewestApp(t *testing.T) {
	for _, c := range [][2]string{{"", MacApp}, {"v0.0.1", MacApp}, {MacApp, MacApp}, {"v9.0.0", "v9.0.0"}, {"v9.0.0-rc.1", "v9.0.0-rc.1"}} {
		if got := NewestApp(c[0]); got != c[1] {
			t.Errorf("NewestApp(%q) = %q, want %q", c[0], got, c[1])
		}
	}
	app := &App{Version: "v0.1.0", Release: true}
	if !app.OutdatedFor("v0.2.0") || app.OutdatedFor("v0.1.0") || (&App{Version: "v0.1.0"}).OutdatedFor("v0.2.0") {
		t.Error("OutdatedFor")
	}
}
