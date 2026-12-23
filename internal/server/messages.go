package server

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/models"
)

// messagesPage is how many messages GET /api/messages gives at a time.
const messagesPage = 20

// listMessages answers GET /api/messages?before=ms: what people said to each
// other on Home, the newest first, 20 at a time; before (the created_at of
// the last one shown) gives the next 20.
func (s *server) listMessages(c *gin.Context) {
	before, _ := strconv.ParseInt(c.Query("before"), 10, 64)
	list, err := s.store.Messages(c.Request.Context(), before, messagesPage)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

// createMessage answers POST /api/messages: what the person signed in says
// to the other people ({text, files}), which no agent answers. The people it
// names with @ are kept with it.
func (s *server) createMessage(c *gin.Context) {
	var in struct {
		Text  string   `json:"text"`
		Files []string `json:"files"`
	}
	if !readJSON(c, &in) {
		return
	}
	ctx := c.Request.Context()
	in.Text = strings.TrimSpace(in.Text)
	switch {
	case in.Text == "":
		writeError(c, http.StatusBadRequest, "Write the message first.")
		return
	case len(in.Text) > models.MaxMessage:
		writeError(c, http.StatusBadRequest, "The message is too long: at most 20 KB.")
		return
	case len(in.Files) > models.MaxMessageFiles:
		writeError(c, http.StatusBadRequest, "A message takes at most 20 files.")
		return
	}
	files := []string{}
	for _, f := range in.Files {
		clean, ok := s.store.CleanFilePath(f)
		if !ok || !s.store.IsFile(ctx, clean) {
			writeError(c, http.StatusBadRequest, "There is no file "+f+" in the company's files.")
			return
		}
		if !slices.Contains(files, clean) {
			files = append(files, clean)
		}
	}
	people, err := s.store.Users(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	m, err := s.store.CreateMessage(ctx, models.Message{UserID: currentUser(c).ID, Text: in.Text, Files: files, Mentions: models.Mentions(in.Text, people)})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, m)
}

// deleteMessage answers DELETE /api/messages/:id: a message goes, as the
// person who said it, or an admin, asks. Its files stay.
func (s *server) deleteMessage(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	m, err := s.store.Message(ctx, id)
	if err != nil {
		fail(c, err)
		return
	}
	if m.UserID != currentUser(c).ID && !can(c, models.RoleAdmin) {
		writeError(c, http.StatusForbidden, "Only whoever said it, or an admin, can delete a message.")
		return
	}
	if err := s.store.DeleteMessage(ctx, id); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
