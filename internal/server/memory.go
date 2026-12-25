package server

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/runner"
	"github.com/swarble/swarble/internal/store"
)

// listMemory answers GET /api/memory: the files of the company memory, notes
// first, without their text.
func (s *server) listMemory(c *gin.Context) {
	files, err := s.store.Memory(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, files)
}

// getNote answers GET /api/memory/:name: a note, with its text.
func (s *server) getNote(c *gin.Context) {
	n, err := s.store.MemoryNote(c.Request.Context(), c.Param("name"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, n)
}

// saveNote answers PUT /api/memory/:name: it changes the note as the body
// says, making it if it is new: its text (content), its description, and
// its "always" (true, false, or null for "as it fits"); a field the body
// leaves out stays as it is. For an uploaded file, only its description
// changes.
func (s *server) saveNote(c *gin.Context) {
	ctx := c.Request.Context()
	name := c.Param("name")
	var in map[string]json.RawMessage
	if !readJSON(c, &in) {
		return
	}
	var change store.NoteChange
	if raw, ok := in["content"]; ok {
		var v string
		if json.Unmarshal(raw, &v) != nil {
			writeError(c, http.StatusBadRequest, "The note's text isn't what Swarble takes.")
			return
		}
		change.Content = &v
	}
	if raw, ok := in["description"]; ok {
		var v string
		if json.Unmarshal(raw, &v) != nil {
			writeError(c, http.StatusBadRequest, "The note's description isn't what Swarble takes.")
			return
		}
		if v = strings.Join(strings.Fields(v), " "); len(v) > models.MaxDescription {
			writeError(c, http.StatusBadRequest, "The description is too long: say what it is in a line.")
			return
		}
		change.Description = &v
	}
	if raw, ok := in["always"]; ok {
		var v *bool // null: as it fits
		if json.Unmarshal(raw, &v) != nil {
			writeError(c, http.StatusBadRequest, "The note's \"always\" isn't what Swarble takes.")
			return
		}
		change.SetAlways, change.Always = true, v
	}
	if !models.ValidNoteName(name) {
		// An uploaded file: what it is, and nothing else.
		if !models.ValidFileName(name) || change.Description == nil || change.Content != nil || change.SetAlways {
			writeError(c, http.StatusBadRequest, "A note's name is lowercase letters, digits and hyphens, then .md, like about-us.md.")
			return
		}
		f, err := s.store.DescribeMemoryFile(ctx, name, *change.Description, "")
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(http.StatusOK, f)
		return
	}
	if change.Content != nil && len(*change.Content) > models.MaxNote {
		writeError(c, http.StatusBadRequest, "The note is too long: at most 64 KB.")
		return
	}
	if change.Content == nil {
		if _, err := s.store.MemoryNote(ctx, name); err != nil {
			fail(c, err) // a new note needs its text
			return
		}
	}
	n, err := s.store.UpdateNote(ctx, name, change, currentUser(c).Name)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, n)
}

// noteVersions answers GET /api/memory/:name/versions: the versions kept of
// the note, newest first, without their text.
func (s *server) noteVersions(c *gin.Context) {
	versions, err := s.store.NoteVersions(c.Request.Context(), c.Param("name"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, versions)
}

// noteVersion answers GET /api/memory/:name/versions/:id: a version of the
// note, with its whole file.
func (s *server) noteVersion(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	v, err := s.store.NoteVersion(c.Request.Context(), c.Param("name"), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, v)
}

// restoreNote answers POST /api/memory/:name/versions/:id/restore: it saves
// the version as the note, as it was then, and answers with the note.
func (s *server) restoreNote(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	n, err := s.store.RestoreNote(c.Request.Context(), c.Param("name"), id, currentUser(c).Name)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, n)
}

// memoryBudget answers GET /api/memory-budget: what of the company memory
// an agent is told before every run, for a model with a context window of
// ?window= tokens (200,000, as Anthropic's, if it doesn't say).
func (s *server) memoryBudget(c *gin.Context) {
	window := 200_000
	if w := c.Query("window"); w != "" {
		n, err := strconv.Atoi(w)
		if err != nil || n < models.MinContextWindow || n > models.MaxContextWindow {
			writeError(c, http.StatusBadRequest, "The window is a number of tokens.")
			return
		}
		window = n
	}
	plan, err := runner.PlanMemory(c.Request.Context(), s.store, window)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, plan)
}

// uploadMemory answers POST /api/memory: it adds the files of the multipart
// body (its "files" fields) to the company memory, and answers with them.
func (s *server) uploadMemory(c *gin.Context) {
	readUploads(c, func(name string, r io.Reader) (models.MemoryFile, error) {
		return s.store.SaveMemoryFile(c.Request.Context(), name, r)
	})
}

// getMemoryFile answers GET /api/memory/:name/raw: a file of the company
// memory, to show or, with download=1, to save (see serveFile).
func (s *server) getMemoryFile(c *gin.Context) {
	f, info, err := s.store.OpenMemoryFile(c.Request.Context(), c.Param("name"))
	if err != nil {
		fail(c, err)
		return
	}
	defer f.Close()
	serveFile(c, f, info)
}

// deleteMemoryFile answers DELETE /api/memory/:name: a note, or another file.
func (s *server) deleteMemoryFile(c *gin.Context) {
	if err := s.store.DeleteMemoryFile(c.Request.Context(), c.Param("name")); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
