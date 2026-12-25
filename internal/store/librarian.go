package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
)

// How the librarian works is a setting, as JSON; what it suggests is in the
// memory_suggestions table (see models.Librarian).

// Librarian returns how the librarian works: off, if nobody turned it on.
func (s *Store) Librarian(ctx context.Context) (models.Librarian, error) {
	var l models.Librarian
	value, err := s.setting(ctx, "librarian")
	if err != nil || value == "" {
		return l, err
	}
	err = json.Unmarshal([]byte(value), &l)
	return l, err
}

// SaveLibrarian saves how the librarian works.
func (s *Store) SaveLibrarian(ctx context.Context, l models.Librarian) (models.Librarian, error) {
	if !l.On {
		l.NextAt = 0
	}
	data, err := json.Marshal(l)
	if err != nil {
		return models.Librarian{}, err
	}
	return l, setSetting(ctx, s.db, "librarian", string(data))
}

// AddSuggestion keeps what the librarian suggests, in place of what it
// suggested before for the same note or file that is still open, and
// returns it.
func (s *Store) AddSuggestion(ctx context.Context, sg models.Suggestion) (models.Suggestion, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return models.Suggestion{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "UPDATE memory_suggestions SET status = ?, decided_at = ? WHERE name = ? AND status = ?",
		models.SuggestionReplaced, now(), sg.Name, models.SuggestionOpen); err != nil {
		return models.Suggestion{}, err
	}
	id, err := insertID(tx.ExecContext(ctx, "INSERT INTO memory_suggestions (run_id, name, kind, content, description, reason, base, status, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		sg.RunID, sg.Name, sg.Kind, sg.Content, sg.Description, sg.Reason, sg.Current, models.SuggestionOpen, now()))
	if err != nil {
		return models.Suggestion{}, err
	}
	if err := tx.Commit(); err != nil {
		return models.Suggestion{}, err
	}
	return s.Suggestion(ctx, id)
}

const suggestionColumns = "g.id, g.run_id, g.name, g.kind, g.content, g.description, g.reason, g.base, g.status, COALESCE(u.name, ''), g.created_at, g.decided_at"

func scanSuggestion(row scanner) (models.Suggestion, error) {
	var g models.Suggestion
	err := row.Scan(&g.ID, &g.RunID, &g.Name, &g.Kind, &g.Content, &g.Description, &g.Reason, &g.Current, &g.Status, &g.DecidedBy, &g.CreatedAt, &g.DecidedAt)
	return g, err
}

// Suggestion returns suggestion id, with the note or description it would
// change as it is now.
func (s *Store) Suggestion(ctx context.Context, id int64) (models.Suggestion, error) {
	g, err := scanSuggestion(s.db.QueryRowContext(ctx, "SELECT "+suggestionColumns+" FROM memory_suggestions g LEFT JOIN users u ON u.id = g.decided_by WHERE g.id = ?", id))
	if err != nil {
		return models.Suggestion{}, notFound(err)
	}
	g.Current = s.suggestionCurrent(ctx, g)
	return g, nil
}

// Suggestions returns the suggestions of status ("" for any), newest
// first, at most limit; each open one with what it would change as it is
// now.
func (s *Store) Suggestions(ctx context.Context, status string, limit int) ([]models.Suggestion, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+suggestionColumns+" FROM memory_suggestions g LEFT JOIN users u ON u.id = g.decided_by "+
		"WHERE ? = '' OR g.status = ? ORDER BY g.id DESC LIMIT ?", status, status, limit)
	if err != nil {
		return nil, err
	}
	list := []models.Suggestion{}
	for rows.Next() {
		g, err := scanSuggestion(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, g)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].Status == models.SuggestionOpen {
			list[i].Current = s.suggestionCurrent(ctx, list[i])
		}
	}
	return list, nil
}

// suggestionCurrent returns what suggestion g would change as it is now: a
// note's text, or a file's description; "" for a note that doesn't exist.
func (s *Store) suggestionCurrent(ctx context.Context, g models.Suggestion) string {
	if g.Kind == models.SuggestDescribe {
		files, err := s.Memory(ctx)
		if err != nil {
			return ""
		}
		for _, f := range files {
			if f.Name == g.Name {
				return f.Description
			}
		}
		return ""
	}
	note, err := s.MemoryNote(ctx, g.Name)
	if err != nil {
		return ""
	}
	return note.Content
}

// ErrDecided means a suggestion was accepted or declined already.
var ErrDecided = errors.New("decided already")

// DecideSuggestion accepts or declines open suggestion id, for user userID,
// named name. Accepted, it changes the memory as it says, saved by the
// librarian and name, in the company's language (that of ctx).
func (s *Store) DecideSuggestion(ctx context.Context, id int64, accept bool, userID int64, name string) (models.Suggestion, error) {
	g, err := s.Suggestion(ctx, id)
	if err != nil {
		return models.Suggestion{}, err
	}
	if g.Status != models.SuggestionOpen {
		return models.Suggestion{}, ErrDecided
	}
	status := models.SuggestionDeclined
	if accept {
		status = models.SuggestionAccepted
		by := i18n.Sprintf(i18n.Language(ctx), "librarian, accepted by %s", name)
		switch g.Kind {
		case models.SuggestNote:
			change := NoteChange{Content: &g.Content}
			if strings.TrimSpace(g.Description) != "" {
				change.Description = &g.Description
			}
			_, err = s.UpdateNote(ctx, g.Name, change, by)
		case models.SuggestDelete:
			err = s.DeleteMemoryFile(ctx, g.Name)
			if errors.Is(err, ErrNotFound) {
				err = nil // gone already
			}
		case models.SuggestDescribe:
			_, err = s.DescribeMemoryFile(ctx, g.Name, g.Description, models.DescribedByLibrarian)
		}
		if err != nil {
			return models.Suggestion{}, err
		}
	}
	ok, err := changed(s.db.ExecContext(ctx, "UPDATE memory_suggestions SET status = ?, decided_by = ?, decided_at = ? WHERE id = ? AND status = ?",
		status, userID, now(), id, models.SuggestionOpen))
	if err != nil {
		return models.Suggestion{}, err
	}
	if !ok {
		return models.Suggestion{}, ErrDecided
	}
	return s.Suggestion(ctx, id)
}
