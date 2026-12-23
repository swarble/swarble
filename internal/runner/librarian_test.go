package runner

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/swarble/swarble/internal/models"
)

func TestLibrarian(t *testing.T) {
	ctx := context.Background()
	st, q := start(t, NewClaude(fakeTool(t, "claude", claudeDone)))
	a := evalStore(t, st)
	st.SaveAgentMemory(ctx, a.ID, "- Customers in Germany pay by invoice, 14 days.")

	if _, err := q.ReviewMemory(ctx, 1); err == nil || !strings.Contains(err.Error(), "Pick the agent") {
		t.Fatalf("a review without an agent: %v", err)
	}
	// Due: the queue starts its review, and sets the next one a week on.
	st.SaveLibrarian(ctx, models.Librarian{On: true, AgentID: a.ID, NextAt: time.Now().UnixMilli() - 1, UserID: 1})
	q.Wake()
	var l models.Librarian
	for deadline := time.Now().Add(5 * time.Second); l.LastRunID == 0 && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		l, _ = st.Librarian(ctx)
	}
	if l.LastRunID == 0 || l.NextAt < time.Now().UnixMilli()+models.LibrarianEvery-60_000 {
		t.Fatalf("librarian after its time: %+v", l)
	}
	run := waitFor(t, st, l.LastRunID, models.StatusDone)
	if run.Purpose != models.PurposeLibrarian || run.UserID != 1 {
		t.Fatalf("the librarian's run %+v", run)
	}
	if got := readFile(t, a.Workspace, "prompt.txt"); !strings.HasPrefix(got, "Review the company memory now, as the office's librarian") {
		t.Fatalf("the librarian was asked %q", got)
	}

	srv := q.officeTools(ctx, run, Job{Agent: a}, false, true)
	call := func(name, args string) string {
		t.Helper()
		got, err := srv.Call(ctx, name, json.RawMessage(args))
		if err != nil {
			return "error: " + err.Error()
		}
		return got.(string)
	}
	// A file nobody described gets its description at once.
	if got := call("describe_memory_file", `{"name":"Fiyat listesi 2027.csv","description":"Prices of our notebooks in TL, 2027"}`); got != "Described Fiyat listesi 2027.csv." {
		t.Fatalf("describe: %s", got)
	}
	// One a person described gets a suggestion.
	st.DescribeMemoryFile(ctx, "Brand guide.pdf", "Ours", "")
	if got := call("describe_memory_file", `{"name":"Brand guide.pdf","description":"Logo, colors and type"}`); !strings.Contains(got, "suggestion") {
		t.Fatalf("describe a described file: %s", got)
	}
	if got := call("read_agent_memories", `{}`); !strings.Contains(got, "# Writer (writer)") || !strings.Contains(got, "pay by invoice") {
		t.Fatalf("read_agent_memories: %s", got)
	}
	if got := call("suggest_note", `{"name":"payments.md","content":"# Payments\n\nCustomers in Germany pay by invoice, in 14 days.","reason":"Writer learned it."}`); !strings.HasPrefix(got, "Suggested") {
		t.Fatalf("suggest_note: %s", got)
	}
	if got := call("suggest_delete", `{"name":"toplanti-notlari-2026.md","reason":"Meeting notes, not memory."}`); !strings.HasPrefix(got, "Suggested") {
		t.Fatalf("suggest_delete: %s", got)
	}
	for name, args := range map[string]string{
		"suggest_note":         `{"name":"Bad Name","content":"x","reason":"y"}`,
		"suggest_delete":       `{"name":"missing.md","reason":"y"}`,
		"describe_memory_file": `{"name":"about-us.md","description":"a note"}`,
	} {
		if got := call(name, args); !strings.HasPrefix(got, "error:") {
			t.Errorf("%s %s: %s", name, args, got)
		}
	}
	open, _ := st.Suggestions(ctx, models.SuggestionOpen, 50)
	if len(open) != 3 || open[0].Kind != models.SuggestDelete || open[1].Name != "payments.md" || open[2].Kind != models.SuggestDescribe {
		t.Fatalf("suggestions %+v", open)
	}
	files, _ := st.Memory(ctx)
	for _, f := range files {
		if f.Name == "Fiyat listesi 2027.csv" && (f.Description == "" || f.DescribedBy != models.DescribedByLibrarian) {
			t.Fatalf("described file %+v", f)
		}
	}
}
