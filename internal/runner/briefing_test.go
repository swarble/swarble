package runner

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/integrations"
	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

func TestBudgetFor(t *testing.T) {
	for window, want := range map[int]models.MemoryBudget{
		200_000: {Window: 200_000, Total: 12 << 10, Company: 6 << 10, Agent: 3 << 10, Found: 3 << 10},
		32_000:  {Window: 32_000, Total: 4800, Company: 2400, Agent: 1200, Found: 1200},
		8_000:   {Window: 8_000, Total: 1200, Company: 600, Agent: 300, Found: 300},
	} {
		if got := models.BudgetFor(window); got != want {
			t.Errorf("BudgetFor(%d) = %+v, want %+v", window, got, want)
		}
	}
	for _, c := range []struct {
		agent models.Agent
		want  int
	}{
		{models.Agent{Provider: models.ProviderAnthropic}, 200_000},
		{models.Agent{Provider: models.ProviderAnthropic, Model: "opus[1m]"}, 1_000_000},
		{models.Agent{Provider: models.ProviderOpenAI, Model: "gpt-5.2"}, 128_000},
		{models.Agent{Provider: models.ProviderOllama, Model: "qwen3:8b"}, 32_000},
		{models.Agent{Provider: models.ProviderOllama, ContextWindow: 65_536}, 65_536},
	} {
		if got := c.agent.Window(); got != c.want {
			t.Errorf("%+v has a window of %d, want %d", c.agent, got, c.want)
		}
	}
}

func TestPlanCompany(t *testing.T) {
	yes, no := true, false
	note := func(name, text string, always *bool) models.MemoryFile {
		return models.MemoryFile{Name: name, Note: true, Content: text, Always: always}
	}
	notes := []models.MemoryFile{
		note("zeta.md", "# Zeta\n\nLast by name.", nil),
		note("about-us.md", "We make notebooks.", &yes),
		note("long.md", strings.Repeat("x", 3000), nil),
		note("private.md", "Only by its line.", &no),
	}
	files := []models.MemoryFile{{Name: "prices.pdf", Description: "Our prices"}, {Name: "logo.png"}}

	// Room for all: the "always" first, then the others that fit, by name,
	// and an index of the rest.
	full, index, more := planCompany(notes, files, 2000)
	if names := noteNames(full); names != "about-us.md zeta.md" {
		t.Fatalf("in full: %s", names)
	}
	if got := strings.Join(index, "\n"); got != "- long.md: "+strings.Repeat("x", 160)+"…\n- private.md: Only by its line.\n- logo.png\n- prices.pdf: Our prices" || more != 0 {
		t.Fatalf("index:\n%s\nmore %d", got, more)
	}
	// Plenty of room: still none of "always: false" in full.
	if full, _, _ := planCompany(notes, files, 100_000); noteNames(full) != "about-us.md long.md zeta.md" {
		t.Fatalf("in full with room: %s", noteNames(full))
	}
	// Little room: the index keeps the lines that fit, and says how many
	// it left out.
	full, index, more = planCompany(notes, files, 140)
	if noteNames(full) != "about-us.md" || strings.Join(index, "|") != "- private.md: Only by its line.|- zeta.md: Zeta|- logo.png" || more != 2 || companySize(full, index) > 140 {
		t.Fatalf("with little room: %v, %q, %d more", noteNames(full), index, more)
	}
}

func noteNames(notes []models.MemoryFile) string {
	var names []string
	for _, n := range notes {
		names = append(names, n.Name)
	}
	return strings.Join(names, " ")
}

func TestPlanAgentAndFound(t *testing.T) {
	memory := "- one\n- two\n- three\n- four"
	if got, cut := planAgent(memory, 100); got != memory || cut {
		t.Fatalf("a memory that fits: %q, %v", got, cut)
	}
	if got, cut := planAgent(memory, 16); got != "- one\n- two" || !cut {
		t.Fatalf("a memory cut where a line ends: %q, %v", got, cut)
	}
	hits := []models.MemoryHit{
		{Ref: "company:about-us.md", Title: "about-us.md", Text: "told in full already"},
		{Ref: "own:MEMORY.md", Title: "MEMORY.md", Text: "told already"},
		{Ref: "company:prices.md", Title: "prices.md", Text: "Pro is 29 USD."},
		{Ref: "company:long.md", Title: "long.md", Text: strings.Repeat("y", 5000)},
	}
	full := []models.MemoryFile{{Name: "about-us.md"}}
	found := planFound(hits, full, false, 1000)
	if len(found) != 2 || found[0].Ref != "company:prices.md" || len(found[1].Text) > 1000 {
		t.Fatalf("found %+v", found)
	}
	if found := planFound(hits, full, true, 1000); found[0].Ref != "own:MEMORY.md" {
		t.Fatalf("a MEMORY.md that was cut isn't found: %+v", found)
	}
}

// evalStore is a store with the test company's memory of the eval (see
// store's TestSearchEval), and an agent.
func evalStore(t *testing.T, st *store.Store) models.Agent {
	t.Helper()
	ctx := context.Background()
	dir := filepath.Join("..", "store", "testdata", "memory-eval", "memory")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		data, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		if strings.HasSuffix(e.Name(), ".md") {
			if err := os.WriteFile(filepath.Join(st.Folder(), "memory", e.Name()), data, 0o600); err != nil {
				t.Fatal(err)
			}
		} else if _, err := st.SaveMemoryFile(ctx, e.Name(), strings.NewReader(string(data))); err != nil {
			t.Fatal(err)
		}
	}
	a, err := st.CreateAgent(ctx, writer, "")
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// systemPromptOf returns what the fake claude of a run was told before its
// task, from its arguments.
func systemPromptOf(t *testing.T, a models.Agent) string {
	t.Helper()
	args := readFile(t, a.Workspace, "args.txt")
	_, after, ok := strings.Cut(args, "--append-system-prompt=")
	if !ok {
		t.Fatalf("no system prompt in:\n%s", args)
	}
	prompt, _, _ := strings.Cut(after, "\n--")
	return prompt
}

// TestHelloEval is the eval of what a greeting costs: with the test
// company's memory, 54 KB of notes that every run was told before the
// memory budget, "merhaba" is told no more of the memory than its budget,
// and a question is told what answers it.
func TestHelloEval(t *testing.T) {
	ctx := context.Background()
	st, q := start(t, NewClaude(fakeTool(t, "claude", claudeDone)))
	h, err := integrations.Listen()
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	q.ServeIntegrations(h)
	a := evalStore(t, st)

	notes, _, _ := st.MemoryForAgents(ctx)
	all := 0
	for _, n := range notes {
		all += len(n.Content)
	}
	run := func(prompt string) string {
		t.Helper()
		r, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: prompt})
		q.Wake()
		waitFor(t, st, r.ID, models.StatusDone)
		return systemPromptOf(t, a)
	}
	hello := run("merhaba")
	budget := models.BudgetFor(a.Window())
	company := section(hello, "# Company memory", "# Asking the people")
	t.Logf("notes: %d bytes; the system prompt of \"merhaba\": %d bytes, its company memory %d (budget %d)", all, len(hello), len(company), budget.Company)
	if len(company) > budget.Company+400 || strings.Contains(hello, "# Found for this task") {
		t.Fatalf("\"merhaba\" is told %d bytes of the company memory:\n%s", len(company), company)
	}
	for _, want := range []string{"## about-us.md\n\n# About us", "- calisan-el-kitabi.md: Çalışan el kitabı", "- Brand guide.pdf", "search_memory", "remember"} {
		if !strings.Contains(hello, want) {
			t.Errorf("\"merhaba\" isn't told %q", want)
		}
	}

	// A question whose answer is in a file of the index is told it.
	asked := run("Yıllık planlayıcının fiyatı ne kadar?")
	found := section(asked, "# Found for this task", "")
	if !strings.Contains(found, "## Fiyat listesi 2027.csv (company:Fiyat listesi 2027.csv)") || !strings.Contains(found, "Yıllık planlayıcı,450") {
		t.Fatalf("the question isn't told what answers it:\n%s", found)
	}
	// What it is told of the company memory doesn't change with the task,
	// so that the start of its prompt stays the same.
	if section(asked, "# Company memory", "# Asking the people") != company {
		t.Error("the company memory a question is told isn't what \"merhaba\" is told")
	}
}

// section returns the part of prompt from the line from to the line to, or
// to its end if to is "".
func section(prompt, from, to string) string {
	i := strings.Index(prompt, "\n"+from+"\n")
	if i < 0 {
		return ""
	}
	s := prompt[i+1:]
	if to != "" {
		if j := strings.Index(s, "\n"+to+"\n"); j >= 0 {
			s = s[:j]
		}
	}
	return s
}

func TestReadTokens(t *testing.T) {
	var tokens usage
	step := func(string, string) {}
	for _, line := range []string{
		`{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":2,"cache_creation_input_tokens":11028,"cache_read_input_tokens":0},"content":[{"type":"text","text":"Hi"}]}}`,
		// The same call again, for its next block: counted once.
		`{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":2,"cache_creation_input_tokens":11028,"cache_read_input_tokens":0},"content":[{"type":"tool_use","name":"Read","input":{}}]}}`,
		`{"type":"assistant","message":{"id":"m2","usage":{"input_tokens":5,"cache_creation_input_tokens":300,"cache_read_input_tokens":11030},"content":[]}}`,
	} {
		readClaudeLine([]byte(line), "", "en", step, &tokens)
	}
	res := readClaudeLine([]byte(`{"type":"result","subtype":"success","result":"Hi","session_id":"s1","usage":{"input_tokens":9}}`), "", "en", step, &tokens)
	if res.InputTokens != 11030+11335 || res.ContextTokens != 11335 {
		t.Fatalf("claude's tokens: %d in all, %d in the last call", res.InputTokens, res.ContextTokens)
	}
	// Without the calls', the result's.
	res = readClaudeLine([]byte(`{"type":"result","subtype":"success","result":"Hi","usage":{"input_tokens":9,"cache_read_input_tokens":100}}`), "", "en", step, &usage{})
	if res.InputTokens != 109 || res.ContextTokens != 0 {
		t.Fatalf("claude's tokens from its result: %+v", res)
	}

	var out openCodeOutput
	for _, line := range []string{
		`{"type":"step_finish","sessionID":"s1","part":{"cost":0.01,"tokens":{"input":9000,"output":20,"cache":{"read":0,"write":0}}}}`,
		`{"type":"step_finish","sessionID":"s1","part":{"cost":0.01,"tokens":{"input":200,"output":20,"cache":{"read":9000,"write":50}}}}`,
	} {
		out.read([]byte(line), "", "en", step)
	}
	if out.tokens.input != 18250 || out.tokens.last != 9250 {
		t.Fatalf("opencode's tokens: %+v", out.tokens)
	}
}

func TestMemoryTools(t *testing.T) {
	ctx := context.Background()
	st, q := start(t)
	a := evalStore(t, st)
	run, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "remember things"})
	srv := q.officeTools(ctx, run, Job{Agent: a}, false, false)
	call := func(name, args string) string {
		t.Helper()
		got, err := srv.Call(ctx, name, json.RawMessage(args))
		if err != nil {
			return "error: " + err.Error()
		}
		return got.(string)
	}
	if got := call("remember", `{"fact":"Ayşe wants weekly reports on Monday.","topic":"people"}`); !strings.Contains(got, "memory-topics/people.md") {
		t.Fatalf("remember: %s", got)
	}
	if got := call("search_memory", `{"query":"weekly reports"}`); !strings.Contains(got, "[own:memory-topics/people.md]") || !strings.Contains(got, "post 1](#/posts/1)") {
		t.Fatalf("search_memory found:\n%s", got)
	}
	if got := call("search_memory", `{"query":"iade politikası","scope":"company"}`); !strings.HasPrefix(got, "[company:iade-politikasi.md]") {
		t.Fatalf("search_memory in the company memory found:\n%s", got)
	}
	if got := call("read_memory", `{"ref":"[company:sla.md]"}`); !strings.Contains(got, "2 saat içinde yanıt") {
		t.Fatalf("read_memory: %s", got)
	}
	for args, want := range map[string]string{
		`{"query":"x","scope":"else"}`: `"else" isn't a scope`,
		`{"query":" "}`:                "Say what to find",
		`{"query":"zzzqqq"}`:           "Nothing found",
	} {
		if got := call("search_memory", args); !strings.Contains(got, want) {
			t.Errorf("search_memory %s: %s", args, got)
		}
	}
	if got := call("read_memory", `{"ref":"own:../../swarble.db"}`); !strings.Contains(got, "There is nothing at") {
		t.Errorf("read_memory outside its memory: %s", got)
	}
	// The librarian's tools are the librarian's only.
	if got := call("suggest_delete", `{"name":"sla.md","reason":"x"}`); !strings.Contains(got, "there is no tool") {
		t.Errorf("an agent that isn't the librarian suggested: %s", got)
	}
}

// fakeOpenCode stands in for opencode, for what doesn't run it.
type fakeOpenCode struct{ Runner }

func (fakeOpenCode) ID() string { return models.RunnerOpenCode }

func TestRotateSession(t *testing.T) {
	ctx := context.Background()
	st, q := start(t)
	a, _ := st.CreateAgent(ctx, models.Agent{Name: "Local", Runner: models.RunnerOpenCode, Provider: models.ProviderOllama, Model: "qwen3:8b", Tools: models.DefaultTools}, "")
	first, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "Plan the autumn newsletter"})
	st.StartRun(ctx, first.ID)
	first.Status, first.Result, first.SessionID, first.ContextTokens, first.Made = models.StatusDone, "Planned it in plan.md.", "s1", 12_000, []string{"plan.md"}
	st.FinishRun(ctx, first, asks(first))
	reply, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, ParentID: first.ID, Prompt: "now write it"})

	// 12,000 of 32,000 tokens: the session goes on.
	j := Job{Agent: a, Session: "s1", Prompt: "now write it"}
	q.rotateSession(ctx, reply, fakeOpenCode{}, &j)
	if j.Session != "s1" || j.Prompt != "now write it" {
		t.Fatalf("a session that fits was rotated: %+v", j)
	}
	// Past 60%: a fresh one, told what the conversation is.
	st.StartRun(ctx, reply.ID)
	reply.Status, reply.Result, reply.SessionID, reply.ContextTokens = models.StatusDone, "Wrote it.", "s1", 20_000
	st.FinishRun(ctx, reply, asks(reply))
	again, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, ParentID: first.ID, Prompt: "shorter"})
	j = Job{Agent: a, Session: "s1", Prompt: "shorter"}
	q.rotateSession(ctx, again, fakeOpenCode{}, &j)
	if j.Session != "" || !strings.Contains(j.Prompt, "It started with this task:\n\nPlan the autumn newsletter") ||
		!strings.Contains(j.Prompt, "Your last reply in it:\n\nWrote it.") || !strings.HasSuffix(j.Prompt, "---\n\nshorter") {
		t.Fatalf("rotated: %+v", j)
	}
	if events, _ := st.Events(ctx, again.ID); len(events) != 1 || !strings.Contains(events[0].Text, "filled 62%") {
		t.Fatalf("events %+v", events)
	}
	// Claude Code makes room itself.
	j = Job{Agent: a, Session: "s1", Prompt: "shorter"}
	q.rotateSession(ctx, again, NewClaude(""), &j)
	if j.Session != "s1" {
		t.Fatal("a Claude Code session was rotated")
	}
}

// An agent is told the people, who gave it the task, and which of its
// questions still wait for their answers, or were cancelled.
func TestPeopleAndQuestionsInPrompt(t *testing.T) {
	b := briefing{
		people:  []models.User{{Name: "Ada Lovelace", Role: models.RoleOwner, Title: "Head of product", About: "Ask me about pricing."}},
		askedBy: "Ada Lovelace (Head of product)",
		questions: []models.Question{
			{Title: "Which plan?", Ref: "PROJ-1", Status: models.QuestionOpen},
			{Title: "Which date?", Status: models.QuestionCancelled, ByName: "Sam"},
			{Title: "Which tone?", Status: models.QuestionAnswered},
		},
	}
	p := systemPrompt(models.Agent{Name: "Writer"}, b)
	for _, want := range []string{
		"- Ada Lovelace (owner, Head of product): Ask me about pricing.",
		`<question to="everyone" ref="PROJ-123">`,
		"Ada Lovelace (Head of product) gave you this task",
		"still wait for their answers: “Which plan? (PROJ-1)”",
		"were cancelled: “Which date?”, by Sam",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("the prompt doesn't say %q:\n%s", want, p)
		}
	}
	if strings.Contains(p, "Which tone?") {
		t.Errorf("an answered question is in the prompt:\n%s", p)
	}
}
