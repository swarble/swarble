package server

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/models"
)

// listQuestions answers GET /api/questions: the questions agents asked the
// people that wait for their answers, the oldest first (see
// models.Question). Each says whom it asks: one person, or everyone.
func (s *server) listQuestions(c *gin.Context) {
	qs, err := s.store.OpenQuestions(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, qs)
}

// answerQuestion answers POST /api/questions/:id/answer: the answer to each
// field of the question in the body ({fields: [{choices, other, text}],
// note}), or, to a question answered in words, the words ({note}). It goes
// to the agent that asked, as a reply in the post, and answers with that
// reply. Anyone can answer, as anyone can reply.
func (s *server) answerQuestion(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in struct {
		Fields []models.FieldAnswer `json:"fields"`
		Note   string               `json:"note"`
	}
	if !readJSON(c, &in) {
		return
	}
	ctx, me := c.Request.Context(), currentUser(c)
	q, err := s.store.Question(ctx, id)
	if err != nil {
		fail(c, err)
		return
	}
	if q.Status != models.QuestionOpen {
		writeError(c, http.StatusConflict, "Someone answered or cancelled this question already.")
		return
	}
	var answer string
	if len(q.Fields) == 0 {
		answer = strings.TrimSpace(in.Note)
		switch {
		case answer == "":
			writeError(c, http.StatusBadRequest, "Write the answer first.")
			return
		case len(answer) > models.MaxPrompt:
			writeError(c, http.StatusBadRequest, "The answer is too long: at most 100 KB.")
			return
		}
	} else if answer, err = q.AnswerText(in.Fields, in.Note, me.Name); err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	run, ok, err := s.store.AnswerQuestion(ctx, id, answer, me.ID, models.Run{AgentID: q.AgentID, UserID: me.ID, Prompt: answer})
	if err != nil {
		fail(c, err)
		return
	}
	if !ok {
		writeError(c, http.StatusConflict, "Someone answered or cancelled this question already.")
		return
	}
	s.queue.Wake()
	c.JSON(http.StatusCreated, run)
}

// cancelQuestion answers POST /api/questions/:id/cancel: the question closes
// without an answer, and nobody does what it was about. Once the agent waits
// for no other answer in the post, its part of the work ends: the post's
// own agent's, the whole post, as Stop all does; a colleague's, its part,
// which goes back to whoever gave it, saying the question was cancelled.
// It answers with the question.
func (s *server) cancelQuestion(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	q, ok, err := s.store.CancelQuestion(ctx, id, currentUser(c).ID)
	if err != nil {
		fail(c, err)
		return
	}
	if !ok {
		writeError(c, http.StatusConflict, "Someone answered or cancelled this question already.")
		return
	}
	if asks, err := s.store.HasOpenQuestions(ctx, q.RootID, q.AgentID); err != nil {
		fail(c, err)
		return
	} else if !asks {
		// The post is gone if its first run went with its agent.
		if root, err := s.store.Run(ctx, q.RootID); err == nil && root.AgentID == q.AgentID {
			if _, err := s.queue.StopPost(ctx, q.RootID); err != nil {
				fail(c, err)
				return
			}
		}
	}
	s.queue.Wake() // a colleague's part may be over
	c.JSON(http.StatusOK, q)
}
