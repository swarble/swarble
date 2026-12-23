package server

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/models"
)

// listSchedules answers GET /api/schedules: every agent's schedules, by
// agent, each with its latest run.
func (s *server) listSchedules(c *gin.Context) {
	list, err := s.store.Schedules(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

// listAgentSchedules answers GET /api/agents/:id/schedules: the agent's
// schedules, each with its latest run.
func (s *server) listAgentSchedules(c *gin.Context) {
	list, err := s.store.AgentSchedules(c.Request.Context(), c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

// scheduleInput is a schedule as the request's body gives it: what it does
// (a skill, or a task), and when.
type scheduleInput struct {
	Skill    string `json:"skill"`
	Prompt   string `json:"prompt"`
	Cron     string `json:"cron"`
	Timezone string `json:"timezone"`
	Enabled  *bool  `json:"enabled"` // on if absent
}

// readSchedule reads the schedule in the request's body for agent agentID
// into sc, checks it, and sets when it runs next. If it can't, it answers
// the request and returns false.
func (s *server) readSchedule(c *gin.Context, agentID string, sc *models.Schedule) bool {
	var in scheduleInput
	if !readJSON(c, &in) {
		return false
	}
	sc.AgentID = agentID
	sc.Skill, sc.Prompt = strings.TrimSpace(in.Skill), strings.TrimSpace(in.Prompt)
	sc.Cron, sc.Timezone = strings.Join(strings.Fields(in.Cron), " "), strings.TrimSpace(in.Timezone)
	sc.Enabled = in.Enabled == nil || *in.Enabled
	if msg := s.checkTask(c.Request.Context(), agentID, sc.Skill, sc.Prompt); msg != "" {
		writeError(c, http.StatusBadRequest, msg)
		return false
	}
	next, err := models.NextRun(sc.Cron, sc.Timezone, time.Now())
	if err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return false
	}
	sc.NextRunAt = 0
	if sc.Enabled {
		sc.NextRunAt = next.UnixMilli()
	}
	return true
}

// createSchedule answers POST /api/agents/:id/schedules: a new schedule of
// the agent ({skill, prompt, cron, timezone, enabled}), whose runs the
// person signed in gives.
func (s *server) createSchedule(c *gin.Context) {
	a, err := s.store.Agent(c.Request.Context(), c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	sc := models.Schedule{CreatedBy: currentUser(c).ID}
	if !s.readSchedule(c, a.ID, &sc) {
		return
	}
	sc, err = s.store.CreateSchedule(c.Request.Context(), sc)
	if err != nil {
		fail(c, err)
		return
	}
	s.queue.Wake()
	c.JSON(http.StatusCreated, sc)
}

// updateSchedule answers PUT /api/schedules/:id: what the schedule does and
// when, or pausing it (enabled false) and starting it again, as
// createSchedule takes it.
func (s *server) updateSchedule(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	sc, err := s.store.Schedule(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	if !s.readSchedule(c, sc.AgentID, &sc) {
		return
	}
	sc, err = s.store.UpdateSchedule(c.Request.Context(), sc)
	if err != nil {
		fail(c, err)
		return
	}
	s.queue.Wake()
	c.JSON(http.StatusOK, sc)
}

// deleteSchedule answers DELETE /api/schedules/:id. Its runs stay.
func (s *server) deleteSchedule(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	if err := s.store.DeleteSchedule(c.Request.Context(), id); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// runSchedule answers POST /api/schedules/:id/run: a run of the schedule
// now, given by the person signed in. When it runs next stays.
func (s *server) runSchedule(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	sc, err := s.store.Schedule(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	if msg := s.checkTask(c.Request.Context(), sc.AgentID, sc.Skill, sc.Prompt); msg != "" {
		writeError(c, http.StatusBadRequest, msg)
		return
	}
	s.queueRun(c, models.Run{AgentID: sc.AgentID, UserID: currentUser(c).ID, ScheduleID: sc.ID, Skill: sc.Skill, Prompt: sc.Prompt})
}
