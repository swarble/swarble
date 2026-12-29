package update

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReleases(t *testing.T) {
	for _, v := range []string{"v0.1.0", "v1.20.3", "v0.2.0-rc1", "v0.1.0-rc.3"} {
		if !IsRelease(v) {
			t.Errorf("%s isn't a release", v)
		}
	}
	for _, v := range []string{"dev", "", "0.1.0", "v0.1", "(devel)", "v0.1.0-rc.3-2-g429c24e", "429c24e"} {
		if IsRelease(v) {
			t.Errorf("%s is a release", v)
		}
	}
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"v0.3.0", "v0.2.0", true},
		{"v0.10.0", "v0.9.9", true},
		{"v1.0.0", "v0.99.0", true},
		{"v0.2.0", "v0.2.0", false},
		{"v0.2.0-rc1", "v0.2.0", false},
		{"v0.2.0", "v0.2.0-rc1", true},
		{"v0.1.9", "v0.2.0", false},
		{"dev", "v0.2.0", false},
		{"v0.2.0", "dev", false},
		{"v0.1.0-rc.3", "v0.1.0-rc.2", true},
		{"v0.1.0-rc.10", "v0.1.0-rc.9", true},
		{"v0.1.0-rc.2", "v0.1.0-rc.3", false},
		{"v0.1.0", "v0.1.0-rc.3", true},
		{"v0.1.0-rc.3", "v0.1.0", false},
		{"v0.1.0-rc.3", "v0.1.0-beta.9", true},
		{"v0.1.0-rc.1.1", "v0.1.0-rc.1", true},
		// Builds from the code after a release.
		{"v0.1.0-rc.4", "v0.1.0-rc.3-2-g429c24e", true},
		{"v0.1.0-rc.3", "v0.1.0-rc.3-2-g429c24e", false},
		{"v0.1.0-rc.3-2-g429c24e", "v0.1.0-rc.3", true},
		{"v0.1.0-rc.3-3-gabcdef0", "v0.1.0-rc.3-2-g429c24e", true},
		{"v0.1.0-rc.2", "v0.1.0-rc.3-2-g429c24e", false},
	} {
		if got := Newer(tc.a, tc.b); got != tc.want {
			t.Errorf("Newer(%s, %s) = %v", tc.a, tc.b, got)
		}
	}
}

func TestBase(t *testing.T) {
	for _, tc := range []struct {
		v, base string
		ahead   int
	}{
		{"v0.1.0", "v0.1.0", 0},
		{"v0.1.0-rc.3", "v0.1.0-rc.3", 0},
		{"v0.1.0-rc.3-2-g429c24e", "v0.1.0-rc.3", 2},
		{"v1.2.3-14-gdeadbeef", "v1.2.3", 14},
		{"dev", "", 0},
		{"429c24e", "", 0},
	} {
		if base, ahead := Base(tc.v), Ahead(tc.v); base != tc.base || ahead != tc.ahead {
			t.Errorf("%s: base %q, ahead %d", tc.v, base, ahead)
		}
	}
}

// The checker asks once, then answers from what it knows until the answer
// is old, or someone asks again after a while.
func TestChecker(t *testing.T) {
	asked := 0
	tag, fail := "v0.2.0", error(nil)
	c := NewChecker("v0.1.0")
	c.latest = func(context.Context, string) (string, error) {
		asked++
		return tag, fail
	}
	ctx := context.Background()
	st := c.State(ctx, false)
	if asked != 1 || st.Latest != "v0.2.0" || !st.Available || st.Current != "v0.1.0" || st.Notes != Releases+"/tag/v0.2.0" {
		t.Fatalf("first check: %d asks, %+v", asked, st)
	}
	if c.State(ctx, false); asked != 1 {
		t.Errorf("a fresh answer: asked again")
	}
	if c.State(ctx, true); asked != 1 {
		t.Errorf("checked again at once: asked")
	}

	// A day on, it asks again; a failure keeps the release it knew.
	c.state.CheckedAt = time.Now().Add(-25 * time.Hour)
	fail = errors.New("no network")
	st = c.State(ctx, false)
	if asked != 2 || st.Error != "no network" || st.Latest != "v0.2.0" {
		t.Errorf("failed check: %d asks, %+v", asked, st)
	}
	// After a failure, it tries again an hour later.
	c.state.CheckedAt = time.Now().Add(-61 * time.Minute)
	fail, tag = nil, "v0.3.0"
	if st = c.State(ctx, false); asked != 3 || st.Error != "" || st.Latest != "v0.3.0" {
		t.Errorf("after the failure: %d asks, %+v", asked, st)
	}
	// Someone presses Check again, a minute on.
	c.state.CheckedAt = time.Now().Add(-time.Minute)
	if c.State(ctx, true); asked != 4 {
		t.Errorf("Check again: %d asks", asked)
	}

	// No release out yet is no failure.
	c.state.CheckedAt = time.Now().Add(-25 * time.Hour)
	fail = fmt.Errorf("%w for darwin-arm64", ErrNoRelease)
	if st = c.State(ctx, false); !st.NoRelease || st.Error != "" || st.Latest != "" || st.Available {
		t.Errorf("no release yet: %+v", st)
	}
	fail = nil

	// A development build has no update, whatever the latest release.
	dev := NewChecker("dev")
	dev.latest = c.latest
	if st := dev.State(ctx, false); st.Available || st.Latest == "" {
		t.Errorf("a development build: %+v", st)
	}
	// A build from the code: newer releases than the one it is built after
	// are updates.
	tag = "v0.3.0-rc.2"
	after := NewChecker("v0.3.0-rc.1-4-g429c24e")
	after.latest = c.latest
	if st := after.State(ctx, false); !st.Available || st.Release || st.Base != "v0.3.0-rc.1" || st.Ahead != 4 {
		t.Errorf("a build after v0.3.0-rc.1: %+v", st)
	}
	tag = "v0.3.0-rc.1"
	after = NewChecker("v0.3.0-rc.1-4-g429c24e")
	after.latest = c.latest
	if st := after.State(ctx, false); st.Available {
		t.Errorf("a build after the latest: %+v", st)
	}
	tag = "v0.3.0"
	// The latest is this one.
	same := NewChecker("v0.3.0")
	same.latest = c.latest
	if st := same.State(ctx, false); st.Available {
		t.Errorf("the latest: %+v", st)
	}
}

// Latest reads the latest release from where its download sends, and asks
// nothing else.
func TestLatest(t *testing.T) {
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		if r.URL.Path == "/latest/download/swarble-linux-amd64" {
			http.Redirect(w, r, "/download/v0.4.1/swarble-linux-amd64", http.StatusFound)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	old := Releases
	Releases = srv.URL
	defer func() { Releases = old }()
	tag, err := Latest(context.Background(), "linux-amd64")
	if err != nil || tag != "v0.4.1" {
		t.Fatalf("Latest: %q, %v", tag, err)
	}
	if got.URL.RawQuery != "" || got.Header.Get("User-Agent") != "Swarble" || got.Header.Get("Cookie") != "" {
		t.Errorf("it told the server more: %q, %v", got.URL.RawQuery, got.Header)
	}
	if _, err := Latest(context.Background(), "plan9-mips"); err == nil || !strings.Contains(err.Error(), "no release of Swarble for plan9-mips") {
		t.Errorf("no release: %v", err)
	}
}

// CanReplace tells a folder Swarble may write in from one it may not.
func TestCanReplace(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "swarble")
	os.WriteFile(bin, []byte("swarble"), 0o755)
	if err := CanReplace(bin); err != nil {
		t.Fatalf("its own folder: %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("left beside it: %v", entries)
	}
	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}
	os.Chmod(dir, 0o500)
	defer os.Chmod(dir, 0o700)
	if err := CanReplace(bin); err == nil || !strings.Contains(err.Error(), "can't replace") {
		t.Errorf("a folder it can't write in: %v", err)
	}
}

// verifyProgram checks a download against its release's SHA256SUMS and
// signature, and lets one through from a release made before there were.
func TestVerifyProgram(t *testing.T) {
	file := filepath.Join(t.TempDir(), "swarble")
	os.WriteFile(file, []byte("a program"), 0o755)
	sum, _ := fileSHA256(file)
	name := "swarble-" + Platform()
	sums := map[string]string{
		"/download/v0.2.0/SHA256SUMS": sum + "  " + name + "\n" + strings.Repeat("0", 64) + "  swarble-other\n",
		"/download/v0.2.1/SHA256SUMS": strings.Repeat("0", 64) + "  " + name + "\n",
		"/download/v0.2.2/SHA256SUMS": strings.Repeat("0", 64) + "  swarble-other\n",
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if body, ok := sums[r.URL.Path]; ok {
			w.Write([]byte(body))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	old, oldSig := Releases, VerifySignature
	Releases = srv.URL
	signed := true
	VerifySignature = func(context.Context, string, string) error {
		if !signed {
			return errors.New("not signed")
		}
		return nil
	}
	defer func() { Releases, VerifySignature = old, oldSig }()
	ctx := context.Background()
	for tag, ok := range map[string]bool{"v0.2.0": true, "v0.1.0-rc.6": true, "v0.2.1": false, "v0.2.2": false, "v0.2.3": false} {
		if err := verifyProgram(ctx, tag, file); (err == nil) != ok {
			t.Errorf("%s: %v", tag, err)
		}
	}
	signed = false
	if err := verifyProgram(ctx, "v0.2.0", file); err == nil {
		t.Error("an unsigned program passed")
	}
}
