package cli

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// On Linux, Swarble is the systemd unit install.sh makes,
// /etc/systemd/system/swarble.service, which runs as the user swarble.
// Starting and stopping it takes root: run those with sudo.

type systemd struct{}

const systemdUnit = "/etc/systemd/system/swarble.service"

func newService() (service, error) { return systemd{}, nil }

func (systemd) file() string    { return systemdUnit }
func (systemd) logFile() string { return "the journal: journalctl -u swarble" }

func (systemd) installed() bool {
	_, err := os.Stat(systemdUnit)
	return err == nil
}

func (systemd) pid() int {
	out, err := exec.Command("systemctl", "show", "-p", "MainPID", "--value", "swarble").Output()
	if err != nil {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	return pid
}

func (systemd) install(bin string) error {
	return errors.New("on Linux, install.sh installs Swarble as a systemd service: curl -fsSL https://raw.githubusercontent.com/swarble/swarble/main/install.sh | sudo bash")
}

func (systemd) uninstall() error {
	if err := systemctl("disable", "--now", "swarble"); err != nil {
		return err
	}
	if err := os.Remove(systemdUnit); err != nil && !os.IsNotExist(err) {
		return err
	}
	return systemctl("daemon-reload")
}

func (systemd) start() error   { return systemctl("start", "swarble") }
func (systemd) stop() error    { return systemctl("stop", "swarble") }
func (systemd) restart() error { return systemctl("restart", "swarble") }

func (systemd) runs() (serviceRun, error) {
	data, err := os.ReadFile(systemdUnit)
	if err != nil {
		return serviceRun{}, err
	}
	return parseUnit(string(data)), nil
}

func (systemd) logs(follow bool, lines int) error {
	args := []string{"-u", "swarble", "-n", strconv.Itoa(lines), "--no-pager"}
	if follow {
		args = append(args, "-f")
	}
	return run("journalctl", args...)
}

// systemctl runs systemctl with args, which takes root to change a service.
func systemctl(args ...string) error {
	err := run("systemctl", args...)
	if err != nil && os.Geteuid() != 0 {
		return errors.New("systemctl " + strings.Join(args, " ") + " failed: run it with sudo")
	}
	return err
}

// run runs a program in this terminal.
func run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
