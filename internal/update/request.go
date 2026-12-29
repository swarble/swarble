package update

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/swarble/swarble/internal/i18n"
)

// On a server, install.sh puts swarble in /usr/local/bin, which the user
// Swarble runs as may not write in. To install a release from the web UI
// there, Swarble asks the swarble-update service, which install.sh makes:
// systemd starts it, as root, when a file named request appears in the
// folder that Swarble and the service share. It runs swarble update
// -request on that folder: it installs the latest release, unless this is
// it, and writes what came of it in the file result, which Swarble reads.
// Swarble then restarts with the new program, as it does where it replaces
// its own.
//
// What Swarble writes in request says nothing to the service: it installs
// the latest release, whatever asked for it, and never an older one.

const (
	requestFile = "request"
	resultFile  = "result"
	// takeWithin is how soon the service takes a request, by deleting it,
	// once systemd sees it.
	takeWithin = 15 * time.Second
	askEvery   = 500 * time.Millisecond
)

// Result is what came of a request: the version installed, or why none was.
type Result struct {
	Version string    `json:"version,omitempty"`
	Error   string    `json:"error,omitempty"`
	At      time.Time `json:"at"`
}

// Request asks the swarble-update service to install the latest release,
// through folder dir, and waits until it has, or ctx ends. It returns the
// version installed.
func Request(ctx context.Context, dir string) (string, error) {
	req, res := filepath.Join(dir, requestFile), filepath.Join(dir, resultFile)
	if err := os.Remove(res); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := os.WriteFile(req, []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o600); err != nil {
		return "", i18n.Errorf("couldn't ask the swarble-update service: %v", err)
	}
	asked := time.Now()
	tick := time.NewTicker(askEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			os.Remove(req)
			return "", i18n.Errorf("the swarble-update service hasn't finished: its log says why, journalctl -u swarble-update")
		case <-tick.C:
		}
		if data, err := os.ReadFile(res); err == nil {
			var r Result
			if err := json.Unmarshal(data, &r); err != nil {
				return "", i18n.Errorf("the swarble-update service said what can't be read: %v", err)
			}
			if r.Error != "" {
				return "", errors.New(r.Error) // the service's, in English
			}
			return r.Version, nil
		}
		if time.Since(asked) > takeWithin {
			if _, err := os.Stat(req); err == nil {
				os.Remove(req)
				return "", i18n.Errorf("the swarble-update service didn't take the request: on the server, run sudo systemctl enable --now swarble-update.path, or install.sh again")
			}
		}
	}
}

// Take deletes the request in dir, as the service does first: one request,
// one update.
func Take(dir string) error {
	err := os.Remove(filepath.Join(dir, requestFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// WriteResult writes r in dir, for Swarble to read. The folder is Swarble's
// and the service runs as root, so it writes a new file and renames it over
// the old one, which never follows a link Swarble might have put there.
func WriteResult(dir string, r Result) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".result-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // if it wasn't renamed
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, resultFile))
}
