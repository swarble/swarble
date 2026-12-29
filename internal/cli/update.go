package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/swarble/swarble/internal/update"
)

// updateCmd puts the latest release of swarble in this one's place, unless
// this is it, and restarts the background service with it.
func updateCmd(b Build, args []string) error {
	fs := flags("update", "Usage: swarble update [-force]\n\nDownloads the latest release of Swarble for this computer, as install.sh does, unless this is it, "+
		"and puts it in this swarble's place. If the background service runs, it restarts with it: the runs going stop, as on swarble restart. "+
		"On a server, run it with sudo. In Docker, build the image again instead.")
	force := fs.Bool("force", false, "install the latest release even if this is it, or a development build")
	request := fs.String("request", "", "for the swarble-update service, which install.sh makes on a server: install the latest release because Swarble asked, in `folder`, and say what came of it there")
	if err := noArgs(fs, args); err != nil {
		return err
	}
	if *request != "" {
		return updateOnRequest(b, *request)
	}
	if os.Getenv("SWARBLE_DOCKER") != "" {
		if image := os.Getenv("SWARBLE_IMAGE"); image != "" {
			return fmt.Errorf("Swarble runs in Docker here, from the image %s, and a newer image updates it: in the folder of its compose.yaml, "+
				"docker compose pull && docker compose up -d pulls the latest and starts it. The data stays, in its volume", image)
		}
		return errors.New("Swarble runs in Docker here, and a new image updates it: in the folder of its compose.yaml, " +
			"docker compose build --pull && docker compose up -d builds it with the latest release. The data stays, in its volume")
	}
	if !*force && !update.IsRelease(b.Version) {
		return fmt.Errorf("this swarble is a development build (%s): build it again from the code, or swarble update -force puts the latest release in its place", b.Version)
	}
	bin, err := update.Program()
	if err != nil {
		return err
	}
	version, err := updateBinary(b.Version, bin, *force)
	if err != nil || version == "" {
		return err
	}
	return restartUpdated(version, bin)
}

// updateOnRequest is the swarble-update service: it installs the latest
// release, as root, because Swarble asked for it in folder dir (see
// update.Request), and writes what came of it there. It doesn't restart
// Swarble: Swarble does, once it reads that the new program is in place.
func updateOnRequest(b Build, dir string) error {
	if os.Geteuid() != 0 {
		return errors.New("-request is for the swarble-update service, which runs as root")
	}
	if err := update.Take(dir); err != nil {
		return err
	}
	res := update.Result{}
	version, err := func() (string, error) {
		if !update.IsRelease(b.Version) {
			return "", fmt.Errorf("this swarble is a development build (%s): build it again from the code", b.Version)
		}
		bin, err := update.Program()
		if err != nil {
			return "", err
		}
		version, err := updateBinary(b.Version, bin, false)
		if err == nil && version == "" {
			err = fmt.Errorf("Swarble %s is the latest release", b.Version)
		}
		return version, err
	}()
	if err != nil {
		res.Error = err.Error()
	}
	res.Version, res.At = version, time.Now()
	if werr := update.WriteResult(dir, res); werr != nil {
		return errors.Join(err, werr)
	}
	return err
}

// updateBinary puts the latest release for this computer in bin's place,
// unless current is it, or newer, and not force. It says what it does, and
// returns the version it installed: "" if none.
func updateBinary(current, bin string, force bool) (string, error) {
	ctx := context.Background()
	plat := update.Platform()
	tag, err := update.Latest(ctx, plat)
	if err != nil {
		return "", err
	}
	switch {
	case !force && tag == current:
		fmt.Printf("swarble %s is the latest.\n", current)
		return "", nil
	case !force && update.Newer(current, tag):
		fmt.Printf("swarble %s is newer than the latest release, %s: swarble update -force puts that one in its place.\n", current, tag)
		return "", nil
	}
	fmt.Printf("Downloading swarble %s for %s…\n", tag, plat)
	version, err := update.Install(ctx, tag, bin)
	if err != nil {
		return "", err
	}
	fmt.Printf("Replaced %s: swarble %s → %s.\n", bin, current, version)
	return version, nil
}

// restartUpdated restarts the background service with swarble version,
// now at bin, if the service runs it.
func restartUpdated(version, bin string) error {
	svc, err := newService()
	if err != nil || !svc.installed() {
		if c, err := loadConfig(); err == nil {
			if _, up := ping(c, 2*time.Second); up {
				fmt.Printf("The Swarble at %s goes on with the one before until it restarts.\n", c.url())
			}
		}
		return nil
	}
	c, run, _ := serviceConfig()
	switch {
	case run.bin != "" && !sameFile(run.bin, bin):
		fmt.Printf("The background service runs %s, not this swarble, and goes on with it.\n", run.bin)
		return nil
	case svc.pid() == 0:
		fmt.Println("The background service is stopped: swarble start starts it, with this version.")
		return nil
	}
	fmt.Println("Restarting the background service with it…")
	if err := svc.restart(); err != nil {
		return err
	}
	if _, err := waitUp(c, 20*time.Second); err != nil {
		return err
	}
	fmt.Printf("Swarble %s is running at %s.\n", version, c.url())
	return nil
}
