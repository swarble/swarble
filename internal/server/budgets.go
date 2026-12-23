package server

import (
	"math"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/models"
)

// getBudget answers GET /api/budget: the company's monthly budget for all
// its agents, and what their runs cost this month (a models.Budget).
func (s *server) getBudget(c *gin.Context) {
	ctx := c.Request.Context()
	budget, err := s.store.Budget(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	spent, since, err := s.store.Spent(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	b := models.Budget{Budget: budget, Since: since}
	for _, cost := range spent {
		b.Spent += cost
	}
	c.JSON(http.StatusOK, b)
}

// saveBudget answers PUT /api/budget: it saves the company's monthly budget
// ({budget}, in US dollars; 0 for no limit), and answers as getBudget.
func (s *server) saveBudget(c *gin.Context) {
	var in struct {
		Budget float64 `json:"budget"`
	}
	if !readJSON(c, &in) {
		return
	}
	if err := models.CheckBudget(in.Budget); err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.SetBudget(c.Request.Context(), math.Round(in.Budget*100)/100); err != nil {
		fail(c, err)
		return
	}
	s.getBudget(c)
}
