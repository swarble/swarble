package server

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/runner"
)

// runnerJSON is a runner as GET /api/info shows it: how it stands on this
// computer, and for each provider it runs, whether agents can use it with
// it, and how.
type runnerJSON struct {
	models.RunnerInfo
	runner.Status
	Enabled bool `json:"enabled"` // an admin hasn't turned it off
	// Ready says, by provider, what a run thinks with: "key" (the company's
	// API key), "sign-in" (the runner's own), "local" (a provider on a
	// computer of the company's that answers), or "" (it can't).
	Ready map[string]string `json:"ready"`
	// InImage says it came with Swarble's Docker image, which updates it
	// when it is built again; false for one installed in its volume.
	InImage bool `json:"in_image"`
	// Pays is how it pays for its own provider's models, the one its plan
	// sign-in is to: models.PayKey or models.PayPlan, as an admin chose it,
	// or else the key if there is one; "" for a runner with no plan.
	Pays string `json:"pays"`
}

// providerJSON is an AI provider as GET /api/info shows it to everyone: not
// its key.
type providerJSON struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Local  bool   `json:"local"`
	HasKey bool   `json:"has_key"` // an admin added the company's key
	Ready  bool   `json:"ready"`   // it has a key, or answers at its address
}

// info answers GET /api/info: what an agent can run on and do. The runners,
// whether an admin turned each off, where each is installed and what it is
// signed in to, as checked last (one not checked lately is checked in the
// background, and says checking; ?fresh=1 checks them all again first); the AI providers, and which are ready (Ollama is when it
// answers); the tools an agent can be given, described in the company's
// language; what agents may do on this computer; how to run a runner's
// commands here: as the user that runs agents (agent_user, "" for
// Swarble's own), or in Docker; where the
// company's files are (files_folder); the modules, on or off; whether
// artifacts are on (artifacts: see Host.Artifacts); and the
// organization the request is for, and those of the person who asks
// (organization, organizations: see organizations).
func (s *server) info(c *gin.Context) {
	ctx := c.Request.Context()
	all, err := s.store.Providers(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	providers := make([]providerJSON, len(all))
	for i, p := range all {
		providers[i] = providerJSON{ID: p.ID, Name: p.Name, Local: p.Local, HasKey: p.HasKey, Ready: p.Ready}
		if p.Local {
			// It is ready if it answers within a second.
			quick, cancel := context.WithTimeout(ctx, time.Second)
			_, err := ollamaModels(quick, p.Address)
			cancel()
			providers[i].Ready = err == nil
		}
	}
	// The runners as they were checked last, at once, which those not
	// checked lately say Checking for (the page asks again); or, if fresh,
	// as they are now.
	statuses := s.queue.Known(ctx)
	if c.Query("fresh") == "1" {
		statuses = s.queue.Statuses(ctx, true)
	}
	off, err := s.store.RunnersOff(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	pays, err := s.store.RunnersPay(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	runners := make([]runnerJSON, len(models.Runners))
	for i, r := range models.Runners {
		runners[i] = runnerJSON{
			RunnerInfo: r, Status: statuses[i], Enabled: !slices.Contains(off, r.ID), Ready: map[string]string{},
			InImage: s.host.Docker && statuses[i].Path != "" && !runner.InHome(statuses[i].Path),
		}
		for _, id := range r.Providers {
			p := providers[slices.IndexFunc(providers, func(p providerJSON) bool { return p.ID == id })]
			chose := ""
			if r.SignIn != nil && r.SignIn.Provider == id {
				chose = pays[r.ID]
				runners[i].Pays = chose
				if chose == "" {
					runners[i].Pays = models.PayPlan
					if p.HasKey {
						runners[i].Pays = models.PayKey
					}
				}
			}
			switch {
			case statuses[i].Path == "":
			case p.Local:
				if p.Ready {
					runners[i].Ready[id] = "local"
				}
			default:
				if by := models.PaysWith(chose, p.HasKey, slices.Contains(statuses[i].SignedIn, id)); by != "" {
					runners[i].Ready[id] = by
				}
			}
		}
	}
	access, err := s.store.Access(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	agentUser := ""
	if a := s.queue.Account(); a != nil {
		agentUser = a.Name
	}
	modules, err := s.moduleList(c)
	if err != nil {
		fail(c, err)
		return
	}
	org, orgs, err := s.organizations(c)
	if err != nil {
		fail(c, err)
		return
	}
	lang := i18n.Language(ctx)
	tools := make([]models.Tool, len(models.Tools))
	for i, t := range models.Tools {
		tools[i] = models.Tool{Name: t.Name, Description: i18n.Say(lang, t.Description)}
	}
	c.JSON(http.StatusOK, gin.H{
		"version":         s.host.Version,
		"organization":    org,
		"organizations":   orgs,
		"agent_user":      agentUser,
		"docker":          s.host.Docker,
		"can_restart":     s.host.Restart != nil,
		"runners":         runners,
		"providers":       providers,
		"tools":           tools,
		"default_tools":   models.DefaultTools,
		"access":          access,
		"browser_problem": runner.BrowserProblem(i18n.Language(ctx)),
		"files_folder":    s.store.FilesFolder(),
		"modules":         modules,
		"artifacts":       s.host.Artifacts,
	})
}

// listTemplates answers GET /api/templates: the agent templates, by name.
func (s *server) listTemplates(c *gin.Context) {
	templates, err := s.store.Templates(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, templates)
}

// organizations returns the organization the request is for, and those of
// the person who asks that Swarble serves, with their role in each: the home
// organization only, for now (see models.Org). A request names another one
// with the X-Swarble-Org header.
func (s *server) organizations(c *gin.Context) (models.Org, []models.Org, error) {
	ctx := c.Request.Context()
	name, err := s.store.Company(ctx)
	if err != nil {
		return models.Org{}, nil, err
	}
	all, err := s.store.MemberOrgs(ctx, currentUser(c).ID)
	if err != nil {
		return models.Org{}, nil, err
	}
	var org models.Org
	served := []models.Org{}
	for _, o := range all {
		if o.ID == s.store.OrgID() {
			o.Name = name
			org = o
			served = append(served, o)
		}
	}
	return org, served, nil
}
