package runner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/swarble/swarble/internal/artifacts"
	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/integrations"
	"github.com/swarble/swarble/internal/integrations/mcp"
	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/module"
	"github.com/swarble/swarble/internal/store"
)

// Queue starts queued runs and keeps track of those going. Each agent does
// one run at a time: its later runs wait their turn.
type Queue struct {
	store   *store.Store
	runners map[string]Runner // by ID
	account *Account          // the user that runs agents; nil for Swarble's own

	wake chan struct{}
	wg   sync.WaitGroup // the runs going

	mu      sync.Mutex
	running map[int64]job // the runs going, by run ID
	paused  bool          // WhileStopped is going: no run starts

	statuses statusCache // how the runners stand, as checked lately

	tools   *integrations.Host // serves the tools of agents' integrations, and Swarble's own, to their runs; nil for none
	sources *artifacts.Fetcher // fetches what the sources of the artifacts agents publish give
	modules module.List        // the modules Swarble has (see UseModules)
	// artifacts gives runs the tools to publish artifacts, and tells agents
	// of them (see UseArtifacts).
	artifacts bool

	giving sync.Mutex // held while a run gives a colleague work (see giveWork)
}

// job is a run going.
type job struct {
	agentID string
	stop    context.CancelCauseFunc
}

// errStopped is why a run that someone stopped ended.
var errStopped = errors.New("stopped")

// NewQueue returns the queue of the agents in st, which it runs with
// runners, as account (nil for Swarble's own user).
func NewQueue(st *store.Store, runners []Runner, account *Account) *Queue {
	q := &Queue{
		store:   st,
		runners: map[string]Runner{},
		account: account,
		wake:    make(chan struct{}, 1),
		running: map[int64]job{},
		sources: artifacts.New(st),
	}
	for _, r := range runners {
		q.runners[r.ID()] = r
	}
	return q
}

// UseArtifacts gives runs the tools to publish artifacts, and tells their
// agents how, if on; else they have neither. Call it before Run.
func (q *Queue) UseArtifacts(on bool) { q.artifacts = on }

// ServeIntegrations has runs get the tools of their agents' integrations
// from h.
func (q *Queue) ServeIntegrations(h *integrations.Host) { q.tools = h }

// Account returns the user that runs agents; nil for Swarble's own.
func (q *Queue) Account() *Account { return q.account }

// Runner returns the runner of id, or nil if there is none.
func (q *Queue) Runner(id string) Runner { return q.runners[id] }

// Wake tells the queue that a run was queued, or a schedule changed.
func (q *Queue) Wake() {
	select {
	case q.wake <- struct{}{}:
	default: // it is already woken
	}
}

// Run starts queued runs as their agents become free, and queues the runs
// of the schedules that are due, until ctx ends. Then it stops the runs
// going and waits for them to end.
func (q *Queue) Run(ctx context.Context) {
	// Wake starts new runs at once; the ticker is a safety net.
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		q.queueDue(ctx)
		q.queueLibrarian(ctx)
		q.settleHandoffs(ctx)
		q.startQueued(ctx)
		select {
		case <-ctx.Done():
			q.wg.Wait()
			return
		case <-q.wake:
		case <-tick.C:
		}
	}
}

// startQueued starts each queued run whose agent has no run going.
func (q *Queue) startQueued(ctx context.Context) {
	runs, err := q.store.QueuedRuns(ctx)
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("list queued runs", "err", err)
		}
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.paused {
		return
	}
	for _, run := range runs {
		if q.busy(run.AgentID) {
			continue
		}
		// It may have been stopped, or its agent deleted, since the list.
		if ok, err := q.store.StartRun(ctx, run.ID); err != nil || !ok {
			if err != nil {
				slog.Error("start run", "run", run.ID, "err", err)
			}
			continue
		}
		runCtx, stop := context.WithCancelCause(ctx)
		q.running[run.ID] = job{agentID: run.AgentID, stop: stop}
		q.wg.Add(1)
		go func() {
			defer q.wg.Done()
			q.execute(runCtx, run)
			stop(nil)
			q.mu.Lock()
			delete(q.running, run.ID)
			q.mu.Unlock()
			q.Wake() // its agent may have more runs queued
		}()
	}
}

// busy reports whether agent agentID has a run going. Call it with q.mu held.
func (q *Queue) busy(agentID string) bool {
	for _, j := range q.running {
		if j.agentID == agentID {
			return true
		}
	}
	return false
}

// Stop stops run id: a queued run never starts, and a running one ends; so
// does the work it gave colleagues (see stopGiven). It reports false if the
// run had already ended.
func (q *Queue) Stop(ctx context.Context, id int64) (bool, error) {
	stopped, err := q.stopRun(ctx, id)
	if err != nil || !stopped {
		return stopped, err
	}
	if _, err := q.stopGiven(ctx, id); err != nil {
		return true, err
	}
	q.Wake() // it may have been work a colleague waits for
	return true, nil
}

// stopRun stops run id, and only it, as Stop does.
func (q *Queue) stopRun(ctx context.Context, id int64) (bool, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if j, ok := q.running[id]; ok {
		j.stop(errStopped)
		return true, nil
	}
	return q.store.StopQueuedRun(ctx, id)
}

// StopAgent ends the run agent agentID has going, if any. Delete the agent
// first, so that none of its queued runs starts next.
func (q *Queue) StopAgent(agentID string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.running {
		if j.agentID == agentID {
			j.stop(errStopped)
		}
	}
}

// WhileStopped stops every run going, keeps queued runs from starting, and
// calls f once the runs have ended, as when the server is reset. Then runs
// start again.
func (q *Queue) WhileStopped(ctx context.Context, f func() error) error {
	q.mu.Lock()
	q.paused = true
	for _, j := range q.running {
		j.stop(errStopped)
	}
	q.mu.Unlock()
	defer func() {
		q.mu.Lock()
		q.paused = false
		q.mu.Unlock()
		q.Wake()
	}()
	// A runner ends within its WaitDelay of being stopped, and its run is
	// saved: then it is out of q.running.
	deadline := time.Now().Add(30 * time.Second)
	for {
		q.mu.Lock()
		going := len(q.running)
		q.mu.Unlock()
		if going == 0 {
			return f()
		}
		if time.Now().After(deadline) {
			return errors.New("the runs going didn't stop")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// execute has the agent's runner work on run, saving its steps as they come,
// and records how the run ended: why it failed, if it did, in the language
// of ctx (see i18n.Language).
func (q *Queue) execute(ctx context.Context, run models.Run) {
	// Saving goes on after ctx ends: a stopped run is still recorded.
	save := context.WithoutCancel(ctx)
	lang := i18n.Language(save)
	log := slog.With("run", run.ID, "agent", run.AgentID)
	run.Status = models.StatusFailed
	var questions []models.Question // what its reply asks the people
	defer func() {
		if err := q.store.FinishRun(save, run, questions); err != nil {
			log.Error("save run", "err", err)
		}
		log.Info("run ended", "status", run.Status, "cost_usd", run.CostUSD)
		q.modules.Emit(save, module.Event{Kind: module.RunEnded, Run: run})
	}()

	j, rn, tools, err := q.prepare(ctx, save, run)
	defer tools.Close()
	defer j.forgetBrowserSecrets()
	if errors.Is(context.Cause(ctx), errStopped) {
		run.Status = models.StatusStopped // while it cloned a repository
		return
	}
	if err != nil {
		run.Error = i18n.Text(lang, err)
		return
	}
	log.Info("run started", "name", j.Agent.Name, "runner", rn.ID(), "workspace", j.Dir, "sign_in", j.SignIn)

	// What it made: the company's files written while it ran. A file
	// system's clock may round down to the second.
	since := time.Now().Truncate(time.Second).UnixMilli()
	res, err := rn.Run(ctx, j, func(kind, text string) {
		if kind == models.EventText {
			if text, _ = models.TakeQuestions(text); text == "" {
				return
			}
		}
		if err := q.store.AddEvent(save, run.ID, kind, text); err != nil {
			log.Error("save step", "err", err)
		}
	})
	// The files given with it are on the post already.
	run.Made = slices.DeleteFunc(q.store.MadeFiles(save, since), func(p string) bool { return slices.Contains(run.Files, p) })
	if res != nil {
		run.SessionID, run.CostUSD = res.SessionID, res.CostUSD
		run.InputTokens, run.ContextTokens = res.InputTokens, res.ContextTokens
	}
	switch {
	case errors.Is(context.Cause(ctx), errStopped):
		run.Status = models.StatusStopped
	case ctx.Err() != nil:
		run.Error = i18n.Sprintf(lang, "Swarble stopped before the run ended.")
	case err != nil:
		run.Error = i18n.Text(lang, err)
	case res.IsError:
		run.Error = res.Text // the runner's words, or Swarble's in lang
		if run.Error == "" {
			run.Error = i18n.Sprintf(lang, "The runner reported an error.")
		}
	default:
		run.Status = models.StatusDone
		run.Result, questions = models.TakeQuestions(shortPaths(res.Text, j.Files, q.store.FilesFolder()))
		if len(questions) > 0 && q.passed(save, run) {
			questions = nil // it waits for its colleagues, not for the people
		}
		q.addressQuestions(save, questions)
		run.Asking = len(questions) > 0
	}
}

// addressQuestions finds the person each of questions asks, by the name the
// agent gave: their full name, or their first name, in any case. A name of
// nobody asks everyone.
func (q *Queue) addressQuestions(ctx context.Context, questions []models.Question) {
	if len(questions) == 0 {
		return
	}
	people, err := q.store.Users(ctx)
	if err != nil {
		slog.Error("list people", "err", err)
	}
	for i := range questions {
		name := strings.TrimSpace(strings.TrimPrefix(questions[i].ToName, "@"))
		questions[i].To, questions[i].ToName = 0, ""
		if name == "" {
			continue
		}
		for _, p := range people {
			first, _, _ := strings.Cut(p.Name, " ")
			if strings.EqualFold(p.Name, name) || strings.EqualFold(first, name) {
				questions[i].To, questions[i].ToName = p.ID, p.Name
				break
			}
		}
	}
}

// passed reports whether run passed a colleague work or a question.
func (q *Queue) passed(ctx context.Context, run models.Run) bool {
	root := run.ID
	if run.ParentID != 0 {
		root = run.ParentID
	}
	given, err := q.store.Handoffs(ctx, root)
	return err == nil && slices.ContainsFunc(given, func(h models.Handoff) bool { return h.FromRun == run.ID })
}

// prepare gathers what run needs, and the runner that does it, bringing its
// agent's copies of the code repositories up to date. ctx is the run's,
// which stopping it ends; save outlives it. Its errors are written for the
// people of the office (see i18n.Errorf), but for the store's; the steps it
// adds to the run's post are in the language of ctx.
func (q *Queue) prepare(ctx, save context.Context, run models.Run) (Job, Runner, integrations.Tools, error) {
	agent, err := q.store.Agent(save, run.AgentID)
	if err != nil {
		return Job{}, nil, integrations.Tools{}, i18n.Errorf("Its agent couldn't be read: %w", err)
	}
	info, _ := models.RunnerByID(agent.Runner)
	var maxCost float64
	rn := q.runners[agent.Runner]
	if rn == nil || rn.Path() == "" {
		return Job{}, nil, integrations.Tools{}, i18n.Errorf("%s isn't installed on this computer. An admin can see how to install it in Settings → AI.", info.Name)
	}
	if on, err := q.store.RunnerOn(save, rn.ID()); err != nil {
		return Job{}, nil, integrations.Tools{}, err
	} else if !on {
		return Job{}, nil, integrations.Tools{}, i18n.Errorf("%s is turned off on this computer. An admin can turn it on in Settings → AI.", info.Name)
	}
	// What it may spend: nothing once the company's budget is used up.
	if left, used, err := q.budgetLeft(save); err != nil {
		return Job{}, nil, integrations.Tools{}, err
	} else if used != nil {
		return Job{}, nil, integrations.Tools{}, used
	} else if left > 0 {
		maxCost = left
	}
	provider, err := q.store.Provider(save, agent.Provider)
	if err != nil {
		return Job{}, nil, integrations.Tools{}, i18n.Errorf("Its AI provider, %s, isn't one Swarble knows.", agent.Provider)
	}
	if !slices.Contains(info.Providers, provider.ID) {
		// opencode ran Claude's and OpenAI's models before Claude Code and
		// Codex took them.
		return Job{}, nil, integrations.Tools{}, i18n.Errorf("%s doesn't run %s's models. An admin can have the agent think with another runner, in its settings.", info.Name, provider.Name)
	}
	access, err := q.store.Access(save)
	if err != nil {
		return Job{}, nil, integrations.Tools{}, err
	}
	agent.Tools = access.ToolsOf(agent.Tools)
	j := Job{Agent: agent, Provider: provider.ID, Address: provider.Address, Account: q.account, Access: access, MaxCost: maxCost}

	// What it thinks with: the company's key for its provider, or the
	// runner's own sign-in on this computer, as an admin chose it pays (see
	// models.PaysWith).
	if !provider.Local {
		key, err := q.store.ProviderKey(save, provider.ID)
		if err != nil {
			return Job{}, nil, integrations.Tools{}, err
		}
		chose := ""
		if info.SignIn != nil && info.SignIn.Provider == provider.ID {
			pays, err := q.store.RunnersPay(save)
			if err != nil {
				return Job{}, nil, integrations.Tools{}, err
			}
			chose = pays[info.ID]
		}
		signedIn := chose != models.PayKey && key == "" || chose == models.PayPlan
		if signedIn {
			signedIn = slices.Contains(q.Status(save, rn.ID(), false).SignedIn, provider.ID)
		}
		switch models.PaysWith(chose, key != "", signedIn) {
		case "key":
			j.Env = append(j.Env, provider.KeyEnv+"="+key)
		case "sign-in":
			j.SignIn = true
		default:
			switch chose {
			case models.PayKey:
				return Job{}, nil, integrations.Tools{}, i18n.Errorf("%[2]s pays with the company's %[1]s API key, and there is none yet. "+
					"An admin can add one, or have it pay with a plan, in Settings → AI.", provider.Name, info.Name)
			case models.PayPlan:
				return Job{}, nil, integrations.Tools{}, i18n.Errorf("%[1]s pays with a %[2]s plan, and isn't signed in to %[3]s on this computer. "+
					"An admin can sign it in, or have it pay with the company's API key, in Settings → AI.", info.Name, info.SignIn.Plan, provider.Name)
			}
			return Job{}, nil, integrations.Tools{}, i18n.Errorf("There is no %[1]s API key yet, and %[2]s isn't signed in to %[1]s on this computer. "+
				"An admin can add a key, or sign %[2]s in, in Settings → AI.", provider.Name, info.Name)
		}
	}

	var skill *models.Skill
	if run.Skill != "" {
		sk, err := q.store.Skill(save, agent.ID, run.Skill)
		if err != nil {
			return Job{}, nil, integrations.Tools{}, i18n.Errorf("Its skill %s isn't there anymore.", run.Skill)
		}
		skill = &sk
	}
	giver := ""
	if run.GivenBy != "" {
		giver = q.agentName(save, run.GivenBy)
	}
	j.Files = q.filesFolder()
	j.Prompt = taskPrompt(run, skill, giver, j.Files)
	// The librarian's review, and a reply to it, which may ask it for more:
	// both have its tools.
	librarian := run.Purpose == models.PurposeLibrarian
	if librarian {
		j.Prompt = librarianTask(run)
	}
	if run.ParentID != 0 {
		if root, err := q.store.Run(save, run.ParentID); err == nil && root.Purpose == models.PurposeLibrarian {
			librarian = true
		}
		// Each agent of a conversation goes on with a session of its own
		// there; a colleague given work starts one, if it has none yet.
		if j.Session, err = q.store.ConversationSession(save, run.ParentID, agent.ID); err != nil {
			return Job{}, nil, integrations.Tools{}, err
		}
		if j.Session == "" && run.GivenBy == "" {
			return Job{}, nil, integrations.Tools{}, i18n.Errorf("There is no conversation to continue: the first run ended before it started one. Run the task again instead.")
		}
		q.rotateSession(save, run, rn, &j)
	}

	// The runners name files by their real path: name the workspace so too.
	j.Dir = agent.Workspace
	if real, err := filepath.EvalSymlinks(j.Dir); err == nil {
		j.Dir = real
	}
	j.Data = q.store.Folder()
	if real, err := filepath.EvalSymlinks(j.Data); err == nil {
		j.Data = real
	}
	agents, err := q.store.Agents(save)
	if err != nil {
		return Job{}, nil, integrations.Tools{}, err
	}
	for _, a := range agents {
		if a.ID != agent.ID {
			j.Others = append(j.Others, a.ID)
		}
	}
	if slices.Contains(agent.Tools, "browser") {
		var env []string
		if j.Browser, env = browserCommand(j, access.BrowserWindow); j.Browser == nil {
			agent.Tools = slices.DeleteFunc(agent.Tools, func(t string) bool { return t == "browser" })
			j.Agent = agent
		}
		j.Env = append(j.Env, env...)
	}

	b := briefing{access: access, files: j.Files}
	if b.company, err = q.store.Company(save); err != nil {
		return Job{}, nil, integrations.Tools{}, err
	}
	if b.language, err = q.store.Language(save); err != nil {
		return Job{}, nil, integrations.Tools{}, err
	}
	if b.people, err = q.store.Users(save); err != nil {
		return Job{}, nil, integrations.Tools{}, err
	}
	for _, p := range b.people {
		if p.ID == run.UserID {
			b.askedBy = p.Name
			if p.Title != "" {
				b.askedBy += " (" + p.Title + ")"
			}
		}
	}
	if b.questions, err = q.store.ConversationQuestions(save, rootOf(run), agent.ID); err != nil {
		return Job{}, nil, integrations.Tools{}, err
	}
	rules, err := q.store.Rules(save)
	if err != nil {
		return Job{}, nil, integrations.Tools{}, err
	}
	b.rules = rules.Content
	if err := q.store.CopyMemory(save, agent.ID); err != nil {
		return Job{}, nil, integrations.Tools{}, i18n.Errorf("The company memory couldn't be copied into its workspace: %w", err)
	}
	notes, files, err := q.store.MemoryForAgents(save)
	if err != nil {
		return Job{}, nil, integrations.Tools{}, err
	}
	own, err := q.store.AgentMemory(save, agent.ID)
	if err != nil {
		return Job{}, nil, integrations.Tools{}, err
	}
	b.memory = planMemory(models.BudgetFor(agent.Window()), notes, files, own, q.findForTask(save, run, skill, agent.ID))
	b.memoryTools = q.tools != nil
	secrets, err := q.store.SecretValues(save, agent.Secrets)
	if err != nil {
		return Job{}, nil, integrations.Tools{}, err
	}
	for _, sec := range secrets {
		b.secrets = append(b.secrets, sec.Secret)
		if !sec.Missing {
			j.Env = append(j.Env, sec.Name+"="+sec.Value)
		}
	}
	var repos []Repo
	for _, name := range agent.Repositories {
		r, err := q.store.Repository(save, name)
		if err != nil {
			continue // removed since: the agent works without it
		}
		token, err := q.store.RepositoryToken(save, name)
		if err != nil {
			return Job{}, nil, integrations.Tools{}, err
		}
		repos = append(repos, Repo{Repository: r, Token: token})
	}
	b.repos = syncRepos(ctx, j, repos, func(text string) {
		q.store.AddEvent(save, run.ID, models.EventTool, text)
	})
	if ctx.Err() != nil {
		return Job{}, nil, integrations.Tools{}, ctx.Err()
	}
	j.Env = append(j.Env, tokenEnv(repos)...)
	tools, err := q.openTools(save, j)
	if err != nil {
		return Job{}, nil, integrations.Tools{}, err
	}
	if q.tools != nil {
		// Swarble's own tools: the memory's, publishing artifacts if they
		// are on, and passing its colleagues work, if it has any.
		if b.colleagues, err = q.colleagues(save, agent.ID); err != nil {
			tools.Close()
			return Job{}, nil, integrations.Tools{}, err
		}
		name := officeServer
		if slices.Contains(agent.MCPServers, name) {
			name = officeServerAlt
		}
		tools.Add(q.tools, map[string]mcp.Server{name: q.officeTools(ctx, run, j, len(b.colleagues) > 0, librarian)})
		b.artifacts = q.artifacts
	}
	b.modules = q.moduleTools(save, run, j, &tools)
	j.Integrations, b.tools = tools.Servers, tools.Notes
	j.System = systemPrompt(agent, b)
	// Last, so that nothing after it leaves the file behind.
	if err := j.giveBrowserSecrets(secrets); err != nil {
		tools.Close()
		return Job{}, nil, integrations.Tools{}, i18n.Errorf("Its secrets couldn't be given to its browser: %w", err)
	}
	if j.Session != "" {
		j.Update = replyBriefing(b)
	}
	return j, rn, tools, nil
}

// colleagues returns the agents but agent id, by name, as many as it is
// told of.
func (q *Queue) colleagues(ctx context.Context, id string) ([]models.Agent, error) {
	agents, err := q.store.Agents(ctx)
	if err != nil {
		return nil, err
	}
	agents = slices.DeleteFunc(agents, func(a models.Agent) bool { return a.ID == id })
	return agents[:min(len(agents), maxColleagues)], nil
}

// openTools serves the tools of the integrations of the agent of job to
// its run, and says what it is told of them. Integrations removed since are
// left out.
func (q *Queue) openTools(ctx context.Context, j Job) (integrations.Tools, error) {
	a := j.Agent
	var list []models.Integration
	for _, id := range a.Integrations {
		in, err := q.store.Integration(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return integrations.Tools{}, err
		}
		list = append(list, in)
	}
	if len(list) == 0 {
		return integrations.Tools{}, nil
	}
	if q.tools == nil {
		return integrations.Tools{Notes: []string{"Your integrations' tools can't be served on this computer now, so you have none: " +
			"if your task needs them, say so in your reply."}}, nil
	}
	taken := func(name string) bool {
		return name == browserServer || name == officeServer || name == officeServerAlt || slices.Contains(a.MCPServers, name)
	}
	return q.tools.Open(list, integrations.Run{Agent: a, Dir: j.Files, Store: q.store}, taken), nil
}

// filesFolder returns the company's files folder by its real path, as the
// runners name files.
func (q *Queue) filesFolder() string {
	dir := q.store.FilesFolder()
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		return real
	}
	return dir
}

// findForTask searches the memory for what run, of agent agentID, may need,
// before it starts: in the company memory and the agent's own, with what
// its person wrote (for a reply, with what the conversation started with
// too), and for a skill, with what the skill is. It finds nothing in a
// greeting. What can't be searched is left out: the run goes on without.
func (q *Queue) findForTask(ctx context.Context, run models.Run, skill *models.Skill, agentID string) []models.MemoryHit {
	text := run.Prompt
	if skill != nil {
		text = skill.Name + " " + skill.Description + " " + text
	}
	if run.ParentID != 0 {
		if root, err := q.store.Run(ctx, run.ParentID); err == nil {
			text = root.Prompt + "\n" + text
		}
	}
	hits, err := q.store.Search(ctx, store.SearchQuery{
		Text:    text,
		AgentID: agentID,
		Scopes:  []string{models.ScopeCompany, models.ScopeOwn},
		Limit:   6,
		// A long task matches a little of everything: what is found has two
		// of its words at least.
		MinTerms: 2,
	})
	if err != nil {
		slog.Warn("search the memory for a run", "run", run.ID, "err", err)
		return nil
	}
	return hits
}

// rotateShare is how full of its context window, in percent, an opencode
// session may get before its agent goes on in a fresh one.
const rotateShare = 60

// rotateSession has run, a reply, go on in a fresh session of its runner
// rn, if the session it would continue has filled more than rotateShare
// percent of its model's context window: with a note of what the
// conversation is, in place of all that was said in it, and a step of the
// run's post that says so, in the language of ctx. It is for opencode only:
// Claude Code makes room in a long session itself.
func (q *Queue) rotateSession(ctx context.Context, run models.Run, rn Runner, j *Job) {
	if j.Session == "" || rn.ID() != models.RunnerOpenCode {
		return
	}
	last, err := q.store.LastSessionRun(ctx, run.ParentID, j.Agent.ID)
	window := int64(j.Agent.Window())
	if err != nil || last.ContextTokens*100 <= window*rotateShare {
		return
	}
	root, err := q.store.Run(ctx, run.ParentID)
	if err != nil {
		return
	}
	note := "This conversation got too long for your model's context, so you go on with it in a fresh session, " +
		"without what was said in it before. It started with this task:\n\n" + cut(strings.TrimSpace(root.Prompt), 1500)
	if r := strings.TrimSpace(last.Result); r != "" {
		note += "\n\nYour last reply in it:\n\n" + cut(r, 1500)
	}
	if len(last.Made) > 0 {
		note += "\n\nThe files you made then, in the company's files: " + strings.Join(last.Made, ", ")
	}
	if q.tools != nil {
		note += fmt.Sprintf("\n\nread_memory with %s:%d reads the whole conversation, if you need more of it.", models.RefPost, root.ID)
	}
	j.Session = ""
	j.Prompt = note + "\n\n---\n\n" + j.Prompt
	q.store.AddEvent(ctx, run.ID, models.EventTool, i18n.Sprintf(i18n.Language(ctx), "Fresh session: the last one had filled %d%% of the model's context window", last.ContextTokens*100/window))
}

// rootOf returns the first run of the conversation run is in.
func rootOf(run models.Run) int64 {
	if run.ParentID != 0 {
		return run.ParentID
	}
	return run.ID
}
