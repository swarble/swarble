package server

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

// The librarian (see models.Librarian): how it works, which admins set,
// and what it suggests, which people of the office accept or decline.

// getLibrarian answers GET /api/librarian.
func (s *server) getLibrarian(c *gin.Context) {
	l, err := s.store.Librarian(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, l)
}

// saveLibrarian answers PUT /api/librarian: it turns the librarian on or
// off, with the agent that does its work ({on, agent_id}). Turned on, it
// reviews the memory a week from now, and every week after.
func (s *server) saveLibrarian(c *gin.Context) {
	ctx := c.Request.Context()
	var in struct {
		On      bool   `json:"on"`
		AgentID string `json:"agent_id"`
	}
	if !readJSON(c, &in) {
		return
	}
	in.AgentID = strings.TrimSpace(in.AgentID)
	if in.AgentID != "" {
		if _, err := s.store.Agent(ctx, in.AgentID); errors.Is(err, store.ErrNotFound) {
			writeError(c, http.StatusBadRequest, "There is no agent "+in.AgentID+".")
			return
		} else if err != nil {
			fail(c, err)
			return
		}
	}
	if in.On && in.AgentID == "" {
		writeError(c, http.StatusBadRequest, "Pick the agent that does the librarian's work.")
		return
	}
	l, err := s.store.Librarian(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	u := currentUser(c)
	if in.On && (!l.On || l.NextAt == 0) {
		l.NextAt = time.Now().UnixMilli() + models.LibrarianEvery
	}
	l.On, l.AgentID, l.UpdatedBy, l.UserID = in.On, in.AgentID, u.Name, u.ID
	if l, err = s.store.SaveLibrarian(ctx, l); err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, l)
}

// reviewMemory answers POST /api/librarian/review: the librarian reviews
// the memory now, in a run it answers with.
func (s *server) reviewMemory(c *gin.Context) {
	run, err := s.queue.ReviewMemory(c.Request.Context(), currentUser(c).ID)
	if err != nil {
		writeError(c, http.StatusConflict, err.Error())
		return
	}
	c.JSON(http.StatusCreated, run)
}

// listSuggestions answers GET /api/suggestions: what the librarian
// suggests, newest first, the last 200; ?status=open for those nobody
// decided yet.
func (s *server) listSuggestions(c *gin.Context) {
	list, err := s.store.Suggestions(c.Request.Context(), c.Query("status"), 200)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

// acceptSuggestion answers POST /api/suggestions/:id/accept: it changes the
// memory as the suggestion says.
func (s *server) acceptSuggestion(c *gin.Context) { s.decideSuggestion(c, true) }

// declineSuggestion answers POST /api/suggestions/:id/decline.
func (s *server) declineSuggestion(c *gin.Context) { s.decideSuggestion(c, false) }

func (s *server) decideSuggestion(c *gin.Context, accept bool) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	u := currentUser(c)
	g, err := s.store.DecideSuggestion(c.Request.Context(), id, accept, u.ID, u.Name)
	if errors.Is(err, store.ErrDecided) {
		writeError(c, http.StatusConflict, "Someone decided on it already.")
		return
	}
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, g)
}
