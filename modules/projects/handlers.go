package projects

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/module"
)

// The module's API, under /api/m/projects, for its pages. Everyone signed
// in sees and changes the projects and their tasks; only admins delete a
// project.

// routes adds the API: in for everyone signed in, admin for admins.
func (p *projects) routes(in, admin gin.IRouter) {
	in.GET("/projects", p.getProjects)
	in.POST("/projects", p.postProject)
	in.GET("/projects/:id", p.getProject)
	in.PUT("/projects/:id", p.putProject)
	in.POST("/projects/:id/tasks", p.postTask)
	admin.DELETE("/projects/:id", p.deleteProjectHandler)

	in.GET("/tasks", p.getTasks)
	in.GET("/tasks/:id", p.getTask)
	in.PUT("/tasks/:id", p.putTask)
	in.DELETE("/tasks/:id", p.deleteTaskHandler)
	in.POST("/tasks/:id/notes", p.postNote)
	in.POST("/tasks/:id/start", p.postStart)

	in.GET("/people", p.getPeople)
}

// person is who made the request of c, as who does things.
func person(c *gin.Context) who { return who{userID: module.User(c).ID} }

// idParam reads the ID in the request's path; if it isn't one, it answers
// the request and returns false.
func idParam(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		module.Error(c, http.StatusNotFound, "not found")
		return 0, false
	}
	return id, true
}

// readJSON reads the request's body into v; if it can't, it answers the
// request and returns false.
func readJSON(c *gin.Context, v any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	if err := c.ShouldBindJSON(v); err != nil {
		module.Error(c, http.StatusBadRequest, "The request isn't valid JSON: "+err.Error())
		return false
	}
	return true
}

// answer answers with err: 400 with its words if it is written for people
// (said), else as module.Fail does.
func answer(c *gin.Context, err error) {
	var s said
	if errors.As(err, &s) {
		module.Error(c, http.StatusBadRequest, s.Error())
		return
	}
	module.Fail(c, err)
}

// getProjects answers GET /projects: every project, with how many tasks
// it has in each column.
func (p *projects) getProjects(c *gin.Context) {
	list, err := p.listProjects(c.Request.Context())
	if err != nil {
		module.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

// projectInput is a project as people write it.
type projectInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// check checks in, and returns it as it is kept.
func (in projectInput) check() (projectInput, error) {
	var err error
	if in.Name, err = checkName(in.Name, "project's name"); err != nil {
		return in, err
	}
	in.Description, err = checkDescription(in.Description)
	return in, err
}

// postProject answers POST /projects ({name, description}): it makes a
// project.
func (p *projects) postProject(c *gin.Context) {
	var in projectInput
	if !readJSON(c, &in) {
		return
	}
	in, err := in.check()
	if err != nil {
		module.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	pr, err := p.createProject(c.Request.Context(), in.Name, in.Description, person(c))
	if err != nil {
		module.Fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, pr)
}

// getProject answers GET /projects/:id: the project and its tasks, {project,
// tasks}.
func (p *projects) getProject(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	pr, err := p.project(ctx, id)
	if err != nil {
		module.Fail(c, err)
		return
	}
	tasks, err := p.listTasks(ctx, taskFilter{projectID: id})
	if err != nil {
		module.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"project": pr, "tasks": tasks})
}

// putProject answers PUT /projects/:id ({name, description}): it changes
// the project.
func (p *projects) putProject(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in projectInput
	if !readJSON(c, &in) {
		return
	}
	in, err := in.check()
	if err != nil {
		module.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	pr, err := p.updateProject(c.Request.Context(), Project{ID: id, Name: in.Name, Description: in.Description})
	if err != nil {
		module.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, pr)
}

// deleteProjectHandler answers DELETE /projects/:id, for admins: it deletes
// the project, with its tasks and their notes.
func (p *projects) deleteProjectHandler(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	if err := p.deleteProject(c.Request.Context(), id); err != nil {
		module.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// postTask answers POST /projects/:id/tasks ({title, description, status,
// agent_id, user_id}): it adds a task to the project.
func (p *projects) postTask(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in taskInput
	if !readJSON(c, &in) {
		return
	}
	t, err := p.newTask(c.Request.Context(), id, in, person(c))
	if err != nil {
		answer(c, err)
		return
	}
	c.JSON(http.StatusCreated, t)
}

// getTasks answers GET /tasks?agent=<id>&user=<id>&status=<status>: the
// tasks given to the agent, or to the person, in the column, as the query
// says, the one changed last first; at most 200.
func (p *projects) getTasks(c *gin.Context) {
	f := taskFilter{agentID: strings.TrimSpace(c.Query("agent")), status: c.Query("status"), limit: 200}
	if u := c.Query("user"); u != "" {
		id, err := strconv.ParseInt(u, 10, 64)
		if err != nil || id <= 0 {
			module.Error(c, http.StatusBadRequest, "user is a person's ID.")
			return
		}
		f.userID = id
	}
	if f.status != "" {
		if err := checkStatus(f.status); err != nil {
			module.Error(c, http.StatusBadRequest, err.Error())
			return
		}
	}
	list, err := p.listTasks(c.Request.Context(), f)
	if err != nil {
		module.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

// getTask answers GET /tasks/:id: the task and its notes, the last 200,
// {task, notes}.
func (p *projects) getTask(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	t, err := p.task(ctx, id)
	if err != nil {
		module.Fail(c, err)
		return
	}
	notes, err := p.notes(ctx, id, 200)
	if err != nil {
		module.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"task": t, "notes": notes})
}

// putTask answers PUT /tasks/:id ({title, description, status, agent_id,
// user_id, note}, each optional): it changes the task, and notes what
// changed.
func (p *projects) putTask(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in taskChange
	if !readJSON(c, &in) {
		return
	}
	t, err := p.changeTask(c.Request.Context(), id, in, person(c))
	if err != nil {
		answer(c, err)
		return
	}
	c.JSON(http.StatusOK, t)
}

// deleteTaskHandler answers DELETE /tasks/:id: it deletes the task, with
// its notes. The posts of its work stay.
func (p *projects) deleteTaskHandler(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	if err := p.deleteTask(c.Request.Context(), id); err != nil {
		module.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// postNote answers POST /tasks/:id/notes ({text}): it adds a note to the
// task.
func (p *projects) postNote(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in struct {
		Text string `json:"text"`
	}
	if !readJSON(c, &in) {
		return
	}
	if strings.TrimSpace(in.Text) == "" {
		module.Error(c, http.StatusBadRequest, "Write the note.")
		return
	}
	t, err := p.changeTask(c.Request.Context(), id, taskChange{Note: in.Text}, person(c))
	if err != nil {
		answer(c, err)
		return
	}
	c.JSON(http.StatusOK, t)
}

// postStart answers POST /tasks/:id/start ({more}, optional): it asks the
// task's agent to work on it, with more that the person says, and answers
// {task, run}: the run starts a post on Home.
func (p *projects) postStart(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in struct {
		More string `json:"more"`
	}
	if c.Request.ContentLength != 0 && !readJSON(c, &in) {
		return
	}
	t, run, err := p.start(c.Request.Context(), id, module.User(c).ID, in.More)
	if err != nil {
		answer(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"task": t, "run": run})
}

// getPeople answers GET /people: the people of the company a task may be
// given to, by name, [{id, name}]: Swarble's own list of people is for
// admins only.
func (p *projects) getPeople(c *gin.Context) {
	users, err := p.office.Users(c.Request.Context())
	if err != nil {
		module.Fail(c, err)
		return
	}
	type person struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	list := make([]person, len(users))
	for i, u := range users {
		list[i] = person{u.ID, u.Name}
	}
	c.JSON(http.StatusOK, list)
}
