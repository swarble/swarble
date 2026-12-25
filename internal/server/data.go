package server

import (
	"log/slog"
	"mime"
	"net/http"
	"slices"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/store"
)

// getData answers GET /api/data: where Swarble keeps everything, and the
// room each part of it takes: {folder, files: {folder, count, bytes},
// parts: [{name, bytes}]}. files are the company's files, which a reset
// deletes too, wherever their folder is.
func (s *server) getData(c *gin.Context) {
	ctx := c.Request.Context()
	parts, err := s.store.DataUsage(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	if !s.host.Artifacts {
		// Their folder stays, and is backed up, but isn't shown.
		parts = slices.DeleteFunc(parts, func(p store.DataPart) bool { return p.Name == "artifacts" })
	}
	count, bytes := s.store.FilesSize(ctx)
	c.JSON(http.StatusOK, gin.H{
		"folder": s.store.Folder(),
		"files":  gin.H{"folder": s.store.FilesFolder(), "count": count, "bytes": bytes},
		"parts":  parts,
	})
}

// getBackup answers GET /api/backup: the whole data folder, as a .tar.gz
// to download (see store.Backup). It holds the AI keys, the repositories'
// tokens and the integrations' secret settings, with secret.key, which
// decrypts them: keep it as safe as the server. The secrets are in it
// without their values.
func (s *server) getBackup(c *gin.Context) {
	name := "swarble-backup-" + time.Now().Format("2006-01-02-1504") + ".tar.gz"
	h := c.Writer.Header()
	h.Set("Content-Type", "application/gzip")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	h.Set("Cache-Control", "no-store")
	c.Status(http.StatusOK)
	if err := s.store.Backup(c.Request.Context(), c.Writer); err != nil {
		// Too late for an error page: the download ends short, and the log
		// says why.
		slog.Error("backup", "err", err)
	}
}
