// Package cli is the swarble command: it runs Swarble, and sets it up and
// manages it from a terminal. `swarble help` lists its commands.
//
// This file lists the commands and reads the shared settings (config.go
// keeps them in a file). Then a file per group of commands: serve.go runs
// the server; setup.go and password.go set it up and let someone back in;
// service.go installs it as a background service and starts, stops and
// shows it, with service_darwin.go (launchd) and service_linux.go (systemd)
// for each system; status.go says how it is, and opens it in the browser;
// doctor.go checks what it needs on this computer, and update.go puts its
// latest release in its place.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"runtime"
	"strings"
)

// Build is what the swarble binary carries: its version, the web UI and
// the agent templates.
type Build struct {
	Version   string
	UI        fs.FS
	Templates fs.FS
}

// command is one of swarble's commands.
type command struct {
	name, args, summary string
	run                 func(b Build, args []string) error
}

// group is a heading of `swarble help`, and its commands.
type group struct {
	title    string
	commands []command
}

// groups are swarble's commands, as `swarble help` lists them.
var groups []group

func init() {
	groups = []group{
		{"Get started", []command{
			{"install", "", "install Swarble as a background service that starts when you log in, start it, and open it", installCmd},
			{"setup", "", "set up a new Swarble here: the company's name and language, and you, its owner", setupCmd},
			{"open", "", "open Swarble in the browser, starting it first if it isn't running", openCmd},
		}},
		{"Run", []command{
			{"start", "", "start the background service", startCmd},
			{"stop", "", "stop the background service, until you start it again", stopCmd},
			{"restart", "", "restart the background service, as after changing its settings", restartCmd},
			{"status", "", "whether Swarble runs, where, and whether it is set up", statusCmd},
			{"logs", "[-f]", "show Swarble's log; -f follows it", logsCmd},
			{"doctor", "", "check this computer as Swarble's service sees it, and say what to fix", doctorCmd},
			{"serve", "[flags]", "run Swarble in this terminal, until Ctrl-C", serveCmd},
		}},
		{"Manage", []command{
			{"config", "[set <key> <value>]", "show or change how Swarble runs: its address, data folder and runners", configCmd},
			{"password", "<email>", "give someone a new password, as an admin who forgot theirs", passwordCmd},
			{"update", "[-force]", "put the latest release of Swarble in this one's place, and restart the service", updateCmd},
			{"update-app", "", "put the newest Swarble for Mac in place of the one on this Mac", updateAppCmd},
			{"uninstall", "", "remove the background service; the data stays", uninstallCmd},
			{"version", "", "print Swarble's version", versionCmd},
			{"help", "", "list these commands", helpCmd},
		}},
	}
}

// Main runs the command args name, and returns the exit code.
func Main(b Build, args []string) int {
	if len(args) == 0 {
		usage(os.Stdout)
		return 0
	}
	name := args[0]
	switch name {
	case "-h", "-help", "--help":
		name = "help"
	case "-version", "--version":
		name = "version"
	}
	cmd, ok := find(name)
	if !ok && strings.HasPrefix(name, "-") {
		// Before swarble had commands, it served with flags alone, as a
		// systemd unit of an earlier install.sh still runs it.
		cmd, ok, args = command{name: "serve", run: serveCmd}, true, append([]string{"serve"}, args...)
	}
	if !ok {
		fmt.Fprintf(os.Stderr, "swarble: there is no command %q\n\n", name)
		usage(os.Stderr)
		return 2
	}
	if err := cmd.run(b, args[1:]); err != nil {
		switch err {
		case flag.ErrHelp:
			return 0
		case errShown:
			return 2
		}
		if _, usageErr := err.(usageError); usageErr {
			fmt.Fprintf(os.Stderr, "swarble %s: %v\n", cmd.name, err)
			return 2
		}
		fmt.Fprintf(os.Stderr, "swarble: %v\n", err)
		return 1
	}
	return 0
}

// find returns the command named name.
func find(name string) (command, bool) {
	for _, g := range groups {
		for _, c := range g.commands {
			if c.name == name {
				return c, true
			}
		}
	}
	return command{}, false
}

// usage lists every command on w.
func usage(w io.Writer) {
	fmt.Fprintln(w, "Swarble is an office where people and AI agents work together, on a computer of your own.")
	fmt.Fprintln(w, "\nUsage: swarble <command> [arguments]")
	for _, g := range groups {
		fmt.Fprintf(w, "\n%s\n", g.title)
		for _, c := range g.commands {
			name := c.name
			if c.args != "" {
				name += " " + c.args
			}
			fmt.Fprintf(w, "  %-26s %s\n", name, c.summary)
		}
	}
	fmt.Fprintln(w, "\nswarble <command> -h shows a command's flags. Its settings are in "+configPath()+" (swarble config).")
}

func helpCmd(b Build, args []string) error {
	if len(args) > 0 {
		if c, ok := find(args[0]); ok {
			return c.run(b, []string{"-h"})
		}
	}
	usage(os.Stdout)
	return nil
}

func versionCmd(b Build, args []string) error {
	fmt.Printf("swarble %s (%s/%s)\n", b.Version, runtime.GOOS, runtime.GOARCH)
	return nil
}

// usageError is a command used wrong: its exit code is 2.
type usageError string

func (e usageError) Error() string { return string(e) }

// flags returns the flag set of command name, which prints about, then
// its flags, for -h.
func flags(name, about string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), about)
		n := 0
		fs.VisitAll(func(*flag.Flag) { n++ })
		if n > 0 {
			fmt.Fprintln(fs.Output(), "\nFlags:")
			fs.PrintDefaults()
		}
	}
	return fs
}

// errShown is a command used wrong, which the flags have said already.
var errShown = errors.New("used wrong")

// parse parses args with fs. A flag it doesn't know is errShown: fs has
// said so.
func parse(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil && err != flag.ErrHelp {
		return errShown
	} else if err != nil {
		return err
	}
	return nil
}

// noArgs parses args, which take no arguments but flags, with fs.
func noArgs(fs *flag.FlagSet, args []string) error {
	if err := parse(fs, args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return usageError("it takes no arguments: swarble " + fs.Name() + " -h says how to use it")
	}
	return nil
}
