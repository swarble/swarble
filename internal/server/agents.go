package server

import (
	"math"
	"net/http"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/module"
)

// agentJSON is an agent as GET /api/agents lists it: with its last run, the
// run it works on and how many wait their turn, the questions it waits for
// answers to, the work it passed colleagues and waits for, what it said that
// the person who asks hasn't read, how many schedules it has, and what its
// runs cost this month.
type agentJSON struct {
	models.Agent
	LastRun     *models.Run       `json:"last_run"`     // null if it has none
	Running     *models.Run       `json:"running"`      // the run it works on now; null for none
	Queued      int               `json:"queued"`       // how many of its runs wait their turn
	QueuedSince int64             `json:"queued_since"` // when the oldest of them was queued; 0 for none
	Asking      []models.Run      `json:"asking"`       // its runs whose reply asks something nobody has answered yet, newest first
	Questions   []models.Question `json:"questions"`    // the questions it waits for answers to, oldest first
	Waiting     []models.Handoff  `json:"waiting"`      // the work it passed colleagues and waits for, oldest first
	Unread      *models.Unread    `json:"unread"`       // what it said that the person who asks hasn't read; null for nothing
	Schedules   int               `json:"schedules"`
	Spent       float64           `json:"spent"` // what its runs that started this month cost, in US dollars (see models.Budget)
}

// listAgents answers GET /api/agents: every agent, by name, with its last
// run, what it works on and what waits its turn, the questions it waits for
// answers to, the work it passed colleagues and waits for, what it said that
// the person signed in hasn't read, how many schedules it has, and what it
// spent this month.
func (s *server) listAgents(c *gin.Context) {
	ctx := c.Request.Context()
	agents, err := s.store.Agents(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	last, err := s.store.LastRuns(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	asking, err := s.store.Asking(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	questions, err := s.store.OpenQuestions(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	active, err := s.store.ActiveRunsOfAll(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	me := currentUser(c)
	unread, err := s.store.Unread(ctx, me.ID, me.CreatedAt)
	if err != nil {
		fail(c, err)
		return
	}
	waiting, err := s.store.Waiting(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	schedules, err := s.store.ScheduleCounts(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	spent, _, err := s.store.Spent(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	list := make([]agentJSON, len(agents))
	for i, a := range agents {
		list[i] = agentJSON{Agent: a, Asking: asking[a.ID], Questions: []models.Question{}, Waiting: waiting[a.ID], Schedules: schedules[a.ID], Spent: spent[a.ID]}
		if list[i].Asking == nil {
			list[i].Asking = []models.Run{}
		}
		for _, q := range questions {
			if q.AgentID == a.ID {
				list[i].Questions = append(list[i].Questions, q)
			}
		}
		for _, r := range active {
			switch {
			case r.AgentID != a.ID:
			case r.Status == models.StatusRunning:
				list[i].Running = &r
			case list[i].Queued == 0:
				list[i].QueuedSince = r.CreatedAt
				fallthrough
			default:
				list[i].Queued++
			}
		}
		if u, ok := unread[a.ID]; ok {
			list[i].Unread = &u
		}
		if list[i].Waiting == nil {
			list[i].Waiting = []models.Handoff{}
		}
		if r, ok := last[a.ID]; ok {
			list[i].LastRun = &r
		}
	}
	c.JSON(http.StatusOK, list)
}

// getAgent answers GET /api/agents/:id.
func (s *server) getAgent(c *gin.Context) {
	a, err := s.store.Agent(c.Request.Context(), c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, a)
}

// createAgent answers POST /api/agents: it makes a folder for the agent
// defined in the body ({name, title, avatar, color, runner, provider, model,
// tools, repositories, integrations, manager, reports_to, budget,
// instructions}), with the skills of template, if the body names one: those
// skills names, or all of them without skills. Only an admin gives it a
// budget.
func (s *server) createAgent(c *gin.Context) {
	var in struct {
		models.Agent
		Template string `json:"template"`
	}
	if !readJSON(c, &in) {
		return
	}
	a, ok := checkAgent(c, in.Agent)
	if !ok || !s.checkTeam(c, "", a) || !checkBudgetChange(c, 0, a.Budget) {
		return
	}
	a.Skills = in.Skills
	a, err := s.store.CreateAgent(c.Request.Context(), a, in.Template)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, a)
}

// updateAgent answers PUT /api/agents/:id: it saves the definition in the
// body, as createAgent takes it, in the agent's AGENT.md; its context window
// stays as it is if the body leaves it out. Only an admin
// changes its budget. If it stops being a manager, those that reported to
// it report to its own manager.
func (s *server) updateAgent(c *gin.Context) {
	var in models.Agent
	keys, ok := readJSONKeys(c, &in)
	if !ok {
		return
	}
	a, ok := checkAgent(c, in)
	if !ok {
		return
	}
	a.ID = c.Param("id")
	old, err := s.store.Agent(c.Request.Context(), a.ID)
	if err != nil {
		fail(c, err)
		return
	}
	if !keys["context_window"] {
		// A field newer than the one who sent it stays as it is.
		a.ContextWindow = old.ContextWindow
	}
	if !s.checkTeam(c, a.ID, a) || !checkBudgetChange(c, old.Budget, a.Budget) {
		return
	}
	a, err = s.store.UpdateAgent(c.Request.Context(), a)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, a)
}

// deleteAgent answers DELETE /api/agents/:id: it deletes the agent's runs
// and its folder, with its skills and workspace, and stops the run it has
// going.
func (s *server) deleteAgent(c *gin.Context) {
	id := c.Param("id")
	// Delete first: its queued runs go with it, so none starts next.
	if err := s.store.DeleteAgent(c.Request.Context(), id); err != nil {
		fail(c, err)
		return
	}
	s.queue.StopAgent(id)
	s.modules.Emit(c.Request.Context(), module.Event{Kind: module.AgentDeleted, AgentID: id})
	c.Status(http.StatusNoContent)
}

// checkAgent keeps what people write of an agent, and checks it. If it is
// wrong, it answers the request and returns false.
func checkAgent(c *gin.Context, in models.Agent) (models.Agent, bool) {
	// Only what people write: the store finds the rest in the agent's folder.
	a := models.Agent{
		Name:          strings.TrimSpace(in.Name),
		Title:         strings.TrimSpace(in.Title),
		Avatar:        strings.TrimSpace(in.Avatar),
		Color:         strings.TrimSpace(in.Color),
		Runner:        strings.TrimSpace(in.Runner),
		Provider:      strings.TrimSpace(in.Provider),
		Model:         strings.TrimSpace(in.Model),
		Tools:         models.NormalizeTools(in.Tools),
		Repositories:  []string{},
		Integrations:  []string{},
		Modules:       []string{},
		Manager:       in.Manager,
		ReportsTo:     strings.TrimSpace(in.ReportsTo),
		Budget:        math.Round(in.Budget*100) / 100,
		ContextWindow: in.ContextWindow,
		Instructions:  strings.TrimSpace(in.Instructions),
	}
	for _, r := range in.Repositories {
		if r = strings.TrimSpace(r); r != "" && !slices.Contains(a.Repositories, r) {
			a.Repositories = append(a.Repositories, r)
		}
	}
	for _, id := range in.Integrations {
		if id = strings.TrimSpace(id); id != "" && !slices.Contains(a.Integrations, id) {
			a.Integrations = append(a.Integrations, id)
		}
	}
	for _, id := range in.Modules {
		if id = strings.TrimSpace(id); id != "" && !slices.Contains(a.Modules, id) {
			a.Modules = append(a.Modules, id)
		}
	}
	if a.Runner == "" {
		a.Runner = models.RunnerClaude
	}
	if r, ok := models.RunnerByID(a.Runner); ok && a.Provider == "" {
		a.Provider = r.Providers[0]
	}
	if err := a.Validate(); err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return a, false
	}
	return a, true
}

// checkTeam checks the manager agent a reports to, if any: an agent that is
// a manager, and not a itself (id, "" for a new agent) nor one that reports
// to it, however far down. If it is wrong, it answers the request and
// returns false.
func (s *server) checkTeam(c *gin.Context, id string, a models.Agent) bool {
	if a.ReportsTo == "" {
		return true
	}
	agents, err := s.store.Agents(c.Request.Context())
	if err != nil {
		fail(c, err)
		return false
	}
	byID := map[string]models.Agent{}
	for _, o := range agents {
		byID[o.ID] = o
	}
	m, ok := byID[a.ReportsTo]
	switch {
	case !ok:
		writeError(c, http.StatusBadRequest, "There is no agent "+a.ReportsTo+" to report to.")
		return false
	case !m.Manager:
		writeError(c, http.StatusBadRequest, m.Name+" isn't a manager: make it one first.")
		return false
	}
	// Up from its manager, to the top: never back to it.
	for up, n := m, 0; id != "" && n <= len(agents); n++ {
		if up.ID == id {
			writeError(c, http.StatusBadRequest, "An agent can't report to itself, or to one that reports to it.")
			return false
		}
		next, ok := byID[up.ReportsTo]
		if !ok {
			break
		}
		up = next
	}
	return true
}

// checkBudgetChange checks that only an admin changes an agent's budget,
// from old to budget. If someone else does, it answers the request and
// returns false.
func checkBudgetChange(c *gin.Context, old, budget float64) bool {
	if budget != old && !can(c, models.RoleAdmin) {
		writeError(c, http.StatusForbidden, "Only an admin can change an agent's budget.")
		return false
	}
	return true
}
