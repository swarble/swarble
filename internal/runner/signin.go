package runner

import (
	"context"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
)

// Signing a runner in, from Settings → AI: Swarble runs the runner's own
// sign-in to a plan (models.RunnerSignIn), as a person would in a terminal,
// as the user that runs agents, so that what it keeps is where their runs
// look. The runner prints a page to sign in on, and either a code to enter
// there, which it waits for, or a prompt for the code that page shows,
// which the person pastes (SignIn.Paste). Signing in is done in the
// person's own browser: the runner opens none (BROWSER=true), which on a
// server or in Docker isn't there, and on a Mac may not be the person's.

// signInTimeout is the longest a sign-in waits for a person: the codes the
// runners print last 15 minutes.
const signInTimeout = 15 * time.Minute

// maxSignInLog is how many of a sign-in's last lines it keeps.
const maxSignInLog = 100

// SignInState is how a sign-in stands, as Settings → AI shows it.
type SignInState struct {
	URL    string   `json:"url"`    // the page to sign in on; "" until the runner printed it
	Code   string   `json:"code"`   // the code to enter there; "" if the runner prints none
	Answer string   `json:"answer"` // what the runner said of the code pasted last, while it waits for another
	Log    []string `json:"log"`    // the last lines it wrote
}

// SignIn is a runner's sign-in, going on or ended.
type SignIn struct {
	info   models.RunnerInfo
	cancel context.CancelFunc
	done   chan struct{}
	err    error // once done

	mu     sync.Mutex // the fields below, and out
	out    *installLog
	stdin  io.WriteCloser // nil if the runner asks nothing back
	state  SignInState
	pasted bool   // a code was pasted: what the runner says next is its answer
	said   string // the last thing the runner said, in a sentence
}

var (
	signInURL  = regexp.MustCompile(`https://[^\s"'<>]+`)
	signInCode = regexp.MustCompile(`\b[A-Z0-9]{4,}-[A-Z0-9]{4,}\b`)
)

// StartSignIn starts the sign-in of runner info, at path, as account (nil
// for Swarble's own user). It goes on until it ends, ctx ends, it has
// waited signInTimeout, or Stop. Its error is written for the people of the
// office (see i18n.Errorf).
func StartSignIn(ctx context.Context, info models.RunnerInfo, path string, account *Account) (*SignIn, error) {
	if info.SignIn == nil {
		return nil, i18n.Errorf("%s can't sign in from Swarble: sign it in in a terminal.", info.Name)
	}
	if path == "" {
		return nil, i18n.Errorf("%s isn't installed on this computer: install it first.", info.Name)
	}
	ctx, cancel := context.WithTimeout(ctx, signInTimeout)
	exe, args := path, info.SignIn.Args
	home, _ := os.UserHomeDir()
	if account != nil {
		exe, args = account.wrap(exe, args)
		home = account.Home
	}
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = home
	cmd.Env = append(environment(account), "BROWSER=true") // the person opens the page, in their own browser
	s := &SignIn{info: info, cancel: cancel, done: make(chan struct{}), state: SignInState{Log: []string{}}}
	s.out = &installLog{line: s.line}
	w := lockedWriter{s}
	cmd.Stdout, cmd.Stderr = w, w
	if info.SignIn.Paste {
		stdin, err := cmd.StdinPipe()
		if err != nil {
			cancel()
			return nil, err
		}
		s.stdin = stdin
	}
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, i18n.Errorf("%s's sign-in didn't start (%v).", info.Name, err)
	}
	go func() {
		defer close(s.done)
		defer cancel()
		err := cmd.Wait()
		s.mu.Lock()
		s.out.flush()
		said := s.said
		s.mu.Unlock()
		switch {
		case ctx.Err() == context.Canceled: // stopped
		case ctx.Err() == context.DeadlineExceeded:
			s.err = i18n.Errorf("Nobody finished signing in within %d minutes, so it was stopped.", int(signInTimeout/time.Minute))
		case err != nil && said != "":
			s.err = i18n.Errorf("It says: %s", said)
		case err != nil:
			s.err = i18n.Errorf("Its sign-in failed (%v).", err)
		}
	}()
	return s, nil
}

// lockedWriter passes what the runner writes to its sign-in's log, one
// write at a time, as Paste may flush the log meanwhile.
type lockedWriter struct{ s *SignIn }

func (w lockedWriter) Write(p []byte) (int, error) {
	w.s.mu.Lock()
	defer w.s.mu.Unlock()
	return w.s.out.Write(p)
}

// line takes in a line the runner wrote: the page and the code it prints
// first, and else what it says. It runs with s.mu held.
func (s *SignIn) line(l string) {
	s.state.Log = append(s.state.Log, l)
	if n := len(s.state.Log); n > maxSignInLog {
		s.state.Log = s.state.Log[n-maxSignInLog:]
	}
	if s.state.URL == "" {
		if u := signInURL.FindString(l); u != "" {
			s.state.URL = u
			return
		}
	}
	if s.state.Code == "" && !s.info.SignIn.Paste {
		if c := signInCode.FindString(l); c != "" {
			s.state.Code = c
			return
		}
	}
	text := sentence(l)
	if text == "" {
		return // a step's marks, or one word, such as "Failed"
	}
	s.said = text
	if s.pasted {
		s.state.Answer = text
	}
}

// State returns how s stands now.
func (s *SignIn) State() SignInState {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.state
	st.Log = append([]string{}, s.state.Log...)
	return st
}

// Paste passes code, which the sign-in page showed, to the runner, which
// asks for it. Its error is written for the people of the office.
func (s *SignIn) Paste(code string) error {
	code = strings.TrimSpace(code)
	switch {
	case s.stdin == nil:
		return i18n.Errorf("%s doesn't ask for a code: enter the code it shows on its sign-in page.", s.info.Name)
	case code == "":
		return i18n.Errorf("Paste the code the sign-in page shows.")
	case len(code) > 4000 || strings.ContainsAny(code, "\r\n"):
		return i18n.Errorf("That isn't a code the sign-in page shows: copy it again.")
	}
	select {
	case <-s.done:
		return i18n.Errorf("This sign-in has ended: start another.")
	default:
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.out.flush() // its prompt, so that what it says next is a line of its own
	s.pasted, s.state.Answer = true, ""
	if _, err := io.WriteString(s.stdin, code+"\n"); err != nil {
		return i18n.Errorf("This sign-in has ended: start another.")
	}
	return nil
}

// Stop ends s, if it hasn't ended, and waits until it has.
func (s *SignIn) Stop() {
	s.cancel()
	<-s.done
}

// Done is closed once s has ended.
func (s *SignIn) Done() <-chan struct{} { return s.done }

// Err is why s failed, once it has ended: nil if the runner ended well, or
// if it was stopped. Whether the runner is signed in is for its Check to
// say.
func (s *SignIn) Err() error {
	<-s.done
	return s.err
}
