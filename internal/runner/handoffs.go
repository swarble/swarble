package runner

// This file is how agents pass each other work (models.Handoff): the tools
// a run gives a colleague a part of its task with, hands it the whole task
// with, or asks it a question with, which Swarble serves to the run as an
// MCP server of its own (officeServer); and how the colleague's answer goes
// back once it is done (settleHandoffs).
//
// The agent that passes work doesn't wait for it in its run: it ends its
// run, and waits as its post says. The colleague works on it in the same
// conversation, in a session of its own there. Once it is done (its last
// run there has ended, without asking people something, and what it passed
// in turn is back), Swarble queues a run of the agent that passed it, in
// its session, with the answer; with the answers of all it passed, once
// they are all done. A hand-over goes back to nobody: the colleague's reply
// is the answer.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/integrations/mcp"
	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

// officeServer is the name of the MCP server of Swarble's own tools in a
// run, so that its tools are mcp__swarble__give_work and the like;
// officeServerAlt names it when the agent's mcp.json has a server of that
// name.
const (
	officeServer    = "swarble"
	officeServerAlt = "swarble-office"
)

// maxColleagues is how many colleagues an agent is told of, and maxPeople
// how many of the people.
const (
	maxColleagues = 50
	maxPeople     = 50
)

// The arguments of the office's tools.
var (
	colleagueArg = map[string]any{"type": "string", "description": "The colleague's ID, as the list of your colleagues gives it."}
	skillArg     = map[string]any{"type": "string", "description": "One of the colleague's skills to use for it, by name. Leave it out to say it all in the task."}
	filesArg     = map[string]any{"type": "array", "items": map[string]any{"type": "string"},
		"description": "Files of the company's files folder they need, by their paths there or their full paths. Put a file of your workspace there first."}
)

// giveWorkTool is the tool a run gives a colleague a part of its task with.
var giveWorkTool = mcp.Tool{
	Name:  "give_work",
	Title: "Give a colleague work",
	Description: "Give one of your colleagues, the other agents of the office, a part of the task you are on. " +
		"They do it in this same conversation, which the people of the office see, and their answer comes back to you " +
		"in a new message once they are done. They don't see this conversation: write in the task all they need to know.",
	InputSchema: map[string]any{
		"type": "object",
		"properties": map[string]any{
			"colleague": colleagueArg,
			"task":      map[string]any{"type": "string", "description": "What they should do, and all they need to know to do it: what it is for, what you know, what to give back."},
			"skill":     skillArg,
			"files":     filesArg,
		},
		"required":             []string{"colleague", "task"},
		"additionalProperties": false,
	},
}

// handOverTool is the tool a run hands a colleague the whole task with.
var handOverTool = mcp.Tool{
	Name:  "hand_over",
	Title: "Hand the task over",
	Description: "Hand the whole task you are on to one of your colleagues, the other agents of the office, when it is their work more than yours: " +
		"they take it from here, in this same conversation, and their reply is the answer to it; nothing comes back to you. " +
		"They don't see this conversation: write in the task all they need to know, and what you did of it so far.",
	InputSchema: map[string]any{
		"type": "object",
		"properties": map[string]any{
			"colleague": colleagueArg,
			"task":      map[string]any{"type": "string", "description": "The task, as they should do it, and all they need to know: what it is for, what you know, what you did of it."},
			"skill":     skillArg,
			"files":     filesArg,
		},
		"required":             []string{"colleague", "task"},
		"additionalProperties": false,
	},
}

// askTool is the tool a run asks a colleague a question with.
var askTool = mcp.Tool{
	Name:  "ask_colleague",
	Title: "Ask a colleague",
	Description: "Ask one of your colleagues, the other agents of the office, a question you need answered to go on: the one that gave you your work, " +
		"when you can't tell what it wants, or one who knows the answer. They answer in this same conversation, and their answer comes back " +
		"to you in a new message. They don't see this conversation: write in the question all they need to know.",
	InputSchema: map[string]any{
		"type": "object",
		"properties": map[string]any{
			"colleague": colleagueArg,
			"question":  map[string]any{"type": "string", "description": "The question, and all they need to know to answer it."},
		},
		"required":             []string{"colleague", "question"},
		"additionalProperties": false,
	},
}

// officeKinds are the kinds of work the office's tools pass (see
// models.Handoff), by tool.
var officeKinds = map[string]string{
	giveWorkTool.Name: models.HandoffPart,
	handOverTool.Name: models.HandoffWhole,
	askTool.Name:      models.HandoffQuestion,
}

// passing is what a run passes a colleague, as its tool took it.
type passing struct {
	Kind      string   `json:"-"`
	Colleague string   `json:"colleague"`
	Task      string   `json:"task"`
	Question  string   `json:"question"`
	Skill     string   `json:"skill"`
	Files     []string `json:"files"`
}

// officeTools is the MCP server of Swarble's own tools for run, in job j:
// the memory's (see memorytools.go), publishing artifacts if they are on
// (see artifacts.go and UseArtifacts), and, if colleagues, passing its
// colleagues work; and, if
// librarian, the librarian's (see librarian.go). runCtx is the run's: once
// someone stopped it, it passes no more; what the tools keep for people is
// in its language (see i18n.Language).
func (q *Queue) officeTools(runCtx context.Context, run models.Run, j Job, colleagues, librarian bool) mcp.Server {
	agent := j.Agent
	tools := slices.Clone(memoryTools)
	instructions := "Your office's tools: search the office's memory and posts, and read what you find; and remember what you learn."
	if q.artifacts {
		tools = append(tools, artifactTools...)
		instructions = "Your office's tools: search the office's memory and posts, and read what you find; remember what you learn; " +
			"and publish artifacts, pages the people of the office open again and again, whose data Swarble keeps up to date."
	}
	if colleagues {
		tools = append([]mcp.Tool{giveWorkTool, handOverTool, askTool}, tools...)
		instructions = "Your office's tools: give a colleague, another agent of the office, a part of your task, " +
			"hand it the whole task, or ask it a question; search the office's memory and posts, and remember what you learn."
		if q.artifacts {
			instructions = strings.TrimSuffix(instructions, ".") + "; and publish artifacts, pages the people of the office open again and again."
		}
	}
	if librarian {
		tools = append(tools, librarianTools...)
		instructions += " As the librarian: describe the memory's files, read what the agents keep, and suggest changes to the notes."
	}
	has := func(list []mcp.Tool, name string) bool {
		return slices.ContainsFunc(list, func(t mcp.Tool) bool { return t.Name == name })
	}
	return mcp.Server{
		Name:         "swarble-office",
		Title:        "Swarble",
		Version:      "1",
		Instructions: instructions,
		Tools:        tools,
		Call: func(ctx context.Context, name string, args json.RawMessage) (any, error) {
			ctx = i18n.WithLanguage(ctx, func() string { return i18n.Language(runCtx) })
			kind, ok := officeKinds[name]
			if !ok || !colleagues {
				switch {
				case has(memoryTools, name):
					return q.memoryCall(ctx, j, run, name, args)
				case q.artifacts && has(artifactTools, name):
					return q.artifactCall(ctx, j, run, name, args)
				case librarian && has(librarianTools, name):
					return q.librarianCall(ctx, run, name, args)
				}
				return nil, fmt.Errorf("there is no tool %q", name)
			}
			var in passing
			if err := mcp.DecodeArgs(args, &in); err != nil {
				return nil, errors.New("the arguments aren't what " + name + " takes: " + err.Error())
			}
			if runCtx.Err() != nil {
				return nil, errors.New("Your run was stopped: pass no more work.")
			}
			in.Kind = kind
			if kind == models.HandoffQuestion {
				in.Task, in.Skill, in.Files = in.Question, "", nil
			}
			return q.pass(ctx, run, agent, in)
		},
	}
}

// pass has run, of agent, pass a colleague what in says, and returns what
// the agent is told of it. Its errors are written for the agent, which can
// do something else instead.
func (q *Queue) pass(ctx context.Context, run models.Run, agent models.Agent, in passing) (string, error) {
	q.giving.Lock() // one at a time: the limits count what was passed
	defer q.giving.Unlock()

	to, err := q.colleague(ctx, in.Colleague)
	if err != nil {
		return "", err
	}
	ask, whole := in.Kind == models.HandoffQuestion, in.Kind == models.HandoffWhole
	if to.ID == agent.ID {
		switch {
		case ask:
			return "", errors.New("You can't ask yourself: ask a colleague, or the people in your reply.")
		case whole:
			return "", errors.New("You can't hand the task over to yourself: go on with it.")
		}
		return "", errors.New("You can't give work to yourself: do it.")
	}
	task := strings.TrimSpace(in.Task)
	switch {
	case task == "" && ask:
		return "", errors.New("Write the question, and all " + to.Name + " needs to know to answer it.")
	case task == "":
		return "", errors.New("Write the task: what " + to.Name + " should do, and all it needs to know.")
	case len(task) > models.MaxPrompt && ask:
		return "", errors.New("The question is too long: at most 100 KB.")
	case len(task) > models.MaxPrompt:
		return "", errors.New("The task is too long: at most 100 KB. Put the rest in a file, and give it the file.")
	case len(in.Files) > models.MaxRunFiles:
		return "", errors.New("Give at most 20 files.")
	}
	skill := strings.TrimSpace(in.Skill)
	if skill != "" {
		if _, err := q.store.Skill(ctx, to.ID, skill); err != nil {
			return "", fmt.Errorf("%s has no skill %q: its skills are %s. Leave the skill out to say it all in the task.", to.Name, skill, list(to.Skills))
		}
	}

	root := run.ID
	if run.ParentID != 0 {
		root = run.ParentID
	}
	given, err := q.store.Handoffs(ctx, root)
	if err != nil {
		return "", err
	}
	agents, err := q.store.Agents(ctx)
	if err != nil {
		return "", err
	}

	// Where the agent stands in the task: how deep, whether it answers a
	// question, whether it handed the task over in this run already, and
	// whether it waits for what it passed.
	depth := 0
	for _, h := range given {
		if h.ToAgent == agent.ID && h.Status == models.HandoffOpen {
			depth = max(depth, h.Depth)
			if h.Kind == models.HandoffQuestion && !ask {
				return "", errors.New("You are answering " + q.agentName(ctx, h.FromAgent) + "'s question: answer it from what you know, " +
					"without passing work on. You can ask a colleague something, or the people in your reply.")
			}
		}
		if h.FromRun == run.ID && h.Kind == models.HandoffWhole {
			return "", errors.New("You handed this task over to " + q.agentName(ctx, h.ToAgent) + ": pass nothing more, and end your reply.")
		}
	}
	if whole && slices.ContainsFunc(given, func(h models.Handoff) bool { return h.FromAgent == agent.ID && !h.Ended() }) {
		return "", errors.New("You wait for what you passed colleagues in this task: hand the task over once it is back, if it should still go to " + to.Name + ".")
	}

	// Whether the colleague can take it: an agent works on one thing at a
	// time in a task, but answers a question while it waits.
	on := slices.ContainsFunc(given, func(h models.Handoff) bool { return h.ToAgent == to.ID && h.Status == models.HandoffOpen })
	waits := slices.ContainsFunc(given, func(h models.Handoff) bool { return h.FromAgent == to.ID && !h.Ended() })
	switch {
	case ask && slices.ContainsFunc(given, func(h models.Handoff) bool {
		return h.ToAgent == to.ID && h.Status == models.HandoffOpen && h.Kind == models.HandoffQuestion
	}):
		return "", errors.New(to.Name + " is answering another question in this task now. Go on without its answer, or ask the people in your reply.")
	case ask && on && !waits:
		return "", errors.New(to.Name + " is working on its own part of this task now. Go on without its answer, or ask the people in your reply.")
	case !ask && (on || waits):
		return "", errors.New(to.Name + " is already on a part of this task, or waits for one: it can't take another until it is done. " +
			"Do this part yourself, or say in your reply what is left for it.")
	}
	if _, used, err := q.budgetLeft(ctx, to); err != nil {
		return "", err
	} else if used != nil {
		return "", errors.New(to.Name + " can't work now: it, or the company, has used its budget for this month. " +
			"Do it yourself, or say in your reply what is left for it.")
	}

	// The limits.
	next := depth + 1
	if whole {
		next = depth // the colleague takes its place
	}
	if next > models.MaxHandoffDepth {
		return "", fmt.Errorf("This task has passed through %d agents already, as far as work goes from what a person started: do this yourself, "+
			"or ask the people about it in your reply.", models.MaxHandoffDepth)
	}
	// What a manager passes its team counts apart, against a limit of its own.
	team, others := 0, 0
	for _, h := range given {
		switch {
		case !onTeam(agents, h.FromAgent, h.ToAgent):
			others++
		case h.FromAgent == agent.ID:
			team++
		}
	}
	if onTeam(agents, agent.ID, to.ID) {
		if team >= models.MaxTeamHandoffs {
			return "", fmt.Errorf("You have passed your team %d pieces of work in this task, as many as a manager may: finish the task yourself, "+
				"or ask the people in your reply.", models.MaxTeamHandoffs)
		}
	} else if others >= models.MaxHandoffs {
		return "", fmt.Errorf("This task has had %d pieces of work and questions passed already, as many as a task may: do this yourself.", models.MaxHandoffs)
	}

	// The files: the company's, which the colleague reads where they are.
	var files []string
	for _, f := range in.Files {
		clean, ok := q.store.CleanFilePath(f)
		if !ok || !q.store.IsFile(ctx, clean) {
			return "", errors.New("There is no file " + f + " in the company's files folder (" + q.filesFolder() + "): " +
				"give the files by their paths there, and put one of your workspace there first.")
		}
		files = append(files, clean)
	}

	work := models.Run{AgentID: to.ID, UserID: run.UserID, Skill: skill, Prompt: task, Files: files}
	queued, h, err := q.store.GiveWork(ctx, models.Handoff{RootID: root, Kind: in.Kind, FromRun: run.ID, FromAgent: agent.ID, ToAgent: to.ID, Depth: next, Task: task}, work)
	if err != nil {
		return "", err
	}
	q.Wake()
	slog.Info("work passed", "kind", in.Kind, "run", run.ID, "from", agent.ID, "to", to.ID, "handoff", h.ID, "colleague_run", queued.ID)
	switch {
	case ask:
		return "Asked " + to.Name + ". It answers in this conversation, and its answer comes back to you here, in a new message: " +
			"then you go on with the task. Don't wait for it now: pass what else you pass, then end your reply, saying what you asked whom, " +
			"without a question form, which is for questions to the people.", nil
	case whole:
		return "Handed over to " + to.Name + ": it takes the task from here, in this conversation, and its reply is the answer to it. " +
			"Do no more of the task: end your reply now, saying to whom you handed it, and why.", nil
	}
	return "Given to " + to.Name + ". It does it in this conversation, and its answer comes back to you here, in a new message, once it is done: " +
		"then you go on with the task. Don't wait for it now: give what else you give, then end your reply, " +
		"saying what you gave whom and what you wait for, without a question form, which is for questions to the people.", nil
}

// onTeam reports whether agent to reports to agent from, a manager, among
// agents.
func onTeam(agents []models.Agent, from, to string) bool {
	for _, a := range agents {
		if a.ID == to && a.ReportsTo == from {
			return slices.ContainsFunc(agents, func(m models.Agent) bool { return m.ID == from && m.Manager })
		}
	}
	return false
}

// colleague returns the agent that name names, by its ID or by its name.
func (q *Queue) colleague(ctx context.Context, name string) (models.Agent, error) {
	name = strings.TrimSpace(name)
	a, err := q.store.Agent(ctx, name)
	if err == nil {
		return a, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return models.Agent{}, err
	}
	agents, err := q.store.Agents(ctx)
	if err != nil {
		return models.Agent{}, err
	}
	var ids []string
	for _, a := range agents {
		if strings.EqualFold(a.Name, name) {
			return a, nil
		}
		ids = append(ids, a.ID)
	}
	return models.Agent{}, fmt.Errorf("There is no colleague %q: give one of %s, by ID.", name, list(ids))
}

// list joins names for a sentence.
func list(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

// settleHandoffs ends the work colleagues are done with, and gives the
// answers back to the agents that passed it: a run of each, once all it
// passed in a conversation is done. A hand-over goes back to nobody. Once
// is enough each time a run ends, or is stopped before it starts; the queue
// does it whenever it is woken.
func (q *Queue) settleHandoffs(ctx context.Context) {
	open, err := q.store.HandoffsWith(ctx, models.HandoffOpen)
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("list open work", "err", err)
		}
		return
	}
	for _, h := range open {
		if err := q.finishHandoff(ctx, h); err != nil {
			slog.Error("finish work", "handoff", h.ID, "err", err)
		}
	}

	done, err := q.store.HandoffsWith(ctx, models.HandoffDone)
	if err != nil {
		slog.Error("list finished work", "err", err)
		return
	}
	// By conversation, then by the agent that gave it.
	type giver struct {
		root  int64
		agent string
	}
	var order []giver
	byGiver := map[giver][]models.Handoff{}
	for _, h := range done {
		if h.Kind == models.HandoffWhole {
			// The colleague's reply was the answer: it ends there. Work the
			// agent that handed it over was on goes back now (finishHandoff).
			if err := q.store.GiveBack(ctx, []int64{h.ID}, nil); err != nil {
				slog.Error("end handed-over work", "handoff", h.ID, "err", err)
			}
			q.Wake()
			continue
		}
		g := giver{h.RootID, h.FromAgent}
		if byGiver[g] == nil {
			order = append(order, g)
		}
		byGiver[g] = append(byGiver[g], h)
	}
	for _, g := range order {
		if err := q.giveBack(ctx, g.root, g.agent, byGiver[g]); err != nil {
			slog.Error("give work back", "root", g.root, "agent", g.agent, "err", err)
		}
	}
}

// finishHandoff ends open work h if its colleague is done with it: its runs
// on it have ended, the last without asking people something, and what it
// passed in turn is back. If its last run handed the work over, what goes
// back is what came of that.
func (q *Queue) finishHandoff(ctx context.Context, h models.Handoff) error {
	runs, err := q.store.AgentRunsSince(ctx, h.RootID, h.ToAgent, h.ToRun)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(runs, models.Run.Active) {
		return nil
	}
	if asks, err := q.store.HasOpenQuestions(ctx, h.RootID, h.ToAgent); err != nil || asks {
		return err // it waits for the people's answer
	}
	given, err := q.store.Handoffs(ctx, h.RootID)
	if err != nil {
		return err
	}
	var over *models.Handoff // the hand-over of its last run, if it handed the work over
	for i, o := range given {
		if o.FromAgent != h.ToAgent || o.ID <= h.ID {
			continue
		}
		if !o.Ended() {
			return nil // it waits for a colleague of its own
		}
		if o.Kind == models.HandoffWhole && o.Status == models.HandoffBack && len(runs) > 0 && o.FromRun == runs[len(runs)-1].ID {
			over = &given[i]
		}
	}

	name := h.ToAgent
	to, err := q.store.Agent(ctx, h.ToAgent)
	if err == nil {
		name = to.Name
	}
	var answer string
	var made []string
	if len(runs) == 0 {
		answer = name + " left the office before it was done: it was removed."
	} else {
		last := runs[len(runs)-1]
		switch {
		case last.Status == models.StatusFailed:
			answer = name + " couldn't finish it: " + last.Error
		case last.Status == models.StatusStopped:
			answer = "Someone in the office stopped " + name + " before it was done."
			if last.Result != "" {
				answer += " What it said:\n\n" + last.Result
			}
		case over != nil:
			answer = "(" + name + " handed it over to " + q.agentName(ctx, over.ToAgent) + ", whose answer this is.)\n\n" + strings.TrimSpace(over.Answer)
		case cancelled(ctx, q, last.ID) != "":
			answer = name + " asked the people " + cancelled(ctx, q, last.ID) + ", and it was cancelled: " + name + " didn't finish."
		default:
			answer = last.Result
			if strings.TrimSpace(answer) == "" {
				answer = name + " is done, with nothing to say."
			}
		}
		// The files it made, and those of the colleague it handed the work
		// to: in the company's files, where the agent that passed it the
		// work reads them.
		mine := [][]string{}
		for _, r := range runs {
			mine = append(mine, r.Made)
		}
		if over != nil {
			mine = append(mine, over.Made)
		}
		for _, list := range mine {
			for _, p := range list {
				if len(made) < models.MaxMade && !slices.Contains(made, p) && q.store.IsFile(ctx, p) {
					made = append(made, p) // not if deleted since, say
				}
			}
		}
	}
	return q.store.FinishHandoff(ctx, h.ID, answer, made)
}

// giveBack gives the answers of the work agent gave in the conversation of
// first run root back to it, in a run of its own, once all that work is
// done (done).
func (q *Queue) giveBack(ctx context.Context, root int64, agent string, done []models.Handoff) error {
	given, err := q.store.Handoffs(ctx, root)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(given, func(h models.Handoff) bool { return h.FromAgent == agent && h.Status == models.HandoffOpen }) {
		return nil // it waits for the rest
	}
	ids := make([]int64, len(done))
	for i, h := range done {
		ids[i] = h.ID
	}
	_, errAgent := q.store.Agent(ctx, agent)
	from, errRun := q.store.Run(ctx, done[0].FromRun)
	if _, err := q.store.Run(ctx, root); errors.Is(errAgent, store.ErrNotFound) || errors.Is(err, store.ErrNotFound) {
		return q.store.GiveBack(ctx, ids, nil) // nobody to give them to
	}
	if errRun != nil && !errors.Is(errRun, store.ErrNotFound) {
		return errRun
	}
	back := models.Run{AgentID: agent, UserID: from.UserID, ParentID: root, Prompt: q.backPrompt(ctx, done)}
	if err := q.store.GiveBack(ctx, ids, &back); err != nil {
		return err
	}
	q.Wake()
	return nil
}

// cancelled says which questions of run id someone cancelled, and who:
// "“Which plan?” (Ada cancelled it)"; "" for none.
func cancelled(ctx context.Context, q *Queue, id int64) string {
	qs, err := q.store.CancelledQuestions(ctx, id)
	if err != nil || len(qs) == 0 {
		return ""
	}
	var said []string
	for _, x := range qs {
		said = append(said, "“"+cmpOr(x.Title, "a question")+"” ("+cmpOr(x.ByName, "someone")+" cancelled it)")
	}
	return strings.Join(said, ", ")
}

// backPrompt is what an agent is told when the work it passed comes back.
func (q *Queue) backPrompt(ctx context.Context, done []models.Handoff) string {
	var w strings.Builder
	switch {
	case len(done) == 1 && done[0].Kind == models.HandoffQuestion:
		w.WriteString("Your colleague " + q.agentName(ctx, done[0].ToAgent) + " answered your question.")
	case len(done) == 1:
		w.WriteString("The work you gave your colleague " + q.agentName(ctx, done[0].ToAgent) + " is back.")
	default:
		w.WriteString("What you passed your colleagues is back.")
	}
	for _, h := range done {
		w.WriteString("\n\n")
		if len(done) > 1 {
			w.WriteString("# " + q.agentName(ctx, h.ToAgent) + "\n\n")
		}
		w.WriteString("You asked: " + cut(strings.ReplaceAll(h.Task, "\n", " "), 300) + "\n\nIts answer:\n\n" + strings.TrimSpace(h.Answer))
		if len(h.Made) > 0 {
			w.WriteString("\n\nThe files it made, in the company's files:")
			for _, p := range h.Made {
				w.WriteString("\n- " + filepath.Join(q.filesFolder(), filepath.FromSlash(p)))
			}
		}
	}
	w.WriteString("\n\n---\n\nGo on with the task from here.")
	return w.String()
}

// agentName returns agent id's name, or its ID if it is gone.
func (q *Queue) agentName(ctx context.Context, id string) string {
	if a, err := q.store.Agent(ctx, id); err == nil {
		return a.Name
	}
	return id
}

// stopGiven stops the work run id gave that isn't over, and what came of it:
// the colleagues' runs on it, and the work they gave in turn. It ends as
// stopped, and nothing of it goes back. It reports whether it stopped
// anything.
func (q *Queue) stopGiven(ctx context.Context, id int64) (bool, error) {
	run, err := q.store.Run(ctx, id)
	if err != nil {
		return false, err
	}
	root := run.ID
	if run.ParentID != 0 {
		root = run.ParentID
	}
	return q.stopWork(ctx, root, func(h models.Handoff) bool { return h.FromRun == id })
}

// StopPost stops the work of the post of first run root: every run going in
// it, and the work agents gave in it that isn't over, which ends as
// stopped. It reports false if there was nothing to stop.
func (q *Queue) StopPost(ctx context.Context, root int64) (bool, error) {
	stopped, err := q.stopWork(ctx, root, func(models.Handoff) bool { return true })
	if err != nil {
		return stopped, err
	}
	active, err := q.store.ActiveRuns(ctx, root)
	if err != nil {
		return stopped, err
	}
	for _, r := range active {
		ok, err := q.stopRun(ctx, r.ID)
		if err != nil {
			return stopped, err
		}
		stopped = stopped || ok
	}
	if stopped {
		q.Wake()
	}
	return stopped, nil
}

// stopWork stops the work in the conversation of first run root that
// isn't over and that from picks, with what came of it (see stopGiven).
func (q *Queue) stopWork(ctx context.Context, root int64, from func(models.Handoff) bool) (bool, error) {
	q.giving.Lock() // nobody gives work meanwhile
	defer q.giving.Unlock()
	given, err := q.store.Handoffs(ctx, root)
	if err != nil {
		return false, err
	}
	// The work picked, and what its colleagues gave in turn, and so on.
	var stop []models.Handoff
	for _, h := range given {
		if h.Ended() {
			continue
		}
		if from(h) || slices.ContainsFunc(stop, func(p models.Handoff) bool { return h.FromAgent == p.ToAgent && h.ID > p.ID }) {
			stop = append(stop, h)
		}
	}
	if len(stop) == 0 {
		return false, nil
	}
	// Ended first, so that nothing of it goes back as the runs stop.
	ids := make([]int64, len(stop))
	for i, h := range stop {
		ids[i] = h.ID
	}
	if err := q.store.StopHandoffs(ctx, ids); err != nil {
		return false, err
	}
	for _, h := range stop {
		runs, err := q.store.AgentRunsSince(ctx, root, h.ToAgent, h.ToRun)
		if err != nil {
			return true, err
		}
		for _, r := range runs {
			if r.Active() {
				if _, err := q.stopRun(ctx, r.ID); err != nil {
					return true, err
				}
			}
		}
	}
	slog.Info("work stopped", "root", root, "handoffs", ids)
	return true, nil
}
