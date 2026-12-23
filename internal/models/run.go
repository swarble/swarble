package models

// The statuses of a run. A run waits as StatusQueued until its agent is
// free, is StatusRunning while its runner works on it, and ends as
// StatusDone, StatusFailed or StatusStopped.
const (
	StatusQueued  = "queued"
	StatusRunning = "running"
	StatusDone    = "done"
	StatusFailed  = "failed"
	StatusStopped = "stopped"
)

// Run is one task given to an agent, and how it went.
//
// A reply to a run is a run too, whose ParentID is the first run of the
// conversation: it continues the same session of the runner, so the agent
// remembers the task and its answer. A conversation may have runs of more
// than one agent, when one gave a colleague work in it (see Handoff): each
// agent continues a session of its own there.
type Run struct {
	ID         int64    `json:"id"`
	AgentID    string   `json:"agent_id"`    // its agent's ID
	UserID     int64    `json:"user_id"`     // who gave the task, or made its schedule; 0 for runs from before sign-in
	UserName   string   `json:"user_name"`   // their name; "" if they are gone
	ScheduleID int64    `json:"schedule_id"` // the schedule it started on, by itself; 0 if someone started it
	ParentID   int64    `json:"parent_id"`   // the run it replies to, the first of its conversation; 0 if none
	Skill      string   `json:"skill"`       // the skill it runs, when someone ran one with a click; "" for a task
	Prompt     string   `json:"prompt"`      // the task, as the person wrote it; for a skill, what the run is for
	Files      []string `json:"files"`       // files given with the task: paths in the company's files folder
	Made       []string `json:"made"`        // files the run made or changed in the company's files folder, once it ended
	Status     string   `json:"status"`      // one of the Status constants
	Result     string   `json:"result"`      // the agent's reply, once StatusDone, without the questions it asks
	Asking     bool     `json:"asking"`      // the reply asks something nobody has answered yet, and the agent waits for the answer (see Question)
	Error      string   `json:"error"`       // what went wrong, once StatusFailed
	SessionID  string   `json:"session_id"`  // the runner's session, to continue it in a reply
	CostUSD    float64  `json:"cost_usd"`    // what the runner reported the run cost
	// The tokens its model read, as the runner reported them: InputTokens
	// in all its calls to the model, cached or not; ContextTokens in its
	// last call, which is how full the model's context was when it ended.
	// Both are 0 for a run from before Swarble kept them.
	InputTokens   int64  `json:"input_tokens"`
	ContextTokens int64  `json:"context_tokens"`
	Purpose       string `json:"purpose,omitempty"` // what Swarble started it for itself: PurposeLibrarian; "" for a task
	CreatedAt     int64  `json:"created_at"`        // Unix milliseconds
	StartedAt     int64  `json:"started_at"`        // 0 until it starts
	FinishedAt    int64  `json:"finished_at"`       // 0 until it ends

	// The schedule it started on, when it did: when it runs, in what time
	// zone ("" for the server's). Both are "" if it didn't, or the schedule
	// is gone.
	ScheduleCron     string `json:"schedule_cron,omitempty"`
	ScheduleTimezone string `json:"schedule_timezone,omitempty"`

	// Work agents passed in the conversation (see Handoff): the agent that
	// passed this run its task, when a colleague did, and as what (a
	// Handoff kind); and the agents whose answers this run took back, to go
	// on with the task.
	GivenBy  string   `json:"given_by,omitempty"`
	GivenAs  string   `json:"given_as,omitempty"`
	BackFrom []string `json:"back_from,omitempty"`

	// The artifacts the run published, each with the version it made.
	Artifacts []ArtifactRef `json:"artifacts,omitempty"`

	Questions []Question `json:"questions,omitempty"` // what its reply asks the people, where its conversation is listed

	Replies  []Run     `json:"replies,omitempty"`  // the replies to a first run, oldest first, where listed
	Handoffs []Handoff `json:"handoffs,omitempty"` // the work agents gave in a first run's conversation, oldest first, where its replies are listed
	LastID   int64     `json:"last_id,omitempty"`  // the newest run of its conversation, where its replies are listed
}

// PurposeLibrarian is the purpose of a run of the librarian (see
// Librarian).
const PurposeLibrarian = "librarian"

// AskMark is how agents said that their reply asks something and they wait
// for the answer, before question forms (see Question): by ending the reply
// with this line. Swarble still takes it as a question answered in words.
const AskMark = "<waiting-for-answer/>"

// Active reports whether the run is waiting or working.
func (r Run) Active() bool { return r.Status == StatusQueued || r.Status == StatusRunning }

// MaxMade is the most files a run is said to have made.
const MaxMade = 20

// UploadsFolder is the folder of the company's files where the web UI puts
// the files people give with a task. They may arrive while another run goes,
// but that run didn't make them.
const UploadsFolder = "uploads"

// MaxPrompt is the longest task Swarble takes, in bytes, and MaxRunFiles the
// most files a task is given with.
const (
	MaxPrompt   = 100 << 10
	MaxRunFiles = 20
)
