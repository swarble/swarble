package update

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/swarble/swarble/internal/i18n"
)

// This file is about Swarble for Mac, the app that runs Swarble on a Mac
// (Swarble's apple repository): which of its versions is the newest, and
// how swarble puts that one in place of the app.
//
// The app carries no swarble: the first time it opens, it downloads the
// latest release to ~/.local/bin, as install.sh does; from then on swarble
// updates itself (update.go), and the app needs no new version for it. A
// release of Swarble that changes the app has the app too, as Swarble.zip
// (what swarble installs) and Swarble.dmg (what people download), and the
// app takes that release's version. Each later release carries that app,
// and names its release in its manifest (manifest.go): the latest release
// names the newest app.

// MacApp is the release of the oldest Mac app this swarble knows of, for
// a Swarble that can't read the latest release's manifest: the newest app
// is the latest release's (NewestApp).
const MacApp = "v0.1.0"

// AppID is the app's bundle identifier, which its signature names.
const AppID = "com.swarble"

// appRequirement is what the signature of an app from a release must meet:
// Swarble's, with the Developer ID certificate Apple gave Swarble's team
// (not one for development).
const appRequirement = `anchor apple generic and identifier "` + AppID + `" and ` + developerID + ` and certificate leaf[subject.OU] = "` + Team + `"`

// App is Swarble for Mac, as the app says where it is: each time it opens,
// it writes its place and its process in AppFile.
type App struct {
	Path    string // the app, such as /Applications/Swarble.app
	Version string // its version, as a release names it: v0.1.0
	// Release is true for an app from a release, false for one built in
	// Xcode, which has no version to update.
	Release bool
	pid     int // its process when it last opened
}

// AppFile is where the app says where it is: ~/.swarble/app.json, of the
// user Swarble runs as, as {"path": "/Applications/Swarble.app", "pid": 501}.
func AppFile() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".swarble", "app.json")
}

// AppZip is the address of the app of release tag, which swarble installs;
// AppDMG, of the disk image people download it in.
func AppZip(tag string) string { return Releases + "/download/" + tag + "/Swarble.zip" }
func AppDMG(tag string) string { return Releases + "/download/" + tag + "/Swarble.dmg" }

// FindApp returns the app that wrote file; nil if none did, or if what it
// names isn't Swarble for Mac any more (someone deleted it, say).
func FindApp(file string) *App {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var at struct {
		Path string `json:"path"`
		PID  int    `json:"pid"`
	}
	if json.Unmarshal(data, &at) != nil || !filepath.IsAbs(at.Path) {
		return nil
	}
	info, err := readInfo(at.Path)
	if err != nil || info.ID != AppID || info.Version == "" {
		return nil
	}
	return &App{Path: at.Path, Version: "v" + info.Version, Release: info.Release == "YES", pid: at.PID}
}

// appInfo is what swarble reads in an app's Info.plist.
type appInfo struct {
	ID      string // CFBundleIdentifier
	Version string // CFBundleShortVersionString: 0.1.0
	Release string // SwarbleRelease: YES in a release's build
}

// plistString matches a key of a plist whose value is a string.
var plistString = regexp.MustCompile(`<key>([^<]+)</key>\s*<string>([^<]*)</string>`)

// readInfo reads the Info.plist of the app at path. The app's is XML
// (INFOPLIST_OUTPUT_FORMAT in its project); one in binary, plutil turns
// into XML first.
func readInfo(path string) (appInfo, error) {
	var info appInfo
	file := filepath.Join(path, "Contents", "Info.plist")
	data, err := os.ReadFile(file)
	if err != nil {
		return info, err
	}
	if bytes.HasPrefix(data, []byte("bplist")) {
		if data, err = exec.Command("plutil", "-convert", "xml1", "-o", "-", file).Output(); err != nil {
			return info, err
		}
	}
	for _, m := range plistString.FindAllSubmatch(data, -1) {
		value := html.UnescapeString(string(m[2]))
		switch string(m[1]) {
		case "CFBundleIdentifier":
			info.ID = value
		case "CFBundleShortVersionString":
			info.Version = value
		case "SwarbleRelease":
			info.Release = value
		}
	}
	return info, nil
}

// OutdatedFor reports whether a is older than newest, the newest app (see
// NewestApp): a release's, of a version before it.
func (a *App) OutdatedFor(newest string) bool { return a.Release && Newer(newest, a.Version) }

// Running reports whether the app runs: its process is there, and is the
// app's program.
func (a *App) Running() bool {
	if a.pid <= 0 || !alive(a.pid) {
		return false
	}
	out, err := exec.Command("ps", "-o", "comm=", "-p", strconv.Itoa(a.pid)).Output()
	return err == nil && strings.HasPrefix(strings.TrimSpace(string(out)), a.Path+"/")
}

// alive reports whether process pid is there.
func alive(pid int) bool {
	p, err := os.FindProcess(pid)
	return err == nil && p.Signal(syscall.Signal(0)) == nil
}

// CanReplace says why swarble can't put another app in a's place; nil if
// it can. It puts the new one beside it, in the same folder, which has to
// take files: Applications does for an admin of the Mac. An app that macOS
// runs from a copy of its own, as it does for one opened in Downloads, has
// to move to Applications first.
func (a *App) CanReplace() error {
	if strings.Contains(a.Path, "/AppTranslocation/") {
		return i18n.Errorf("macOS runs Swarble for Mac from a copy of its own: move the app to Applications, and open it from there")
	}
	dir, err := os.MkdirTemp(filepath.Dir(a.Path), ".swarble-app-*")
	if err != nil {
		return cantReplace(a.Path, err)
	}
	os.Remove(dir)
	return nil
}

// AppUpdate is the app of a release, downloaded beside the app it replaces
// and checked: Finish puts it in place, Discard throws it away.
type AppUpdate struct {
	Version string // its version: v0.2.0
	app     *App
	dir     string // the folder it is in, beside the app
	next    string // the app, in dir
}

// PrepareApp downloads the app of release tag beside a, and checks that it
// is Swarble for Mac, signed by Swarble's team, of a version newer than a's.
// Nothing changes for a until Finish.
func PrepareApp(ctx context.Context, tag string, a *App) (*AppUpdate, error) {
	dir, err := os.MkdirTemp(filepath.Dir(a.Path), ".swarble-app-*")
	if err != nil {
		return nil, cantReplace(a.Path, err)
	}
	u := &AppUpdate{app: a, dir: dir, next: filepath.Join(dir, "new", "Swarble.app")}
	if err := u.fetch(ctx, tag); err != nil {
		u.Discard()
		return nil, err
	}
	return u, nil
}

func (u *AppUpdate) fetch(ctx context.Context, tag string) error {
	src := AppZip(tag)
	zip, err := os.Create(filepath.Join(u.dir, "Swarble.zip"))
	if err != nil {
		return err
	}
	err = download(ctx, src, zip, isZip, i18n.Errorf("what %s gave isn't a zip archive", src))
	zip.Close()
	if errors.Is(err, errNotThere) {
		// Its release is out, and the app comes a few minutes after it:
		// it is notarized first.
		return i18n.Errorf("release %s doesn't have Swarble for Mac yet. It comes a few minutes after the release: try again in a while", tag)
	}
	if err != nil {
		return err
	}
	// ditto keeps what the app's signature covers: links, modes, its
	// extended attributes.
	if out, err := exec.CommandContext(ctx, "ditto", "-x", "-k", zip.Name(), filepath.Dir(u.next)).CombinedOutput(); err != nil {
		return i18n.Errorf("couldn't unpack %s: %s", src, strings.TrimSpace(string(out)))
	}
	if err := verifyApp(u.next); err != nil {
		return err
	}
	info, err := readInfo(u.next)
	if err != nil || info.ID != AppID {
		return i18n.Errorf("what %s gave isn't Swarble for Mac", src)
	}
	u.Version = "v" + info.Version
	if !Newer(u.Version, u.app.Version) {
		return i18n.Errorf("the app of release %s is %s, no newer than this one, %s", tag, u.Version, u.app.Version)
	}
	return nil
}

// verifyApp checks the signature of the app at path: every file it has is
// as Swarble's team signed it. Tests give their own.
var verifyApp = func(path string) error {
	out, err := exec.Command("codesign", "--verify", "--deep", "--strict", "-R="+appRequirement, path).CombinedOutput()
	if err != nil {
		return i18n.Errorf("the app from the release isn't signed by Swarble: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

// isZip reports whether a file that starts with head is a zip archive.
func isZip(head []byte) bool { return len(head) == 4 && string(head) == "PK\x03\x04" }

// Finish puts the new app in place of the old one. If the old one runs, it
// quits it first, with SIGTERM, which the app takes as "quit at once, and
// leave Swarble running", and opens the new one after, which starts Swarble
// again. Each app moves in
// one rename: if the second fails, the old one goes back.
func (u *AppUpdate) Finish() error {
	defer u.Discard()
	ran := u.app.Running()
	if ran {
		quit(u.app.pid)
	}
	old := filepath.Join(u.dir, "old.app")
	if err := os.Rename(u.app.Path, old); err != nil {
		return cantReplace(u.app.Path, err)
	}
	if err := os.Rename(u.next, u.app.Path); err != nil {
		os.Rename(old, u.app.Path)
		err = cantReplace(u.app.Path, err)
		if ran {
			openApp(u.app.Path)
		}
		return err
	}
	if ran {
		return openApp(u.app.Path)
	}
	return nil
}

// Discard throws the download away, and the old app once Finish moved it
// aside.
func (u *AppUpdate) Discard() { os.RemoveAll(u.dir) }

// quit asks process pid to quit, and waits for it: ten seconds, then it
// kills it.
func quit(pid int) {
	p, err := os.FindProcess(pid)
	if err != nil {
		return
	}
	p.Signal(syscall.SIGTERM)
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if !alive(pid) {
			return
		}
	}
	p.Kill()
}

// openApp opens the app at path, as the Finder would. Tests give their
// own.
var openApp = func(path string) error {
	if out, err := exec.Command("open", path).CombinedOutput(); err != nil {
		return errors.New(strings.TrimSpace(string(out)))
	}
	return nil
}
