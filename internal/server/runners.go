package server

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/models"
)

// updateRunner answers PUT /api/runners/:id: it turns the runner on or off
// ({enabled}) on this computer. Agents on a runner that is off don't run,
// and say so. GET /api/info shows which are on. A runner that isn't
// installed can't be turned on: install it first.
func (s *server) updateRunner(c *gin.Context) {
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if !readJSON(c, &in) {
		return
	}
	id := c.Param("id")
	info, ok := models.RunnerByID(id)
	if !ok {
		writeError(c, http.StatusNotFound, "There is no runner "+id+".")
		return
	}
	if in.Enabled && s.queue.Status(c.Request.Context(), id, false).Path == "" {
		writeError(c, http.StatusConflict, info.Name+" isn't installed on this computer: install it, then turn it on.")
		return
	}
	if err := s.store.SetRunnerOn(c.Request.Context(), id, in.Enabled); err != nil {
		fail(c, err)
		return
	}
	s.queue.Wake() // runs waiting for it may start
	c.JSON(http.StatusOK, gin.H{"id": id, "enabled": in.Enabled})
}
