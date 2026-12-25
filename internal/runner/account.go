package runner

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"runtime"
	"strconv"
)

// Account is the user of the computer that runs agents, when it isn't
// Swarble's own. On a server, install.sh makes one (swarble-agent): an agent
// then can't read Swarble's database, its keys or the company memory, only
// the agents' folders and the workspaces.
//
// Swarble starts each run through setpriv, from Linux's util-linux, which
// becomes that user and drops every capability, so that a run can't use
// the ones Swarble has: CAP_SETUID and CAP_SETGID, which the systemd unit
// gives it so that it can start programs as another user, and CAP_KILL, so
// that it can stop them. Without CAP_KILL, a signal from Swarble doesn't
// reach a program of another user: stopping a run, an install or a sign-in
// would wait until it ended by itself.
type Account struct {
	Name     string
	UID, GID uint32
	Home     string // its home folder, where the runners keep their sessions
	setpriv  string // setpriv's executable
}

// LookupAccount returns the account of user name. It returns nil if Swarble
// runs as that user already.
func LookupAccount(name string) (*Account, error) {
	if runtime.GOOS != "linux" {
		return nil, errors.New("-agent-user works on Linux only")
	}
	u, err := user.Lookup(name)
	if err != nil {
		return nil, fmt.Errorf("the user that runs agents: %w", err)
	}
	uid, err := strconv.ParseUint(u.Uid, 10, 32)
	if err != nil {
		return nil, fmt.Errorf("the user %s has no number: %s", name, u.Uid)
	}
	gid, err := strconv.ParseUint(u.Gid, 10, 32)
	if err != nil {
		return nil, fmt.Errorf("the user %s has no group number: %s", name, u.Gid)
	}
	if uid == uint64(os.Getuid()) {
		return nil, nil
	}
	setpriv, err := exec.LookPath("setpriv")
	if err != nil {
		return nil, errors.New("-agent-user needs setpriv, from util-linux: install it")
	}
	return &Account{Name: name, UID: uint32(uid), GID: uint32(gid), Home: u.HomeDir, setpriv: setpriv}, nil
}

// wrap returns the command that runs exe with args as the account: as its
// user and group, with no capabilities and no other groups, and with a
// umask that lets Swarble's group read and delete what the agent makes.
func (a *Account) wrap(exe string, args []string) (string, []string) {
	return a.setpriv, append([]string{
		"--reuid=" + strconv.FormatUint(uint64(a.UID), 10),
		"--regid=" + strconv.FormatUint(uint64(a.GID), 10),
		"--clear-groups",
		"--inh-caps=-all",
		"--ambient-caps=-all",
		"--",
		"/bin/sh", "-c", `umask 007 && exec "$0" "$@"`, exe,
	}, args...)
}
