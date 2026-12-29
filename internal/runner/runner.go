// Package runner runs agents. Swarble has no agent loop of its own: a
// runner is an agent tool that has one, run as a program, headless. Each run
// is one child process.
//
// This file is what every runner shares: the Runner interface, what a run is
// given and gives back, and how its program starts. queue.go takes queued
// runs and starts them, one at a time per agent; claude.go runs Claude Code,
// opencode.go opencode and codex.go Codex; account.go has the user of the
// computer that runs agents.
package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

// Runner runs agents with one agent tool.
type Runner interface {
	// ID is models.RunnerClaude, models.RunnerOpenCode or models.RunnerCodex.
	ID() string
	// Path is the tool's executable, or "" if Swarble found none (see
	// locator).
	Path() string
	// Check says how the tool stands, run as account: its version, and the
	// providers it is signed in to by itself (see Status).
	Check(ctx context.Context, account *Account) Status
	// Run has the tool work on job until it ends or ctx ends. It calls step
	// with each thing the agent says (models.EventText) and each tool it uses
	// (models.EventTool), as they happen. It returns an error only if the tool
	// ended without a result: a result with IsError set is returned as is.
	Run(ctx context.Context, job Job, step func(kind, text string)) (*Result, error)
}

// Job is what a run is given.
type Job struct {
	Agent    models.Agent  // its Tools only those this computer allows (see models.Access)
	Dir      string        // the workspace, by its real path: the run works in it, and only it sees it
	Files    string        // the company's files folder, by its real path, which every agent and person shares
	Prompt   string        // the task
	System   string        // what the agent is told before the task: who it is and what it knows
	Session  string        // the session to continue, for a reply; "" for a new one
	Provider string        // the AI provider of its model, set up (see models.Provider)
	Address  string        // where a local provider answers
	SignIn   bool          // it thinks with the runner's own sign-in on this computer, not an API key of the company's
	Env      []string      // more environment, KEY=value: the provider's API key, the secrets, the repositories' tokens
	Account  *Account      // the user of the computer that runs it; nil for Swarble's own
	Access   models.Access // what agents may do on this computer
	Data     string        // Swarble's data folder, by its real path: out of every agent's reach (see offLimits)
	Others   []string      // the IDs of the other agents, whose folders and workspaces are out of its reach
	Browser  []string      // the command of the browser's MCP server, if the agent has one
	MaxCost  float64       // the most the run may spend, in US dollars, as the budgets allow; 0 for no limit (see models.Budget)
	// Integrations are the MCP servers of the agent's integrations, which
	// Swarble serves for this run (see integrations.Host): their addresses,
	// by name.
	Integrations map[string]string
	// Update is, for a reply, what the agent is told that changes from one
	// run of a conversation to the next (see replyBriefing): for a runner
	// whose session keeps the instructions it began with, as Codex's does.
	Update string
}

// locator finds the executable of a runner: the one Swarble was given, or
// one where the runner's installers put it. Until it finds one, it looks
// again each time it is asked, so that a runner installed while Swarble
// runs is found without a restart.
type locator struct {
	mu   sync.Mutex
	path string                 // the executable; "" while there is none
	want string                 // the executable Swarble was given; "" to look for one
	find func() (string, error) // where the runner's installers put it; nil to look no more
}

// Path returns the runner's executable, or "" if there is none yet.
func (l *locator) Path() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.path != "" || l.find == nil {
		return l.path
	}
	if l.want == "" {
		l.path, _ = l.find()
	} else if _, err := exec.LookPath(l.want); err == nil {
		l.path = l.want
	}
	return l.path
}

// InHome reports whether path is in the home folder of the user Swarble
// runs as: where a runner's own installer puts it, as against a system
// folder, where an image or a package manager does.
func InHome(path string) bool {
	home, err := os.UserHomeDir()
	return err == nil && home != "" && strings.HasPrefix(path, home+string(os.PathSeparator))
}

// look sets l up to find the executable at want, or, if want is "", the
// one find finds.
func (l *locator) look(want string, find func() (string, error)) {
	l.want, l.find = want, find
}

// StateFolder is the folder of a workspace where Swarble keeps what the
// runners keep of a run: their sessions, settings and the browser's
// profile. It is hidden from people, like every name starting with ".".
const StateFolder = ".swarble"

// state returns the path of name in the job's StateFolder, making the
// folder if it is new.
func (j Job) state(name string) (string, error) {
	dir, err := ownFolder(j.Dir, StateFolder)
	if err != nil {
		return "", err
	}
	if err := os.Mkdir(dir, 0o770); err == nil {
		// As the workspace: what the user that runs agents makes in it,
		// Swarble may read and delete.
		if err := os.Chmod(dir, 0o770|os.ModeSetgid); err != nil {
			return "", err
		}
	} else if !os.IsExist(err) {
		return "", err
	}
	return filepath.Join(dir, name), nil
}

// ownFolder returns the path of name in the workspace dir, where Swarble
// keeps a folder of its own. What an agent put in its place that isn't a
// folder, as a link to another agent's, goes first: what Swarble writes
// there stays in this workspace.
func ownFolder(dir, name string) (string, error) {
	path := filepath.Join(dir, name)
	if fi, err := os.Lstat(path); err == nil && (fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir()) {
		if err := os.Remove(path); err != nil {
			return "", err
		}
	}
	return path, nil
}

// aPath is a path a run must keep out of: a file, or a folder with
// everything in it.
type aPath struct {
	path   string
	folder bool
}

// offLimits are the paths of Swarble's own data that a run of job neither
// reads nor changes, whatever the access allows: the database, its key, the
// search index (which has the other agents' own memories), the HTTPS
// certificates, and the other agents' folders and workspaces, where
// their sessions, browser sign-ins and MCP servers' settings are. readOnly
// are those it may read but not change: the agents' folders, its own too,
// and the company memory, which it gets a copy of; and the .claude folder
// of the company's files, which Claude Code would take skills from for
// every agent.
func offLimits(job Job) (hidden, readOnly []aPath) {
	if job.Data == "" {
		return nil, nil
	}
	in := func(parts ...string) string { return filepath.Join(append([]string{job.Data}, parts...)...) }
	for _, f := range []string{"swarble.db", "swarble.db-wal", "swarble.db-shm", "secret.key", store.IndexFile, store.IndexFile + "-wal", store.IndexFile + "-shm"} {
		hidden = append(hidden, aPath{path: in(f)})
	}
	hidden = append(hidden, aPath{path: in("certs"), folder: true})
	for _, id := range job.Others {
		if models.ValidFolderName(id) && id != job.Agent.ID {
			hidden = append(hidden, aPath{path: in("agents", id), folder: true}, aPath{path: in("workspaces", id), folder: true})
		}
	}
	readOnly = []aPath{{path: in("agents"), folder: true}, {path: in("memory"), folder: true}}
	if job.Files != "" {
		readOnly = append(readOnly, aPath{path: filepath.Join(job.Files, ".claude"), folder: true})
	}
	return hidden, readOnly
}

// mcpServer is an MCP server of an agent's mcp.json, which is in Claude
// Code's format: a program it starts (Command), or an address (URL).
type mcpServer struct {
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
}

// agentMCPServers are the MCP servers of agent a's mcp.json, by name; nil
// if it has none.
func agentMCPServers(a models.Agent) (map[string]mcpServer, error) {
	if len(a.MCPServers) == 0 {
		return nil, nil
	}
	data, err := os.ReadFile(filepath.Join(a.Folder, models.MCPFile))
	if err != nil {
		return nil, err
	}
	var file struct {
		MCPServers map[string]mcpServer `json:"mcpServers"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("%s: %w", models.MCPFile, err)
	}
	return file.MCPServers, nil
}

// browserServer is the name of the browser's MCP server, so that its tools
// are mcp__swarble-browser__browser_navigate and the like.
const browserServer = "swarble-browser"

// BrowserFolder is the folder of the company's files where the browser
// saves its screenshots and downloads, for people to see.
const BrowserFolder = "browser"

// Result is how a run ended, as the runner reported it.
type Result struct {
	Text      string  // the agent's last message, or what went wrong if IsError
	SessionID string  // to continue the session in a reply
	CostUSD   float64 // what the run cost
	IsError   bool
	// The tokens its model read: in all its calls, cached or not, and in
	// its last call (see models.Run); 0 if the runner didn't say.
	InputTokens   int64
	ContextTokens int64
}

// usage adds up the tokens a run's model read, call by call, as a runner
// reports them.
type usage struct {
	input, last int64
	lastCall    string // the ID of the call counted last, if the runner gives calls one
}

// add counts a call of the model that read tokens tokens, cached or not.
// A runner may report a call more than once, with its ID each time: it is
// counted once.
func (u *usage) add(call string, tokens int64) {
	if tokens <= 0 {
		return
	}
	if call == "" || call != u.lastCall {
		u.input += tokens
	}
	u.last, u.lastCall = tokens, call
}

// command returns the command that runs exe with args in job.Dir, as
// job.Account. The task goes on its stdin.
//
// Stopping asks the program to end, so it can stop the commands it started;
// it is killed if it hasn't ended 10 seconds later.
func command(ctx context.Context, job Job, exe string, args ...string) *exec.Cmd {
	name := exe
	if job.Account != nil {
		name, args = job.Account.wrap(exe, args)
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = job.Dir
	cmd.Env = append(environment(job.Account), job.Env...)
	cmd.Stdin = strings.NewReader(job.Prompt) // not in argv: no size limit, not in `ps`
	// setpriv and sh exec the program in their place: the signal reaches it.
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 10 * time.Second
	return cmd
}

// environment returns Swarble's environment for a run, as account if it
// isn't nil: without API keys of its own, which only Job.Env hands a run.
func environment(account *Account) []string {
	env := []string{}
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		switch {
		case strings.HasSuffix(key, "_API_KEY"), strings.HasPrefix(key, "ANTHROPIC_"), strings.HasPrefix(key, "OPENAI_"):
			continue
		case key == "CLAUDE_CODE_ADDITIONAL_DIRECTORIES_CLAUDE_MD":
			continue // the CLAUDE.md files of the company's files folder would reach every agent
		case account != nil && (key == "HOME" || key == "USER" || key == "LOGNAME"):
			continue
		}
		env = append(env, kv)
	}
	if account != nil {
		env = append(env, "HOME="+account.Home, "USER="+account.Name, "LOGNAME="+account.Name)
	}
	return env
}

// output runs cmd, passing each line it writes to line, and returns what it
// wrote to stderr, for when it ends without a result.
func output(cmd *exec.Cmd, line func([]byte)) (stderr string, err error) {
	stdout := &lineWriter{line: line}
	var errBuf bytes.Buffer
	cmd.Stdout, cmd.Stderr = stdout, &errBuf
	err = cmd.Run()
	stdout.flush()
	msg := strings.TrimSpace(errBuf.String())
	if msg == "" {
		msg = "no output"
	}
	return cut(msg, 2000), err
}

// taskPrompt is the task of run as its agent is given it: what the person
// wrote, and the files they gave with it. A run of a skill, which someone
// started with a click or a schedule started, is the skill's instructions,
// and what the person wrote is what this run is for. giver names the
// colleague that passed the run its task, if one did (Run.GivenBy, as
// Run.GivenAs): then what it wrote is the task, and the agent's reply goes
// back to it, or for a hand-over, is the answer to the task. files is the
// company's files folder, where the files given with it are.
func taskPrompt(run models.Run, skill *models.Skill, giver, files string) string {
	prompt := run.Prompt
	if giver != "" && skill == nil {
		switch run.GivenAs {
		case models.HandoffWhole:
			prompt = "Your colleague " + giver + " hands you a task it was on: you take it from here. What it says:\n\n" + run.Prompt
		case models.HandoffQuestion:
			prompt = "Your colleague " + giver + " asks you a question, about a task it is on:\n\n" + run.Prompt +
				"\n\nAnswer it from what you know and can find out quickly; don't do its task."
		default:
			prompt = "Your colleague " + giver + " gives you a part of a task it is on. What it asks of you:\n\n" + run.Prompt
		}
	}
	if skill != nil {
		why := "someone in the office ran it with a click"
		switch {
		case giver != "" && run.GivenAs == models.HandoffWhole:
			why = "your colleague " + giver + " hands you a task it was on, which you take from here"
		case giver != "":
			why = "your colleague " + giver + " asks you to, for a part of a task it is on"
		case run.ScheduleID != 0:
			why = "it runs on a schedule someone in the office set"
		}
		prompt = "Use your skill " + skill.Name + " now: " + why + ". Its instructions:\n\n" +
			strings.TrimSpace(skill.Instructions)
		if p := strings.TrimSpace(run.Prompt); p != "" {
			prompt += "\n\n---\n\nWhat this run is for"
			if skill.Input != "" {
				prompt += " (" + skill.Input + ")"
			}
			prompt += ": " + p
		}
	}
	if len(run.Files) > 0 {
		prompt += "\n\nThe files given with this task, in the company's files:"
		for _, f := range run.Files {
			prompt += "\n- " + filepath.Join(files, filepath.FromSlash(f))
		}
	}
	switch {
	case giver != "" && run.GivenAs == models.HandoffWhole:
		prompt += "\n\nYour reply is the answer to the task, as " + giver + "'s would have been; the people of the office see it."
	case giver != "":
		prompt += "\n\nYour reply goes back to " + giver + ", which goes on with the task; the people of the office see it too."
	}
	return prompt
}

// shortPaths writes the company's files in text, an agent's reply, by
// their paths in the folder, as people open them: [the report](reports/may.md)
// rather than by its full path. folders are the folder's names: its path,
// and its real path.
func shortPaths(text string, folders ...string) string {
	for _, f := range folders {
		if f != "" {
			text = strings.ReplaceAll(text, f+string(filepath.Separator), "")
		}
	}
	return text
}

// filesFolder names the company's files folder, folder, in what an agent
// is told.
func filesFolder(folder string) string {
	if folder == "" {
		return "the company's files folder"
	}
	return folder
}

// replyBriefing is what changes in what an agent is told from one run of a
// conversation to the next, which systemPrompt says last: who gave it the
// task, its questions, and what Swarble found for this run. A runner whose
// session keeps the instructions it began with is given it with a reply
// (Job.Update).
func replyBriefing(b briefing) string {
	var w strings.Builder
	writeTask(&w, b.askedBy, b.questions)
	writeFound(&w, b.memory, b.memoryTools)
	return strings.TrimSpace(w.String())
}

// briefing is what an agent is told before a run, besides who it is.
type briefing struct {
	company  string
	language models.Language // the company's language, which it writes in: the default one if none
	files    string          // the company's files folder
	rules    string          // the company's rules, which every agent follows
	memory   memoryBriefing  // what it is told of the memory (see planMemory)
	secrets  []models.Secret // the secrets it gets, without their values
	repos    []repoState     // its copies of the code repositories, as they are now
	access   models.Access   // what agents may do on this computer
	tools    []string        // what it is told of each of its integrations
	modules  []moduleNote    // what it is told of the modules whose tools it has

	colleagues  []models.Agent    // the other agents, whom it can pass work to; none if it can't now
	people      []models.User     // the people of the office, by name
	askedBy     string            // who gave the task, or made its schedule: their name, and their title
	questions   []models.Question // the questions it asked in this conversation
	artifacts   bool              // it has the tools to publish artifacts
	memoryTools bool              // it has the tools to search the memory and remember (see memorytools.go)
}

// systemPrompt tells agent a who it is in a run, and what it knows (b).
func systemPrompt(a models.Agent, b briefing) string {
	var w strings.Builder
	w.WriteString("You are " + a.Name)
	if a.Title != "" {
		w.WriteString(" (" + a.Title + ")")
	}
	w.WriteString(", an AI agent in a Swarble office")
	if b.company != "" {
		w.WriteString(" at " + b.company)
	}
	w.WriteString(", where people and AI agents work together. " +
		"Someone in the office gave you the task in this conversation. Nobody can answer you while you work: " +
		"if something is unclear, choose what is most sensible, and say what you chose. " +
		"Your last message is your reply to them: say what you did, and where any files you made are. " +
		"They can answer your reply, and you go on from there: when you can't do the task without their answer, " +
		"or the task asks you to ask them something, ask it as a form at the end of your reply (see Asking the people below). " +
		"The company's files are in " + filesFolder(b.files) + ", a folder that every person and agent of the office shares: " +
		"put each file you make for people there, in a folder that fits it (reports/, say), and look there for the files a task names. " +
		"Link such a file in your reply by its path in that folder, like [the report](reports/may.md) or ![the chart](charts/may.png): people open it from your reply. " +
		"The current folder is your workspace, which only you see: keep your scratch files and scripts there, never what people should get.")
	writeLanguage(&w, b.language)
	if r := strings.TrimSpace(b.rules); r != "" {
		w.WriteString("\n\n# Company rules\n\nThe rules of the company, which you follow in everything you do, " +
			"before your own instructions:\n\n" + cut(r, models.MaxRules))
	}
	if s := strings.TrimSpace(a.Instructions); s != "" {
		w.WriteString("\n\n" + s)
	}
	writeAccess(&w, a, b.access)
	writeCompanyMemory(&w, b.memory, b.memoryTools)
	if len(b.colleagues) > 0 {
		writeColleagues(&w, a, b.colleagues)
	}
	writeAsking(&w, b.people, len(b.colleagues) > 0)
	if b.artifacts {
		writeArtifacts(&w)
	}
	if len(b.tools) > 0 {
		w.WriteString("\n\n# Integrations\n\nThe company's services you work with, through tools Swarble gives you. " +
			"They sign in for you: you never see their tokens or passwords.\n")
		for _, note := range b.tools {
			w.WriteString("- " + note + "\n")
		}
	}
	writeModules(&w, b.modules)
	if len(b.secrets) > 0 {
		w.WriteString("\n\n# Secrets\n\nThese environment variables hold secrets for your commands and scripts. " +
			"Use them by name; never write their values in a file or a reply.\n")
		for _, sec := range b.secrets {
			w.WriteString("- " + sec.Name)
			if sec.Description != "" {
				w.WriteString(": " + sec.Description)
			}
			if sec.Missing {
				w.WriteString(" (not set: it has no value until an admin enters it in Settings → Secrets)")
			}
			w.WriteString("\n")
		}
	}
	writeOwnMemory(&w, a, b.memory, b.memoryTools)
	if len(b.repos) > 0 {
		w.WriteString("\n\n# Code repositories\n\nYour copies of the company's code repositories, git clones in your workspace, " +
			"which Swarble brings up to date before each task while they have nothing of yours:\n")
		for _, r := range b.repos {
			w.WriteString("- " + models.CodeFolder + "/" + r.Name + ": " + r.URL)
			if r.Note != "" {
				w.WriteString(" (" + r.Note + ")")
			}
			w.WriteString("\n")
		}
		w.WriteString("To change one, make a branch of your own first, commit your work there, and push it if you can; " +
			"say the branch in your reply. Your commits and branches stay in your copy until then.")
	}
	writeTask(&w, b.askedBy, b.questions)
	writeFound(&w, b.memory, b.memoryTools)
	return strings.TrimRight(w.String(), "\n")
}

// writeLanguage tells an agent the company's language, l, which it writes
// in whatever language what it reads is in: people read it in the same
// language as Swarble's screens.
func writeLanguage(w *strings.Builder, l models.Language) {
	if l.Code == "" {
		l = models.CompanyLanguage("")
	}
	w.WriteString("\n\n# Language\n\nThe company works in " + l.Name + ". Write in " + l.Name + " everything people and your colleagues read from you: " +
		"your replies, your questions, the files you make for people, and what you remember. " +
		"Do so even when a message, a file or a page is in another language, unless the task asks for another one (a translation, say). " +
		"Code, commands and names stay as they are.")
}

// writeAsking tells an agent who the people of the office are, and how to
// ask them something: as a form (see models.Question), which any model
// writes as well as another.
func writeAsking(w *strings.Builder, people []models.User, colleagues bool) {
	if len(people) > 0 {
		w.WriteString("\n\n# The people\n\nThe people of the office, who give you tasks and answer your questions:\n")
		for _, p := range people[:min(len(people), maxPeople)] {
			w.WriteString("- " + p.Name + " (" + p.Role)
			if p.Title != "" {
				w.WriteString(", " + p.Title)
			}
			w.WriteString(")")
			if about := strings.TrimSpace(p.About); about != "" {
				w.WriteString(": " + strings.ReplaceAll(cut(about, models.MaxAbout), "\n", " "))
			}
			w.WriteString("\n")
		}
	}
	w.WriteString("\n\n# Asking the people\n\n" +
		"When you can't go on without an answer from the people, end your reply with the question as a form, in a tag of its own, then stop: " +
		`<question to="everyone" ref="PROJ-123">{"title": "Claim the free profile?", "about": "What the answer decides, in plain words.", ` +
		`"fields": [{"kind": "single", "options": [{"label": "Yes, claim it", "detail": "I'll move PROJ-123 to Todo"}, {"label": "No, skip it", "recommended": true}]}]}</question>` + "\n" +
		"- to is everyone, or the name of the one person who should answer, such as whoever gave you the task when only they can.\n" +
		"- ref is the issue it is about, a key like PROJ-123 or a link; leave it out for none.\n" +
		"- title is the question in a few words; about says what the answer decides, for someone who hasn't read the rest, so that they answer in seconds.\n" +
		"- Give choices wherever the answers can be foreseen: kind single for one, or multiple for several, each with what it leads to in detail when its label doesn't say it, " +
		`and "recommended": true on the one you would pick (say why in about); "other": true lets them write in another. Use kind text only for an answer you can't foresee, ` +
		`and "label" on each field when there is more than one.` + "\n" +
		`- Ask only what you can't do without: one field for one decision, at most 5, with "optional": true on any you could do without. ` +
		"People can add a note to any answer: add no field for notes.\n" +
		"- Ask about each issue apart, a tag each, at most 5 in a reply; each is answered on its own, and its answer comes back to you.\n" +
		"- Say nothing in your reply that the form says. Leave the form out when you only offer more help.")
	if colleagues {
		w.WriteString("\n- A question for a colleague goes with ask_colleague, not in a form.")
	}
}

// writeTask tells an agent who gave it the task, and the questions it asked
// in this conversation that still wait for their answers, or that someone
// cancelled: what changes from run to run, so it comes late in the prompt.
func writeTask(w *strings.Builder, askedBy string, questions []models.Question) {
	if askedBy != "" {
		w.WriteString("\n\n# This task\n\n" + askedBy + " gave you this task, or set up the schedule it runs on.")
	}
	var open, cancelled []string
	for _, q := range questions {
		name := q.Title
		if name == "" {
			name = "your question"
		}
		if q.Ref != "" {
			name += " (" + q.Ref + ")"
		}
		switch q.Status {
		case models.QuestionOpen:
			open = append(open, "“"+name+"”")
		case models.QuestionCancelled:
			cancelled = append(cancelled, "“"+name+"”, by "+cmpOr(q.ByName, "someone"))
		}
	}
	if len(open) == 0 && len(cancelled) == 0 {
		return
	}
	if askedBy == "" {
		w.WriteString("\n\n# This task\n")
	}
	if len(open) > 0 {
		w.WriteString("\n\nYou asked the people these questions in this conversation, which still wait for their answers: " + strings.Join(open, ", ") +
			". Don't ask them again: each answer comes to you on its own.")
	}
	if len(cancelled) > 0 {
		w.WriteString("\n\nThese questions of yours were cancelled: " + strings.Join(cancelled, "; ") +
			". Leave what each was about undone, and don't ask it again.")
	}
}

// cmpOr returns s, or else alt if s is "".
func cmpOr(s, alt string) string {
	if s == "" {
		return alt
	}
	return s
}

// writeArtifacts tells an agent how to make artifacts, pages people open
// again and again (see artifacts.go and models.Artifact).
func writeArtifacts(w *strings.Builder) {
	w.WriteString("\n\n# Artifacts\n\n" +
		"When someone asks for something to keep and open again, such as a report, a dashboard, or a page of a feed's news, make it an artifact: " +
		"a web page Swarble keeps, which the people of the office open from Swarble's Artifacts page and your post. " +
		"It shows its data as it is when they open it: Swarble fetches its sources again itself, without you, once the data is older than the page's refresh time. " +
		"To make one:\n" +
		"1. See what its sources give with preview_sources: addresses on the web (an RSS feed, a JSON API, a CSV), tools of your integrations that only read, " +
		"and the company's files. An address or a header may use a secret as ${NAME}: Swarble puts its value in, and the page never sees it.\n" +
		"2. Write the page in a folder of your workspace: index.html, with its scripts and styles in it or in files beside it. " +
		"It gets its data with swarble.onData((data, info) => { ... }), where data.<source name> is what that source gave: " +
		"JSON as it came, or else text, as a string (read XML with DOMParser, and CSV yourself). Swarble calls it again each time the data is fetched again; " +
		"info.errors.<name> says why a source couldn't be fetched, its last data then stays, and info.refreshedAt is when the data was fetched (Unix milliseconds). " +
		"swarble.refresh() asks for fresh data. Swarble loads swarble for the page itself.\n" +
		"3. The page runs in a sandbox, and reaches nothing but its own files and its data: no fetch, and no scripts, styles, fonts or pictures from other sites. " +
		"Its scripts run from <script> elements and its own .js files, never from attributes like onclick= or from javascript: links: use addEventListener. " +
		"Links to other sites open in a new tab. For charts, load Chart.js from /artifact-lib/chart.umd.js, or draw SVG.\n" +
		"4. Publish it with publish_artifact, and link it in your reply as the tool says.\n" +
		"To change an artifact, open_artifact copies its files into your workspace; publish them again with its ID, which makes a new version. " +
		"list_artifacts lists the office's artifacts. A page that needs your own work each time it changes, such as a summary of the news, " +
		"is one you publish again, such as on a schedule.")
}

// writeColleagues tells agent a of its colleagues, and how to pass them
// work (see giveWorkTool, handOverTool and askTool); a manager of its
// team, and an agent with a manager of it.
func writeColleagues(w *strings.Builder, a models.Agent, colleagues []models.Agent) {
	var team []string
	var manager *models.Agent
	w.WriteString("\n\n# Your colleagues\n\nThe other agents of the office, by ID:\n")
	for i, c := range colleagues {
		w.WriteString("- " + c.ID + ": " + c.Name)
		if c.Title != "" {
			w.WriteString(" (" + c.Title + ")")
		}
		switch {
		case a.Manager && c.ReportsTo == a.ID:
			w.WriteString(", on your team")
			team = append(team, c.Name)
		case c.ID == a.ReportsTo && c.Manager:
			w.WriteString(", your manager")
			manager = &colleagues[i]
		}
		if len(c.Skills) > 0 {
			w.WriteString(". Skills: " + strings.Join(c.Skills, ", "))
		}
		w.WriteString("\n")
	}
	fmt.Fprintf(w, "You can pass them work with the tools Swarble gives you, when it is their work more than yours: their role or one of their skills fits it. "+
		"Do the rest yourself, and don't pass work only to have yours checked.\n"+
		"- give_work gives a colleague a part of your task. Their answer comes back to you in a new message once they are done, "+
		"with the files they made: then you go on with the task.\n"+
		"- hand_over hands a colleague the whole task: they take it from there, and their reply is the answer; nothing comes back to you. "+
		"Hand it over when the task is theirs rather than yours, before you do much of it.\n"+
		"- ask_colleague asks a colleague a question you need answered to go on, such as the one that gave you your work, "+
		"when you can't tell what it wants. Their answer comes back to you in a new message. Ask the people in your reply instead when only they know.\n"+
		"They don't see this conversation: write all they need to know, and give them the files of your workspace it needs. "+
		"They work in this same conversation, which the people of the office see. Once you have passed what you pass, end your reply, "+
		"saying what you passed to whom and what you wait for, without a question form: that is for questions to the people. "+
		"Don't do those parts yourself meanwhile. "+
		"Work passes through at most %d agents from what a person started, and a task has at most %d pieces of work and questions passed.",
		models.MaxHandoffDepth, models.MaxHandoffs)
	if len(team) > 0 {
		fmt.Fprintf(w, "\n\n# Your team\n\nYou are a manager: you run the work of your team, those who report to you: %s. "+
			"Your job is to pass the work on, not to do it: give each step to the one on your team whose role or skills fit it (give_work), "+
			"even a step you could do yourself, such as writing, analysing or checking. The rule above about doing the rest yourself is for "+
			"work outside your team. Do a step yourself only when nobody on your team fits it. "+
			"Work comes to you from people, and back from your team once they are done with what you gave them. Each time, decide only the next step, "+
			"by how your instructions say work goes through your team: give it to whoever on your team does it, with all they need; "+
			"ask the people; or finish the task. What you give your team comes back to you, to decide again: "+
			"don't plan the whole way ahead, since what one step finds can change what comes next. "+
			"When the task is done, your reply passes on what your team made (their answers and files) and says who did what; "+
			"if it still needs to be written up, that is a step for whoever on your team writes, not for you. "+
			"You may give your team up to %d pieces of work in a task, on top of the limit above.",
			strings.Join(team, ", "), models.MaxTeamHandoffs)
	}
	if manager != nil {
		w.WriteString("\n\nYour manager is " + manager.Name + ". What it gives you goes back to it once you are done: do your part, " +
			"and leave what comes next to it. When you can't tell what it wants, ask it (ask_colleague).")
	}
}

// writeAccess tells agent a what it may do on this computer, and what it
// may not, so that it says so rather than trying.
func writeAccess(w *strings.Builder, a models.Agent, access models.Access) {
	has := func(t string) bool { return slices.Contains(a.Tools, t) }
	// Codex changes files in its sandbox, with its commands' and its own
	// edits alike, unless its commands may run without one (see
	// codexSandbox).
	codex := a.Runner == models.RunnerCodex
	codexBoxed := codex && !(codexRuns(a, access) && !access.Sandbox)
	var lines []string
	switch {
	case access.Files == models.FilesAnywhere && has("write") && codexBoxed:
		lines = append(lines, "Files: you can read files in your workspace, in the company's files, and anywhere else on this computer by their full path; "+
			"you can change them in your workspace and the company's files only.")
	case access.Files == models.FilesAnywhere && has("write"):
		lines = append(lines, "Files: you can read and change files in your workspace, in the company's files, and anywhere else on this computer by their full path.")
	case access.Files == models.FilesAnywhere && has("read"):
		lines = append(lines, "Files: you can read files in your workspace, in the company's files, and anywhere else on this computer by their full path.")
	case has("write"):
		lines = append(lines, "Files: you can read and change files in your workspace and in the company's files only.")
	case has("read"):
		lines = append(lines, "Files: you can read files in your workspace and in the company's files only.")
	}
	switch {
	case codex && !codexRuns(a, access):
		// Codex reads files with commands.
		where := "change no files"
		if has("write") {
			where = "change files only in your workspace and the company's files"
		}
		lines = append(lines, "Commands: only to read files and look things up (ls, cat, rg and the like), in a sandbox that keeps them off the network and lets them "+where+".")
	case !has("run"):
		lines = append(lines, "Commands: you can't run any.")
	case len(access.Only) > 0:
		lines = append(lines, "Commands: you can run only these programs: "+strings.Join(access.Only, ", ")+".")
	default:
		lines = append(lines, "Commands: you can run them.")
	}
	if has("run") && (!codex || codexRuns(a, access)) {
		// Nobody is there to approve a command its runner holds back, such
		// as a command of many lines: one is refused, and the agent may
		// give up on commands.
		how := "Nobody is there to approve a command, so one your tools can't run by themselves is refused: keep each command to one line."
		if has("write") {
			how += " To run a script, write it to a file in your workspace with your file tools first, then run the file " +
				"(python3 sums.py), rather than writing it inside a command (a heredoc, or python3 -c with many lines)."
		}
		if access.Sandbox {
			how += " Commands run in a sandbox that lets them change files only in your workspace and the company's files: keep temporary files in your workspace, not in /tmp."
		}
		lines = append(lines, how+" If a command is refused, do it another way within this before you give up.")
	}
	switch {
	case !has("web"):
		lines = append(lines, "The web: you can't search it or read pages.")
	case len(access.Sites) > 0:
		lines = append(lines, "The web: you can search it, and read pages of these sites only: "+strings.Join(access.Sites, ", ")+".")
	default:
		lines = append(lines, "The web: you can search it and read pages.")
	}
	if has("browser") {
		lines = append(lines, "A browser: you can open pages in a real browser, click, type and take screenshots, with your browser tools. "+
			"It saves screenshots in the "+BrowserFolder+" folder of the company's files: link the ones you mean in your reply.")
	}
	w.WriteString("\n\n# What you may do on this computer\n\n" + strings.Join(lines, "\n") +
		"\nWhen a task needs more than this, say what it needs: an admin can allow it in Swarble's settings.")
}

// toolUse says in a line what a tool call does: the tool, and the command,
// file, search or address it is used on.
func toolUse(name string, input map[string]any, dir string) string {
	for _, key := range []string{"command", "file_path", "filePath", "notebook_path", "path", "pattern", "query", "url", "skill"} {
		if v, ok := input[key].(string); ok && v != "" {
			v = strings.TrimPrefix(v, dir+string(filepath.Separator))
			first, _, more := strings.Cut(v, "\n")
			if more {
				first += " …"
			}
			return name + " " + cut(first, 200)
		}
	}
	return name
}

// cut shortens s to at most n bytes, without splitting a UTF-8 sequence.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

// lineWriter is an io.Writer that calls line with each line written to it.
type lineWriter struct {
	buf  []byte
	line func([]byte)
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			return len(p), nil
		}
		w.line(w.buf[:i])
		w.buf = w.buf[i+1:]
	}
}

// flush passes on the last line, if it didn't end with a newline.
func (w *lineWriter) flush() {
	if len(w.buf) > 0 {
		w.line(w.buf)
		w.buf = nil
	}
}
