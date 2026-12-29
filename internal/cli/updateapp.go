package cli

import (
	"context"
	"errors"
	"fmt"
	"os/signal"
	"runtime"
	"syscall"

	"github.com/swarble/swarble/internal/update"
)

// updateAppCmd puts the newest Swarble for Mac in place of the one on this
// Mac, as Settings → Updates does. The app runs it when someone picks
// Update in its menu: it quits the app, swaps the two, and opens the new
// one, which starts Swarble again.
func updateAppCmd(b Build, args []string) error {
	fs := flags("update-app", "Usage: swarble update-app\n\nPuts the newest Swarble for Mac, the one the latest release carries, in place of the app on this Mac, "+
		"as Settings → Updates does. It checks that Swarble signed it first. If the app is open, it closes and opens again as the new one.")
	if err := noArgs(fs, args); err != nil {
		return err
	}
	if runtime.GOOS != "darwin" {
		return errors.New("Swarble for Mac runs on a Mac only")
	}
	app := update.FindApp(update.AppFile())
	if app == nil {
		return errors.New("Swarble for Mac hasn't opened on this Mac as this user: open it first")
	}
	if !app.Release {
		return errors.New("this Swarble for Mac was built in Xcode, so it has no updates: build it again for a newer one")
	}
	ctx := context.Background()
	newest := update.MacApp
	if m, err := update.LatestManifest(ctx); err == nil {
		newest = update.NewestApp(m.MacApp)
	}
	if !app.OutdatedFor(newest) {
		fmt.Printf("Swarble for Mac %s is the newest.\n", app.Version)
		return nil
	}
	if err := app.CanReplace(); err != nil {
		return err
	}
	fmt.Printf("Downloading Swarble for Mac %s…\n", newest)
	next, err := update.PrepareApp(ctx, newest, app)
	if err != nil {
		return err
	}
	// The app that ran this may be gone before this is: what this writes
	// then goes nowhere, and mustn't stop it halfway.
	signal.Ignore(syscall.SIGPIPE)
	fmt.Printf("Putting Swarble for Mac %s in place of %s.\n", next.Version, app.Version)
	return next.Finish()
}
