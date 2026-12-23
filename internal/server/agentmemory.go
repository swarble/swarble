package server

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/models"
)

// An agent's own memory: its MEMORY.md, which it is told before every run,
// and its topic files, which it reads when a task needs them.

// getAgentMemory answers GET /api/agents/:id/memory: what the agent
// remembers ({agent_id, content, size, updated_at, told, topics}).
func (s *server) getAgentMemory(c *gin.Context) {
	m, err := s.store.AgentMemory(c.Request.Context(), c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, m)
}

// saveAgentMemory answers PUT /api/agents/:id/memory: it saves what the
// agent remembers ({content}), as someone corrected it; empty, it forgets
// all of it.
func (s *server) saveAgentMemory(c *gin.Context) {
	var in struct {
		Content string `json:"content"`
	}
	if !readJSON(c, &in) {
		return
	}
	if len(in.Content) > models.MaxAgentMemorySaved {
		writeError(c, http.StatusBadRequest, "The memory is too long: at most 32 KB. Keep MEMORY.md a short index, and put the details in topic files.")
		return
	}
	m, err := s.store.SaveAgentMemory(c.Request.Context(), c.Param("id"), in.Content)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, m)
}

// getAgentTopic answers GET /api/agents/:id/memory/topics/:name: a topic
// file of the agent's memory, with its text.
func (s *server) getAgentTopic(c *gin.Context) {
	t, err := s.store.AgentTopic(c.Request.Context(), c.Param("id"), c.Param("name"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, t)
}

// saveAgentTopic answers PUT /api/agents/:id/memory/topics/:name: it saves
// the text in the body ({content}) as the topic file, making it if it is
// new; empty, it deletes it.
func (s *server) saveAgentTopic(c *gin.Context) {
	name := c.Param("name")
	if !models.ValidNoteName(name) {
		writeError(c, http.StatusBadRequest, "A topic's name is lowercase letters, digits and hyphens, then .md, like customers.md.")
		return
	}
	var in struct {
		Content string `json:"content"`
	}
	if !readJSON(c, &in) {
		return
	}
	if len(in.Content) > models.MaxNote {
		writeError(c, http.StatusBadRequest, "The topic is too long: at most 64 KB.")
		return
	}
	t, err := s.store.SaveAgentTopic(c.Request.Context(), c.Param("id"), name, in.Content)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, t)
}

// deleteAgentTopic answers DELETE /api/agents/:id/memory/topics/:name.
func (s *server) deleteAgentTopic(c *gin.Context) {
	if _, err := s.store.AgentTopic(c.Request.Context(), c.Param("id"), c.Param("name")); err != nil {
		fail(c, err)
		return
	}
	if _, err := s.store.SaveAgentTopic(c.Request.Context(), c.Param("id"), c.Param("name"), ""); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
