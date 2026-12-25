package runner

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
)

// Installing a runner, from Settings → AI: Swarble runs the runner's own
// installer (models.RunnerInfo), as a person would in a terminal, as the
// user that runs agents, so that the runner lands where its runs find it.
// On a Mac that is the person's own user, and the runner goes in their home
// folder; on a server, install.sh's agent user, swarble-agent; in Docker,
// the container's user, in the volume.

// installTimeout is the longest an installer may take: Codex's download
// alone is some 300 MB.
const installTimeout = 15 * time.Minute

// Install installs runner info with its installer, as account (nil for
// Swarble's own user), until it ends or ctx ends. It calls line with each
// line the installer writes, without a terminal's colors. Its error is
// written for the people of the office (see i18n.Errorf).
func Install(ctx context.Context, info models.RunnerInfo, account *Account, line func(string)) error {
	if info.InstallScript == "" {
		return i18n.Errorf("%s has no installer Swarble knows.", info.Name)
	}
	ctx, cancel := context.WithTimeout(ctx, installTimeout)
	defer cancel()
	// The address is Swarble's own, from models.Runners: nobody writes it.
	exe, args := "/bin/sh", []string{"-c", "curl -fsSL '" + info.InstallScript + "' | " + info.InstallShell}
	home, _ := os.UserHomeDir()
	if account != nil {
		exe, args = account.wrap(exe, args)
		home = account.Home
	}
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = home
	cmd.Env = append(environment(account),
		"CODEX_NON_INTERACTIVE=1", // Codex's asks nothing, such as whether to start it now
	)
	out := &installLog{line: line}
	cmd.Stdout, cmd.Stderr = out, out
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 10 * time.Second
	err := cmd.Run()
	out.flush()
	switch {
	case ctx.Err() == context.DeadlineExceeded:
		return i18n.Errorf("Its installer took more than %d minutes, and was stopped.", int(installTimeout/time.Minute))
	case err != nil:
		return i18n.Errorf("Its installer failed (%v).", err)
	}
	return nil
}

// installLog is an io.Writer that calls line with each line an installer
// writes: of a line it rewrites in place (a progress bar's), the last, and
// without a terminal's colors and cursor moves. It skips empty lines.
type installLog struct {
	buf  []byte
	line func(string)
}

func (w *installLog) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			return len(p), nil
		}
		w.say(w.buf[:i])
		w.buf = w.buf[i+1:]
	}
}

// flush passes on the last line, if it didn't end with a newline.
func (w *installLog) flush() {
	if len(w.buf) > 0 {
		w.say(w.buf)
		w.buf = nil
	}
}

func (w *installLog) say(b []byte) {
	s := strings.TrimRight(string(b), "\r")
	if i := strings.LastIndexByte(s, '\r'); i >= 0 {
		s = s[i+1:]
	}
	if s = strings.TrimSpace(ansi.ReplaceAllString(s, "")); s != "" {
		w.line(cut(s, 300))
	}
}
