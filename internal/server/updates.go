package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/update"
)

// updateStatus is what GET /api/update answers: what Swarble knows of its
// releases, whether it checks for them, and whether it can install the
// latest itself; if it can't, how someone does it where it runs.
type updateStatus struct {
	update.State
	// Check is false when an admin turned the check off: Swarble then asks
	// GitHub nothing, unless someone presses Check now.
	Check bool `json:"check"`
	// CanInstall is true when Swarble can put the latest release in its
	// own place and restart with it, from the web UI.
	CanInstall bool `json:"can_install"`
	// HowTo says how to update it where it runs, when it can't itself: in
	// Docker, a development build, or a program it may not replace.
	HowTo string `json:"how_to,omitempty"`
	// Command is the command for HowTo, to copy.
	Command string `json:"command,omitempty"`
	// App is Swarble for Mac, where the app runs this Swarble; nil
	// elsewhere.
	App *appStatus `json:"app,omitempty"`
}

// appStatus is Swarble for Mac as GET /api/update shows it: its version,
// whether the one that goes with this Swarble is newer, and whether Swarble
// can put that one in its place; if it can't, why, and where to download it.
type appStatus struct {
	Version string `json:"version"` // as a release names it: v0.1.0
	// Release is false for an app built in Xcode, which has no update.
	Release bool `json:"release"`
	// Latest is the newest app: the latest release's (update.NewestApp).
	Latest string `json:"latest"`
	// Notes is the address of Latest's release page: what changed.
	Notes     string `json:"notes"`
	Available bool   `json:"available"` // Latest is newer than Version
	// CanInstall is true when Swarble can put Latest in the app's place.
	CanInstall bool `json:"can_install"`
	// HowTo says why it can't, and to download it instead, from Download:
	// Latest's disk image.
	HowTo    string `json:"how_to,omitempty"`
	Download string `json:"download,omitempty"`
}

// getUpdate answers GET /api/update: whether a newer release of Swarble is
// out. It checks GitHub at most once a day (an hour after a failure), or
// again on ?check=1, when someone presses Check now; with the check off,
// only then.
func (s *server) getUpdate(c *gin.Context) {
	ctx := c.Request.Context()
	on, err := s.store.UpdateCheck(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	force := c.Query("check") == "1"
	st := s.updates.Cached(ctx)
	if on || force {
		st = s.updates.State(ctx, force)
	}
	c.JSON(http.StatusOK, s.updateStatus(i18n.Language(ctx), st, on))
}

// dockerUpdate builds Swarble's image again, with the latest release's
// swarble and the runners' latest versions, and starts it; dockerPull pulls
// the latest published image, which has them, and starts it.
const (
	dockerUpdate = "docker compose build --pull && docker compose up -d"
	dockerPull   = "docker compose pull && docker compose up -d"
)

// updateStatus adds to st whether Swarble can install a release itself
// here, and if it can't, how to, in language lang.
func (s *server) updateStatus(lang string, st update.State, on bool) updateStatus {
	out := updateStatus{State: st, Check: on}
	_, out.App = s.macApp(lang, st)
	switch {
	case s.host.Docker && s.host.Image != "":
		out.HowTo = i18n.Sprintf(lang, "Swarble runs in Docker here, from the image %s on Docker Hub, and a newer image updates it. Run this on the computer Docker runs on, in the folder of Swarble’s compose.yaml: it pulls the latest image, with the latest Claude Code, Codex and opencode, and starts it. The data stays, in its volume.", s.host.Image)
		out.Command = dockerPull
		if s.host.Clone != "" {
			out.Command = "cd " + shellQuote(s.host.Clone) + " && " + dockerPull
		}
	case s.host.Docker && s.host.Clone != "":
		out.HowTo = i18n.Sprintf(lang, "Swarble runs in Docker here, in an image built on this computer, and a new image updates it. Run this on the computer Docker runs on: it builds the image again, as its compose.yaml says (with the latest release, or from the code), and starts it. The data stays, in its volume.")
		out.Command = "cd " + shellQuote(s.host.Clone) + " && " + dockerUpdate
	case s.host.Docker:
		out.HowTo = i18n.Sprintf(lang, "Swarble runs in Docker here, in an image built on this computer, and a new image updates it. In the folder of Swarble’s compose.yaml, build the image again, as it says (with the latest release, or from the code), and start it: the data stays, in its volume.")
		out.Command = dockerUpdate
	case !update.IsRelease(st.Current):
		out.HowTo = i18n.Sprintf(lang, "This Swarble is a development build, made from the code. Get the latest code and build it again.")
		out.Command = "git pull && make"
	case s.host.Program == "":
		out.HowTo = i18n.Sprintf(lang, "Swarble can’t replace its own program here. Update it where it runs:")
		out.Command = "swarble update"
	case s.host.Updater != "":
		// The swarble-update service installs it, as root.
		out.CanInstall = true
	default:
		if err := update.CanReplace(s.host.Program); err != nil {
			out.HowTo = i18n.Sprintf(lang, "Swarble may not replace its own program, %s, as the user it runs as. Update it on the computer it runs on:", s.host.Program)
			out.Command = "swarble update"
			if runtime.GOOS == "linux" {
				out.Command = "sudo swarble update"
			}
		} else {
			out.CanInstall = true
		}
	}
	return out
}

// macApp returns Swarble for Mac, and how it stands, in language lang; nil
// if the app doesn't run this Swarble. Its version is the app's own; the
// newest is the one st, the last check, found (update.NewestApp): nothing
// is asked of GitHub.
func (s *server) macApp(lang string, st update.State) (*update.App, *appStatus) {
	if s.host.MacApp == "" {
		return nil, nil
	}
	app := update.FindApp(s.host.MacApp)
	if app == nil {
		return nil, nil
	}
	newest := update.NewestApp(st.MacApp)
	out := &appStatus{Version: app.Version, Release: app.Release, Latest: newest, Notes: update.NotesURL(newest), Available: app.OutdatedFor(newest)}
	if out.Available {
		if err := app.CanReplace(); err != nil {
			out.HowTo = i18n.Sprintf(lang, "Swarble can’t put the new app in place of this one: %s. Download Swarble for Mac %s instead, and drag it to Applications.", i18n.Text(lang, err), newest)
			out.Download = update.AppDMG(newest)
		} else {
			out.CanInstall = true
		}
	}
	return app, out
}

// saveUpdateCheck answers PUT /api/update, {"check": false}: it turns the
// daily check for new releases off, or on.
func (s *server) saveUpdateCheck(c *gin.Context) {
	var in struct {
		Check bool `json:"check"`
	}
	if !readJSON(c, &in) {
		return
	}
	if err := s.store.SetUpdateCheck(c.Request.Context(), in.Check); err != nil {
		fail(c, err)
		return
	}
	st := s.updates.Cached(c.Request.Context())
	if in.Check {
		st = s.updates.State(c.Request.Context(), false)
	}
	c.JSON(http.StatusOK, s.updateStatus(i18n.Language(c.Request.Context()), st, in.Check))
}

// installUpdate answers POST /api/update: it downloads the latest release
// of Swarble for this computer, puts it in this one's place, and restarts
// with it, as swarble update does. It answers {from, to, boot} once the
// new program is in place, and restarts after: GET /api/state then answers
// with another boot once Swarble is back. The runs going stop, as on a
// restart; those queued start once it is back.
func (s *server) installUpdate(c *gin.Context) {
	ctx := c.Request.Context()
	on, err := s.store.UpdateCheck(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	// What the latest release is now, not what it was this morning.
	status := s.updateStatus(i18n.Language(ctx), s.updates.State(ctx, true), on)
	switch {
	case !status.CanInstall:
		writeErr(c, http.StatusConflict, errors.New(status.HowTo+" "+status.Command)) // in the company's language already
		return
	case status.Latest == "":
		writeError(c, http.StatusBadGateway, "Couldn’t find the latest release: %s", status.Error)
		return
	case !status.Available:
		writeError(c, http.StatusConflict, "Swarble %s is the latest release.", status.Current)
		return
	}
	if !s.installing.TryLock() {
		writeError(c, http.StatusConflict, "An update is being installed already.")
		return
	}
	defer s.installing.Unlock()

	// The download goes on if the person leaves the page: the program is
	// replaced whole, or not at all.
	ictx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Minute)
	defer cancel()
	var version string
	if s.host.Updater != "" {
		version, err = update.Request(ictx, s.host.Updater)
	} else {
		version, err = update.Install(ictx, status.Latest, s.host.Program)
	}
	if err != nil {
		writeError(c, http.StatusBadGateway, "Couldn’t install Swarble %s: %s", status.Latest, i18n.Text(i18n.Language(ctx), err))
		return
	}
	if s.host.Restart == nil {
		c.JSON(http.StatusOK, gin.H{"from": status.Current, "to": version, "restart": false})
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"from": status.Current, "to": version, "restart": true, "boot": boot})
	c.Writer.Flush()
	s.host.Restart()
}

// installAppUpdate answers POST /api/update/app: it puts the Mac app that
// is the newest (update.NewestApp) in place of the one on this Mac. It
// downloads the new app and checks its signature first, answers {from, to,
// running}, and swaps the two after: an app that runs quits, and opens again
// as the new one, a few seconds later, which restarts Swarble, as the app
// does whenever it opens. An app that doesn't run opens as the new one next
// time.
func (s *server) installAppUpdate(c *gin.Context) {
	ctx := c.Request.Context()
	lang := i18n.Language(ctx)
	app, status := s.macApp(lang, s.updates.Cached(ctx))
	switch {
	case status == nil:
		writeError(c, http.StatusNotFound, "Swarble for Mac doesn’t run this Swarble.")
		return
	case !status.Available:
		writeError(c, http.StatusConflict, "Swarble for Mac %s is the newest.", status.Version)
		return
	case !status.CanInstall:
		writeErr(c, http.StatusConflict, errors.New(status.HowTo)) // in the company's language already
		return
	}
	if !s.installing.TryLock() {
		writeError(c, http.StatusConflict, "An update is being installed already.")
		return
	}
	defer s.installing.Unlock()

	// The download goes on if the person leaves the page, as Swarble's does.
	ictx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Minute)
	defer cancel()
	next, err := update.PrepareApp(ictx, status.Latest, app)
	if err != nil {
		writeError(c, http.StatusBadGateway, "Couldn’t install Swarble for Mac %s: %s", status.Latest, i18n.Text(lang, err))
		return
	}
	running := app.Running()
	c.JSON(http.StatusAccepted, gin.H{"from": app.Version, "to": next.Version, "running": running})
	c.Writer.Flush()
	// The page that asked may be the app's, which quits now.
	if err := next.Finish(); err != nil {
		slog.Error("update the Mac app", "app", app.Path, "err", err)
		return
	}
	slog.Info("Mac app updated", "app", app.Path, "from", app.Version, "to", next.Version)
}

// shellQuote quotes s for a shell, as a command to copy says a folder.
func shellQuote(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/._-") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
