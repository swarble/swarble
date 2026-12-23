package models

// Handoff is what an agent passed a colleague in the middle of a task, in
// the same conversation, the post the task started (Kind says which):
//
//   - a part of the task (HandoffPart): once the colleague is done, its
//     answer goes back to the agent that gave the work, which goes on with
//     the task from there, in a run of its own that Swarble starts
//     (BackRun);
//   - the whole task (HandoffWhole): the colleague takes it from there, and
//     its reply is the answer; nothing goes back to the agent that handed
//     it over, but if that agent was on a part a colleague gave it, the
//     answer goes back to that colleague, as the agent's own would have;
//   - a question (HandoffQuestion): the colleague answers it, and the
//     answer goes back as a part's does.
//
// An agent passes work with tools Swarble serves to its runs (see
// runner.Queue); it can't pass work to itself, to a colleague that has
// unfinished work in the conversation, or past the limits below.
type Handoff struct {
	ID         int64    `json:"id"`
	RootID     int64    `json:"root_id"`    // the conversation: its first run
	Kind       string   `json:"kind"`       // one of the HandoffPart constants
	FromRun    int64    `json:"from_run"`   // the run that passed it
	FromAgent  string   `json:"from_agent"` // the agent that passed it
	ToAgent    string   `json:"to_agent"`   // the colleague that does it
	ToRun      int64    `json:"to_run"`     // the colleague's first run on it
	Depth      int      `json:"depth"`      // how many steps from what a person or a schedule started: 1 for a part given by the agent they started; a hand-over keeps the depth of the agent that handed it over
	Task       string   `json:"task"`       // what the colleague was asked, as the run that passed it wrote it
	Status     string   `json:"status"`     // one of the HandoffOpen constants
	Answer     string   `json:"answer"`     // what goes back, once the colleague is done: its reply, or why there is none
	Made       []string `json:"made"`       // the files the colleague made on it, by their paths in the company's files folder
	BackRun    int64    `json:"back_run"`   // the run that took the answer back; 0 until then, for a hand-over, or if that agent is gone
	CreatedAt  int64    `json:"created_at"` // Unix milliseconds
	FinishedAt int64    `json:"finished_at"`
}

// What an agent passes a colleague (see Handoff).
const (
	HandoffPart     = "part"
	HandoffWhole    = "hand_over"
	HandoffQuestion = "question"
)

// The statuses of a handoff. It is HandoffOpen while the colleague works
// on it, HandoffDone once it has finished, and HandoffBack once its answer
// went back (a hand-over is back as soon as it is done). An agent that
// passed several pieces of work gets their answers together, once all are
// done. Work is HandoffStopped when someone stopped the run that passed
// it, or the whole post: it ends there, and nothing goes back.
const (
	HandoffOpen    = "open"
	HandoffDone    = "done"
	HandoffBack    = "back"
	HandoffStopped = "stopped"
)

// Ended reports whether the work is over: back, or stopped.
func (h Handoff) Ended() bool { return h.Status == HandoffBack || h.Status == HandoffStopped }

// The limits of passing work, so that agents can't keep each other busy:
// work goes at most MaxHandoffDepth steps from what a person or a schedule
// started, and a conversation has at most MaxHandoffs pieces of work and
// questions passed in it. A manager may give those who report to it
// MaxTeamHandoffs more on top, since running their work is its job.
const (
	MaxHandoffDepth = 3
	MaxHandoffs     = 10
	MaxTeamHandoffs = 30
)
