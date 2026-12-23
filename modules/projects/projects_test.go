package projects_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/module"
	"github.com/swarble/swarble/internal/runner"
	"github.com/swarble/swarble/internal/server"
	"github.com/swarble/swarble/internal/store"
	"github.com/swarble/swarble/modules/projects"
)

// office is a Swarble with the Projects module, for a test: Alex, an
// admin, and Sam, a member, are signed in, and Writer is an agent. Its
// queue never runs: runs stay queued.
type office struct {
	t             *testing.T
	h             http.Handler
	st            *store.Store
	q             *runner.Queue
	m             *module.Module
	admin, member string
	alex, sam     models.User
	writer        models.Agent
}

func newOffice(t *testing.T) *office {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(t.TempDir(), "", os.DirFS("../../templates"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	q := runner.NewQueue(st, nil, nil)
	m := projects.New(q.Office())
	if err := q.UseModules(ctx, module.List{m}); err != nil {
		t.Fatal(err)
	}
	o := &office{t: t, st: st, q: q, m: m}
	o.h = server.New(st, q, fstest.MapFS{"index.html": {Data: []byte("<h1>Swarble</h1>")}}, server.Host{Modules: module.List{m}})
	o.alex, _ = st.CreateUser(ctx, models.User{Name: "Alex Morgan", Email: "alex@example.com", Role: models.RoleAdmin}, "correct horse battery")
	o.sam, _ = st.CreateUser(ctx, models.User{Name: "Sam Lee", Email: "sam@example.com", Role: models.RoleEditor}, "correct horse battery")
	o.admin, _ = st.CreateSession(ctx, o.alex.ID)
	o.member, _ = st.CreateSession(ctx, o.sam.ID)
	o.writer, err = st.CreateAgent(ctx, models.Agent{Name: "Writer", Runner: models.RunnerClaude, Provider: models.ProviderAnthropic}, "")
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// do sends a request as whoever has the session token, from Swarble's own
// page, and decodes the JSON answer into out, if given. It fails the test
// unless the answer has status want.
func (o *office) do(token, method, path, body string, want int, out any) {
	o.t.Helper()
	req := httptest.NewRequest(method, "http://localhost:7700"+path, strings.NewReader(body))
	req.Header.Set("Origin", "http://localhost:7700")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.AddCookie(&http.Cookie{Name: "swarble_session", Value: token})
	w := httptest.NewRecorder()
	o.h.ServeHTTP(w, req)
	if w.Code != want {
		o.t.Fatalf("%s %s: %d, want %d: %s", method, path, w.Code, want, w.Body)
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			o.t.Fatalf("%s %s: %v: %s", method, path, err, w.Body)
		}
	}
}

// The module is off until an admin turns it on; then everyone makes
// projects and tasks, gives a task to an agent, and asks it to work on it.
func TestProjects(t *testing.T) {
	o := newOffice(t)
	var e struct{ Error string }
	o.do(o.member, "GET", "/api/m/projects/projects", "", http.StatusNotFound, &e)
	if !strings.Contains(e.Error, "Settings → Modules") {
		t.Fatalf("off: %q", e.Error)
	}
	o.do(o.member, "PUT", "/api/modules/projects", `{"on":true}`, http.StatusForbidden, nil)
	o.do(o.admin, "PUT", "/api/modules/nothing", `{"on":true}`, http.StatusNotFound, nil)
	o.do(o.admin, "PUT", "/api/modules/projects", `{"on":true}`, http.StatusOK, nil)
	var info struct {
		Modules []struct {
			ID string
			On bool
		}
	}
	o.do(o.member, "GET", "/api/info", "", http.StatusOK, &info)
	if len(info.Modules) != 1 || info.Modules[0].ID != "projects" || !info.Modules[0].On {
		t.Fatalf("info's modules: %+v", info.Modules)
	}

	var pr projects.Project
	o.do(o.member, "POST", "/api/m/projects/projects", `{"name":"  "}`, http.StatusBadRequest, &e)
	o.do(o.member, "POST", "/api/m/projects/projects", `{"name":"Website   launch","description":"The new site."}`, http.StatusCreated, &pr)
	if pr.Name != "Website launch" || pr.CreatedBy != "Sam Lee" {
		t.Fatalf("the project: %+v", pr)
	}
	var task projects.Task
	o.do(o.member, "POST", fmt.Sprintf("/api/m/projects/projects/%d/tasks", pr.ID), `{"title":"Write the about page","agent_id":"nobody"}`, http.StatusBadRequest, &e)
	if !strings.Contains(e.Error, "There is no agent") {
		t.Fatalf("a task for an agent that isn't there: %q", e.Error)
	}
	o.do(o.member, "POST", fmt.Sprintf("/api/m/projects/projects/%d/tasks", pr.ID), `{"title":"Write the about page","description":"Two paragraphs.","agent_id":"`+o.writer.ID+`"}`, http.StatusCreated, &task)
	if task.Status != projects.StatusTodo || task.AgentID != o.writer.ID || task.Project != "Website launch" {
		t.Fatalf("the task: %+v", task)
	}
	o.do(o.member, "PUT", fmt.Sprintf("/api/m/projects/tasks/%d", task.ID), `{"status":"later"}`, http.StatusBadRequest, nil)

	// Asked to work on it, its agent gets a run, which is a post; the task
	// is in doing.
	var started struct {
		Task projects.Task
		Run  models.Run
	}
	o.do(o.member, "POST", fmt.Sprintf("/api/m/projects/tasks/%d/start", task.ID), `{"more":"Keep it short."}`, http.StatusCreated, &started)
	run := started.Run
	if started.Task.Status != projects.StatusDoing || started.Task.RunID != run.ID || run.AgentID != o.writer.ID || run.UserID != o.sam.ID ||
		!strings.Contains(run.Prompt, "task #1, “Write the about page”") || !strings.Contains(run.Prompt, "Two paragraphs.") || !strings.Contains(run.Prompt, "Keep it short.") {
		t.Fatalf("started: %+v", started)
	}

	// Its run gets the task's tools, though Writer wasn't given the module;
	// an unrelated run doesn't.
	ctx := context.Background()
	tools, err := o.m.ToolsFor(ctx, module.Run{Run: run, Agent: o.writer})
	if err != nil || tools == nil || !strings.Contains(tools.Note, "task #1, “Write the about page”") {
		t.Fatalf("the task's run's tools: %+v, %v", tools, err)
	}
	if none, _ := o.m.ToolsFor(ctx, module.Run{Run: models.Run{ID: run.ID + 100}, Agent: o.writer}); none != nil {
		t.Fatal("an unrelated run got the tools")
	}
	if chosen, _ := o.m.ToolsFor(ctx, module.Run{Run: models.Run{ID: run.ID + 100}, Agent: o.writer, Chosen: true}); chosen == nil || strings.Contains(chosen.Note, "This conversation") {
		t.Fatalf("an agent given the module: %+v", chosen)
	}
	call := func(name, args string) string {
		t.Helper()
		out, err := tools.Server.Call(ctx, name, json.RawMessage(args))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		data, _ := json.Marshal(out)
		return string(data)
	}
	if out := call("list_tasks", `{"assigned_to":"me","status":"doing"}`); !strings.Contains(out, `"title":"Write the about page"`) {
		t.Fatalf("list_tasks: %s", out)
	}
	if out := call("update_task", `{"id":1,"status":"review","note":"Drafted it in site/about.md."}`); !strings.Contains(out, `"status":"review"`) {
		t.Fatalf("update_task: %s", out)
	}
	if out := call("create_task", `{"project_id":1,"title":"Check the links","assign_to":"me"}`); !strings.Contains(out, `"agent_id":"`+o.writer.ID+`"`) {
		t.Fatalf("create_task: %s", out)
	}
	if _, err := tools.Server.Call(ctx, "update_task", json.RawMessage(`{"id":99,"status":"done"}`)); err == nil || !strings.Contains(err.Error(), "no task 99") {
		t.Fatalf("a task that isn't there: %v", err)
	}

	// What its run says when it ends goes in the task's notes.
	run.Status, run.Result = models.StatusDone, "## Done\n\nI drafted the about page in site/about.md."
	// The queue tells the module when a run ends; here, the test does.
	module.List{o.m}.Emit(ctx, module.Event{Kind: module.RunEnded, Run: run})
	var got struct {
		Task  projects.Task
		Notes []projects.Note
	}
	o.do(o.member, "GET", "/api/m/projects/tasks/1", "", http.StatusOK, &got)
	var texts []string
	for _, n := range got.Notes {
		texts = append(texts, n.Text)
	}
	all := strings.Join(texts, " | ")
	for _, want := range []string{"Added it.", "Asked Writer to work on it.", "Moved it from Doing to Review.\n\nDrafted it in site/about.md.", "Replied: Done I drafted the about page"} {
		if !strings.Contains(all, want) {
			t.Errorf("the notes don't say %q: %s", want, all)
		}
	}
	if got.Notes[0].UserName != "Sam Lee" || got.Notes[len(got.Notes)-1].AgentID != o.writer.ID || got.Notes[len(got.Notes)-1].RunID != run.ID {
		t.Errorf("who wrote the notes: %+v", got.Notes)
	}

	// Given to a person instead, and back; a note from a person.
	o.do(o.member, "PUT", "/api/m/projects/tasks/1", fmt.Sprintf(`{"user_id":%d}`, o.alex.ID), http.StatusOK, &task)
	if task.AgentID != "" || task.UserName != "Alex Morgan" {
		t.Fatalf("given to Alex: %+v", task)
	}
	var alexs []projects.Task
	o.do(o.member, "GET", fmt.Sprintf("/api/m/projects/tasks?user=%d", o.alex.ID), "", http.StatusOK, &alexs)
	if len(alexs) != 1 || alexs[0].ID != 1 {
		t.Fatalf("Alex's tasks: %+v", alexs)
	}
	o.do(o.member, "GET", "/api/m/projects/tasks?user=x", "", http.StatusBadRequest, nil)
	o.do(o.member, "POST", "/api/m/projects/tasks/1/start", "", http.StatusBadRequest, &e)
	if !strings.Contains(e.Error, "Give the task to an agent first") {
		t.Fatalf("started without an agent: %q", e.Error)
	}
	o.do(o.admin, "POST", "/api/m/projects/tasks/1/notes", `{"text":"Looks good."}`, http.StatusOK, nil)
	var people []struct {
		ID   int64
		Name string
	}
	o.do(o.member, "GET", "/api/m/projects/people", "", http.StatusOK, &people)
	if len(people) != 2 || people[0].Name != "Alex Morgan" {
		t.Fatalf("the people: %+v", people)
	}

	// The board.
	var board struct {
		Project projects.Project
		Tasks   []projects.Task
	}
	o.do(o.member, "GET", fmt.Sprintf("/api/m/projects/projects/%d", pr.ID), "", http.StatusOK, &board)
	if len(board.Tasks) != 2 || board.Project.Counts["review"] != 1 || board.Project.Counts["todo"] != 1 {
		t.Fatalf("the board: %+v", board)
	}

	// An agent that is deleted gives its tasks back to nobody.
	o.do(o.admin, "DELETE", "/api/agents/"+o.writer.ID, "", http.StatusNoContent, nil)
	var mine []projects.Task
	o.do(o.member, "GET", "/api/m/projects/tasks?agent="+o.writer.ID, "", http.StatusOK, &mine)
	if len(mine) != 0 {
		t.Fatalf("a deleted agent's tasks: %+v", mine)
	}

	// Only an admin deletes a project, with its tasks.
	o.do(o.member, "DELETE", fmt.Sprintf("/api/m/projects/projects/%d", pr.ID), "", http.StatusForbidden, nil)
	o.do(o.admin, "DELETE", fmt.Sprintf("/api/m/projects/projects/%d", pr.ID), "", http.StatusNoContent, nil)
	o.do(o.member, "GET", "/api/m/projects/tasks/1", "", http.StatusNotFound, nil)

	// Turned off, it hides, and its data stays.
	o.do(o.member, "POST", "/api/m/projects/projects", `{"name":"Kept"}`, http.StatusCreated, nil)
	o.do(o.admin, "PUT", "/api/modules/projects", `{"on":false}`, http.StatusOK, nil)
	o.do(o.member, "GET", "/api/m/projects/projects", "", http.StatusNotFound, nil)
	o.do(o.admin, "PUT", "/api/modules/projects", `{"on":true}`, http.StatusOK, nil)
	var list []projects.Project
	o.do(o.member, "GET", "/api/m/projects/projects", "", http.StatusOK, &list)
	if len(list) != 1 || list[0].Name != "Kept" {
		t.Fatalf("after off and on: %+v", list)
	}
}

// An agent's edit page saves the modules it is given in its AGENT.md.
func TestAgentModules(t *testing.T) {
	o := newOffice(t)
	var a models.Agent
	o.do(o.member, "PUT", "/api/agents/"+o.writer.ID, `{"name":"Writer","runner":"claude","provider":"anthropic","modules":["projects"," projects ","gone"]}`, http.StatusOK, &a)
	if len(a.Modules) != 2 || a.Modules[0] != "projects" || a.Modules[1] != "gone" {
		t.Fatalf("its modules: %v", a.Modules)
	}
	data, _ := os.ReadFile(a.Folder + "/AGENT.md")
	if !strings.Contains(string(data), "modules:\n- projects\n- gone") {
		t.Fatalf("AGENT.md:\n%s", data)
	}
	o.do(o.member, "PUT", "/api/agents/"+o.writer.ID, `{"name":"Writer","runner":"claude","provider":"anthropic","modules":["../x"]}`, http.StatusBadRequest, nil)
}
