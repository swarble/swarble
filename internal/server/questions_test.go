package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

// finishAsking ends queued run r as an agent that asks qs would.
func finishAsking(t *testing.T, o *office, r models.Run, result string, qs []models.Question) models.Run {
	t.Helper()
	ctx := t.Context()
	if ok, err := o.st.StartRun(ctx, r.ID); err != nil || !ok {
		t.Fatalf("start run %d: %v", r.ID, err)
	}
	r.Status, r.Result, r.SessionID = models.StatusDone, result, "s1"
	if err := o.st.FinishRun(ctx, r, qs); err != nil {
		t.Fatal(err)
	}
	r, _ = o.st.Run(ctx, r.ID)
	return r
}

func TestQuestions(t *testing.T) {
	o := newOffice(t, testUI)
	ctx := t.Context()
	a, _ := o.st.CreateAgent(ctx, models.Agent{Name: "Writer", Runner: models.RunnerClaude, Provider: models.ProviderAnthropic}, "")
	run, _ := o.st.CreateRun(ctx, models.Run{AgentID: a.ID, UserID: o.alex.ID, Prompt: "Check the board"})
	plan := models.Question{To: o.sam.ID, Ref: "PROJ-1", Title: "Which plan?", Fields: []models.QuestionField{
		{Kind: models.FieldSingle, Options: []models.QuestionOption{{Label: "Pro"}, {Label: "Team", Recommended: true}}},
	}}
	date := models.Question{Ref: "PROJ-2", Title: "Which date?", Fields: []models.QuestionField{{Kind: models.FieldText}}}
	run = finishAsking(t, o, run, "I checked the board.", []models.Question{plan, date})
	if !run.Asking {
		t.Fatalf("run %+v, want it to wait for its answers", run)
	}

	// The office sees them: on the agent, and among the open questions.
	var agents []agentJSON
	o.do(o.member, "GET", "/api/agents", "", &agents)
	if len(agents) != 1 || len(agents[0].Questions) != 2 || agents[0].Questions[0].ToName != "Sam Lee" || len(agents[0].Asking) != 1 {
		t.Fatalf("agents %+v", agents)
	}
	var open []models.Question
	if o.do(o.member, "GET", "/api/questions", "", &open); len(open) != 2 || open[0].Title != "Which plan?" || open[1].To != 0 {
		t.Fatalf("open questions %+v", open)
	}
	var post models.Run
	if o.do(o.member, "GET", fmt.Sprintf("/api/feed/%d", run.ID), "", &post); len(post.Questions) != 2 {
		t.Fatalf("post %+v, want its questions", post)
	}

	// A wrong answer is turned down; a right one goes to the agent as a
	// reply, and the other question still waits.
	answer := fmt.Sprintf("/api/questions/%d/answer", open[0].ID)
	if w := o.do(o.member, "POST", answer, `{"fields":[{"choices":["Gold"]}]}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("an answer that isn't a choice: status %d", w.Code)
	}
	var reply models.Run
	if w := o.do(o.member, "POST", answer, `{"fields":[{"choices":["Team"]}],"note":"For now."}`, &reply); w.Code != http.StatusCreated {
		t.Fatalf("answer: status %d: %s", w.Code, w.Body)
	}
	if reply.ParentID != run.ID || reply.AgentID != a.ID || reply.UserID != o.sam.ID || reply.Status != models.StatusQueued ||
		reply.Prompt != "Sam Lee answered your question “Which plan?” (PROJ-1):\n\nTeam\n\nNote: For now." {
		t.Fatalf("reply %+v", reply)
	}
	if w := o.do(o.member, "POST", answer, `{"fields":[{"choices":["Pro"]}]}`, nil); w.Code != http.StatusConflict {
		t.Fatalf("answering twice: status %d", w.Code)
	}
	if o.do(o.member, "GET", "/api/questions", "", &open); len(open) != 1 || open[0].Title != "Which date?" {
		t.Fatalf("open questions once one is answered %+v", open)
	}
	if run, _ = o.st.Run(ctx, run.ID); !run.Asking {
		t.Fatal("the run stopped waiting with a question still open")
	}

	// Cancelling the last one ends the post's work.
	if w := o.do(o.member, "POST", fmt.Sprintf("/api/questions/%d/cancel", open[0].ID), "", nil); w.Code != http.StatusOK {
		t.Fatalf("cancel: status %d: %s", w.Code, w.Body)
	}
	if r, _ := o.st.Run(ctx, reply.ID); r.Status != models.StatusStopped {
		t.Fatalf("the answer's run %+v, want it stopped with the post", r)
	}
	if o.do(o.member, "GET", "/api/questions", "", &open); len(open) != 0 {
		t.Fatalf("open questions once cancelled %+v", open)
	}
	if qs, _ := o.st.ConversationQuestions(ctx, run.ID, a.ID); qs[1].Status != models.QuestionCancelled || qs[1].ByName != "Sam Lee" {
		t.Fatalf("questions %+v", qs)
	}

	// A question answered in words: a reply on the post answers it.
	second, _ := o.st.CreateRun(ctx, models.Run{AgentID: a.ID, UserID: o.alex.ID, Prompt: "Draft it"})
	finishAsking(t, o, second, "Which tone?", []models.Question{{}})
	if w := o.do(o.member, "POST", fmt.Sprintf("/api/runs/%d/replies", second.ID), `{"prompt":"Friendly."}`, nil); w.Code != http.StatusCreated {
		t.Fatalf("reply: status %d: %s", w.Code, w.Body)
	}
	if qs, _ := o.st.ConversationQuestions(ctx, second.ID, a.ID); len(qs) != 1 || qs[0].Status != models.QuestionAnswered || qs[0].Answer != "Friendly." {
		t.Fatalf("a question answered in words %+v", qs)
	}
}

func TestMessages(t *testing.T) {
	o := newOffice(t, testUI)
	var m models.Message
	if w := o.do(o.admin, "POST", "/api/messages", `{"text":"  "}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("an empty message: status %d", w.Code)
	}
	if w := o.do(o.admin, "POST", "/api/messages", `{"text":"@sam can you look at the launch?"}`, &m); w.Code != http.StatusCreated ||
		m.UserName != "Alex Morgan" || len(m.Mentions) != 1 || m.Mentions[0] != o.sam.ID {
		t.Fatalf("message: status %d: %s", w.Code, w.Body)
	}
	o.do(o.member, "POST", "/api/messages", `{"text":"Sure."}`, nil)
	var list []models.Message
	if o.do(o.member, "GET", "/api/messages", "", &list); len(list) != 2 || list[0].Text != "Sure." {
		t.Fatalf("messages %+v", list)
	}
	if o.do(o.member, "GET", fmt.Sprintf("/api/messages?before=%d", list[0].CreatedAt), "", &list); len(list) > 1 {
		t.Fatalf("messages before the newest %+v", list)
	}
	if w := o.do(o.member, "DELETE", fmt.Sprintf("/api/messages/%d", m.ID), "", nil); w.Code != http.StatusForbidden {
		t.Fatalf("someone else's message deleted: status %d", w.Code)
	}
	if w := o.do(o.admin, "DELETE", fmt.Sprintf("/api/messages/%d", m.ID), "", nil); w.Code != http.StatusNoContent {
		t.Fatalf("own message deleted: status %d", w.Code)
	}
}

func TestUnread(t *testing.T) {
	o := newOffice(t, testUI)
	ctx := t.Context()
	a, _ := o.st.CreateAgent(ctx, models.Agent{Name: "Writer", Runner: models.RunnerClaude, Provider: models.ProviderAnthropic}, "")
	for _, text := range []string{"First draft.", "Second draft."} {
		r, _ := o.st.CreateRun(ctx, models.Run{AgentID: a.ID, UserID: o.alex.ID, Prompt: "Draft it"})
		finishAsking(t, o, r, text, nil)
	}
	unread := func(token string) *models.Unread {
		var agents []agentJSON
		o.do(token, "GET", "/api/agents", "", &agents)
		return agents[0].Unread
	}
	if u := unread(o.member); u == nil || u.Count != 2 || !strings.HasPrefix(u.Text, "First") {
		t.Fatalf("unread %+v", u)
	}
	if w := o.do(o.member, "POST", "/api/reads", `{"agent_id":"writer"}`, nil); w.Code != http.StatusNoContent {
		t.Fatalf("read: status %d", w.Code)
	}
	if u := unread(o.member); u != nil {
		t.Fatalf("unread once read %+v", u)
	}
	if u := unread(o.admin); u == nil || u.Count != 2 {
		t.Fatalf("someone else's unread %+v", u)
	}
	o.do(o.admin, "POST", "/api/reads", `{}`, nil)
	if u := unread(o.admin); u != nil {
		t.Fatalf("unread once all is read %+v", u)
	}
}

// TestAttention: GET /api/attention lists what waits for the person signed
// in, as Swarble for Mac's notifications say it, and how many for its badge.
func TestAttention(t *testing.T) {
	o := newOffice(t, testUI)
	ctx := t.Context()
	a, _ := o.st.CreateAgent(ctx, models.Agent{Name: "Writer", Runner: models.RunnerClaude, Provider: models.ProviderAnthropic}, "")
	for _, text := range []string{"First draft.", "Second draft."} {
		r, _ := o.st.CreateRun(ctx, models.Run{AgentID: a.ID, UserID: o.alex.ID, Prompt: "Draft it"})
		finishAsking(t, o, r, text, nil)
	}
	r, _ := o.st.CreateRun(ctx, models.Run{AgentID: a.ID, UserID: o.alex.ID, Prompt: "Pick a title"})
	finishAsking(t, o, r, "Which title?", []models.Question{{Title: "Which title?", About: "The newsletter's title."}})
	type answer struct {
		Badge int             `json:"badge"`
		Items []attentionItem `json:"items"`
	}
	var got answer
	if w := o.do(o.member, "GET", "/api/attention", "", &got); w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	if got.Badge != 4 || len(got.Items) != 2 {
		t.Fatalf("attention %+v", got)
	}
	q, u := got.Items[0], got.Items[1]
	if q.Title != "Writer asks everyone" || q.Body != "Which title?" || !strings.HasPrefix(q.ID, "question-") || !strings.HasPrefix(q.Link, "#/posts/") {
		t.Errorf("question %+v", q)
	}
	if u.Title != "Writer replied 3 times" || u.ID != "unread-"+a.ID || u.Count != 3 || !strings.HasPrefix(u.Body, "First") {
		t.Errorf("unread %+v", u)
	}
	// Once read, only the question waits; signed out, nothing.
	o.do(o.member, "POST", "/api/reads", `{}`, nil)
	if o.do(o.member, "GET", "/api/attention", "", &got); got.Badge != 1 || len(got.Items) != 1 {
		t.Errorf("once read %+v", got)
	}
	if w := o.do("", "GET", "/api/attention", "", nil); w.Code != http.StatusUnauthorized {
		t.Errorf("signed out: status %d", w.Code)
	}
}
