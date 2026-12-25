package runner

import (
	"context"
	"time"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
)

// budgetLeft returns what a run of agent a may still spend this month, in
// US dollars, as its budget and the company's allow; -1 for no limit. Once
// either is used up (see models.Budget), it returns why as used, a message
// written for the people of the office (see i18n.Errorf).
func (q *Queue) budgetLeft(ctx context.Context, a models.Agent) (left float64, used, err error) {
	company, err := q.store.Budget(ctx)
	if err != nil {
		return 0, nil, err
	}
	if company == 0 && a.Budget == 0 {
		return -1, nil, nil
	}
	spent, _, err := q.store.Spent(ctx)
	if err != nil {
		return 0, nil, err
	}
	month := monthNames[time.Now().Month()-1]
	left = -1.0
	if a.Budget > 0 {
		left = a.Budget - spent[a.ID]
		if left < 0.01 {
			return 0, i18n.Errorf("%s has used its budget for %s: $%.2f of $%.2f. An admin can raise it on its edit page.",
				a.Name, month, spent[a.ID], a.Budget), nil
		}
	}
	if company > 0 {
		var all float64
		for _, cost := range spent {
			all += cost
		}
		if company-all < 0.01 {
			return 0, i18n.Errorf("The company has used its budget for %s: $%.2f of $%.2f. An admin can raise it in Settings → Company.",
				month, all, company), nil
		}
		if left < 0 || company-all < left {
			left = company - all
		}
	}
	return left, nil, nil
}

// monthNames are the names of the months, January first: a message says
// each in the language of whoever reads it.
var monthNames = [...]i18n.Phrase{
	i18n.Phrase("January"), i18n.Phrase("February"), i18n.Phrase("March"), i18n.Phrase("April"),
	i18n.Phrase("May"), i18n.Phrase("June"), i18n.Phrase("July"), i18n.Phrase("August"),
	i18n.Phrase("September"), i18n.Phrase("October"), i18n.Phrase("November"), i18n.Phrase("December"),
}
