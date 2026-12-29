// Package update finds Swarble's latest release and puts it in this
// swarble's place. The swarble update command uses it from a terminal, and
// the web UI through the server: Settings → Updates says whether a newer
// release is out, and installs it in one click where Swarble may replace its
// own program. Its errors are messages of i18n's (see i18n.Errorf): in
// English on a terminal, and in the company's language in the web UI.
//
// This file downloads and installs a release; checker.go remembers what the
// latest release is, for the web UI.
package update

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/swarble/swarble/internal/i18n"
)

// Releases is where Swarble's releases are, as install.sh downloads them:
// each has a swarble for each system, swarble-<os>-<arch>, at
// download/<tag>/, and latest/download/ sends on to the latest one's. Tests
// point it at a server of their own.
var Releases = "https://github.com/swarble/swarble/releases"

// ErrNoRelease is what Latest says when no release has a swarble for this
// computer's system: none is out yet, say.
var ErrNoRelease = i18n.Errorf("there is no release of Swarble")

// NotesURL is the page of release tag: what changed in it.
func NotesURL(tag string) string { return Releases + "/tag/" + tag }

// Latest returns the tag of the latest release: the address of its swarble
// for plat says, as the latest one's sends on to it. Only a release that
// has a swarble for plat counts, so what Latest names, Install can install.
func Latest(ctx context.Context, plat string) (string, error) {
	src := Releases + "/latest/download/swarble-" + plat
	client := &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, src, nil)
	if err != nil {
		return "", err
	}
	// Nothing about this Swarble: the address asked for says no more.
	req.Header.Set("User-Agent", "Swarble")
	res, err := client.Do(req)
	if err != nil {
		return "", i18n.Errorf("couldn't ask which release is the latest: %v", err)
	}
	res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return "", i18n.Errorf("%w for %s at %s", ErrNoRelease, plat, Releases)
	case res.StatusCode < 300 || res.StatusCode > 399:
		return "", i18n.Errorf("couldn't ask which release is the latest: %s answers %s", src, res.Status)
	}
	to, err := res.Location()
	if err != nil {
		return "", i18n.Errorf("couldn't ask which release is the latest: %s sends nowhere", src)
	}
	// …/releases/download/<tag>/swarble-<plat>
	parts := strings.Split(to.Path, "/")
	for i := 0; i+2 < len(parts); i++ {
		if parts[i] == "download" && parts[i+2] == "swarble-"+plat && parts[i+1] != "" {
			return parts[i+1], nil
		}
	}
	return "", i18n.Errorf("couldn't tell the latest release from where %s sends: %s", src, to)
}

// Install puts release tag of swarble for this computer in bin's place, and
// returns its version, as it says it. The download goes beside bin, then
// over it, in one rename: bin is never half written, and what runs it
// meanwhile runs the one or the other.
func Install(ctx context.Context, tag, bin string) (string, error) {
	tmp, err := os.CreateTemp(filepath.Dir(bin), ".swarble-update-*")
	if err != nil {
		return "", cantReplace(bin, err)
	}
	defer os.Remove(tmp.Name()) // if it wasn't renamed
	src := Releases + "/download/" + tag + "/swarble-" + Platform()
	if err := download(ctx, src, tmp, isProgram, i18n.Errorf("what %s gave isn't a program", src)); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Chmod(0o755); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	// Nothing runs before it is checked.
	if err := verifyProgram(ctx, tag, tmp.Name()); err != nil {
		return "", err
	}
	version, err := VersionOf(ctx, tmp.Name())
	if err != nil {
		return "", i18n.Errorf("the swarble from %s doesn't run on this computer: %v", src, err)
	}
	if err := os.Rename(tmp.Name(), bin); err != nil {
		return "", cantReplace(bin, err)
	}
	return version, nil
}

// CanReplace says why this process can't put another program at bin, as
// Install does; nil if it can. On a server, install.sh puts swarble in
// /usr/local/bin, which the user Swarble runs as may not write in: there,
// sudo swarble update does it.
func CanReplace(bin string) error {
	tmp, err := os.CreateTemp(filepath.Dir(bin), ".swarble-update-*")
	if err != nil {
		return cantReplace(bin, err)
	}
	tmp.Close()
	os.Remove(tmp.Name())
	return nil
}

// Program returns the path of the swarble program this process runs, past
// links: the file an update replaces.
func Program() (string, error) {
	bin, err := os.Executable()
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(bin); err == nil {
		bin = real
	}
	return bin, nil
}

// errNotThere is what GitHub answers for a file a release doesn't have: its
// status, as other answers say theirs.
var errNotThere = errors.New("404 Not Found")

// download writes the file at src to f: a file whose start ok takes, or
// else it refuses it with notOK, as a web page in place of a program.
func download(ctx context.Context, src string, f *os.File, ok func(head []byte) bool, notOK error) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Swarble")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return i18n.Errorf("couldn't download %s: %v", src, err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return i18n.Errorf("couldn't download %s: %w", src, errNotThere)
	}
	if res.StatusCode != http.StatusOK {
		return i18n.Errorf("couldn't download %s: %s", src, res.Status)
	}
	head := make([]byte, 4)
	n, _ := io.ReadFull(res.Body, head)
	if !ok(head[:n]) {
		return notOK
	}
	if _, err := f.Write(head[:n]); err != nil {
		return err
	}
	if _, err := io.Copy(f, res.Body); err != nil {
		return i18n.Errorf("couldn't download %s: %v", src, err)
	}
	return nil
}

// isProgram reports whether a file that starts with head is a program of
// Linux (ELF) or macOS (Mach-O, or a universal one).
func isProgram(head []byte) bool {
	for _, magic := range [][]byte{{0x7f, 'E', 'L', 'F'}, {0xcf, 0xfa, 0xed, 0xfe}, {0xca, 0xfe, 0xba, 0xbe}} {
		if bytes.Equal(head, magic) {
			return true
		}
	}
	return false
}

// VersionOf runs the swarble at bin, and returns its version, as swarble
// version says it: swarble <version> (<os>/<arch>).
func VersionOf(ctx context.Context, bin string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "version").Output()
	if err != nil {
		return "", err
	}
	f := strings.Fields(string(out))
	if len(f) < 2 || f[0] != "swarble" {
		return "", i18n.Errorf("it says it is %q", strings.TrimSpace(string(out)))
	}
	return f[1], nil
}

// cantReplace says why bin couldn't be replaced: on a server, where
// install.sh installs it in /usr/local/bin, to run update with sudo.
func cantReplace(bin string, err error) error {
	if errors.Is(err, fs.ErrPermission) && os.Geteuid() != 0 {
		if runtime.GOOS == "linux" {
			return i18n.Errorf("can't replace %s as %s: run it with sudo, sudo swarble update", bin, currentUser())
		}
		return i18n.Errorf("can't replace %s: you may not write in %s", bin, filepath.Dir(bin))
	}
	return i18n.Errorf("can't replace %s: %v", bin, err)
}

// currentUser is the name of the user this runs as.
func currentUser() string {
	if u, err := user.Current(); err == nil {
		return u.Username
	}
	return "user " + strconv.Itoa(os.Getuid())
}

// Platform is this computer's system, as a release names its swarble:
// darwin-arm64, linux-amd64 and so on. On a Mac with Apple silicon, it is
// arm64, also for a swarble that runs under Rosetta.
func Platform() string {
	arch := runtime.GOARCH
	if runtime.GOOS == "darwin" && arch == "amd64" {
		if out, err := exec.Command("sysctl", "-n", "sysctl.proc_translated").Output(); err == nil && strings.TrimSpace(string(out)) == "1" {
			arch = "arm64"
		}
	}
	return runtime.GOOS + "-" + arch
}

// release matches the version of a release, its tag: v0.1.0, or a release
// candidate before it, v0.1.0-rc.3. make builds the others, dev unless
// VERSION says.
var release = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.]+))?$`)

// described matches the version of a build from the code after a release,
// as git describe says it: v0.1.0-rc.3-2-g429c24e is two changes after
// v0.1.0-rc.3. Swarble's Docker image is built so (see the Dockerfile).
var described = regexp.MustCompile(`^(v\d+\.\d+\.\d+(?:-[0-9A-Za-z.]+)?)-(\d+)-g[0-9a-f]{4,}$`)

// IsRelease reports whether version is a release's, not a development
// build's.
func IsRelease(version string) bool { return release.MatchString(version) }

// Base returns the release version is, or is built after (see described);
// "" for a development build that says none, such as dev.
func Base(version string) string {
	if IsRelease(version) {
		return version
	}
	if m := described.FindStringSubmatch(version); m != nil && IsRelease(m[1]) {
		return m[1]
	}
	return ""
}

// Ahead returns how many changes version is built after its Base: 0 for a
// release.
func Ahead(version string) int {
	if m := described.FindStringSubmatch(version); m != nil {
		n, _ := strconv.Atoi(m[2])
		return n
	}
	return 0
}

// Newer reports whether version a is newer than version b: by their numbers,
// a release after its release candidates (v0.1.0 after v0.1.0-rc.3, which
// comes after v0.1.0-rc.2), and a build from the code after the release it
// is built on. A version with no Base is newer than none.
func Newer(a, b string) bool {
	ba, bb := Base(a), Base(b)
	if ba == "" || bb == "" {
		return false
	}
	if c := compare(ba, bb); c != 0 {
		return c > 0
	}
	return Ahead(a) > Ahead(b)
}

// compare orders releases a and b as semantic versions do: -1, 0 or 1.
func compare(a, b string) int {
	ma, mb := release.FindStringSubmatch(a), release.FindStringSubmatch(b)
	for i := 1; i <= 3; i++ {
		x, _ := strconv.Atoi(ma[i])
		y, _ := strconv.Atoi(mb[i])
		if x != y {
			return sign(x - y)
		}
	}
	pa, pb := ma[4], mb[4]
	switch {
	case pa == pb:
		return 0
	case pa == "": // the release itself, after its candidates
		return 1
	case pb == "":
		return -1
	}
	xs, ys := strings.Split(pa, "."), strings.Split(pb, ".")
	for i := 0; i < len(xs) && i < len(ys); i++ {
		if xs[i] == ys[i] {
			continue
		}
		x, errX := strconv.Atoi(xs[i])
		y, errY := strconv.Atoi(ys[i])
		switch {
		case errX == nil && errY == nil:
			return sign(x - y)
		case errX == nil: // numbers before words
			return -1
		case errY == nil:
			return 1
		case xs[i] < ys[i]:
			return -1
		default:
			return 1
		}
	}
	return sign(len(xs) - len(ys))
}

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}
