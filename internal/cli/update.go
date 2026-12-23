package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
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
)

// releases is where Swarble's releases are, as install.sh downloads them:
// each has a swarble for each system, swarble-<os>-<arch>, at
// download/<tag>/, and latest/download/ sends on to the latest one's. Tests
// point it at a server of their own.
var releases = "https://github.com/swarble/swarble/releases"

// updateCmd puts the latest release of swarble in this one's place, unless
// this is it, and restarts the background service with it.
func updateCmd(b Build, args []string) error {
	fs := flags("update", "Usage: swarble update [-force]\n\nDownloads the latest release of Swarble for this computer, as install.sh does, unless this is it, "+
		"and puts it in this swarble's place. If the background service runs, it restarts with it: the runs going stop, as on swarble restart. "+
		"On a server, run it with sudo. In Docker, build the image again instead.")
	force := fs.Bool("force", false, "install the latest release even if this is it, or a development build")
	if err := noArgs(fs, args); err != nil {
		return err
	}
	if os.Getenv("SWARBLE_DOCKER") != "" {
		return errors.New("Swarble runs in Docker here, and a new image updates it: in the clone of Swarble's repository, git pull, " +
			"then docker compose up -d --build. The data stays, in its volume")
	}
	if !*force && !isRelease(b.Version) {
		return fmt.Errorf("this swarble is a development build (%s): build it again from the code, or swarble update -force puts the latest release in its place", b.Version)
	}
	bin, err := os.Executable()
	if err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(bin); err == nil {
		bin = real
	}
	version, err := update(b.Version, bin, *force)
	if err != nil || version == "" {
		return err
	}
	return restartUpdated(version, bin)
}

// update puts the latest release for this computer in bin's place, unless
// current is it, or newer, and not force. It says what it does, and returns
// the version it installed: "" if none.
func update(current, bin string, force bool) (string, error) {
	plat := platform()
	tag, err := latestRelease(plat)
	if err != nil {
		return "", err
	}
	switch {
	case !force && tag == current:
		fmt.Printf("swarble %s is the latest.\n", current)
		return "", nil
	case !force && newer(current, tag):
		fmt.Printf("swarble %s is newer than the latest release, %s: swarble update -force puts that one in its place.\n", current, tag)
		return "", nil
	}
	// The download goes beside bin, then over it, in one rename: bin is never
	// half written, and what runs it meanwhile runs the one or the other.
	tmp, err := os.CreateTemp(filepath.Dir(bin), ".swarble-update-*")
	if err != nil {
		return "", cantReplace(bin, err)
	}
	defer os.Remove(tmp.Name()) // if it wasn't renamed
	src := releases + "/download/" + tag + "/swarble-" + plat
	fmt.Printf("Downloading swarble %s for %s…\n", tag, plat)
	if err := download(src, tmp); err != nil {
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
	version, err := versionOf(tmp.Name())
	if err != nil {
		return "", fmt.Errorf("the swarble from %s doesn't run on this computer: %v", src, err)
	}
	if err := os.Rename(tmp.Name(), bin); err != nil {
		return "", cantReplace(bin, err)
	}
	fmt.Printf("Replaced %s: swarble %s → %s.\n", bin, current, version)
	return version, nil
}

// restartUpdated restarts the background service with swarble version,
// now at bin, if the service runs it.
func restartUpdated(version, bin string) error {
	svc, err := newService()
	if err != nil || !svc.installed() {
		if c, err := loadConfig(); err == nil {
			if _, up := ping(c, 2*time.Second); up {
				fmt.Printf("The Swarble at %s goes on with the one before until it restarts.\n", c.url())
			}
		}
		return nil
	}
	c, run, _ := serviceConfig()
	switch {
	case run.bin != "" && !sameFile(run.bin, bin):
		fmt.Printf("The background service runs %s, not this swarble, and goes on with it.\n", run.bin)
		return nil
	case svc.pid() == 0:
		fmt.Println("The background service is stopped: swarble start starts it, with this version.")
		return nil
	}
	fmt.Println("Restarting the background service with it…")
	if err := svc.restart(); err != nil {
		return err
	}
	if _, err := waitUp(c, 20*time.Second); err != nil {
		return err
	}
	fmt.Printf("Swarble %s is running at %s.\n", version, c.url())
	return nil
}

// latestRelease returns the tag of the latest release: the address of its
// swarble for plat says, as the latest one's sends on to it.
func latestRelease(plat string) (string, error) {
	src := releases + "/latest/download/swarble-" + plat
	client := &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := client.Get(src)
	if err != nil {
		return "", fmt.Errorf("couldn't ask which release is the latest: %v", err)
	}
	res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return "", fmt.Errorf("there is no release of Swarble for %s at %s", plat, releases)
	case res.StatusCode < 300 || res.StatusCode > 399:
		return "", fmt.Errorf("couldn't ask which release is the latest: %s answers %s", src, res.Status)
	}
	to, err := res.Location()
	if err != nil {
		return "", fmt.Errorf("couldn't ask which release is the latest: %s sends nowhere", src)
	}
	// …/releases/download/<tag>/swarble-<plat>
	parts := strings.Split(to.Path, "/")
	for i := 0; i+2 < len(parts); i++ {
		if parts[i] == "download" && parts[i+2] == "swarble-"+plat && parts[i+1] != "" {
			return parts[i+1], nil
		}
	}
	return "", fmt.Errorf("couldn't tell the latest release from where %s sends: %s", src, to)
}

// download writes the program at src to f. What isn't a program, like a
// web page, it refuses.
func download(src string, f *os.File) error {
	client := &http.Client{Timeout: 10 * time.Minute}
	res, err := client.Get(src)
	if err != nil {
		return fmt.Errorf("couldn't download %s: %v", src, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("couldn't download %s: %s", src, res.Status)
	}
	head := make([]byte, 4)
	n, _ := io.ReadFull(res.Body, head)
	if !isProgram(head[:n]) {
		return fmt.Errorf("what %s gave isn't a program", src)
	}
	if _, err := f.Write(head[:n]); err != nil {
		return err
	}
	if _, err := io.Copy(f, res.Body); err != nil {
		return fmt.Errorf("couldn't download %s: %v", src, err)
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

// versionOf runs the swarble at bin, and returns its version, as swarble
// version says it: swarble <version> (<os>/<arch>).
func versionOf(bin string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "version").Output()
	if err != nil {
		return "", err
	}
	f := strings.Fields(string(out))
	if len(f) < 2 || f[0] != "swarble" {
		return "", fmt.Errorf("it says it is %q", strings.TrimSpace(string(out)))
	}
	return f[1], nil
}

// cantReplace says why bin couldn't be replaced: on a server, where
// install.sh installs it in /usr/local/bin, to run update with sudo.
func cantReplace(bin string, err error) error {
	if errors.Is(err, fs.ErrPermission) && os.Geteuid() != 0 {
		if runtime.GOOS == "linux" {
			return fmt.Errorf("can't replace %s as %s: run it with sudo, sudo swarble update", bin, currentUser())
		}
		return fmt.Errorf("can't replace %s: you may not write in %s", bin, filepath.Dir(bin))
	}
	return fmt.Errorf("can't replace %s: %v", bin, err)
}

// currentUser is the name of the user this runs as.
func currentUser() string {
	if u, err := user.Current(); err == nil {
		return u.Username
	}
	return "user " + strconv.Itoa(os.Getuid())
}

// platform is this computer's system, as a release names its swarble:
// darwin-arm64, linux-amd64 and so on. On a Mac with Apple silicon, it is
// arm64, also for a swarble that runs under Rosetta.
func platform() string {
	arch := runtime.GOARCH
	if runtime.GOOS == "darwin" && arch == "amd64" {
		if out, err := exec.Command("sysctl", "-n", "sysctl.proc_translated").Output(); err == nil && strings.TrimSpace(string(out)) == "1" {
			arch = "arm64"
		}
	}
	return runtime.GOOS + "-" + arch
}

// release matches the version of a release, its tag: v0.1.0, say. make
// builds the others, dev unless VERSION says.
var release = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)`)

func isRelease(version string) bool { return release.MatchString(version) }

// newer reports whether release a is newer than release b, by their
// numbers.
func newer(a, b string) bool {
	ma, mb := release.FindStringSubmatch(a), release.FindStringSubmatch(b)
	if ma == nil || mb == nil {
		return false
	}
	for i := 1; i <= 3; i++ {
		x, _ := strconv.Atoi(ma[i])
		y, _ := strconv.Atoi(mb[i])
		if x != y {
			return x > y
		}
	}
	return false
}
