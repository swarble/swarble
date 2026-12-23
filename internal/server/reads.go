package server

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// markRead answers POST /api/reads: the person signed in read what agent
// agent_id said, up to now ({agent_id}), or what every agent said ({}), as
// on Home. What they haven't read shows in a speech bubble over the agent,
// in the office (see listAgents).
func (s *server) markRead(c *gin.Context) {
	var in struct {
		AgentID string `json:"agent_id"`
	}
	if !readJSON(c, &in) {
		return
	}
	if in.AgentID != "" {
		if _, err := s.store.Agent(c.Request.Context(), in.AgentID); err != nil {
			fail(c, err)
			return
		}
	}
	if err := s.store.MarkRead(c.Request.Context(), currentUser(c).ID, in.AgentID); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
