package server

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/models"
)

// getRules answers GET /api/rules: the company's rules, which everyone sees.
func (s *server) getRules(c *gin.Context) {
	r, err := s.store.Rules(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, r)
}

// saveRules answers PUT /api/rules: it saves the company's rules
// ({content}), which an admin wrote; empty, there are none.
func (s *server) saveRules(c *gin.Context) {
	var in struct {
		Content string `json:"content"`
	}
	if !readJSON(c, &in) {
		return
	}
	if len(in.Content) > models.MaxRules {
		writeError(c, http.StatusBadRequest, "The rules are too long: at most 16 KB, since every agent is told all of them.")
		return
	}
	r, err := s.store.SaveRules(c.Request.Context(), in.Content, currentUser(c).Name)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, r)
}
