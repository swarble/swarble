package store

import (
	"context"
	"strconv"
	"time"

	"github.com/swarble/swarble/internal/models"
)

// Budget returns the company's monthly budget for all its agents, in US
// dollars; 0 for no limit.
func (s *Store) Budget(ctx context.Context) (float64, error) {
	v, err := s.setting(ctx, "budget")
	if err != nil || v == "" {
		return 0, err
	}
	return strconv.ParseFloat(v, 64)
}

// SetBudget saves the company's monthly budget; 0 for no limit.
func (s *Store) SetBudget(ctx context.Context, budget float64) error {
	return setSetting(ctx, s.db, "budget", strconv.FormatFloat(budget, 'f', -1, 64))
}

// Spent returns what the runs that started this month cost, by agent, and
// when the month started (see models.Budget).
func (s *Store) Spent(ctx context.Context) (map[string]float64, int64, error) {
	since := models.MonthStart(time.Now()).UnixMilli()
	rows, err := s.db.QueryContext(ctx, "SELECT agent_id, SUM(cost_usd) FROM runs WHERE started_at >= ? GROUP BY agent_id", since)
	if err != nil {
		return nil, since, err
	}
	defer rows.Close()
	spent := map[string]float64{}
	for rows.Next() {
		var agent string
		var cost float64
		if err := rows.Scan(&agent, &cost); err != nil {
			return nil, since, err
		}
		spent[agent] = cost
	}
	return spent, since, rows.Err()
}
