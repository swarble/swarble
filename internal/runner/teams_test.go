package runner

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/swarble/swarble/internal/models"
)

func TestHandOver(t *testing.T) {
	ctx := context.Background()
	st, q, agents := office(t, "Writer", "Analyst", "Checker")
	w, an, ch := agents[0], agents[1], agents[2]
	whole := func(to, task string) passing { return passing{Kind: models.HandoffWhole, Colleague: to, Task: task} }

	// Handed over by the agent a person asked: the colleague's reply is the
	// answer, and nothing goes back.
	root, _ := st.CreateRun(ctx, models.Run{AgentID: w.ID, UserID: 7, Prompt: "sum up May"})
	said, err := q.pass(ctx, root, w, whole(an.ID, "Sum up May."))
	if err != nil || !strings.Contains(said, "Handed over to Analyst") {
		t.Fatalf("hand over: %q, %v", said, err)
	}
	if _, err := q.pass(ctx, root, w, passing{Kind: models.HandoffPart, Colleague: ch.ID, Task: "check it"}); err == nil ||
		!strings.Contains(err.Error(), "You handed this task over to Analyst") {
		t.Fatalf("passing more after a hand-over: %v", err)
	}
	took := lastRunOf(t, st, an.ID)
	if took.GivenBy != w.ID || took.GivenAs != models.HandoffWhole || took.ParentID != root.ID {
		t.Fatalf("the run handed over: %+v", took)
	}
	if p := taskPrompt(took, nil, "Writer", "/data/files"); !strings.Contains(p, "hands you a task it was on") || !strings.Contains(p, "Your reply is the answer to the task") {
		t.Fatalf("the prompt of a hand-over:\n%s", p)
	}
	ended(t, st, root, models.StatusDone, "Handed it to Analyst.", false)
	ended(t, st, took, models.StatusDone, "May came to 42.", false)
	q.settleHandoffs(ctx)
	list, _ := st.Handoffs(ctx, root.ID)
	if len(list) != 1 || list[0].Status != models.HandoffBack || list[0].BackRun != 0 || list[0].Depth != 0 || list[0].Answer != "May came to 42." {
		t.Fatalf("the hand-over: %+v", list)
	}
	if last := lastRunOf(t, st, w.ID); last.ID != root.ID {
		t.Fatalf("something went back to the writer: %+v", last)
	}

	// Handed over by a colleague given a part: what came of it goes back.
	root, _ = st.CreateRun(ctx, models.Run{AgentID: w.ID, UserID: 7, Prompt: "write up June"})
	if _, err := q.pass(ctx, root, w, passing{Kind: models.HandoffPart, Colleague: an.ID, Task: "Sum up June."}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.pass(ctx, root, w, whole(ch.ID, "Write up June.")); err == nil || !strings.Contains(err.Error(), "You wait for what you passed") {
		t.Fatalf("a hand-over while waiting: %v", err)
	}
	root = ended(t, st, root, models.StatusDone, "Gave it out.", false)
	part := lastRunOf(t, st, an.ID)
	if _, err := q.pass(ctx, part, an, whole(ch.ID, "Sum up June: it's checking work.")); err != nil {
		t.Fatal(err)
	}
	ended(t, st, part, models.StatusDone, "Handed it to Checker.", false)
	ended(t, st, lastRunOf(t, st, ch.ID), models.StatusDone, "June came to 7.", false, "june.md")
	for range 3 {
		q.settleHandoffs(ctx)
	}
	back := lastRunOf(t, st, w.ID)
	if back.ParentID != root.ID || !strings.Contains(back.Prompt, "(Analyst handed it over to Checker, whose answer this is.)\n\nJune came to 7.") {
		t.Fatalf("what went back:\n%+v", back)
	}
	list, _ = st.Handoffs(ctx, root.ID)
	if len(list) != 2 || list[1].Depth != 1 || list[0].Status != models.HandoffBack || list[1].Status != models.HandoffBack {
		t.Fatalf("the work: %+v", list)
	}
}

func TestAskColleague(t *testing.T) {
	ctx := context.Background()
	st, q, agents := office(t, "Writer", "Analyst", "Checker")
	w, an, ch := agents[0], agents[1], agents[2]
	ask := func(to, question string) passing {
		return passing{Kind: models.HandoffQuestion, Colleague: to, Task: question}
	}

	root, _ := st.CreateRun(ctx, models.Run{AgentID: w.ID, UserID: 7, Prompt: "write up May"})
	for _, to := range []models.Agent{an, ch} {
		if _, err := q.pass(ctx, root, w, passing{Kind: models.HandoffPart, Colleague: to.ID, Task: "Sum up the month."}); err != nil {
			t.Fatal(err)
		}
	}
	root = ended(t, st, root, models.StatusDone, "Gave it out.", false)
	part := lastRunOf(t, st, an.ID)

	// The analyst asks the writer, which waits for it, what it meant; not
	// the checker, which works on its own part.
	if _, err := q.pass(ctx, part, an, ask(ch.ID, "Which month?")); err == nil || !strings.Contains(err.Error(), "working on its own part") {
		t.Fatalf("asking a colleague at work: %v", err)
	}
	said, err := q.pass(ctx, part, an, ask(w.ID, "Which month: May 2026?"))
	if err != nil || !strings.Contains(said, "Asked Writer") {
		t.Fatalf("ask: %q, %v", said, err)
	}
	part = ended(t, st, part, models.StatusDone, "Asked Writer which month.", false)
	answering := lastRunOf(t, st, w.ID)
	if answering.GivenBy != an.ID || answering.GivenAs != models.HandoffQuestion || answering.ParentID != root.ID {
		t.Fatalf("the question's run: %+v", answering)
	}
	if p := taskPrompt(answering, nil, "Analyst", "/data/files"); !strings.Contains(p, "asks you a question") || !strings.Contains(p, "don't do its task") {
		t.Fatalf("the prompt of a question:\n%s", p)
	}
	// One question at a time, and an agent answering passes no work.
	if _, err := q.pass(ctx, lastRunOf(t, st, ch.ID), ch, ask(w.ID, "Which year?")); err == nil || !strings.Contains(err.Error(), "answering another question") {
		t.Fatalf("a second question: %v", err)
	}
	if _, err := q.pass(ctx, answering, w, passing{Kind: models.HandoffPart, Colleague: ch.ID, Task: "find out"}); err == nil ||
		!strings.Contains(err.Error(), "You are answering Analyst's question") {
		t.Fatalf("passing work while answering: %v", err)
	}

	// The answer goes back to the analyst; its part only once it is done.
	ended(t, st, answering, models.StatusDone, "Yes, May 2026.", false)
	q.settleHandoffs(ctx)
	back := lastRunOf(t, st, an.ID)
	if back.ID == part.ID || !strings.Contains(back.Prompt, "Your colleague Writer answered your question.") || !strings.Contains(back.Prompt, "Yes, May 2026.") {
		t.Fatalf("the answer back: %+v", back)
	}
	if last := lastRunOf(t, st, w.ID); last.ID != answering.ID {
		t.Fatalf("the part went back too soon: %+v", last)
	}
	ended(t, st, back, models.StatusDone, "May 2026 came to 42.", false)
	ended(t, st, lastRunOf(t, st, ch.ID), models.StatusDone, "Checked.", false)
	q.settleHandoffs(ctx)
	if last := lastRunOf(t, st, w.ID); !strings.Contains(last.Prompt, "May 2026 came to 42.") {
		t.Fatalf("the part's answer: %+v", last)
	}
}

func TestTeams(t *testing.T) {
	ctx := context.Background()
	st, q, agents := office(t, "Lead", "Researcher", "Outsider")
	lead, re, out := agents[0], agents[1], agents[2]
	lead.Manager = true
	lead, _ = st.UpdateAgent(ctx, lead)
	re.ReportsTo = lead.ID
	re, _ = st.UpdateAgent(ctx, re)

	// What it is told: its team, or its manager.
	others, _ := q.colleagues(ctx, lead.ID)
	if p := systemPrompt(lead, briefing{colleagues: others}); !strings.Contains(p, "researcher: Researcher (Content writer), on your team") ||
		!strings.Contains(p, "# Your team") || !strings.Contains(p, "your team, those who report to you: Researcher.") ||
		!strings.Contains(p, "even a step you could do yourself") {
		t.Fatalf("the manager is told:\n%s", p)
	}
	others, _ = q.colleagues(ctx, re.ID)
	if p := systemPrompt(re, briefing{colleagues: others}); !strings.Contains(p, "lead: Lead (Content writer), your manager") ||
		!strings.Contains(p, "Your manager is Lead.") || strings.Contains(p, "# Your team") {
		t.Fatalf("its team is told:\n%s", p)
	}

	// Work for its team counts apart from the task's ten.
	root, _ := st.CreateRun(ctx, models.Run{AgentID: lead.ID, Prompt: "a long task"})
	fill := func(to string, n int) {
		for range n {
			st.GiveWork(ctx, models.Handoff{RootID: root.ID, FromRun: root.ID, FromAgent: lead.ID, ToAgent: to, Depth: 1, Task: "x"}, models.Run{AgentID: to, Prompt: "x"})
		}
		list, _ := st.Handoffs(ctx, root.ID)
		var ids []int64
		for _, h := range list {
			ids = append(ids, h.ID)
		}
		st.StopHandoffs(ctx, ids)
	}
	fill(out.ID, models.MaxHandoffs)
	if _, err := q.pass(ctx, root, lead, passing{Kind: models.HandoffPart, Colleague: out.ID, Task: "more"}); err == nil || !strings.Contains(err.Error(), "had 10 pieces") {
		t.Fatalf("an eleventh piece outside the team: %v", err)
	}
	if _, err := q.pass(ctx, root, lead, passing{Kind: models.HandoffPart, Colleague: re.ID, Task: "research it"}); err != nil {
		t.Fatalf("work for its team: %v", err)
	}
	fill(re.ID, models.MaxTeamHandoffs-1)
	if _, err := q.pass(ctx, root, lead, passing{Kind: models.HandoffPart, Colleague: re.ID, Task: "again"}); err == nil || !strings.Contains(err.Error(), "as many as a manager may") {
		t.Fatalf("a 31st piece for its team: %v", err)
	}
}

func TestBudgets(t *testing.T) {
	ctx := context.Background()
	st, q, agents := office(t, "Writer", "Analyst")
	w, an := agents[0], agents[1]
	spend := func(agent string, cost float64) {
		r, _ := st.CreateRun(ctx, models.Run{AgentID: agent, Prompt: "x"})
		st.StartRun(ctx, r.ID)
		r.Status, r.CostUSD = models.StatusDone, cost
		st.FinishRun(ctx, r, asks(r))
	}
	if left, used, err := q.budgetLeft(ctx, w); left != -1 || used != nil || err != nil {
		t.Fatalf("no budget: %v, %v, %v", left, used, err)
	}
	spend(w.ID, 1.5)
	spend(an.ID, 2)
	w.Budget = 5
	if left, used, err := q.budgetLeft(ctx, w); left != 3.5 || used != nil || err != nil {
		t.Fatalf("its own budget: %v, %v, %v", left, used, err)
	}
	st.SetBudget(ctx, 4)
	if left, used, err := q.budgetLeft(ctx, w); left != 0.5 || used != nil || err != nil {
		t.Fatalf("the company's budget, which leaves less: %v, %v, %v", left, used, err)
	}
	spend(an.ID, 0.5)
	if _, used, err := q.budgetLeft(ctx, w); err != nil || used == nil || !strings.Contains(used.Error(), "The company has used its budget for "+time.Now().Month().String()) ||
		!strings.Contains(used.Error(), "$4.00 of $4.00") {
		t.Fatalf("the company's used up: %v, %v", used, err)
	}
	st.SetBudget(ctx, 0)
	an.Budget = 2.5
	an, _ = st.UpdateAgent(ctx, an)
	if _, used, err := q.budgetLeft(ctx, an); err != nil || used == nil || !strings.Contains(used.Error(), "Analyst has used its budget") {
		t.Fatalf("its own used up: %v, %v", used, err)
	}
	root, _ := st.CreateRun(ctx, models.Run{AgentID: w.ID, Prompt: "write it"})
	if _, err := q.pass(ctx, root, w, passing{Kind: models.HandoffPart, Colleague: an.ID, Task: "sum it"}); err == nil || !strings.Contains(err.Error(), "Analyst can't work now") {
		t.Fatalf("work for an agent out of budget: %v", err)
	}

	// Claude Code stops once it has spent what is left.
	if args := strings.Join(claudeArgs(Job{Agent: w, MaxCost: 3.456}, ""), " "); !strings.Contains(args, "--max-budget-usd=3.45") {
		t.Fatalf("args: %s", args)
	}
	if args := strings.Join(claudeArgs(Job{Agent: w}, ""), " "); strings.Contains(args, "--max-budget-usd") {
		t.Fatalf("args without a budget: %s", args)
	}
	res := readClaudeLine([]byte(`{"type":"result","subtype":"error_max_budget_usd","is_error":false,"total_cost_usd":3.5}`), "", "en", func(string, string) {}, &usage{})
	if res == nil || !res.IsError || !strings.Contains(res.Text, "this month's budget") || res.CostUSD != 3.5 {
		t.Fatalf("a run out of budget: %+v", res)
	}
}

// A run doesn't start once its agent's budget is used up.
func TestBudgetStopsRuns(t *testing.T) {
	ctx := context.Background()
	st, q := start(t, NewClaude(fakeTool(t, "claude", claudeDone)))
	a := writer
	a.Budget = 0.3
	a, _ = st.CreateAgent(ctx, a, "")
	first, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "draft a post"})
	q.Wake()
	waitFor(t, st, first.ID, models.StatusDone) // it costs 0.25
	if args := readFile(t, a.Workspace, "args.txt"); !strings.Contains(args, "--max-budget-usd=0.30") {
		t.Fatalf("args: %s", args)
	}
	second, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "and another"})
	q.Wake()
	waitFor(t, st, second.ID, models.StatusDone)
	third, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "one more"})
	q.Wake()
	if r := waitFor(t, st, third.ID, models.StatusFailed); !strings.Contains(r.Error, "Writer has used its budget for") || !strings.Contains(r.Error, "$0.50 of $0.30") {
		t.Fatalf("the run past the budget: %+v", r)
	}
}
