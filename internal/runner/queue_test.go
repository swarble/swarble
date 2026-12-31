package runner

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

const anthropicKey = "sk-ant-test-0123456789abcdef"

// fakeTool writes a shell script that stands in for a runner's program: it
// saves the task to prompt.txt in the workspace, its arguments to args.txt
// and its environment to env.txt, then runs body.
func fakeTool(t *testing.T, name, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for a runner is a shell script")
	}
	path := filepath.Join(t.TempDir(), name)
	script := "#!/bin/sh\ncat > prompt.txt\nprintf '%s\\n' \"$@\" > args.txt\nenv > env.txt\n" + body + "\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// start opens a store with an Anthropic key, and runs a queue of runners on
// it until the test ends.
func start(t *testing.T, runners ...Runner) (*store.Store, *Queue) {
	t.Helper()
	// Checking a runner runs it in the temporary folder: the stand-ins
	// write their files there.
	t.Setenv("TMPDIR", t.TempDir())
	st, err := store.Open(t.TempDir(), "", fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetProviderKey(context.Background(), models.ProviderAnthropic, anthropicKey, 0); err != nil {
		t.Fatal(err)
	}
	q := NewQueue(st, runners, nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		q.Run(ctx)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
		st.Close()
	})
	return st, q
}

// waitFor waits until run id has status.
func waitFor(t *testing.T, st *store.Store, id int64, status string) models.Run {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		run, err := st.Run(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if run.Status == status {
			return run
		}
		if time.Now().After(deadline) {
			t.Fatalf("run %d is %q, want %q (error: %s)", id, run.Status, status, run.Error)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// readFile returns the text of file name in dir.
func readFile(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

var writer = models.Agent{Name: "Writer", Title: "Content writer", Instructions: "- Short sentences.", Runner: models.RunnerClaude, Provider: models.ProviderAnthropic, Model: "haiku", Tools: models.DefaultTools}

const claudeDone = `
echo '{"type":"system","subtype":"init","session_id":"s1"}'
echo '{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Write","input":{"file_path":"'"$(pwd -P)"'/post.md"}}]}}'
echo '{"type":"user","message":{"content":"a string, not blocks"}}'
echo '{"type":"assistant","message":{"content":[{"type":"text","text":"Drafted post.md."}]}}'
echo '{"type":"result","subtype":"success","is_error":false,"result":"Drafted post.md.","session_id":"s1","total_cost_usd":0.25}'`

func TestClaudeRun(t *testing.T) {
	ctx := context.Background()
	st, q := start(t, NewClaude(fakeTool(t, "claude", claudeDone)))
	st.SetCompany(ctx, "Acme")
	st.SaveNote(ctx, "about-us.md", "We make invoices simple.")
	a, _ := st.CreateAgent(ctx, writer, "")
	run, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "draft the launch post"})
	q.Wake()

	run = waitFor(t, st, run.ID, models.StatusDone)
	if run.Result != "Drafted post.md." || run.SessionID != "s1" || run.CostUSD != 0.25 {
		t.Fatalf("run %+v", run)
	}
	events, _ := st.Events(ctx, run.ID)
	var steps []string
	for _, e := range events {
		steps = append(steps, e.Kind+": "+e.Text)
	}
	if got, want := strings.Join(steps, "\n"), "tool: Write post.md\ntext: Drafted post.md."; got != want {
		t.Fatalf("steps:\n%s\nwant:\n%s", got, want)
	}

	if got := readFile(t, a.Workspace, "prompt.txt"); got != "draft the launch post" {
		t.Errorf("task on stdin: %q", got)
	}
	// The run found the company memory in its workspace.
	if got := readFile(t, a.Workspace, ".memory/about-us.md"); got != "We make invoices simple.\n" {
		t.Errorf("the memory's copy of about-us.md: %q", got)
	}
	args := readFile(t, a.Workspace, "args.txt")
	for _, want := range []string{"--bare\n", "--model=haiku", "--append-system-prompt=You are Writer (Content writer)", "at Acme", "- Short sentences.",
		"We make invoices simple.", "--setting-sources\n\n", "--tools=Read,Glob,Grep,Write,Edit,Bash\n"} {
		if !strings.Contains(args, want) {
			t.Errorf("claude's arguments lack %q:\n%s", want, args)
		}
	}
	env := readFile(t, a.Workspace, "env.txt")
	if !strings.Contains(env, "ANTHROPIC_API_KEY="+anthropicKey+"\n") {
		t.Errorf("the run didn't get the company's Anthropic key")
	}
	// With the company's key, its sessions stay in the workspace.
	if !strings.Contains(env, "CLAUDE_CONFIG_DIR=") || !strings.Contains(env, "/workspaces/writer/.swarble/claude\n") {
		t.Errorf("the run keeps its sessions out of the workspace:\n%s", env)
	}

	// A reply continues the session.
	reply, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, ParentID: run.ID, Prompt: "shorter, please"})
	q.Wake()
	waitFor(t, st, reply.ID, models.StatusDone)
	if args := readFile(t, a.Workspace, "args.txt"); !strings.Contains(args, "--resume=s1\n") {
		t.Errorf("the reply's arguments lack --resume=s1:\n%s", args)
	}
}

// TestCompanyFiles has a run make one of the company's files, in the
// folder Claude Code is given beside the workspace, and a scratch file in its
// workspace: the run made only the first, and its reply links it by its path
// in the folder.
func TestCompanyFiles(t *testing.T) {
	ctx := context.Background()
	st, q := start(t, NewClaude(fakeTool(t, "claude", `
for a in "$@"; do case "$a" in --add-dir=*) files="${a#--add-dir=}";; esac; done
mkdir -p "$files/reports"
echo May > "$files/reports/may.md"
echo 'print(1)' > scratch.py
echo '{"type":"result","subtype":"success","is_error":false,"result":"Here is [May]('"$files"'/reports/may.md).","session_id":"s1"}'`)))
	os.WriteFile(filepath.Join(st.FilesFolder(), "brief.md"), []byte("Brief"), 0o644)
	a, _ := st.CreateAgent(ctx, writer, "")
	other := writer
	other.Name = "Analyst"
	st.CreateAgent(ctx, other, "")
	run, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "write up May", Files: []string{"brief.md"}})
	q.Wake()

	run = waitFor(t, st, run.ID, models.StatusDone)
	if !slices.Equal(run.Made, []string{"reports/may.md"}) {
		t.Errorf("made %v: want the company's file, not the scratch file of the workspace", run.Made)
	}
	if run.Result != "Here is [May](reports/may.md)." {
		t.Errorf("reply %q: want the file linked by its path in the folder", run.Result)
	}
	files := q.filesFolder()
	if got := readFile(t, a.Workspace, "prompt.txt"); !strings.Contains(got, "in the company's files:\n- "+filepath.Join(files, "brief.md")) {
		t.Errorf("the task names the files given otherwise:\n%s", got)
	}
	args := readFile(t, a.Workspace, "args.txt")
	for _, want := range []string{"--add-dir=" + files + "\n", "The company's files are in " + files,
		"Read(/" + filepath.Join(filepath.Dir(files), "secret.key") + ")", "Read(/" + filepath.Join(filepath.Dir(files), "workspaces", "analyst") + "/**)"} {
		if !strings.Contains(args, want) {
			t.Errorf("claude's arguments lack %q:\n%s", want, args)
		}
	}
}

func TestRunAsks(t *testing.T) {
	ctx := context.Background()
	st, q := start(t, NewClaude(fakeTool(t, "claude", `
echo '{"type":"assistant","message":{"content":[{"type":"text","text":"Which topic?\\n\\n<waiting-for-answer/>"}]}}'
echo '{"type":"result","subtype":"success","is_error":false,"result":"Which topic?\\n\\n<waiting-for-answer/>","session_id":"s1"}'`)))
	a, _ := st.CreateAgent(ctx, writer, "")
	run, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "ask me a question, then write a tweet"})
	q.Wake()

	// The agent was told how to say it waits for an answer; its reply says it without the mark.
	run = waitFor(t, st, run.ID, models.StatusDone)
	if run.Result != "Which topic?" || !run.Asking {
		t.Fatalf("run %+v, want it asking, without the mark", run)
	}
	if args := readFile(t, a.Workspace, "args.txt"); !strings.Contains(args, "<question to=") {
		t.Errorf("the agent wasn't told how to ask the people:\n%s", args)
	}
	if events, _ := st.Events(ctx, run.ID); len(events) != 1 || events[0].Text != "Which topic?" {
		t.Errorf("steps %+v, want what it said without the mark", events)
	}
	if asking, _ := st.Asking(ctx); len(asking[a.ID]) != 1 || asking[a.ID][0].ID != run.ID {
		t.Fatalf("questions %+v, want the run", asking)
	}

	// A reply that someone writes to it answers it.
	st.AnswerInWords(ctx, run.ID, a.ID, "cats", 0)
	reply, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, ParentID: run.ID, Prompt: "cats"})
	if asking, _ := st.Asking(ctx); len(asking) != 0 {
		t.Fatalf("questions %+v, want none once answered", asking)
	}
	q.Wake()
	waitFor(t, st, reply.ID, models.StatusDone)
}

func TestRunFailed(t *testing.T) {
	ctx := context.Background()
	st, q := start(t, NewClaude(fakeTool(t, "claude", `echo 'Invalid API key' >&2; exit 1`)))
	a, _ := st.CreateAgent(ctx, writer, "")
	run, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "draft the launch post"})
	q.Wake()

	run = waitFor(t, st, run.ID, models.StatusFailed)
	if !strings.Contains(run.Error, "Invalid API key") {
		t.Fatalf("error %q, want Claude Code's message", run.Error)
	}
}

func TestRunWithoutWhatItNeeds(t *testing.T) {
	ctx := context.Background()
	st, q := start(t, NewClaude(fakeTool(t, "claude", claudeDone)), &OpenCode{})
	st.RemoveProvider(ctx, models.ProviderAnthropic)
	a, _ := st.CreateAgent(ctx, writer, "")
	b, _ := st.CreateAgent(ctx, models.Agent{Name: "Analyst", Runner: models.RunnerOpenCode, Provider: models.ProviderOllama, Model: "qwen3:8b"}, "")

	for _, tc := range []struct{ agent, prompt, want string }{
		{a.ID, "draft the launch post", "There is no Anthropic API key yet, and Claude Code isn't signed in to Anthropic"},
		{b.ID, "sum up the numbers", "opencode isn't installed on this computer"},
	} {
		run, _ := st.CreateRun(ctx, models.Run{AgentID: tc.agent, Prompt: tc.prompt})
		q.Wake()
		if run = waitFor(t, st, run.ID, models.StatusFailed); !strings.Contains(run.Error, tc.want) {
			t.Errorf("error %q, want %q", run.Error, tc.want)
		}
	}

	// A reply to a run that never started a session can't continue it.
	st.SetProviderKey(ctx, models.ProviderAnthropic, anthropicKey, 0)
	first, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "x"})
	st.StartRun(ctx, first.ID)
	first.Status = models.StatusFailed
	st.FinishRun(ctx, first, asks(first))
	reply, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, ParentID: first.ID, Prompt: "again"})
	q.Wake()
	if reply = waitFor(t, st, reply.ID, models.StatusFailed); !strings.Contains(reply.Error, "no conversation to continue") {
		t.Errorf("error %q", reply.Error)
	}
}

func TestOneRunAtATimeAndStop(t *testing.T) {
	ctx := context.Background()
	st, q := start(t, NewClaude(fakeTool(t, "claude", `exec sleep 30`)))
	a, _ := st.CreateAgent(ctx, writer, "")
	first, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "one"})
	second, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "two"})
	q.Wake()

	waitFor(t, st, first.ID, models.StatusRunning)
	time.Sleep(100 * time.Millisecond)
	if run, _ := st.Run(ctx, second.ID); run.Status != models.StatusQueued {
		t.Fatalf("second run is %q while the first runs, want queued", run.Status)
	}

	if ok, err := q.Stop(ctx, first.ID); !ok || err != nil {
		t.Fatalf("stop: %v, %v", ok, err)
	}
	waitFor(t, st, first.ID, models.StatusStopped)
	waitFor(t, st, second.ID, models.StatusRunning) // its turn now
	q.Stop(ctx, second.ID)
	waitFor(t, st, second.ID, models.StatusStopped)
}

func TestWhileStopped(t *testing.T) {
	ctx := context.Background()
	st, q := start(t, NewClaude(fakeTool(t, "claude", `exec sleep 30`)))
	a, _ := st.CreateAgent(ctx, writer, "")
	first, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "one"})
	second, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "two"})
	q.Wake()
	waitFor(t, st, first.ID, models.StatusRunning)

	// The run going stops before f is called, and none starts while it runs.
	err := q.WhileStopped(ctx, func() error {
		if run, _ := st.Run(ctx, first.ID); run.Status != models.StatusStopped {
			t.Errorf("first run is %q in f, want stopped", run.Status)
		}
		q.Wake()
		time.Sleep(200 * time.Millisecond)
		if run, _ := st.Run(ctx, second.ID); run.Status != models.StatusQueued {
			t.Errorf("second run is %q in f, want queued", run.Status)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Then runs start again.
	waitFor(t, st, second.ID, models.StatusRunning)
	q.Stop(ctx, second.ID)
	waitFor(t, st, second.ID, models.StatusStopped)
}

// claudeSignedIn is a Claude Code signed in with a Claude plan, which
// finishes its runs.
const claudeSignedIn = `
if [ "$1" = auth ]; then echo '{"loggedIn":true,"authMethod":"claude.ai","apiProvider":"firstParty","email":"ada@acme.com","subscriptionType":"max"}'; exit 0; fi
if [ "$1" = --version ]; then echo '2.1.9 (Claude Code)'; exit 0; fi` + claudeDone

func TestClaudeSignedIn(t *testing.T) {
	ctx := context.Background()
	st, q := start(t, NewClaude(fakeTool(t, "claude", claudeSignedIn)))
	st.RemoveProvider(ctx, models.ProviderAnthropic)
	st.SaveSecret(ctx, models.Secret{Name: "STRIPE_API_KEY", Description: "Stripe, read only"}, "rk_live_secret", 0)
	st.SaveSecret(ctx, models.Secret{Name: "PAYROLL_KEY"}, "not-for-the-writer", 0)
	given := writer
	given.Secrets = []string{"STRIPE_API_KEY"}
	a, _ := st.CreateAgent(ctx, given, "")
	st.CreateSkill(ctx, a.ID, models.Skill{Name: "joke", Description: "Tells a joke.", Instructions: "Tell one about invoices."})

	if s := q.Status(ctx, models.RunnerClaude, true); s.Version != "2.1.9" || s.Account != "Claude Max · ada@acme.com" || len(s.SignedIn) != 1 {
		t.Fatalf("status %+v", s)
	}
	run, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Skill: "joke"})
	q.Wake()
	waitFor(t, st, run.ID, models.StatusDone)

	args := readFile(t, a.Workspace, "args.txt")
	if strings.Contains(args, "--bare") || !strings.Contains(args, "claudeMdExcludes") || !strings.Contains(args, "- STRIPE_API_KEY: Stripe, read only") {
		t.Errorf("a run signed in by itself, with a secret:\n%s", args)
	}
	env := readFile(t, a.Workspace, "env.txt")
	if strings.Contains(env, "ANTHROPIC_API_KEY") || strings.Contains(env, "CLAUDE_CONFIG_DIR") || !strings.Contains(env, "STRIPE_API_KEY=rk_live_secret\n") {
		t.Errorf("a run signed in by itself has the environment:\n%s", env)
	}
	if strings.Contains(env, "PAYROLL_KEY") || strings.Contains(args, "PAYROLL_KEY") {
		t.Errorf("a run has a secret that wasn't picked for its agent")
	}
	if got := readFile(t, a.Workspace, "prompt.txt"); !strings.Contains(got, "Use your skill joke now") || !strings.Contains(got, "Tell one about invoices.") {
		t.Errorf("a skill's run is told %q", got)
	}
}

// A runner pays as an admin chose: with a plan, it leaves the company's key
// alone, and says so when it isn't signed in; with the key, it takes it.
func TestRunPaysAsChosen(t *testing.T) {
	ctx := context.Background()
	st, q := start(t, NewClaude(fakeTool(t, "claude", claudeDone)))
	a, _ := st.CreateAgent(ctx, writer, "")
	st.SetRunnerPay(ctx, models.RunnerClaude, models.PayPlan)
	run, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "x"})
	q.Wake()
	if run = waitFor(t, st, run.ID, models.StatusFailed); !strings.Contains(run.Error, "Claude Code pays with a Claude plan, and isn't signed in to Anthropic") {
		t.Errorf("with a plan and no sign-in: %q", run.Error)
	}

	st.SetRunnerPay(ctx, models.RunnerClaude, models.PayKey)
	run, _ = st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "y"})
	q.Wake()
	waitFor(t, st, run.ID, models.StatusDone)
	if env := readFile(t, a.Workspace, "env.txt"); !strings.Contains(env, "ANTHROPIC_API_KEY="+anthropicKey+"\n") {
		t.Errorf("with the key, the run has the environment:\n%s", env)
	}

	st.RemoveProvider(ctx, models.ProviderAnthropic)
	run, _ = st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "z"})
	q.Wake()
	if run = waitFor(t, st, run.ID, models.StatusFailed); !strings.Contains(run.Error, "Claude Code pays with the company's Anthropic API key, and there is none yet") {
		t.Errorf("with the key, and none: %q", run.Error)
	}

	// A model of a provider its runner doesn't run.
	b, _ := st.CreateAgent(ctx, models.Agent{Name: "Analyst", Runner: models.RunnerClaude, Provider: models.ProviderGoogle, Model: "gemini-2.5-pro"}, "")
	run, _ = st.CreateRun(ctx, models.Run{AgentID: b.ID, Prompt: "x"})
	q.Wake()
	if run = waitFor(t, st, run.ID, models.StatusFailed); !strings.Contains(run.Error, "Claude Code doesn't run Google's models") {
		t.Errorf("another provider's model: %q", run.Error)
	}
}

// With a plan chosen and signed in to, a run leaves the company's key out.
func TestRunPaysWithAPlan(t *testing.T) {
	ctx := context.Background()
	st, q := start(t, NewClaude(fakeTool(t, "claude", claudeSignedIn)))
	st.SetRunnerPay(ctx, models.RunnerClaude, models.PayPlan)
	a, _ := st.CreateAgent(ctx, writer, "")
	run, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "x"})
	q.Wake()
	waitFor(t, st, run.ID, models.StatusDone)
	if env := readFile(t, a.Workspace, "env.txt"); strings.Contains(env, "ANTHROPIC_API_KEY") {
		t.Errorf("a run on a plan has the company's key:\n%s", env)
	}
}

func TestRepositories(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git isn't installed")
	}
	ctx := context.Background()
	st, q := start(t, NewClaude(fakeTool(t, "claude", claudeDone)))

	// A repository in a folder of this computer, with a commit.
	origin := t.TempDir()
	gitIn := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=T", "-c", "user.email=t@example.com"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	gitIn(origin, "init", "--quiet", "--initial-branch=main")
	os.WriteFile(filepath.Join(origin, "README.md"), []byte("one\n"), 0o644)
	gitIn(origin, "add", ".")
	gitIn(origin, "commit", "--quiet", "-m", "one")

	url, err := CheckRepository(ctx, nil, Repo{Repository: models.Repository{Name: "website", URL: origin}})
	if err != nil {
		t.Fatal(err)
	}
	st.AddRepository(ctx, models.Repository{Name: "website", URL: url}, "", 0)
	agent := writer
	agent.Repositories = []string{"website"}
	a, _ := st.CreateAgent(ctx, agent, "")
	copyDir := filepath.Join(a.Workspace, "code", "website")

	runOnce := func() string {
		t.Helper()
		run, _ := st.CreateRun(ctx, models.Run{AgentID: a.ID, Prompt: "check the readme"})
		q.Wake()
		waitFor(t, st, run.ID, models.StatusDone)
		return readFile(t, a.Workspace, "args.txt")
	}
	if args := runOnce(); !strings.Contains(args, "- code/website: "+url+" (cloned now, on main)") {
		t.Errorf("the first run's system prompt:\n%s", args)
	}
	if got := readFile(t, copyDir, "README.md"); got != "one\n" {
		t.Fatalf("the copy's README: %q", got)
	}

	// A new commit reaches the copy, which has nothing of the agent's.
	os.WriteFile(filepath.Join(origin, "README.md"), []byte("two\n"), 0o644)
	gitIn(origin, "commit", "--quiet", "-am", "two")
	if args := runOnce(); !strings.Contains(args, "(on main, up to date with origin/main)") || readFile(t, copyDir, "README.md") != "two\n" {
		t.Errorf("the second run's system prompt:\n%s", args)
	}

	// The agent's own changes stay.
	os.WriteFile(filepath.Join(copyDir, "README.md"), []byte("mine\n"), 0o644)
	if args := runOnce(); !strings.Contains(args, "it has changes of yours not committed, on main: left as it was") || readFile(t, copyDir, "README.md") != "mine\n" {
		t.Errorf("the third run's system prompt:\n%s", args)
	}

	if _, err := CheckRepository(ctx, nil, Repo{Repository: models.Repository{Name: "nothing", URL: t.TempDir()}}); err == nil {
		t.Error("a folder that isn't a repository passes the check")
	}
}

// asks is what a run of a test asks the people: a question answered in
// words, if it is Asking.
func asks(r models.Run) []models.Question {
	if r.Asking {
		return []models.Question{{}}
	}
	return nil
}
