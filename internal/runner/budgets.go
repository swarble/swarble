package runner

import (
	"context"
	"fmt"
	"time"

	"github.com/swarble/swarble/internal/models"
)

// budgetUsed is why an agent can't run: its budget for the month, or the
// company's, is used up (see models.Budget). It is written for the people
// of the office.
type budgetUsed struct{ msg string }

func (e budgetUsed) Error() string { return e.msg }

// budgetLeft returns what a run of agent a may still spend this month, in
// US dollars, as its budget and the company's allow; -1 for no limit. Once
// either is used up, it returns a budgetUsed error.
func (q *Queue) budgetLeft(ctx context.Context, a models.Agent) (float64, error) {
	company, err := q.store.Budget(ctx)
	if err != nil {
		return 0, err
	}
	if company == 0 && a.Budget == 0 {
		return -1, nil
	}
	spent, _, err := q.store.Spent(ctx)
	if err != nil {
		return 0, err
	}
	month := time.Now().Month().String()
	left := -1.0
	if a.Budget > 0 {
		left = a.Budget - spent[a.ID]
		if left < 0.01 {
			return 0, budgetUsed{fmt.Sprintf("%s has used its budget for %s: $%.2f of $%.2f. An admin can raise it on its edit page.",
				a.Name, month, spent[a.ID], a.Budget)}
		}
	}
	if company > 0 {
		var all float64
		for _, cost := range spent {
			all += cost
		}
		if company-all < 0.01 {
			return 0, budgetUsed{fmt.Sprintf("The company has used its budget for %s: $%.2f of $%.2f. An admin can raise it in Settings → Company.",
				month, all, company)}
		}
		if left < 0 || company-all < left {
			left = company - all
		}
	}
	return left, nil
}
