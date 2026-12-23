package cli

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// errRestart is what serve returns when an admin restarted Swarble from its
// settings: it has stopped, and starts again.
var errRestart = errors.New("swarble restarts")

// reexec replaces this process with a new run of the swarble command, with
// the same arguments and environment: the binary as it is on disk now, and
// the settings as they are in its config file. The process keeps its ID, so
// launchd, systemd and Docker see Swarble go on running.
func reexec() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("restart: %w", err)
	}
	return fmt.Errorf("restart: %w", syscall.Exec(exe, os.Args, os.Environ()))
}
