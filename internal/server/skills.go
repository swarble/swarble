package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

// listSkills answers GET /api/agents/:id/skills: the agent's skills, by name.
func (s *server) listSkills(c *gin.Context) {
	skills, err := s.store.Skills(c.Request.Context(), c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, skills)
}

// createSkill answers POST /api/agents/:id/skills: it gives the agent the
// skill in the body ({name, description, input, instructions}): input says
// what a run of it needs, if anything.
func (s *server) createSkill(c *gin.Context) {
	sk, ok := readSkill(c, "")
	if !ok {
		return
	}
	sk, err := s.store.CreateSkill(c.Request.Context(), c.Param("id"), sk)
	if errors.Is(err, store.ErrExists) {
		writeError(c, http.StatusConflict, "This agent has a skill of that name already.")
		return
	}
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, sk)
}

// updateSkill answers PUT /api/agents/:id/skills/:skill: it saves the
// description, input and instructions in the body in the skill's SKILL.md.
func (s *server) updateSkill(c *gin.Context) {
	sk, ok := readSkill(c, c.Param("skill"))
	if !ok {
		return
	}
	sk, err := s.store.UpdateSkill(c.Request.Context(), c.Param("id"), sk)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, sk)
}

// deleteSkill answers DELETE /api/agents/:id/skills/:skill: it deletes the
// skill's folder, with every file in it.
func (s *server) deleteSkill(c *gin.Context) {
	if err := s.store.DeleteSkill(c.Request.Context(), c.Param("id"), c.Param("skill")); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// readSkill reads a skill from the request's body, and checks it. name, if
// given, is its name, from the path. If it can't, it answers the request and
// returns false.
func readSkill(c *gin.Context, name string) (models.Skill, bool) {
	var in models.Skill
	if !readJSON(c, &in) {
		return in, false
	}
	if name == "" {
		name = strings.TrimSpace(in.Name)
	}
	sk := models.Skill{
		Name:         name,
		Description:  strings.TrimSpace(in.Description),
		Input:        strings.TrimSpace(in.Input),
		Instructions: strings.TrimSpace(in.Instructions),
	}
	if err := sk.Validate(); err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return sk, false
	}
	return sk, true
}
