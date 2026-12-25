package server

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/store"
)

// idParam reads the :id in the request's path as a number: of a run, a
// person or an invite. If it isn't a number, it answers the request and
// returns false.
func idParam(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		writeError(c, http.StatusNotFound, "not found")
		return 0, false
	}
	return id, true
}

// maxBody is the largest request body the API reads.
const maxBody = 1 << 20

// readJSON reads the request's JSON body into v. If it can't, it answers
// the request and returns false.
func readJSON(c *gin.Context, v any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBody)
	if err := c.ShouldBindJSON(v); err != nil {
		writeError(c, http.StatusBadRequest, "The request isn't valid JSON: %s", err)
		return false
	}
	return true
}

// readJSONKeys reads the request's JSON body into v, as readJSON does, and
// says which of its fields the body has: a field it leaves out, a client
// older than the field may not know of. If it can't, it answers the
// request and returns false.
func readJSONKeys(c *gin.Context, v any) (map[string]bool, bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBody)
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		writeError(c, http.StatusBadRequest, "The request is too large.")
		return nil, false
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		writeError(c, http.StatusBadRequest, "The request isn't valid JSON: %s", err)
		return nil, false
	}
	if err := json.Unmarshal(body, v); err != nil {
		writeError(c, http.StatusBadRequest, "The request isn't valid JSON: %s", err)
		return nil, false
	}
	keys := map[string]bool{}
	for k := range fields {
		keys[k] = true
	}
	return keys, true
}

// writeError answers with {"error": message}, and stops the request there:
// no handler after this one runs. The message is format, with args as
// fmt.Sprintf does, in the company's language (see i18n): format must be
// written out, as the catalogs have it.
func writeError(c *gin.Context, status int, format string, args ...any) {
	c.AbortWithStatusJSON(status, gin.H{"error": i18n.Sprintf(i18n.Language(c.Request.Context()), format, args...)})
}

// writeErr answers with err's text, as writeError does: in the company's
// language if err is a message of i18n's (see i18n.Errorf), and as it is
// if it isn't, such as what another service said.
func writeErr(c *gin.Context, status int, err error) {
	c.AbortWithStatusJSON(status, gin.H{"error": i18n.Text(i18n.Language(c.Request.Context()), err)})
}

// withLanguage keeps in the request's context how to know the company's
// language, for the messages written to it (see writeError).
func (s *server) withLanguage(c *gin.Context) {
	c.Request = c.Request.WithContext(s.store.WithLanguage(c.Request.Context()))
	c.Next()
}

// fail answers with err: not found, or an internal error, which it logs.
func fail(c *gin.Context, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(c, http.StatusNotFound, "not found")
		return
	}
	slog.Error("api", "method", c.Request.Method, "path", c.Request.URL.Path, "err", err)
	writeError(c, http.StatusInternalServerError, "Something went wrong: %s", i18n.Text(i18n.Language(c.Request.Context()), err))
}
