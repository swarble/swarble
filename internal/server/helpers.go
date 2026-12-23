package server

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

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
		writeError(c, http.StatusBadRequest, "The request isn't valid JSON: "+err.Error())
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
		writeError(c, http.StatusBadRequest, "The request isn't valid JSON: "+err.Error())
		return nil, false
	}
	if err := json.Unmarshal(body, v); err != nil {
		writeError(c, http.StatusBadRequest, "The request isn't valid JSON: "+err.Error())
		return nil, false
	}
	keys := map[string]bool{}
	for k := range fields {
		keys[k] = true
	}
	return keys, true
}

// writeError answers with {"error": msg}, and stops the request there: no
// handler after this one runs.
func writeError(c *gin.Context, status int, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"error": msg})
}

// fail answers with err: not found, or an internal error, which it logs.
func fail(c *gin.Context, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(c, http.StatusNotFound, "not found")
		return
	}
	slog.Error("api", "method", c.Request.Method, "path", c.Request.URL.Path, "err", err)
	writeError(c, http.StatusInternalServerError, "Something went wrong: "+err.Error())
}
