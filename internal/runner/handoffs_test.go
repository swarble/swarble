package runner

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/swarble/swarble/internal/integrations"
	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

// office opens a store with agents named names, and a queue on it that
// starts no run: the test runs them by hand.
func office(t *testing.T, names ...string) (*store.Store, *Queue, []models.Agent) {
	t.Helper()
	st, err := store.Open(t.TempDir(), "", fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	var agents []models.Agent
	for _, name := range names {
		a := writer
		a.Name = name
		a, err := st.CreateAgent(context.Background(), a, "")
		if err != nil {
			t.Fatal(err)
		}
		agents = append(agents, a)
	}
	return st, NewQueue(st, nil, nil), agents
}

// ended has run r end as the queue would: with status, its answer, whether
// it asks something, and the files it made.
func ended(t *testing.T, st *store.Store, r models.Run, status, result string, asking bool, made ...string) models.Run {
	t.Helper()
	ctx := context.Background()
	if ok, err := st.StartRun(ctx, r.ID); !ok || err != nil {
		t.Fatalf("start run %d: %v, %v", r.ID, ok, err)
	}
	r.Status, r.SessionID, r.Asking, r.Made = status, "s"+r.AgentID, asking, made
	if status == models.StatusFailed {
		r.Error = result
	} else {
		r.Result = result
	}
	if err := st.FinishRun(ctx, r, asks(r)); err != nil {
		t.Fatal(err)
	}
	r, _ = st.Run(ctx, r.ID)
	return r
}

// lastRunOf returns agent's newest run.
func lastRunOf(t *testing.T, st *store.Store, agent string) models.Run {
	t.Helper()
	last, err := st.LastRuns(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return last[agent]
}

func TestGiveWork(t *testing.T) {
	ctx := context.Background()
	st, q, agents := office(t, "Writer", "Analyst", "Checker", "Editor", "Designer", "Printer")
	w, an, ch, ed, de, pr := agents[0], agents[1], agents[2], agents[3], agents[4], agents[5]
	os.WriteFile(filepath.Join(st.FilesFolder(), "notes.md"), []byte("May: 40, 2"), 0o644)
	os.WriteFile(filepath.Join(w.Workspace, "scratch.md"), []byte("mine"), 0o644)
	root, _ := st.CreateRun(ctx, models.Run{AgentID: w.ID, UserID: 7, Prompt: "write up May's numbers"})

	for _, c := range []struct {
		in   passing
		want string
	}{
		{passing{Kind: models.HandoffPart, Colleague: "nobody", Task: "sum it"}, `There is no colleague "nobody"`},
		{passing{Kind: models.HandoffPart, Colleague: w.ID, Task: "sum it"}, "You can't give work to yourself"},
		{passing{Kind: models.HandoffPart, Colleague: an.ID, Task: "  "}, "Write the task"},
		{passing{Kind: models.HandoffPart, Colleague: an.ID, Task: "sum it", Skill: "sums"}, `Analyst has no skill "sums"`},
		{passing{Kind: models.HandoffPart, Colleague: an.ID, Task: "sum it", Files: []string{"june.md"}}, "There is no file june.md in the company's files folder"},
		// A file of its workspace, which only it sees, goes in the company's files first.
		{passing{Kind: models.HandoffPart, Colleague: an.ID, Task: "sum it", Files: []string{filepath.Join(w.Workspace, "scratch.md")}}, "put one of your workspace there first"},
		{passing{Kind: models.HandoffPart, Colleague: an.ID, Task: "sum it", Files: []string{"../swarble.db"}}, "There is no file ../swarble.db"},
	} {
		if _, err := q.pass(ctx, root, w, c.in); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("give %+v: %v, want %q", c.in, err, c.want)
		}
	}

	// By name, with one of the company's files, which it reads where it is.
	said, err := q.pass(ctx, root, w, passing{Kind: models.HandoffPart, Colleague: "analyst", Task: "Sum up May.", Files: []string{"./notes.md"}})
	if err != nil || !strings.Contains(said, "Given to Analyst") {
		t.Fatalf("give: %q, %v", said, err)
	}
	given := lastRunOf(t, st, an.ID)
	if given.ParentID != root.ID || given.GivenBy != w.ID || given.UserID != 7 || given.Prompt != "Sum up May." ||
		!slices.Equal(given.Files, []string{"notes.md"}) {
		t.Fatalf("the run given: %+v", given)
	}
	if _, err := os.Stat(filepath.Join(an.Workspace, "uploads")); err == nil {
		t.Fatal("the file was copied into the colleague's workspace")
	}
	// Not twice to the same colleague, nor back to one that waits.
	if _, err := q.pass(ctx, root, w, passing{Kind: models.HandoffPart, Colleague: an.ID, Task: "and June"}); err == nil || !strings.Contains(err.Error(), "already on a part") {
		t.Fatalf("given twice: %v", err)
	}
	if _, err := q.pass(ctx, given, an, passing{Kind: models.HandoffPart, Colleague: w.ID, Task: "which month?"}); err == nil || !strings.Contains(err.Error(), "Writer is already on a part") {
		t.Fatalf("given back to the one that waits: %v", err)
	}

	// Three steps from what a person started, at most.
	from := given
	for _, to := range []models.Agent{ch, ed} {
		if _, err := q.pass(ctx, from, agentOf(t, st, from.AgentID), passing{Kind: models.HandoffPart, Colleague: to.ID, Task: "check it"}); err != nil {
			t.Fatalf("give to %s: %v", to.Name, err)
		}
		from = lastRunOf(t, st, to.ID)
	}
	list, _ := st.Handoffs(ctx, root.ID)
	if len(list) != 3 || list[2].Depth != 3 {
		t.Fatalf("handoffs %+v", list)
	}
	if _, err := q.pass(ctx, from, ed, passing{Kind: models.HandoffPart, Colleague: de.ID, Task: "draw it"}); err == nil || !strings.Contains(err.Error(), "passed through 3 agents") {
		t.Fatalf("a fourth step: %v", err)
	}

	// Ten pieces of work a task, at most.
	other, _ := st.CreateRun(ctx, models.Run{AgentID: w.ID, Prompt: "the yearly report"})
	for range models.MaxHandoffs {
		st.GiveWork(ctx, models.Handoff{RootID: other.ID, FromRun: other.ID, FromAgent: w.ID, ToAgent: de.ID, Depth: 1, Task: "x", Status: models.HandoffBack},
			models.Run{AgentID: de.ID, Prompt: "x"})
	}
	if _, err := q.pass(ctx, other, w, passing{Kind: models.HandoffPart, Colleague: pr.ID, Task: "print it"}); err == nil || !strings.Contains(err.Error(), "had 10 pieces of work") {
		t.Fatalf("an eleventh piece: %v", err)
	}
}

// agentOf returns agent id.
func agentOf(t *testing.T, st *store.Store, id string) models.Agent {
	t.Helper()
	a, err := st.Agent(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestSettleHandoffs(t *testing.T) {
	ctx := context.Background()
	st, q, agents := office(t, "Writer", "Analyst", "Checker", "Editor", "Designer")
	w, an, ch, ed, de := agents[0], agents[1], agents[2], agents[3], agents[4]
	root, _ := st.CreateRun(ctx, models.Run{AgentID: w.ID, UserID: 7, Prompt: "write up May's numbers"})
	root = ended(t, st, root, models.StatusDone, "Gave the numbers out.", false)
	for _, to := range []models.Agent{an, ch} {
		if _, err := q.pass(ctx, root, w, passing{Kind: models.HandoffPart, Colleague: to.ID, Task: "look at May"}); err != nil {
			t.Fatal(err)
		}
	}
	waits := func(want bool) {
		t.Helper()
		q.settleHandoffs(ctx)
		if last := lastRunOf(t, st, w.ID); (last.ID == root.ID) != want {
			t.Fatalf("the writer's last run: %+v, want it to wait: %v", last, want)
		}
	}
	waits(true) // they haven't started

	os.MkdirAll(filepath.Join(st.FilesFolder(), "reports"), 0o770)
	os.WriteFile(filepath.Join(st.FilesFolder(), "reports", "sum.md"), []byte("42"), 0o644)
	ended(t, st, lastRunOf(t, st, an.ID), models.StatusDone, "The sum is 42.", false, "reports/sum.md", "gone.md")
	waits(true) // the checker isn't done
	question := ended(t, st, lastRunOf(t, st, ch.ID), models.StatusDone, "Which May?", true)
	waits(true) // the checker asks the people
	st.AnswerInWords(ctx, question.ParentID, ch.ID, "May 2026", 7)
	answer, _ := st.CreateRun(ctx, models.Run{AgentID: ch.ID, UserID: 7, ParentID: question.ParentID, Prompt: "May 2026"})
	waits(true)
	ended(t, st, answer, models.StatusFailed, "It ran out of time.", false)
	waits(false)

	back := lastRunOf(t, st, w.ID)
	if back.ParentID != root.ID || back.UserID != 7 || back.Status != models.StatusQueued || !slices.Equal(back.BackFrom, []string{an.ID, ch.ID}) {
		t.Fatalf("the run that takes the work back: %+v", back)
	}
	for _, want := range []string{"What you passed your colleagues is back.", "# Analyst", "The sum is 42.",
		"The files it made, in the company's files:\n- " + filepath.Join(q.filesFolder(), "reports", "sum.md"),
		"# Checker", "Checker couldn't finish it: It ran out of time.", "Go on with the task"} {
		if !strings.Contains(back.Prompt, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, back.Prompt)
		}
	}
	if strings.Contains(back.Prompt, "gone.md") {
		t.Errorf("the prompt names a file deleted since:\n%s", back.Prompt)
	}
	if list, _ := st.Handoffs(ctx, root.ID); len(list) != 2 || !slices.Equal(list[0].Made, []string{"reports/sum.md"}) {
		t.Errorf("the handoffs: %+v", list)
	}
	if waiting, _ := st.Waiting(ctx); len(waiting) != 0 {
		t.Fatalf("still waiting: %+v", waiting)
	}
	q.settleHandoffs(ctx)
	if again := lastRunOf(t, st, w.ID); again.ID != back.ID {
		t.Fatalf("given back twice: %+v", again)
	}

	// Work whose colleague is removed ends; so does work stopped before it
	// started.
	back = ended(t, st, back, models.StatusDone, "Here is May.", false)
	for _, to := range []models.Agent{ed, de} {
		if _, err := q.pass(ctx, back, w, passing{Kind: models.HandoffPart, Colleague: to.ID, Task: "polish it"}); err != nil {
			t.Fatal(err)
		}
	}
	st.DeleteAgent(ctx, ed.ID)
	st.StopQueuedRun(ctx, lastRunOf(t, st, de.ID).ID)
	q.settleHandoffs(ctx)
	last := lastRunOf(t, st, w.ID)
	if !strings.Contains(last.Prompt, ed.ID+" left the office before it was done") || !strings.Contains(last.Prompt, "Someone in the office stopped Designer") {
		t.Fatalf("the run that takes it back:\n%s", last.Prompt)
	}
}

func TestHandoffRun(t *testing.T) {
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("the stand-in for Claude Code gives work with curl")
	}
	ctx := context.Background()
	// The stand-in gives the analyst work when its task says GIVE, takes
	// the answer back when it says so, and sums up otherwise.
	st, q := start(t, NewClaude(fakeTool(t, "claude", `
cat args.txt >> all-args.txt
if grep -q GIVE prompt.txt; then
  for a in "$@"; do case "$a" in --mcp-config=*) cfg="${a#--mcp-config=}";; esac; done
  url=$(sed -E 's/.*"swarble":\{[^}]*"url":"([^"]+)".*/\1/' "$cfg")
  curl -s -X POST -H 'Content-Type: application/json' -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"give_work","arguments":{"colleague":"analyst","task":"Sum up the numbers in notes.md.","files":["notes.md"]}}}' "$url" > give.json
  text="Gave the numbers to Analyst. <waiting-for-answer/>"
elif grep -q "is back" prompt.txt; then
  text="May came to 42."
else
  echo 42 > sum.md
  text="The sum is 42."
fi
echo '{"type":"system","subtype":"init","session_id":"s-'$$'"}'
echo '{"type":"result","subtype":"success","is_error":false,"result":"'"$text"'","session_id":"s-'$$'","total_cost_usd":0.1}'`)))
	h, err := integrations.Listen()
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	q.ServeIntegrations(h)

	w, _ := st.CreateAgent(ctx, writer, "")
	an := writer
	an.Name, an.Title = "Analyst", "Sums things up"
	an, _ = st.CreateAgent(ctx, an, "")
	os.WriteFile(filepath.Join(st.FilesFolder(), "notes.md"), []byte("40, 2"), 0o644)
	root, _ := st.CreateRun(ctx, models.Run{AgentID: w.ID, Prompt: "GIVE the numbers to the analyst, then write up May"})
	q.Wake()

	root = waitFor(t, st, root.ID, models.StatusDone)
	if root.Asking || root.Result != "Gave the numbers to Analyst." {
		t.Fatalf("a run that gave work asks the people: %+v", root) // it waits for its colleague
	}
	if !strings.Contains(readFile(t, w.Workspace, "give.json"), "Given to Analyst") {
		t.Fatalf("the tool said: %s", readFile(t, w.Workspace, "give.json"))
	}
	given := waitFor(t, st, lastRunOf(t, st, an.ID).ID, models.StatusDone)
	if given.ParentID != root.ID || given.GivenBy != w.ID || given.Result != "The sum is 42." {
		t.Fatalf("the analyst's run: %+v", given)
	}
	prompt := readFile(t, an.Workspace, "prompt.txt")
	for _, want := range []string{"Your colleague Writer gives you a part of a task", "Sum up the numbers in notes.md.",
		"The files given with this task, in the company's files:\n- " + filepath.Join(q.filesFolder(), "notes.md"), "Your reply goes back to Writer"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the analyst's task lacks %q:\n%s", want, prompt)
		}
	}

	back := lastRunOf(t, st, w.ID)
	for deadline := time.Now().Add(10 * time.Second); back.ID == root.ID && time.Now().Before(deadline); back = lastRunOf(t, st, w.ID) {
		time.Sleep(20 * time.Millisecond)
	}
	back = waitFor(t, st, back.ID, models.StatusDone)
	if back.ParentID != root.ID || !slices.Equal(back.BackFrom, []string{an.ID}) || back.Result != "May came to 42." {
		t.Fatalf("the run that took the work back: %+v", back)
	}
	args := readFile(t, w.Workspace, "all-args.txt")
	for _, want := range []string{"# Your colleagues", an.ID + ": Analyst (Sums things up)", "mcp__swarble", "--resume=" + root.SessionID} {
		if !strings.Contains(args, want) {
			t.Errorf("the writer's runs lack %q", want)
		}
	}
	if strings.Contains(readFile(t, an.Workspace, "all-args.txt"), "--resume") {
		t.Error("the analyst continued the writer's session")
	}
	if list, _ := st.Handoffs(ctx, root.ID); len(list) != 1 || list[0].Status != models.HandoffBack || list[0].BackRun != back.ID {
		t.Fatalf("handoffs %+v", list)
	}
}

func TestStopHandoffs(t *testing.T) {
	ctx := context.Background()
	st, q, agents := office(t, "Writer", "Analyst", "Checker", "Designer")
	w, an, ch, de := agents[0], agents[1], agents[2], agents[3]
	root, _ := st.CreateRun(ctx, models.Run{AgentID: w.ID, UserID: 7, Prompt: "write up May's numbers"})
	root = ended(t, st, root, models.StatusDone, "Gave it out.", false)
	for _, to := range []models.Agent{an, de} {
		if _, err := q.pass(ctx, root, w, passing{Kind: models.HandoffPart, Colleague: to.ID, Task: "look at May"}); err != nil {
			t.Fatal(err)
		}
	}
	analyst := lastRunOf(t, st, an.ID)
	if _, err := q.pass(ctx, analyst, an, passing{Kind: models.HandoffPart, Colleague: ch.ID, Task: "check the sum"}); err != nil {
		t.Fatal(err)
	}
	checker := lastRunOf(t, st, ch.ID)

	// Stopping the analyst stops what it gave the checker, which goes back
	// to nobody; the analyst's own work goes back to the writer, stopped.
	if ok, err := q.Stop(ctx, analyst.ID); !ok || err != nil {
		t.Fatalf("stop: %v, %v", ok, err)
	}
	if r, _ := st.Run(ctx, checker.ID); r.Status != models.StatusStopped {
		t.Fatalf("the checker's run: %+v", r)
	}
	list, _ := st.Handoffs(ctx, root.ID)
	if list[0].Status != models.HandoffOpen || list[1].Status != models.HandoffOpen || list[2].Status != models.HandoffStopped {
		t.Fatalf("handoffs %+v", list)
	}
	q.settleHandoffs(ctx)
	if last := lastRunOf(t, st, an.ID); last.ID != analyst.ID {
		t.Fatalf("work went back to the analyst: %+v", last)
	}
	ended(t, st, lastRunOf(t, st, de.ID), models.StatusDone, "A chart.", false)
	q.settleHandoffs(ctx)
	back := lastRunOf(t, st, w.ID)
	if !slices.Equal(back.BackFrom, []string{an.ID, de.ID}) || !strings.Contains(back.Prompt, "Someone in the office stopped Analyst") {
		t.Fatalf("the run that takes the work back: %+v", back)
	}

	// Stopping the post stops all that goes on in it, and nothing goes back.
	back = ended(t, st, back, models.StatusDone, "Here is May.", false)
	if _, err := q.pass(ctx, back, w, passing{Kind: models.HandoffPart, Colleague: an.ID, Task: "one more look"}); err != nil {
		t.Fatal(err)
	}
	if ok, err := q.StopPost(ctx, root.ID); !ok || err != nil {
		t.Fatalf("stop the post: %v, %v", ok, err)
	}
	if r := lastRunOf(t, st, an.ID); r.Status != models.StatusStopped {
		t.Fatalf("the analyst's run: %+v", r)
	}
	q.settleHandoffs(ctx)
	if last := lastRunOf(t, st, w.ID); last.ID != back.ID {
		t.Fatalf("work went back after the post was stopped: %+v", last)
	}
	if waiting, _ := st.Waiting(ctx); len(waiting) != 0 {
		t.Fatalf("still waiting: %+v", waiting)
	}
	if ok, _ := q.StopPost(ctx, root.ID); ok {
		t.Fatal("stopped a post with nothing going on")
	}

	// A run that was stopped gives no more work.
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	srv := q.officeTools(stopped, back, Job{Agent: w}, true, false)
	if _, err := srv.Call(ctx, "give_work", []byte(`{"colleague":"`+de.ID+`","task":"draw it"}`)); err == nil || !strings.Contains(err.Error(), "was stopped") {
		t.Fatalf("give from a stopped run: %v", err)
	}
}

// A colleague's question that someone cancels ends its part: the work goes
// back, saying so.
func TestCancelledQuestionGoesBack(t *testing.T) {
	ctx := context.Background()
	st, q, agents := office(t, "Writer", "Analyst")
	w, an := agents[0], agents[1]
	root, _ := st.CreateRun(ctx, models.Run{AgentID: w.ID, UserID: 7, Prompt: "write up May's numbers"})
	root = ended(t, st, root, models.StatusDone, "Gave the numbers out.", false)
	if _, err := q.pass(ctx, root, w, passing{Kind: models.HandoffPart, Colleague: an.ID, Task: "sum May"}); err != nil {
		t.Fatal(err)
	}
	asked := ended(t, st, lastRunOf(t, st, an.ID), models.StatusDone, "Which May?", true)
	q.settleHandoffs(ctx)
	if last := lastRunOf(t, st, w.ID); last.ID != root.ID {
		t.Fatalf("the writer took the work back while its colleague waits for an answer: %+v", last)
	}
	qs, _ := st.ConversationQuestions(ctx, root.ID, an.ID)
	if len(qs) != 1 || qs[0].RunID != asked.ID {
		t.Fatalf("questions %+v", qs)
	}
	st.CancelQuestion(ctx, qs[0].ID, 0)
	q.settleHandoffs(ctx)
	back := lastRunOf(t, st, w.ID)
	if back.ID == root.ID || !strings.Contains(back.Prompt, "and it was cancelled: Analyst didn't finish") {
		t.Fatalf("the run that takes the work back: %+v", back)
	}
}
