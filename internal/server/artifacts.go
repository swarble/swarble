package server

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

// Artifacts are the pages agents publish (see models.Artifact): everyone
// signed in lists them, opens one with its versions, gets its data (fetched
// again if it is old), goes back to an earlier version, and deletes one.
//
// A page is an agent's work, scripts and all, and runs in a frame of the
// web UI. It must never run with the cookie of whoever opens it, so its
// files come from addresses of their own, outside /api: an address that
// Swarble signed and that names the version, which the UI gets with the
// artifact and which lasts a while (pageURL). The files go out sandboxed:
// the page has an origin of its own, runs only its own scripts, and
// reaches nothing but its own files. Its data comes from the web UI, which
// gets it with the person's sign-in and hands it to the page as a message.

// listArtifacts answers GET /api/artifacts: every artifact, the one
// published last first.
func (s *server) listArtifacts(c *gin.Context) {
	list, err := s.store.Artifacts(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

// getArtifact answers GET /api/artifacts/:id: the artifact, with its
// versions and the address of its page.
func (s *server) getArtifact(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	s.writeArtifact(c, id)
}

// writeArtifact answers with artifact id, its versions and the address of
// its page.
func (s *server) writeArtifact(c *gin.Context, id int64) {
	ctx := c.Request.Context()
	a, err := s.store.Artifact(ctx, id)
	if err != nil {
		fail(c, err)
		return
	}
	if a.Versions, err = s.store.ArtifactVersions(ctx, id); err != nil {
		fail(c, err)
		return
	}
	a.URL = s.pageURL(a.ID, a.Version)
	c.JSON(http.StatusOK, a)
}

// artifactData answers GET /api/artifacts/:id/data with the data of the
// artifact's page, fetched again first if it is older than the artifact's
// refresh time; POST fetches it again anyway, unless it was a moment ago.
func (s *server) artifactData(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	a, err := s.store.Artifact(ctx, id)
	if err != nil {
		fail(c, err)
		return
	}
	data, err := s.sources.Data(ctx, a, c.Request.Method == http.MethodPost)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, data)
}

// restoreArtifact answers POST /api/artifacts/:id/restore, {"version": 2}:
// it makes that version the artifact's current one again, as a new
// version, and answers with the artifact.
func (s *server) restoreArtifact(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req struct {
		Version int `json:"version"`
	}
	if !readJSON(c, &req) {
		return
	}
	if _, err := s.store.RestoreArtifact(c.Request.Context(), id, req.Version, currentUser(c).ID); err != nil {
		fail(c, err)
		return
	}
	s.writeArtifact(c, id)
}

// deleteArtifact answers DELETE /api/artifacts/:id: it deletes the
// artifact, with every version.
func (s *server) deleteArtifact(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	if err := s.store.DeleteArtifact(c.Request.Context(), id); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// pageLifetime is how long the address of an artifact's page lasts: the
// web UI gets a new one each time it opens the artifact.
const pageLifetime = 12 * time.Hour

// pageURL returns the address of version of artifact id's page, which its
// files are under: /artifact/<id>-<version>-<until>-<signature>/.
func (s *server) pageURL(id int64, version int) string {
	until := time.Now().Add(pageLifetime).Unix()
	return fmt.Sprintf("/artifact/%d-%d-%d-%s/", id, version, until, s.pageSignature(id, version, until))
}

// pageSignature signs the address of a page, with a key that Swarble makes
// each time it starts.
func (s *server) pageSignature(id int64, version int, until int64) string {
	m := hmac.New(sha256.New, s.pageKey)
	fmt.Fprintf(m, "artifact %d %d %d", id, version, until)
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil)[:18])
}

// readPageToken reads the part of a page's address that names it: the
// artifact and the version, if Swarble signed it and it still lasts.
func (s *server) readPageToken(token string) (id int64, version int, ok bool) {
	f := strings.SplitN(token, "-", 4)
	if len(f) != 4 {
		return 0, 0, false
	}
	id, err1 := strconv.ParseInt(f[0], 10, 64)
	version, err2 := strconv.Atoi(f[1])
	until, err3 := strconv.ParseInt(f[2], 10, 64)
	if err1 != nil || err2 != nil || err3 != nil || time.Now().Unix() > until {
		return 0, 0, false
	}
	return id, version, hmac.Equal([]byte(f[3]), []byte(s.pageSignature(id, version, until)))
}

// pageTypes are the types of the files a page is made of, by extension.
// Others go out as data to download.
var pageTypes = map[string]string{
	".html":  "text/html; charset=utf-8",
	".htm":   "text/html; charset=utf-8",
	".js":    "text/javascript; charset=utf-8",
	".mjs":   "text/javascript; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".json":  "application/json",
	".map":   "application/json",
	".txt":   "text/plain; charset=utf-8",
	".csv":   "text/csv; charset=utf-8",
	".xml":   "application/xml",
	".svg":   "image/svg+xml",
	".png":   "image/png",
	".jpg":   "image/jpeg",
	".jpeg":  "image/jpeg",
	".gif":   "image/gif",
	".webp":  "image/webp",
	".avif":  "image/avif",
	".ico":   "image/x-icon",
	".woff":  "font/woff",
	".woff2": "font/woff2",
	".ttf":   "font/ttf",
	".otf":   "font/otf",
	".mp3":   "audio/mpeg",
	".mp4":   "video/mp4",
	".webm":  "video/webm",
}

// HelperScript is the script of Swarble's own that every page of an
// artifact loads first: it hands the page its data (swarble.onData), and
// opens links to other sites in a new tab. The web UI serves it, with
// Chart.js beside it, for pages to draw charts with.
const HelperScript = "/artifact-lib/swarble.js"

// artifactFile answers GET /artifact/:token/*path: a file of an artifact's
// page, sandboxed, to anyone who has its signed address. What it says when
// it can't is in the company's language.
func (s *server) artifactFile(c *gin.Context) {
	// Outside /api, which keeps the company's language in the context.
	c.Request = c.Request.WithContext(s.store.WithLanguage(c.Request.Context()))
	ctx := c.Request.Context()
	id, version, ok := s.readPageToken(c.Param("token"))
	if !ok {
		c.String(http.StatusNotFound, i18n.Sprintf(i18n.Language(ctx), "This page's address doesn't last anymore: open the artifact in Swarble again."))
		return
	}
	f, info, err := s.store.OpenArtifactFile(ctx, id, version, c.Param("path"))
	if errors.Is(err, store.ErrNotFound) {
		c.String(http.StatusNotFound, i18n.Sprintf(i18n.Language(ctx), "The page has no such file."))
		return
	}
	if err != nil {
		fail(c, err)
		return
	}
	defer f.Close()

	ext := strings.ToLower(path.Ext(info.Name()))
	ctype, ok := pageTypes[ext]
	if !ok {
		ctype = "application/octet-stream"
	}
	h := c.Writer.Header()
	h.Set("Content-Type", ctype)
	h.Set("X-Frame-Options", "SAMEORIGIN")  // in Swarble's own frame only
	h.Set("Referrer-Policy", "no-referrer") // a link out doesn't tell where it was
	h.Set("Cache-Control", "private, max-age=3600")
	// The page's origin is its own: its module scripts and fonts are of
	// another origin to it.
	h.Set("Access-Control-Allow-Origin", "*")
	if ctype != pageTypes[".html"] {
		h.Set("Content-Security-Policy", pageCSP(nil))
		http.ServeContent(c.Writer, c.Request, "", info.ModTime(), f)
		return
	}
	b, err := io.ReadAll(io.LimitReader(f, models.MaxArtifactBytes))
	if err != nil {
		fail(c, err)
		return
	}
	b = withHelper(b)
	h.Set("Content-Security-Policy", pageCSP(scriptHashes(b)))
	c.Data(http.StatusOK, ctype, b)
}

// pageCSP is the Content-Security-Policy of a page's files: a sandbox, with
// an origin of its own, where the page runs its scripts (those of its own
// files, and its <script> elements whose hashes are hashes), opens links in
// new tabs and saves downloads, and reaches nothing but its own files:
// nothing of Swarble's with the sign-in of whoever opens it, and nothing on
// other sites, where it could send what it shows.
func pageCSP(hashes []string) string {
	script := "'self'"
	for _, h := range hashes {
		script += " 'sha256-" + h + "'"
	}
	return "sandbox allow-scripts allow-popups allow-popups-to-escape-sandbox allow-downloads; " +
		"default-src 'none'; script-src " + script + "; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data: blob:; font-src 'self' data:; media-src 'self' data: blob:; " +
		"connect-src 'none'; frame-src 'none'; worker-src 'none'; form-action 'none'; base-uri 'self'; frame-ancestors 'self'"
}

// inlineScript finds a <script> element and what is in it, and scriptSrc
// one that loads a file.
var (
	inlineScript = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script\s*>`)
	scriptSrc    = regexp.MustCompile(`(?i)\ssrc\s*=`)
)

// scriptHashes returns the hashes of the scripts written in page, an HTML
// document: those may run, and no other inline script, such as one that
// data the page shows brought in, or an onclick= attribute.
func scriptHashes(page []byte) []string {
	var hashes []string
	for _, m := range inlineScript.FindAllSubmatch(page, -1) {
		if scriptSrc.Match(m[1]) || len(bytes.TrimSpace(m[2])) == 0 {
			continue
		}
		sum := sha256.Sum256(m[2])
		hashes = append(hashes, base64.StdEncoding.EncodeToString(sum[:]))
	}
	return hashes
}

// openingTags find where the helper script goes in an HTML document: after
// its <head>, or else its <html>, or else its doctype.
var openingTags = []*regexp.Regexp{
	regexp.MustCompile(`(?i)<head(\s[^>]*)?>`),
	regexp.MustCompile(`(?i)<html(\s[^>]*)?>`),
	regexp.MustCompile(`(?i)<!doctype[^>]*>`),
}

// withHelper returns page, an HTML document, loading Swarble's helper
// script before anything else.
func withHelper(page []byte) []byte {
	tag := []byte(`<script src="` + HelperScript + `"></script>`)
	for _, re := range openingTags {
		if loc := re.FindIndex(page); loc != nil {
			return slices.Concat(page[:loc[1]], tag, page[loc[1]:])
		}
	}
	return slices.Concat(tag, page)
}
