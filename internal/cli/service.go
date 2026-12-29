package cli

import (
	"errors"
	"fmt"
	"html"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

// service is Swarble as a background service of this computer: a launchd
// agent on a Mac (service_darwin.go), which starts when its user logs in;
// the systemd unit install.sh makes on Linux (service_linux.go).
type service interface {
	file() string    // its definition: the launchd plist, or the systemd unit
	logFile() string // where its log is, to say so; "" for the journal
	installed() bool // it is defined
	pid() int        // its process, 0 if it isn't running
	install(bin string) error
	uninstall() error
	start() error
	stop() error
	restart() error
	logs(follow bool, lines int) error
	runs() (serviceRun, error) // how its definition runs swarble
}

// serviceRun is how the background service runs swarble, as its definition
// says: swarble doctor and swarble update look at what it sees.
type serviceRun struct {
	bin  string   // the swarble it runs
	args []string // what it gives that swarble: serve, and its flags
	user string   // the user it runs as; "" for whoever installed it
	home string   // that user's home folder, where its settings are; "" for this user's
	path string   // the PATH it runs with; "" if it doesn't say
}

// systemdPath is the PATH systemd starts a service with, unless its unit
// says another.
const systemdPath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

// plistValue matches a key of the plist that plist writes, and its string.
var plistValue = regexp.MustCompile(`(?s)<key>(ProgramArguments|PATH)</key>\s*(<array>.*?</array>|<string>.*?</string>)`)

// plistString matches a string of a plist.
var plistString = regexp.MustCompile(`(?s)<string>(.*?)</string>`)

// parsePlist reads how a launchd plist, as plist writes it, runs swarble.
func parsePlist(text string) serviceRun {
	var r serviceRun
	for _, m := range plistValue.FindAllStringSubmatch(text, -1) {
		var values []string
		for _, s := range plistString.FindAllStringSubmatch(m[2], -1) {
			values = append(values, html.UnescapeString(s[1]))
		}
		switch {
		case m[1] == "ProgramArguments" && len(values) > 0:
			r.bin, r.args = values[0], values[1:]
		case m[1] == "PATH" && len(values) == 1:
			r.path = values[0]
		}
	}
	return r
}

// parseUnit reads how a systemd unit, as install.sh writes it, runs
// swarble: its ExecStart, User and the PATH of its Environment, if it sets
// one. Its paths have no spaces.
func parseUnit(text string) serviceRun {
	r := serviceRun{path: systemdPath}
	for _, line := range strings.Split(text, "\n") {
		key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		switch key {
		case "ExecStart":
			if f := strings.Fields(value); len(f) > 0 {
				r.bin, r.args = f[0], f[1:]
			}
		case "User":
			r.user = value
		case "Environment":
			for _, kv := range strings.Fields(value) {
				if path, ok := strings.CutPrefix(strings.Trim(kv, `"`), "PATH="); ok {
					r.path = path
				}
			}
		}
	}
	return r
}

// configFile is the settings file of the user the service runs as.
func (r serviceRun) configFile() string {
	if r.home == "" {
		return configPath()
	}
	return filepath.Join(r.home, ".swarble", "config.json")
}

// settings returns c with the settings the flags of the service set. It
// skips what isn't a setting's flag, as serve's others.
func (r serviceRun) settings(c Config) Config {
	for i := 0; i < len(r.args); i++ {
		name, value, given := strings.Cut(r.args[i], "=")
		if !strings.HasPrefix(name, "-") {
			continue
		}
		name = strings.TrimLeft(name, "-")
		for _, s := range settings {
			if s.key != name {
				continue
			}
			if !given && i+1 < len(r.args) {
				i++
				value = r.args[i]
			}
			*s.field(&c) = value
		}
	}
	return c
}

// serviceConfig returns the settings the background service runs with: those
// in the settings file of the user it runs as, then those its flags set. It
// returns this user's settings, and no run, if it isn't installed.
func serviceConfig() (Config, serviceRun, error) {
	svc, err := newService()
	if err != nil || !svc.installed() {
		c, err := loadConfig()
		return c, serviceRun{}, err
	}
	r, err := svc.runs()
	if err != nil {
		c, _ := loadConfig()
		return c, r, err
	}
	if r.user != "" {
		if u, err := user.Lookup(r.user); err == nil {
			r.home = u.HomeDir
		}
	}
	c, err := readConfig(r.configFile())
	return r.settings(c), r, err
}

// sameFile reports whether paths a and b are one file.
func sameFile(a, b string) bool {
	ia, errA := os.Stat(a)
	ib, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(ia, ib)
}

// errNoService is a computer whose background services swarble doesn't
// manage.
var errNoService = errors.New("swarble runs as a background service on a Mac, or on Linux with install.sh: here, run it with swarble serve")

// binFolder is where swarble install puts the swarble command on a Mac:
// beside Claude Code's, which is on PATH once Claude Code is installed.
func binFolder() string { return filepath.Join(home(), ".local", "bin") }

func installCmd(b Build, args []string) error {
	fs := flags("install", "Usage: swarble install [flags]\n\nOn a Mac: puts the swarble command in "+binFolder()+", runs Swarble as a background service that starts when you log in, "+
		"links it into a folder your terminal looks in (/usr/local/bin, or Homebrew's), and opens it in the browser. If it isn't set up yet, it asks whether to set it up here, in the terminal. Run it again to update it.\n\n"+
		"On a Linux server, install.sh installs Swarble.")
	noOpen := fs.Bool("no-open", false, "don't open it in the browser")
	if err := noArgs(fs, args); err != nil {
		return err
	}
	c, err := loadConfig()
	if err != nil {
		return err
	}
	return install(b, c, true, !*noOpen)
}

// install installs Swarble as a background service and starts it; then
// offers to set it up in the terminal (askSetup), and opens it (open).
func install(b Build, c Config, askSetup, open bool) error {
	svc, err := newService()
	if err != nil {
		return err
	}
	bin, err := installBinary()
	if err != nil {
		return err
	}
	if err := svc.install(bin); err != nil {
		return err
	}
	fmt.Printf("Swarble runs in the background now, and starts whenever you log in.\n  The swarble command: %s\n  The service: %s\n  Its log: %s\n", bin, svc.file(), svc.logFile())
	if runtime.GOOS == "darwin" {
		// So that swarble works when typed, in this terminal too.
		if err := typeable(bin, askSetup && newPrompter().terminal); err != nil {
			fmt.Printf("  Typing swarble in a terminal may not find it: %v. Add %s to your PATH.\n", err, filepath.Dir(bin))
		}
	} else if !onPath(filepath.Dir(bin)) {
		fmt.Printf("\n%s isn't on your PATH: add it, to type swarble in a new terminal:\n  echo 'export PATH=\"%s:$PATH\"' >> ~/.zshrc\n", filepath.Dir(bin), filepath.Dir(bin))
	}
	state, err := waitUp(c, 20*time.Second)
	if err != nil {
		return err
	}
	if state.SetupNeeded && askSetup && newPrompter().terminal {
		fmt.Print("\nSwarble isn't set up yet. Set it up here, in the terminal? [Y/n] ")
		if answer := strings.ToLower(newPrompter().line()); answer == "" || answer == "y" || answer == "yes" {
			fmt.Println()
			if err := setup(b, c, "", "", "", ""); err != nil {
				return err
			}
		} else {
			fmt.Println("Then the first person to open it sets it up, and becomes its owner.")
		}
	}
	if open {
		return openBrowser(c.url())
	}
	fmt.Println("\nOpen it: swarble open")
	return nil
}

// installBinary puts the running swarble in binFolder as swarble, unless it
// is that already, and returns its path. A running service keeps the old
// file until it restarts.
func installBinary() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	target := filepath.Join(binFolder(), "swarble")
	if real, err := filepath.EvalSymlinks(target); err == nil && real == exe {
		return target, nil
	}
	if err := os.MkdirAll(binFolder(), 0o755); err != nil {
		return "", err
	}
	src, err := os.Open(exe)
	if err != nil {
		return "", err
	}
	defer src.Close()
	tmp, err := os.CreateTemp(binFolder(), ".swarble-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name()) // if it wasn't renamed
	if _, err := io.Copy(tmp, src); err != nil {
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
	return target, os.Rename(tmp.Name(), target)
}

// onPath reports whether folder is on PATH.
func onPath(folder string) bool {
	return slices.Contains(filepath.SplitList(os.Getenv("PATH")), folder)
}

func uninstallCmd(b Build, args []string) error {
	fs := flags("uninstall", "Usage: swarble uninstall\n\nStops the background service and removes it. The data folder stays, and so does the swarble command.")
	if err := noArgs(fs, args); err != nil {
		return err
	}
	svc, err := newService()
	if err != nil {
		return err
	}
	if !svc.installed() {
		fmt.Println("Swarble isn't installed as a background service.")
		return nil
	}
	if err := svc.uninstall(); err != nil {
		return err
	}
	c, _ := loadConfig()
	fmt.Printf("Swarble's background service is removed. Its data stays in %s; the swarble command, in %s.\n", c.dataDir(), filepath.Join(binFolder(), "swarble"))
	return nil
}

// serviceCmd is start, stop or restart: what it says (did) once it has
// done it.
func serviceCmd(name, about, did string, do func(service) error) func(Build, []string) error {
	return func(b Build, args []string) error {
		fs := flags(name, "Usage: swarble "+name+"\n\n"+about)
		if err := noArgs(fs, args); err != nil {
			return err
		}
		svc, err := installedService()
		if err != nil {
			return err
		}
		if err := do(svc); err != nil {
			return err
		}
		c, _ := loadConfig()
		if name == "stop" {
			fmt.Println(did)
			return nil
		}
		if _, err := waitUp(c, 20*time.Second); err != nil {
			return err
		}
		fmt.Printf(did+"\n", c.url())
		return nil
	}
}

var (
	startCmd   = serviceCmd("start", "Starts Swarble's background service.", "Swarble is running at %s.", service.start)
	stopCmd    = serviceCmd("stop", "Stops Swarble's background service, until you start it again: swarble start.", "Swarble is stopped. swarble start starts it again.", service.stop)
	restartCmd = serviceCmd("restart", "Restarts Swarble's background service, as after changing its settings.", "Swarble is running again at %s.", service.restart)
)

// installedService returns the background service, if it is installed.
func installedService() (service, error) {
	svc, err := newService()
	if err != nil {
		return nil, err
	}
	if !svc.installed() {
		if runtime.GOOS == "linux" {
			return nil, errors.New("Swarble isn't installed as a systemd service: install.sh installs it")
		}
		return nil, errors.New("Swarble isn't installed as a background service yet: swarble install")
	}
	return svc, nil
}

func logsCmd(b Build, args []string) error {
	fs := flags("logs", "Usage: swarble logs [-f] [-n lines]\n\nShows the end of the background service's log.")
	follow := fs.Bool("f", false, "follow it: show what it logs next, until Ctrl-C")
	lines := fs.Int("n", 100, "how many of its last lines to show")
	if err := noArgs(fs, args); err != nil {
		return err
	}
	svc, err := installedService()
	if err != nil {
		return err
	}
	return svc.logs(*follow, *lines)
}
