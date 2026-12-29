package cli

import (
	"errors"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// On a Mac, Swarble is a launchd agent of the user who installed it,
// ~/Library/LaunchAgents/com.swarble.server.plist: it runs as them while
// they are logged in, and its agents run as them too, as in a terminal.

const launchdLabel = "com.swarble.server"

// updaterFolder is "" on a Mac, where Swarble replaces its own program.
func updaterFolder(string) string { return "" }

type launchd struct {
	plist, log string
}

func newService() (service, error) {
	return &launchd{
		plist: filepath.Join(home(), "Library", "LaunchAgents", launchdLabel+".plist"),
		log:   filepath.Join(home(), "Library", "Logs", "Swarble", "swarble.log"),
	}, nil
}

func (l *launchd) file() string    { return l.plist }
func (l *launchd) logFile() string { return l.log }

func (l *launchd) installed() bool {
	_, err := os.Stat(l.plist)
	return err == nil
}

// domain is the user's login session, or, without one (over SSH, before
// they log in at the screen), their background session.
func (l *launchd) domain() string {
	gui := "gui/" + strconv.Itoa(os.Getuid())
	if _, err := launchctl("print", gui); err == nil {
		return gui
	}
	return "user/" + strconv.Itoa(os.Getuid())
}

func (l *launchd) target() string { return l.domain() + "/" + launchdLabel }

func (l *launchd) loaded() bool {
	_, err := launchctl("print", l.target())
	return err == nil
}

var pidLine = regexp.MustCompile(`(?m)^\s*pid = (\d+)`)

func (l *launchd) pid() int {
	out, err := launchctl("print", l.target())
	if err != nil {
		return 0
	}
	m := pidLine.FindStringSubmatch(out)
	if m == nil {
		return 0
	}
	pid, _ := strconv.Atoi(m[1])
	return pid
}

func (l *launchd) install(bin string) error {
	if l.loaded() {
		launchctl("bootout", l.target())
	}
	for _, dir := range []string{filepath.Dir(l.plist), filepath.Dir(l.log)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(l.plist, []byte(plist(bin, l.log)), 0o644); err != nil {
		return err
	}
	return l.start()
}

func (l *launchd) uninstall() error {
	if l.loaded() {
		if _, err := launchctl("bootout", l.target()); err != nil {
			return err
		}
	}
	launchctl("enable", l.target()) // forget that stop disabled it
	if err := os.Remove(l.plist); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (l *launchd) start() error {
	launchctl("enable", l.target())
	if l.loaded() {
		_, err := launchctl("kickstart", l.target())
		return err
	}
	// Just after a bootout, launchd may still be letting it go.
	var err error
	for range 10 {
		if _, err = launchctl("bootstrap", l.domain(), l.plist); err == nil || l.loaded() {
			return nil
		}
		time.Sleep(300 * time.Millisecond)
	}
	return err
}

// stop stops it, and keeps it from starting at the next login, until start.
func (l *launchd) stop() error {
	if l.loaded() {
		if _, err := launchctl("bootout", l.target()); err != nil {
			return err
		}
	}
	_, err := launchctl("disable", l.target())
	return err
}

func (l *launchd) restart() error {
	if !l.loaded() {
		return l.start()
	}
	_, err := launchctl("kickstart", "-k", l.target())
	return err
}

func (l *launchd) runs() (serviceRun, error) {
	data, err := os.ReadFile(l.plist)
	if err != nil {
		return serviceRun{}, err
	}
	return parsePlist(string(data)), nil
}

func (l *launchd) logs(follow bool, lines int) error {
	if _, err := os.Stat(l.log); err != nil {
		return errors.New("there is no log yet, at " + l.log)
	}
	args := []string{"-n", strconv.Itoa(lines)}
	if follow {
		args = append(args, "-F")
	}
	cmd := exec.Command("tail", append(args, l.log)...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

// launchctl runs launchctl with args, and returns what it wrote.
func launchctl(args ...string) (string, error) {
	out, err := exec.Command("launchctl", args...).CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("launchctl %s: %s", strings.Join(args, " "), strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// plist is the launchd agent that runs bin serve, logging to log. It runs
// with the PATH of the terminal that installed it, so that it finds the
// runners and what agents use (git, node), as they are found there; it
// restarts if it fails.
func plist(bin, log string) string {
	path := os.Getenv("PATH")
	if path == "" {
		path = "/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin"
	}
	if !onPath(filepath.Dir(bin)) {
		path = filepath.Dir(bin) + ":" + path
	}
	x := html.EscapeString
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + launchdLabel + `</string>
	<key>ProgramArguments</key>
	<array>
		<string>` + x(bin) + `</string>
		<string>serve</string>
	</array>
	<key>EnvironmentVariables</key>
	<dict>
		<key>PATH</key>
		<string>` + x(path) + `</string>
	</dict>
	<key>WorkingDirectory</key>
	<string>` + x(home()) + `</string>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<dict>
		<key>SuccessfulExit</key>
		<false/>
	</dict>
	<key>ThrottleInterval</key>
	<integer>10</integer>
	<key>StandardOutPath</key>
	<string>` + x(log) + `</string>
	<key>StandardErrorPath</key>
	<string>` + x(log) + `</string>
</dict>
</plist>
`
}
