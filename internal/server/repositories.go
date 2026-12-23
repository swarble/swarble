package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/runner"
	"github.com/swarble/swarble/internal/store"
)

// listRepositories answers GET /api/repositories: the code repositories, by
// name, for everyone who picks them for agents.
func (s *server) listRepositories(c *gin.Context) {
	repos, err := s.store.Repositories(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, repos)
}

// repositoryInput is a repository as an admin adds or changes it.
type repositoryInput struct {
	Name       string `json:"name"`
	URL        string `json:"url"`
	Branch     string `json:"branch"`
	Token      string `json:"token"`       // "" keeps the one it has
	ClearToken bool   `json:"clear_token"` // drop the token it has
	Force      bool   `json:"force"`       // save it, even if Swarble can't reach it now
}

// readRepository reads and checks the repository in the body, for one of
// that name if name isn't "". Unless the body says force, it checks that
// agents can clone it, as the user that runs them, and keeps a folder's
// top folder. If something is wrong, it answers the request and returns
// false.
func (s *server) readRepository(c *gin.Context, name string, token func() string) (models.Repository, repositoryInput, bool) {
	var in repositoryInput
	if !readJSON(c, &in) {
		return models.Repository{}, in, false
	}
	if name == "" {
		name = strings.TrimSpace(in.Name)
	}
	r := models.Repository{Name: name, URL: strings.TrimRight(strings.TrimSpace(in.URL), "/"), Branch: strings.TrimSpace(in.Branch)}
	in.Token = strings.TrimSpace(in.Token)
	if err := r.Validate(); err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return r, in, false
	}
	if len(in.Token) > models.MaxRepositoryToken {
		writeError(c, http.StatusBadRequest, "The token is too long.")
		return r, in, false
	}
	if in.Force {
		return r, in, true
	}
	check := runner.Repo{Repository: r, Token: in.Token}
	if check.Token == "" && !in.ClearToken {
		check.Token = token()
	}
	url, err := runner.CheckRepository(c.Request.Context(), s.queue.Account(), check)
	if err != nil {
		// 502: Swarble couldn't reach it; the page offers to save it anyway.
		writeError(c, http.StatusBadGateway, err.Error())
		return r, in, false
	}
	r.URL = url
	return r, in, true
}

// addRepository answers POST /api/repositories: it adds the code repository
// in the body ({name, url, branch, token}), once Swarble reached it.
func (s *server) addRepository(c *gin.Context) {
	r, in, ok := s.readRepository(c, "", func() string { return "" })
	if !ok {
		return
	}
	r, err := s.store.AddRepository(c.Request.Context(), r, in.Token, currentUser(c).ID)
	if errors.Is(err, store.ErrExists) {
		writeError(c, http.StatusConflict, "There is a repository of that name already: give this one another.")
		return
	}
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, r)
}

// updateRepository answers PUT /api/repositories/:name: it changes the
// repository's address, branch or token ({url, branch, token, clear_token}).
func (s *server) updateRepository(c *gin.Context) {
	ctx := c.Request.Context()
	name := c.Param("name")
	if _, err := s.store.Repository(ctx, name); err != nil {
		fail(c, err)
		return
	}
	r, in, ok := s.readRepository(c, name, func() string {
		token, _ := s.store.RepositoryToken(ctx, name)
		return token
	})
	if !ok {
		return
	}
	r, err := s.store.UpdateRepository(ctx, r, in.Token, in.ClearToken)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, r)
}

// deleteRepository answers DELETE /api/repositories/:name. The agents'
// copies stay in their workspaces.
func (s *server) deleteRepository(c *gin.Context) {
	if err := s.store.DeleteRepository(c.Request.Context(), c.Param("name")); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
