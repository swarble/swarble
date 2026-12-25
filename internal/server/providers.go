package server

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
)

// listProviders answers GET /api/providers: the AI providers, as an admin
// set them up. Not their keys: a hint of each.
func (s *server) listProviders(c *gin.Context) {
	providers, err := s.store.Providers(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, providers)
}

// updateProvider answers PUT /api/providers/:id: it adds the provider, or
// changes how it is set up, with the API key in the body ({key}), or for a
// local provider, its address ({address}). It asks the provider for its
// models first, and saves nothing if that fails, unless the body says
// force: a provider that can't be reached now may answer later. It answers
// {provider, models}.
func (s *server) updateProvider(c *gin.Context) {
	p, ok := models.ProviderByID(c.Param("id"))
	if !ok {
		writeError(c, http.StatusNotFound, "not found")
		return
	}
	var in struct {
		Key     string `json:"key"`
		Address string `json:"address"`
		Force   bool   `json:"force"`
	}
	if !readJSON(c, &in) {
		return
	}
	key, address := strings.TrimSpace(in.Key), strings.TrimRight(strings.TrimSpace(in.Address), "/")
	if p.Local {
		if u, err := url.Parse(address); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			writeError(c, http.StatusBadRequest, "Write the address of the server, like http://127.0.0.1:11434.")
			return
		}
	} else if key == "" || len(key) > models.MaxProviderKey || strings.ContainsAny(key, " \t\r\n") {
		writeError(c, http.StatusBadRequest, "Paste the API key, as the provider's console shows it.")
		return
	}

	ctx, by := c.Request.Context(), currentUser(c).ID
	found, checked := askProvider(ctx, p, key, address)
	switch {
	case errors.Is(checked, errKeyRefused):
		said := strings.TrimPrefix(checked.Error(), errKeyRefused.Error()+": ")
		writeError(c, http.StatusBadRequest, "%s refused the key (%s). Check that you copied all of it.", p.Name, said)
		return
	case checked != nil && !in.Force:
		writeError(c, http.StatusBadGateway, "Swarble couldn't check it with %s: %s", p.Name, i18n.Text(i18n.Language(ctx), checked))
		return
	}
	var err error
	if p.Local {
		p, err = s.store.SetProviderAddress(ctx, p.ID, address, by)
	} else {
		p, err = s.store.SetProviderKey(ctx, p.ID, key, by)
	}
	if err != nil {
		fail(c, err)
		return
	}
	s.models.forget(p.ID)
	if checked == nil {
		s.models.put(p.ID, found)
	}
	if found == nil {
		found = []string{}
	}
	c.JSON(http.StatusOK, gin.H{"provider": p, "models": found})
}

// deleteProvider answers DELETE /api/providers/:id: it forgets the
// provider's API key, or a local one's address.
func (s *server) deleteProvider(c *gin.Context) {
	p, err := s.store.RemoveProvider(c.Request.Context(), c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	s.models.forget(p.ID)
	c.JSON(http.StatusOK, p)
}

// listModels answers GET /api/models?provider=id: the models of an AI
// provider that agents can work with, as it lists them, with the company's
// key: {models, error}. error says why there are none, if the provider
// couldn't be asked, in the company's language. fresh=1 asks it again,
// rather than going by what it said lately.
func (s *server) listModels(c *gin.Context) {
	lang := i18n.Language(c.Request.Context())
	p, err := s.store.Provider(c.Request.Context(), c.Query("provider"))
	if err != nil {
		fail(c, err)
		return
	}
	if found, ok := s.models.get(p.ID); ok && c.Query("fresh") != "1" {
		c.JSON(http.StatusOK, gin.H{"models": found, "error": ""})
		return
	}
	key := ""
	if !p.Local {
		if key, err = s.store.ProviderKey(c.Request.Context(), p.ID); err != nil {
			fail(c, err)
			return
		}
		if key == "" {
			c.JSON(http.StatusOK, gin.H{"models": []string{}, "error": i18n.Sprintf(lang, "There is no %s API key yet.", p.Name)})
			return
		}
	}
	found, err := askProvider(c.Request.Context(), p, key, p.Address)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"models": []string{}, "error": i18n.Text(lang, err)})
		return
	}
	s.models.put(p.ID, found)
	c.JSON(http.StatusOK, gin.H{"models": found, "error": ""})
}
