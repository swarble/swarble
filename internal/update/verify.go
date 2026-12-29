package update

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/swarble/swarble/internal/i18n"
)

// Team is Swarble's Apple Developer team, whose Developer ID signs the Mac
// app and each release's swarble for macOS.
const Team = "6G7GLH94WF"

// developerID is what a signature made with a Developer ID Application
// certificate has, and one made for development doesn't.
const developerID = `certificate leaf[field.1.2.840.113635.100.6.1.13] exists`

// programRequirement is what the signature of a release's swarble for
// macOS meets: Swarble's Developer ID's (the apple repository's
// scripts/sign-swarble.sh signs it before the release is published).
const programRequirement = `anchor apple generic and identifier "swarble" and ` + developerID + ` and certificate leaf[subject.OU] = "` + Team + `"`

// lastUnchecked is the last release made before releases had SHA256SUMS
// and swarble for macOS signed: there is nothing to check its programs, nor
// those of the releases before, against.
const lastUnchecked = "v0.1.0-rc.6"

// verifyProgram checks the swarble downloaded at path from release tag,
// before it runs: its SHA-256 is the one the release's SHA256SUMS lists,
// and on a Mac it is signed by Swarble (VerifySignature).
func verifyProgram(ctx context.Context, tag, path string) error {
	if !Newer(tag, lastUnchecked) {
		return nil
	}
	name := "swarble-" + Platform()
	sums, err := releaseSums(ctx, tag)
	if errors.Is(err, errNotThere) {
		return i18n.Errorf("release %s has no SHA256SUMS to check its %s against", tag, name)
	}
	if err != nil {
		return err
	}
	want, ok := sums[name]
	if !ok {
		return i18n.Errorf("release %s's SHA256SUMS doesn't list %s", tag, name)
	}
	got, err := fileSHA256(path)
	if err != nil {
		return err
	}
	if got != want {
		return i18n.Errorf("the %s downloaded from release %s isn't the one its SHA256SUMS lists", name, tag)
	}
	return VerifySignature(ctx, tag, path)
}

// VerifySignature checks, on a Mac, that the program at path is signed by
// Swarble's Developer ID; elsewhere there is nothing to check. Tests give
// their own.
var VerifySignature = func(ctx context.Context, tag, path string) error {
	if runtime.GOOS != "darwin" {
		return nil
	}
	out, err := exec.CommandContext(ctx, "codesign", "--verify", "--strict", "-R="+programRequirement, path).CombinedOutput()
	if err != nil {
		return i18n.Errorf("the swarble downloaded from release %s isn't signed by Swarble: %s", tag, strings.TrimSpace(string(out)))
	}
	return nil
}

// releaseSums reads release tag's SHA256SUMS: the SHA-256 of each of its
// files, by name. errNotThere if it has none.
func releaseSums(ctx context.Context, tag string) (map[string]string, error) {
	src := Releases + "/download/" + tag + "/SHA256SUMS"
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Swarble")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, i18n.Errorf("couldn't download %s: %v", src, err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return nil, errNotThere
	case res.StatusCode != http.StatusOK:
		return nil, i18n.Errorf("couldn't download %s: %s", src, res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if err != nil {
		return nil, i18n.Errorf("couldn't download %s: %v", src, err)
	}
	sums := map[string]string{}
	lines := bufio.NewScanner(bytes.NewReader(data))
	for lines.Scan() {
		// sha256sum's lines: the sum, two spaces (or a space and *), the name.
		f := strings.Fields(lines.Text())
		if len(f) == 2 && len(f[0]) == 64 {
			sums[strings.TrimPrefix(f[1], "*")] = strings.ToLower(f[0])
		}
	}
	return sums, nil
}

// fileSHA256 returns the SHA-256 of the file at path, in hex.
func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
