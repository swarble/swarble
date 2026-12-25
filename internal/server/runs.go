package server

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
)

// maxRuns is how many of an agent's latest conversations the API lists.
const maxRuns = 50

// runJSON is a run as GET /api/runs/:id shows it: the run, and its events.
type runJSON struct {
	models.Run
	Events []models.Event `json:"events"`
}

// listRuns answers GET /api/agents/:id/runs: the agent's latest
// conversations, newest first: each first run, with its replies.
func (s *server) listRuns(c *gin.Context) {
	runs, err := s.store.Runs(c.Request.Context(), c.Param("id"), maxRuns)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, runs)
}

// feedPage is how many conversations GET /api/feed gives at a time.
const feedPage = 20

// feed answers GET /api/feed?before=id: the conversations of every agent,
// the one where something happened last first, each with its replies, 20
// at a time; before (the last_id of the last one shown) gives the next 20.
func (s *server) feed(c *gin.Context) {
	before, _ := strconv.ParseInt(c.Query("before"), 10, 64)
	runs, err := s.store.Feed(c.Request.Context(), before, feedPage)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, runs)
}

// feedPost answers GET /api/feed/:id: a post of the feed, the conversation
// run id is in: its first run, with its replies.
func (s *server) feedPost(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	run, err := s.store.Conversation(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, run)
}

// task is a task as the request's body gives it: what to do, the company's
// files to do it with, and the skill it runs, if someone ran one with a
// click.
type task struct {
	Prompt string   `json:"prompt"`
	Files  []string `json:"files"`
	Skill  string   `json:"skill"`
}

// readTask reads the task in the request's body ({prompt, files}) for agent
// agentID, and checks it. A skill's run needs no prompt, unless the skill
// asks for something (input). If it can't, it answers the request and
// returns false.
func (s *server) readTask(c *gin.Context, agentID string) (in task, ok bool) {
	if !readJSON(c, &in) {
		return in, false
	}
	in.Prompt, in.Skill = strings.TrimSpace(in.Prompt), strings.TrimSpace(in.Skill)
	if err := s.checkTask(c.Request.Context(), agentID, in.Skill, in.Prompt); err != nil {
		writeErr(c, http.StatusBadRequest, err)
		return in, false
	}
	if len(in.Files) > models.MaxRunFiles {
		writeError(c, http.StatusBadRequest, "A task takes at most 20 files.")
		return in, false
	}
	files := []string{}
	for _, f := range in.Files {
		clean, ok := s.store.CleanFilePath(f)
		if !ok || !s.store.IsFile(c.Request.Context(), clean) {
			writeError(c, http.StatusBadRequest, "There is no file %s in the company's files.", f)
			return in, false
		}
		if !slices.Contains(files, clean) {
			files = append(files, clean)
		}
	}
	in.Files = files
	return in, true
}

// checkTask says what is wrong with a run of agent agentID that does skill
// (or a task, for ""), for prompt; "" if nothing is. A skill's run needs no
// prompt, unless the skill asks for something (its input).
func (s *server) checkTask(ctx context.Context, agentID, skill, prompt string) error {
	needsPrompt := true
	if skill != "" {
		sk, err := s.store.Skill(ctx, agentID, skill)
		if err != nil {
			return i18n.Errorf("The agent has no skill %s.", skill)
		}
		needsPrompt = sk.Input != ""
		if needsPrompt && prompt == "" {
			return i18n.Errorf("Say what to run it for: %s.", sk.Input)
		}
	}
	switch {
	case prompt == "" && needsPrompt:
		return i18n.Errorf("Write the task first.")
	case len(prompt) > models.MaxPrompt:
		return i18n.Errorf("The task is too long: at most 100 KB.")
	}
	return nil
}

// createRun answers POST /api/agents/:id/runs: it gives the agent the task
// in the body ({prompt, files}), or runs its skill ({skill, prompt}: what
// the run is for), which only an editor or an admin does. The run waits in
// the queue until the agent is free.
func (s *server) createRun(c *gin.Context) {
	a, err := s.store.Agent(c.Request.Context(), c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	t, ok := s.readTask(c, a.ID)
	if !ok {
		return
	}
	if t.Skill != "" && !can(c, models.RoleEditor) {
		writeError(c, http.StatusForbidden, "Only an editor or an admin can run a skill: give the agent a task instead.")
		return
	}
	s.queueRun(c, models.Run{AgentID: a.ID, UserID: currentUser(c).ID, Skill: t.Skill, Prompt: t.Prompt, Files: t.Files})
}

// createReply answers POST /api/runs/:id/replies: it replies to the run with
// the message in the body ({prompt, files}), in the same conversation. The
// reply is a run too, and answers the questions its agent waits for there.
func (s *server) createReply(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	to, err := s.store.Run(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	t, ok := s.readTask(c, to.AgentID)
	if !ok {
		return
	}
	if t.Skill != "" {
		writeError(c, http.StatusBadRequest, "A reply can't run a skill: run it from the agent's page.")
		return
	}
	root := to.ID
	if to.ParentID != 0 {
		root = to.ParentID // a reply to a reply goes on the same conversation
	}
	// What someone writes to an agent answers its questions there.
	if err := s.store.AnswerInWords(c.Request.Context(), root, to.AgentID, t.Prompt, currentUser(c).ID); err != nil {
		fail(c, err)
		return
	}
	s.queueRun(c, models.Run{AgentID: to.AgentID, UserID: currentUser(c).ID, ParentID: root, Prompt: t.Prompt, Files: t.Files})
}

// queueRun queues run and answers with it.
func (s *server) queueRun(c *gin.Context, run models.Run) {
	run, err := s.store.CreateRun(c.Request.Context(), run)
	if err != nil {
		fail(c, err)
		return
	}
	s.queue.Wake()
	c.JSON(http.StatusCreated, run)
}

// getRun answers GET /api/runs/:id: the run, with its events.
func (s *server) getRun(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	run, err := s.store.Run(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	events, err := s.store.Events(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, runJSON{Run: run, Events: events})
}

// stopRun answers POST /api/runs/:id/stop: a queued run never starts, and a
// running one ends; so does the work it gave colleagues.
func (s *server) stopRun(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	stopped, err := s.queue.Stop(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	if !stopped {
		writeError(c, http.StatusConflict, "The run has already ended.")
		return
	}
	c.Status(http.StatusNoContent)
}

// stopPost answers POST /api/feed/:id/stop: it stops the work of the post
// run id is in: every run going in it, and the work its agents gave each
// other there, which ends without going back.
func (s *server) stopPost(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	root, err := s.store.Conversation(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	stopped, err := s.queue.StopPost(c.Request.Context(), root.ID)
	if err != nil {
		fail(c, err)
		return
	}
	if !stopped {
		writeError(c, http.StatusConflict, "Nothing in this post goes on now.")
		return
	}
	c.Status(http.StatusNoContent)
}
