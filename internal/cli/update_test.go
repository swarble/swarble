package cli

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

	"github.com/swarble/swarble/internal/update"
)

// fakeRelease makes the test binary a swarble of that version, for swarble
// version: the tests serve it as a release.
const fakeRelease = "SWARBLE_TEST_RELEASE"

func TestMain(m *testing.M) {
	if v := os.Getenv(fakeRelease); v != "" && len(os.Args) == 2 && os.Args[1] == "version" {
		fmt.Printf("swarble %s (%s/%s)\n", v, runtime.GOOS, runtime.GOARCH)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// serveReleases serves releases as GitHub does: latest/download/ sends on to
// download/<latest>/, where swarble for this computer is what program
// serves. It returns how many were downloaded.
func serveReleases(t *testing.T, latest string, program http.HandlerFunc) *int {
	t.Helper()
	asset := "swarble-" + update.Platform()
	downloads := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/latest/download/"+asset, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/download/"+latest+"/"+asset, http.StatusFound)
	})
	mux.HandleFunc("/download/"+latest+"/"+asset, func(w http.ResponseWriter, r *http.Request) {
		downloads++
		program(w, r)
	})
	// Its SHA256SUMS lists what program serves.
	mux.HandleFunc("/download/"+latest+"/SHA256SUMS", func(w http.ResponseWriter, r *http.Request) {
		served := httptest.NewRecorder()
		program(served, r)
		fmt.Fprintf(w, "%x  %s\n", sha256.Sum256(served.Body.Bytes()), asset)
	})
	// This test isn't signed by Swarble's Developer ID, as a release's
	// swarble for macOS is.
	oldSignature := update.VerifySignature
	update.VerifySignature = func(context.Context, string, string) error { return nil }
	t.Cleanup(func() { update.VerifySignature = oldSignature })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	old := update.Releases
	update.Releases = srv.URL
	t.Cleanup(func() { update.Releases = old })
	t.Setenv(fakeRelease, latest)
	return &downloads
}

// thisBinary serves the test binary, as a release's swarble.
func thisBinary(t *testing.T) (http.HandlerFunc, []byte) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	return func(w http.ResponseWriter, r *http.Request) { w.Write(data) }, data
}

// oldBinary is a swarble to replace, in a folder of its own.
func oldBinary(t *testing.T) string {
	bin := filepath.Join(t.TempDir(), "swarble")
	if err := os.WriteFile(bin, []byte("the swarble before"), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func TestUpdate(t *testing.T) {
	program, data := thisBinary(t)
	downloads := serveReleases(t, "v0.2.0", program)
	bin := oldBinary(t)

	for _, current := range []string{"v0.2.0", "v0.3.0"} {
		if v, err := updateBinary(current, bin, false); err != nil || v != "" {
			t.Errorf("update from %s: %q, %v", current, v, err)
		}
	}
	if *downloads != 0 {
		t.Errorf("the latest, or newer: %d downloads", *downloads)
	}
	if got, _ := os.ReadFile(bin); string(got) != "the swarble before" {
		t.Fatal("the latest, or newer: replaced")
	}

	v, err := updateBinary("v0.1.0", bin, false)
	if err != nil || v != "v0.2.0" {
		t.Fatalf("update from v0.1.0: %q, %v", v, err)
	}
	got, _ := os.ReadFile(bin)
	if info, _ := os.Stat(bin); len(got) != len(data) || info.Mode().Perm() != 0o755 {
		t.Errorf("replaced with %d bytes (want %d), mode %v", len(got), len(data), info.Mode().Perm())
	}
	if entries, _ := os.ReadDir(filepath.Dir(bin)); len(entries) != 1 {
		t.Errorf("left beside it: %v", entries)
	}

	// -force installs it again.
	if v, err := updateBinary("v0.2.0", bin, true); err != nil || v != "v0.2.0" || *downloads != 2 {
		t.Errorf("-force: %q, %v, %d downloads", v, err, *downloads)
	}
}

func TestUpdateFails(t *testing.T) {
	program, _ := thisBinary(t)
	for name, tc := range map[string]struct {
		latest  string
		program http.HandlerFunc
		before  func(t *testing.T, bin string)
		want    string
	}{
		"no release": {"", nil, nil, "no release of Swarble for " + update.Platform()},
		"a web page": {"v0.2.0", func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte("<!DOCTYPE html><p>Sign in to this network"))
		}, nil, "isn't a program"},
		"missing": {"v0.2.0", http.NotFound, nil, "404"},
		"a folder it can't write in": {"v0.2.0", program, func(t *testing.T, bin string) {
			if os.Geteuid() == 0 {
				t.Skip("root writes anywhere")
			}
			os.Chmod(filepath.Dir(bin), 0o500)
			t.Cleanup(func() { os.Chmod(filepath.Dir(bin), 0o700) })
		}, "can't replace"},
	} {
		t.Run(name, func(t *testing.T) {
			if tc.latest == "" {
				srv := httptest.NewServer(http.NotFoundHandler())
				t.Cleanup(srv.Close)
				old := update.Releases
				update.Releases = srv.URL
				t.Cleanup(func() { update.Releases = old })
			} else {
				serveReleases(t, tc.latest, tc.program)
			}
			bin := oldBinary(t)
			if tc.before != nil {
				tc.before(t, bin)
			}
			v, err := updateBinary("v0.1.0", bin, false)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("%q, %v: want an error with %q", v, err, tc.want)
			}
			if got, _ := os.ReadFile(bin); string(got) != "the swarble before" {
				t.Error("replaced it")
			}
			if entries, _ := os.ReadDir(filepath.Dir(bin)); len(entries) != 1 {
				t.Errorf("left beside it: %v", entries)
			}
		})
	}
}

// update refuses a development build, and Docker, before it asks anything.
func TestUpdateRefuses(t *testing.T) {
	old := update.Releases
	update.Releases = "http://127.0.0.1:1" // nothing: it must not get that far
	t.Cleanup(func() { update.Releases = old })
	if err := updateCmd(Build{Version: "dev"}, nil); err == nil || !strings.Contains(err.Error(), "development build") {
		t.Errorf("a development build: %v", err)
	}
	t.Setenv("SWARBLE_DOCKER", "1")
	if err := updateCmd(Build{Version: "v0.1.0"}, nil); err == nil || !strings.Contains(err.Error(), "docker compose build --pull && docker compose up -d") {
		t.Errorf("in Docker: %v", err)
	}
}
