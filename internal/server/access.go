package server

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/models"
)

// updateAccess answers PUT /api/access: it saves what agents may do on this
// computer (models.Access), and answers with it as kept. GET /api/info shows
// it to everyone.
func (s *server) updateAccess(c *gin.Context) {
	var in models.Access
	if !readJSON(c, &in) {
		return
	}
	a, err := s.store.SetAccess(c.Request.Context(), in)
	if err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	c.JSON(http.StatusOK, a)
}
