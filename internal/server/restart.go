package server

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// boot tells one run of Swarble from the next: GET /api/state says it, so
// that the web UI knows when Swarble has restarted.
var boot = time.Now().UnixMilli()

// restart answers POST /api/restart: it restarts Swarble, as after
// installing a runner, or changing its settings with swarble config. The
// runs going stop, as when Swarble stops; those queued start once it is
// back. It answers {boot} at once, and restarts after; GET /api/state then
// answers with another boot once Swarble is back.
func (s *server) restart(c *gin.Context) {
	if s.host.Restart == nil {
		writeError(c, http.StatusNotImplemented, "Swarble can't restart itself here: restart it where it runs.")
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"boot": boot})
	c.Writer.Flush()
	s.host.Restart()
}
