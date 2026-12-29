package server

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/runner"
)

// updateRunner answers PUT /api/runners/:id: it turns the runner on or off
// on this computer ({enabled}), or sets how it pays for its own provider's
// models ({pays}: "key", the company's API key, or "plan", the plan its
// own sign-in is to; see models.PaysWith), or both. Agents on a runner
// that is off don't run, and say so. GET /api/info shows which are on, and
// how each pays. A runner that isn't installed can't be turned on: install
// it first.
func (s *server) updateRunner(c *gin.Context) {
	var in struct {
		Enabled *bool   `json:"enabled"`
		Pays    *string `json:"pays"`
	}
	if !readJSON(c, &in) {
		return
	}
	ctx, id := c.Request.Context(), c.Param("id")
	info, ok := models.RunnerByID(id)
	if !ok {
		writeError(c, http.StatusNotFound, "There is no runner %s.", id)
		return
	}
	switch {
	case in.Enabled == nil && in.Pays == nil:
		writeError(c, http.StatusBadRequest, "Say what to change: enabled, or pays.")
		return
	case in.Pays != nil && info.SignIn == nil:
		writeError(c, http.StatusBadRequest, "%s pays with the company's API keys only.", info.Name)
		return
	case in.Pays != nil && *in.Pays != models.PayKey && *in.Pays != models.PayPlan:
		writeError(c, http.StatusBadRequest, "It pays with a key or a plan: pays is \"key\" or \"plan\".")
		return
	case in.Enabled != nil && *in.Enabled && s.queue.Status(ctx, id, false).Path == "":
		writeError(c, http.StatusConflict, "%s isn't installed on this computer: install it, then turn it on.", info.Name)
		return
	}
	if in.Enabled != nil {
		if err := s.store.SetRunnerOn(ctx, id, *in.Enabled); err != nil {
			fail(c, err)
			return
		}
	}
	if in.Pays != nil {
		if err := s.store.SetRunnerPay(ctx, id, *in.Pays); err != nil {
			fail(c, err)
			return
		}
	}
	on, err := s.store.RunnerOn(ctx, id)
	if err != nil {
		fail(c, err)
		return
	}
	pays, err := s.store.RunnersPay(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	s.queue.Wake() // runs waiting for it may start
	c.JSON(http.StatusOK, gin.H{"id": id, "enabled": on, "pays": pays[id]})
}

// runnerInstall is an install of a runner from Settings → AI, as GET
// /api/runners/install shows it: the one going on, or the last.
type runnerInstall struct {
	Runner    string   `json:"runner"`  // its ID
	Running   bool     `json:"running"` // its installer runs now
	Error     string   `json:"error"`   // why it failed, in the company's language; "" if it didn't
	Log       []string `json:"log"`     // the last lines its installer wrote
	By        string   `json:"by"`      // who started it
	StartedAt int64    `json:"started_at"`
	EndedAt   int64    `json:"ended_at"` // 0 while it runs
}

// maxInstallLog is how many of an installer's last lines an install keeps.
const maxInstallLog = 200

// runnerInstalls keeps the install going on, or the last: one at a time.
type runnerInstalls struct {
	mu   sync.Mutex
	last *runnerInstall
}

// state returns a copy of the last install, or nil if there was none.
func (r *runnerInstalls) state() *runnerInstall {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.last == nil {
		return nil
	}
	copied := *r.last
	copied.Log = slices.Clone(r.last.Log)
	return &copied
}

// getRunnerInstall answers GET /api/runners/install: the install going on,
// or the last one; null if nobody has installed a runner since Swarble
// started.
func (s *server) getRunnerInstall(c *gin.Context) {
	c.JSON(http.StatusOK, s.runnerInstalls.state())
}

// installRunner answers POST /api/runners/:id/install: it starts the
// runner's own installer, as the user that runs agents (see runner.Install),
// and answers the install as GET /api/runners/install does, at once. The
// install goes on if the person leaves the page; once it ends, Swarble finds
// the runner, without a restart.
func (s *server) installRunner(c *gin.Context) {
	ctx := c.Request.Context()
	id := c.Param("id")
	info, ok := models.RunnerByID(id)
	if !ok {
		writeError(c, http.StatusNotFound, "There is no runner %s.", id)
		return
	}
	rn := s.queue.Runner(id)
	if rn == nil {
		writeError(c, http.StatusNotFound, "There is no runner %s.", id)
		return
	}
	if rn.Path() != "" {
		writeError(c, http.StatusConflict, "%s is installed already.", info.Name)
		return
	}
	in := s.runnerInstalls
	in.mu.Lock()
	if in.last != nil && in.last.Running {
		busy, _ := models.RunnerByID(in.last.Runner)
		in.mu.Unlock()
		writeError(c, http.StatusConflict, "%s is being installed: wait until it is done.", busy.Name)
		return
	}
	user := currentUser(c)
	in.last = &runnerInstall{Runner: id, Running: true, Log: []string{}, By: user.Name, StartedAt: time.Now().UnixMilli()}
	in.mu.Unlock()
	slog.Info("runner install started", "runner", id, "by", user.Email)

	lang := i18n.Language(ctx)
	go func() {
		// It goes on whatever becomes of the request.
		ictx := context.WithoutCancel(ctx)
		err := runner.Install(ictx, info, s.queue.Account(), func(line string) {
			in.mu.Lock()
			in.last.Log = append(in.last.Log, line)
			if n := len(in.last.Log); n > maxInstallLog {
				in.last.Log = in.last.Log[n-maxInstallLog:]
			}
			in.mu.Unlock()
		})
		var problem string
		switch {
		case err != nil:
			problem = i18n.Sprintf(lang, "%s didn't install: %s", info.Name, i18n.Text(lang, err))
		case rn.Path() == "":
			problem = i18n.Sprintf(lang, "Its installer finished, but Swarble doesn't find %s where it looks. swarble doctor, in a terminal, says where that is.", info.Name)
		}
		// What it stands at now: its version and sign-in.
		s.queue.Status(ictx, id, true)
		in.mu.Lock()
		in.last.Running, in.last.Error, in.last.EndedAt = false, problem, time.Now().UnixMilli()
		in.mu.Unlock()
		if problem != "" {
			slog.Warn("runner install failed", "runner", id, "err", problem)
		} else {
			slog.Info("runner installed", "runner", id, "path", rn.Path())
		}
	}()
	c.JSON(http.StatusAccepted, in.state())
}

// runnerSignIn is a sign-in of a runner to a plan, from Settings → AI, as
// GET /api/runners/sign-in shows it: the one going on, or the last. The
// page to sign in on, and the code, are the runner's (see
// runner.SignInState).
type runnerSignIn struct {
	Runner  string `json:"runner"`  // its ID
	Running bool   `json:"running"` // it waits for the person to sign in
	Plan    string `json:"plan"`    // what it signs in with: "Claude" or "ChatGPT"
	Paste   bool   `json:"paste"`   // it asks for the code the sign-in page shows
	runner.SignInState
	Error     string `json:"error"` // why it failed, in the company's language; "" if it didn't
	By        string `json:"by"`    // who started it
	StartedAt int64  `json:"started_at"`
	EndedAt   int64  `json:"ended_at"` // 0 while it runs
}

// runnerSignIns keeps the sign-in going on, or the last: one at a time.
type runnerSignIns struct {
	mu    sync.Mutex
	last  *runnerSignIn
	going *runner.SignIn // the last's, while it runs
}

// state returns a copy of the last sign-in, or nil if there was none.
func (r *runnerSignIns) state() *runnerSignIn {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.last == nil {
		return nil
	}
	copied := *r.last
	if r.going != nil {
		copied.SignInState = r.going.State()
	} else {
		copied.Log = slices.Clone(r.last.Log)
	}
	return &copied
}

// getRunnerSignIn answers GET /api/runners/sign-in: the sign-in going on,
// or the last one; null if nobody has signed a runner in since Swarble
// started, or the last was canceled.
func (s *server) getRunnerSignIn(c *gin.Context) {
	c.JSON(http.StatusOK, s.runnerSignIns.state())
}

// signInRunner answers POST /api/runners/:id/sign-in: it starts the runner's
// own sign-in to a plan, as the user that runs agents (see runner.SignIn),
// and answers it as GET /api/runners/sign-in does. It waits for the person
// to sign in on the page it prints, up to 15 minutes; the page shows it as
// it goes. Once it ends, the runner is checked again.
func (s *server) signInRunner(c *gin.Context) {
	ctx := c.Request.Context()
	id := c.Param("id")
	info, ok := models.RunnerByID(id)
	rn := s.queue.Runner(id)
	if !ok || rn == nil {
		writeError(c, http.StatusNotFound, "There is no runner %s.", id)
		return
	}
	if info.SignIn == nil {
		writeError(c, http.StatusConflict, "%s can't sign in from Swarble: sign it in in a terminal.", info.Name)
		return
	}
	if rn.Path() == "" {
		writeError(c, http.StatusConflict, "%s isn't installed on this computer: install it first.", info.Name)
		return
	}
	in := s.runnerSignIns
	in.mu.Lock()
	if in.going != nil {
		busy, _ := models.RunnerByID(in.last.Runner)
		in.mu.Unlock()
		writeError(c, http.StatusConflict, "%s is being signed in: finish signing in, or cancel it.", busy.Name)
		return
	}
	// It goes on whatever becomes of the request.
	sctx := context.WithoutCancel(ctx)
	si, err := runner.StartSignIn(sctx, info, rn.Path(), s.queue.Account())
	if err != nil {
		in.mu.Unlock()
		writeErr(c, http.StatusInternalServerError, err)
		return
	}
	user := currentUser(c)
	in.going = si
	in.last = &runnerSignIn{
		Runner: id, Running: true, Plan: info.SignIn.Plan, Paste: info.SignIn.Paste,
		SignInState: runner.SignInState{Log: []string{}}, By: user.Name, StartedAt: time.Now().UnixMilli(),
	}
	in.mu.Unlock()
	slog.Info("runner sign-in started", "runner", id, "by", user.Email)
	go s.signInEnded(sctx, info, si)
	c.JSON(http.StatusAccepted, in.state())
}

// signInEnded waits until sign-in si of runner info ends, checks the runner
// again, and keeps how it went, unless it was canceled.
func (s *server) signInEnded(ctx context.Context, info models.RunnerInfo, si *runner.SignIn) {
	err := si.Err()
	st := s.queue.Status(ctx, info.ID, true) // what it is signed in to now
	lang := i18n.Language(ctx)
	var problem string
	switch provider, _ := models.ProviderByID(info.SignIn.Provider); {
	case err != nil:
		problem = i18n.Sprintf(lang, "%s didn't sign in. %s", info.Name, i18n.Text(lang, err))
	case !slices.Contains(st.SignedIn, provider.ID):
		problem = i18n.Sprintf(lang, "Its sign-in ended, but %s isn't signed in to %s.", info.Name, provider.Name)
	}
	in := s.runnerSignIns
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.going != si {
		return // canceled
	}
	in.last.SignInState = si.State()
	in.last.Running, in.last.Error, in.last.EndedAt = false, problem, time.Now().UnixMilli()
	in.going = nil
	if problem != "" {
		slog.Warn("runner sign-in failed", "runner", info.ID, "err", problem)
	} else {
		slog.Info("runner signed in", "runner", info.ID)
	}
}

// signedInRunner returns the sign-in of runner id going on, or answers
// that there is none and returns nil.
func (s *server) signedInRunner(c *gin.Context) *runner.SignIn {
	id := c.Param("id")
	in := s.runnerSignIns
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.going == nil || in.last.Runner != id {
		name := id
		if info, ok := models.RunnerByID(id); ok {
			name = info.Name
		}
		writeError(c, http.StatusConflict, "No sign-in of %s is going on: start one.", name)
		return nil
	}
	return in.going
}

// pasteSignInCode answers POST /api/runners/:id/sign-in/code: it passes
// {code}, which the sign-in page showed the person, to the runner's
// sign-in going on, which asks for it, and answers the sign-in as GET
// /api/runners/sign-in does. Whether the runner takes it shows there a
// moment later. The code is a secret of a moment: Swarble keeps it
// nowhere.
func (s *server) pasteSignInCode(c *gin.Context) {
	var in struct {
		Code string `json:"code"`
	}
	if !readJSON(c, &in) {
		return
	}
	si := s.signedInRunner(c)
	if si == nil {
		return
	}
	if err := si.Paste(in.Code); err != nil {
		writeErr(c, http.StatusBadRequest, err)
		return
	}
	c.JSON(http.StatusOK, s.runnerSignIns.state())
}

// cancelSignIn answers DELETE /api/runners/:id/sign-in: it stops the
// runner's sign-in going on, which leaves the runner as it was.
func (s *server) cancelSignIn(c *gin.Context) {
	si := s.signedInRunner(c)
	if si == nil {
		return
	}
	in := s.runnerSignIns
	in.mu.Lock()
	if in.going == si {
		in.going, in.last = nil, nil
	}
	in.mu.Unlock()
	si.Stop()
	slog.Info("runner sign-in canceled", "runner", c.Param("id"), "by", currentUser(c).Email)
	c.Status(http.StatusNoContent)
}

// signOutRunner answers POST /api/runners/:id/sign-out: it runs the
// runner's own sign-out, as the user that runs agents, which removes every
// sign-in it keeps (see runner.SignOuter), and answers with no content once
// the runner, checked again, is signed in to nothing. Its agents then think
// with the company's API keys, or can't run until it signs in again.
func (s *server) signOutRunner(c *gin.Context) {
	ctx := c.Request.Context()
	id := c.Param("id")
	info, ok := models.RunnerByID(id)
	rn := s.queue.Runner(id)
	if !ok || rn == nil {
		writeError(c, http.StatusNotFound, "There is no runner %s.", id)
		return
	}
	if _, ok := rn.(runner.SignOuter); !ok {
		writeError(c, http.StatusConflict, "%s can't sign out from Swarble: sign it out in a terminal.", info.Name)
		return
	}
	if rn.Path() == "" {
		writeError(c, http.StatusConflict, "%s isn't installed on this computer, so it isn't signed in.", info.Name)
		return
	}
	in := s.runnerSignIns
	in.mu.Lock()
	signingIn := in.going != nil && in.last.Runner == id
	in.mu.Unlock()
	if signingIn {
		writeError(c, http.StatusConflict, "%s is being signed in: finish signing in, or cancel it.", info.Name)
		return
	}
	// It goes on if the person leaves the page: it takes seconds.
	st, err := s.queue.SignOut(context.WithoutCancel(ctx), id)
	if err != nil {
		slog.Warn("runner sign-out failed", "runner", id, "err", err)
		writeError(c, http.StatusInternalServerError, "%s didn't sign out. %s", info.Name, i18n.Text(i18n.Language(ctx), err))
		return
	}
	if len(st.SignedIn) > 0 {
		names := make([]string, 0, len(st.SignedIn))
		for _, p := range st.SignedIn {
			provider, _ := models.ProviderByID(p)
			names = append(names, provider.Name)
		}
		writeError(c, http.StatusInternalServerError, "Its sign-out ended, but %s is still signed in to %s.", info.Name, strings.Join(names, ", "))
		return
	}
	slog.Info("runner signed out", "runner", id, "by", currentUser(c).Email)
	c.Status(http.StatusNoContent)
}
