package server

import (
	"io/fs"
	"net/http"

	"github.com/gin-gonic/gin"
)

// uiHandler serves the files of the web UI in ui, or says how to build the
// UI if this binary was built without it.
func uiHandler(ui fs.FS) gin.HandlerFunc {
	if _, err := fs.Stat(ui, "index.html"); err != nil {
		return func(c *gin.Context) {
			c.String(http.StatusNotFound, "This Swarble was built without its web UI. Run `make` in the swarble folder "+
				"(or press F5 in VS Code), then start it again.")
		}
	}
	files := http.FileServerFS(ui)
	return func(c *gin.Context) {
		// Its frames show only Swarble's own pages (artifacts'): one can't
		// take itself, and what it shows, to another site. No plugins, no
		// other base for its links, and no site may frame it.
		c.Header("Content-Security-Policy", "frame-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
		files.ServeHTTP(c.Writer, c.Request)
	}
}
