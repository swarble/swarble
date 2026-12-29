package update

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/swarble/swarble/internal/i18n"
)

// Manifest is release.json, which each release of Swarble carries: which
// release it is, and the release whose Mac app it carries. The release
// workflow writes it, with the app of the release before; a release that
// brings a new app puts its own tag there once the app is notarized (the
// apple repository's make publish). The latest release's names the newest
// app, so that swarble and the app itself find it without a new swarble.
type Manifest struct {
	Version string `json:"version"`
	MacApp  string `json:"mac_app,omitempty"`
}

// LatestManifest returns the latest release's release.json. A release made
// before there were manifests has none: ErrNoRelease.
func LatestManifest(ctx context.Context) (Manifest, error) {
	var m Manifest
	src := Releases + "/latest/download/release.json"
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil {
		return m, err
	}
	req.Header.Set("User-Agent", "Swarble")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return m, i18n.Errorf("couldn't download %s: %v", src, err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return m, i18n.Errorf("%w at %s", ErrNoRelease, src)
	case res.StatusCode != http.StatusOK:
		return m, i18n.Errorf("couldn't download %s: %s", src, res.Status)
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&m); err != nil || !IsRelease(m.Version) || (m.MacApp != "" && !IsRelease(m.MacApp)) {
		return Manifest{}, i18n.Errorf("what %s gave isn't a release's manifest", src)
	}
	return m, nil
}

// NewestApp returns the newest Mac app this swarble knows of: the one the
// latest release carries, found, if it is newer than MacApp.
func NewestApp(found string) string {
	if found != "" && Newer(found, MacApp) {
		return found
	}
	return MacApp
}
