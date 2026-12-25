package models

import (
	"math"
	"time"

	"github.com/swarble/swarble/internal/i18n"
)

// Budget is how much agents' runs may cost in a calendar month, in US
// dollars, and how much they cost so far this month. The company has one,
// for all its agents together, and each agent may have one of its own
// (Agent.Budget). A run doesn't start once either is used up, and a Claude
// Code run stops once it has spent what is left (opencode's can't be held
// to it while it runs). A run's cost is what its runner reports, also when
// it thinks with the runner's own sign-in, which a plan pays for: then it is
// what the run would have cost with an API key.
type Budget struct {
	Budget float64 `json:"budget"` // 0 for no limit
	Spent  float64 `json:"spent"`  // by the runs that started this month
	Since  int64   `json:"since"`  // when this month started, in Unix milliseconds, in the server's time zone
}

// MaxBudget is the largest budget Swarble takes.
const MaxBudget = 1_000_000

// CheckBudget reports what is wrong with budget, if anything. Its error is
// written for the person who set it.
func CheckBudget(budget float64) error {
	if budget < 0 || budget > MaxBudget || math.IsNaN(budget) {
		return i18n.Errorf("A budget is an amount of US dollars a month, from 0 (no limit) to 1,000,000.")
	}
	return nil
}

// MonthStart returns when the calendar month of t started, in t's time zone.
func MonthStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
}
