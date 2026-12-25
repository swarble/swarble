package projects

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/module"
)

// onEvent keeps the module's data right as the office changes: what the
// runs that work on a task say goes in its notes, and the tasks of an agent
// or a person who goes are given to nobody.
func (p *projects) onEvent(ctx context.Context, e module.Event) {
	var err error
	switch e.Kind {
	case module.RunEnded:
		err = p.runEnded(ctx, e.Run)
	case module.AgentDeleted:
		_, err = p.db().ExecContext(ctx, "UPDATE projects_tasks SET agent_id = '' WHERE agent_id = ?", e.AgentID)
	case module.UserDeleted:
		_, err = p.db().ExecContext(ctx, "UPDATE projects_tasks SET user_id = 0 WHERE user_id = ?", e.UserID)
	}
	if err != nil {
		slog.Error("the projects module, on an event", "event", e.Kind, "err", err)
	}
}

// runEnded notes how run r ended, if its conversation works on a task: its
// reply, the question it asks, or why it stopped, in the company's language
// (that of ctx). The task stays where it is: the agent moves it with its
// tools, or the people do.
func (p *projects) runEnded(ctx context.Context, r models.Run) error {
	t, err := p.taskOf(ctx, conversation(r))
	if errors.Is(err, module.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	lang := i18n.Language(ctx)
	var text string
	switch {
	case r.Status == models.StatusDone && r.Asking:
		text = i18n.Sprintf(lang, "Asks: %s", clip(opening(r.Result), 300))
	case r.Status == models.StatusDone:
		text = i18n.Sprintf(lang, "Replied: %s", clip(opening(r.Result), 300))
	case r.Status == models.StatusStopped:
		text = i18n.Sprintf(lang, "Its work was stopped.")
	default:
		text = i18n.Sprintf(lang, "Its work ended without a reply: %s", clip(r.Error, 200))
	}
	return p.addNote(ctx, t.ID, text, who{agentID: r.AgentID, runID: r.ID})
}

// opening returns the start of a reply, on one line: its first lines that
// say something, without Markdown's headings.
func opening(s string) string {
	var lines []string
	n := 0
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(l), "#"))
		if l == "" {
			continue
		}
		lines = append(lines, l)
		if n += len(l); n > 400 {
			break
		}
	}
	return strings.Join(lines, " ")
}
