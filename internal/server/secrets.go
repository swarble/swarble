package server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

// listSecrets answers GET /api/secrets: every secret, by name, without its
// value, for the editors who pick them for agents. Only an admin gets the
// hints of the values.
func (s *server) listSecrets(c *gin.Context) {
	secrets, err := s.store.Secrets(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	if !can(c, models.RoleAdmin) {
		for i := range secrets {
			secrets[i].Hint = ""
		}
	}
	c.JSON(http.StatusOK, secrets)
}

// saveSecret answers PUT /api/secrets/:name: it adds the secret, or changes
// it ({description, value}). Without a value, it keeps the one it has; a new
// secret needs one. The value is never sent back. The agents it is
// picked for get it.
func (s *server) saveSecret(c *gin.Context) {
	var in struct {
		Description string `json:"description"`
		Value       string `json:"value"`
	}
	if !readJSON(c, &in) {
		return
	}
	sec := models.Secret{Name: c.Param("name"), Description: strings.TrimSpace(in.Description)}
	if err := models.CheckSecretName(sec.Name); err != nil {
		writeErr(c, http.StatusBadRequest, err)
		return
	}
	value := strings.TrimSpace(in.Value)
	switch {
	case len(sec.Description) > models.MaxSecretDescription:
		writeError(c, http.StatusBadRequest, "What it is for is too long: at most 500 characters.")
		return
	case len(value) > models.MaxSecretValue:
		writeError(c, http.StatusBadRequest, "The value is too long: at most 16 KB.")
		return
	case strings.ContainsAny(value, "\x00"):
		writeError(c, http.StatusBadRequest, "The value can't hold a zero byte.")
		return
	}
	sec, err := s.store.SaveSecret(c.Request.Context(), sec, value, currentUser(c).ID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(c, http.StatusBadRequest, "A new secret needs its value.")
		return
	}
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, sec)
}

// deleteSecret answers DELETE /api/secrets/:name. The agents that had it
// stop having it: a new secret of that name isn't theirs until it is picked
// for them.
func (s *server) deleteSecret(c *gin.Context) {
	ctx := c.Request.Context()
	name := c.Param("name")
	if err := s.store.DeleteSecret(ctx, name); err != nil {
		fail(c, err)
		return
	}
	if err := s.dropSecret(ctx, name); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// dropSecret takes secret name out of every agent that has it.
func (s *server) dropSecret(ctx context.Context, name string) error {
	agents, err := s.store.Agents(ctx)
	if err != nil {
		return err
	}
	for _, a := range agents {
		if !slices.Contains(a.Secrets, name) {
			continue
		}
		a.Secrets = slices.DeleteFunc(a.Secrets, func(x string) bool { return x == name })
		if _, err := s.store.UpdateAgent(ctx, a); err != nil {
			return err
		}
	}
	return nil
}
