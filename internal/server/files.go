package server

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/models"
)

// The company's files are one folder that everyone in the office shares,
// people and agents (see store's files.go): anyone signed in browses it,
// uploads to it and deletes from it.

// listFiles answers GET /api/files?path=folder: the files and folders in a
// folder of the company's files, the folder itself if no path is given.
func (s *server) listFiles(c *gin.Context) {
	files, err := s.store.Files(c.Request.Context(), c.Query("path"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, files)
}

// recentFiles answers GET /api/files/recent: the company's files, in every
// folder, the newest first.
func (s *server) recentFiles(c *gin.Context) {
	files, err := s.store.RecentFiles(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, files)
}

// uploadFiles answers POST /api/files?path=folder: it saves the files of
// the multipart body (its "files" fields) in that folder of the company's
// files, making it if it is new, and answers with them.
func (s *server) uploadFiles(c *gin.Context) {
	ctx := c.Request.Context()
	readUploads(c, func(name string, r io.Reader) (models.File, error) {
		return s.store.SaveFile(ctx, c.Query("path"), name, r)
	})
}

// deleteFile answers DELETE /api/files?path=file: it deletes a file or a
// folder of the company's files.
func (s *server) deleteFile(c *gin.Context) {
	if err := s.store.DeleteFile(c.Request.Context(), c.Query("path")); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// getFile answers GET /api/files/raw?path=file: one of the company's files,
// to show or, with download=1, to save (see serveFile).
func (s *server) getFile(c *gin.Context) {
	f, info, err := s.store.OpenFile(c.Request.Context(), c.Query("path"))
	if err != nil {
		fail(c, err)
		return
	}
	defer f.Close()
	serveFile(c, f, info)
}

// imageTypes are the pictures that the web UI shows as they are. An SVG is
// a document, and may hold scripts: the sandbox of serveFile keeps them from
// running, opened on its own as much as in a page.
var imageTypes = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".webp": "image/webp",
	".svg":  "image/svg+xml",
}

// serveFile answers with file f. download=1 has the browser save it.
//
// An agent can write anything, and anyone can upload anything, a web page
// with scripts too: Swarble's pages must never run it with the cookie of
// whoever opens it. A file goes out as a picture, as plain text, or as a
// download, sandboxed.
func serveFile(c *gin.Context, f *os.File, info fs.FileInfo) {
	ext := strings.ToLower(path.Ext(info.Name()))
	ctype, ok := imageTypes[ext]
	if !ok {
		head := make([]byte, 8192)
		n, _ := io.ReadFull(f, head)
		ctype = "application/octet-stream"
		if isText(head[:n], n < len(head)) {
			ctype = "text/plain; charset=utf-8"
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			fail(c, err)
			return
		}
	}

	h := c.Writer.Header()
	h.Set("Content-Type", ctype)
	csp := "sandbox; default-src 'none'; img-src 'self'"
	if ctype == "image/svg+xml" {
		// An SVG's styles are in it: they may apply, its scripts never.
		csp += "; style-src 'unsafe-inline'"
	}
	h.Set("Content-Security-Policy", csp)
	h.Set("Cache-Control", "private, no-cache")
	if c.Query("download") == "1" || ctype == "application/octet-stream" {
		h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": info.Name()}))
	}
	http.ServeContent(c.Writer, c.Request, "", info.ModTime(), f)
}

// isText reports whether head, the start of a file, is text: UTF-8, with no
// zero byte. If head isn't the whole file, a character that its end cut in
// two doesn't count against it.
func isText(head []byte, whole bool) bool {
	for i := 0; !whole && i < utf8.UTFMax-1 && len(head) > 0 && !utf8.Valid(head); i++ {
		head = head[:len(head)-1]
	}
	return utf8.Valid(head) && bytes.IndexByte(head, 0) < 0
}

// readUploads saves each file of the request's multipart body, in its
// "files" fields, with save, as it arrives: nothing waits in memory or in a
// temporary file. It answers with what save returned for each, or with the
// first error.
func readUploads[T any](c *gin.Context, save func(name string, r io.Reader) (T, error)) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, models.MaxUpload)
	mr, err := c.Request.MultipartReader()
	if err != nil {
		writeError(c, http.StatusBadRequest, "Send the files as multipart/form-data, in fields named files.")
		return
	}
	saved := []T{}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			uploadFailed(c, err)
			return
		}
		if part.FormName() != "files" || part.FileName() == "" {
			part.Close()
			continue
		}
		v, err := save(part.FileName(), part)
		part.Close()
		if err != nil {
			uploadFailed(c, err)
			return
		}
		saved = append(saved, v)
	}
	if len(saved) == 0 {
		writeError(c, http.StatusBadRequest, "Pick a file to upload.")
		return
	}
	c.JSON(http.StatusCreated, saved)
}

// uploadFailed answers an upload that failed with err: too large, or
// another error.
func uploadFailed(c *gin.Context, err error) {
	if tooBig := (*http.MaxBytesError)(nil); errors.As(err, &tooBig) {
		writeError(c, http.StatusRequestEntityTooLarge, "The files are too large: at most 100 MB at a time.")
		return
	}
	fail(c, err)
}
