package server

import (
	"net/http"
	"slices"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/module"
)

// moduleJSON is a module as the API shows it: what it is, in the company's
// language, and whether an admin turned it on.
type moduleJSON struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	On          bool   `json:"on"`
}

// newModuleJSON returns module m as the API shows it, in language lang,
// on or off.
func newModuleJSON(m *module.Module, lang string, on bool) moduleJSON {
	return moduleJSON{ID: m.ID, Name: i18n.Say(lang, m.Name), Description: i18n.Say(lang, m.Description), On: on}
}

// moduleList returns the modules Swarble has, in their order, each saying
// whether it is on.
func (s *server) moduleList(c *gin.Context) ([]moduleJSON, error) {
	on, err := s.store.ModulesOn(c.Request.Context())
	if err != nil {
		return nil, err
	}
	lang := i18n.Language(c.Request.Context())
	list := make([]moduleJSON, len(s.modules))
	for i, m := range s.modules {
		list[i] = newModuleJSON(m, lang, slices.Contains(on, m.ID))
	}
	return list, nil
}

// listModules answers GET /api/modules: the modules Swarble has, on or off.
func (s *server) listModules(c *gin.Context) {
	list, err := s.moduleList(c)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

// setModule answers PUT /api/modules/:id ({on}): it turns the module on or
// off, and answers with it. Turning it off hides it and keeps its data.
func (s *server) setModule(c *gin.Context) {
	m := s.modules.Get(c.Param("id"))
	if m == nil {
		writeError(c, http.StatusNotFound, "Swarble has no such module.")
		return
	}
	var in struct {
		On bool `json:"on"`
	}
	if !readJSON(c, &in) {
		return
	}
	if err := s.store.SetModuleOn(c.Request.Context(), m.ID, in.On); err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, newModuleJSON(m, i18n.Language(c.Request.Context()), in.On))
}

// routeModules adds the API of each module under /api/m/<ID>: in for
// everyone signed in, admin for admins only.
func (s *server) routeModules(in, admin *gin.RouterGroup) {
	for _, m := range s.modules {
		if m.Routes == nil {
			continue
		}
		on := s.moduleOn(m)
		m.Routes(in.Group("/m/"+m.ID, on), admin.Group("/m/"+m.ID, on))
	}
}

// moduleOn lets through the requests to the API of module m only while it
// is on, and tells its handlers who made them (see module.User).
func (s *server) moduleOn(m *module.Module) gin.HandlerFunc {
	return func(c *gin.Context) {
		on, err := s.store.ModuleOn(c.Request.Context(), m.ID)
		if err != nil {
			fail(c, err)
			return
		}
		if !on {
			writeError(c, http.StatusNotFound, "The %s module is off: an admin turns it on in Settings → Modules.", i18n.Say(i18n.Language(c.Request.Context()), m.Name))
			return
		}
		module.SetUser(c, currentUser(c))
		c.Next()
	}
}
