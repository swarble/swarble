package store

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

func TestSuggestions(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	u, _ := s.Setup(ctx, "Acme", "", models.User{Name: "Alex", Email: "alex@example.com"}, password)
	s.SaveNote(ctx, "pricing.md", "The Pro plan is 29 USD.")
	s.SaveMemoryFile(ctx, "brand.pdf", strings.NewReader("%PDF"))
	s.DescribeMemoryFile(ctx, "brand.pdf", "Logo and colors", "")

	l, _ := s.Librarian(ctx)
	if l.On || l.AgentID != "" {
		t.Fatalf("librarian before anyone set it: %+v", l)
	}
	if l, _ = s.SaveLibrarian(ctx, models.Librarian{On: false, AgentID: "writer", NextAt: 5}); l.NextAt != 0 {
		t.Fatalf("a librarian turned off keeps its time: %+v", l)
	}

	change, _ := s.AddSuggestion(ctx, models.Suggestion{RunID: 3, Name: "pricing.md", Kind: models.SuggestNote, Content: "The Pro plan is 35 USD.", Description: "Our prices", Reason: "The price list says 35."})
	if change.Current != "The Pro plan is 29 USD.\n" || change.Status != models.SuggestionOpen {
		t.Fatalf("suggestion %+v", change)
	}
	// A new one for the same note takes the place of the last.
	change, _ = s.AddSuggestion(ctx, models.Suggestion{RunID: 3, Name: "pricing.md", Kind: models.SuggestNote, Content: "The Pro plan is 36 USD.", Reason: "Later."})
	describe, _ := s.AddSuggestion(ctx, models.Suggestion{RunID: 3, Name: "brand.pdf", Kind: models.SuggestDescribe, Description: "The brand guide", Reason: "Clearer."})
	open, _ := s.Suggestions(ctx, models.SuggestionOpen, 50)
	if len(open) != 2 || open[1].Content != "The Pro plan is 36 USD." || open[0].Current != "Logo and colors" {
		t.Fatalf("open suggestions %+v", open)
	}

	if g, err := s.DecideSuggestion(ctx, change.ID, true, u.ID, "Alex"); err != nil || g.Status != models.SuggestionAccepted || g.DecidedBy != "Alex" {
		t.Fatalf("accepted %+v, %v", g, err)
	}
	note, _ := s.MemoryNote(ctx, "pricing.md")
	versions, _ := s.NoteVersions(ctx, "pricing.md")
	if note.Content != "The Pro plan is 36 USD.\n" || versions[0].SavedBy != "librarian, accepted by Alex" {
		t.Fatalf("note %+v, versions %+v", note, versions)
	}
	if _, err := s.DecideSuggestion(ctx, change.ID, false, u.ID, "Alex"); !errors.Is(err, ErrDecided) {
		t.Fatalf("deciding twice: %v", err)
	}
	if g, _ := s.DecideSuggestion(ctx, describe.ID, false, u.ID, "Alex"); g.Status != models.SuggestionDeclined {
		t.Fatalf("declined %+v", g)
	}
	if files, _ := s.Memory(ctx); files[1].Name != "brand.pdf" || files[1].Description != "Logo and colors" {
		t.Fatalf("a declined description changed the file: %+v", files[1])
	}
	del, _ := s.AddSuggestion(ctx, models.Suggestion{Name: "pricing.md", Kind: models.SuggestDelete, Reason: "Old."})
	s.DecideSuggestion(ctx, del.ID, true, u.ID, "Alex")
	if _, err := s.MemoryNote(ctx, "pricing.md"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a note deleted by a suggestion: %v", err)
	}
	if all, _ := s.Suggestions(ctx, "", 50); len(all) != 4 || all[3].Status != models.SuggestionReplaced {
		t.Fatalf("all suggestions %+v", all)
	}
}
