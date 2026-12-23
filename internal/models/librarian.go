package models

// Librarian is how the librarian works: an agent of the office that, once
// a week, reviews the company memory in a run of its own (a run with
// PurposeLibrarian), with tools only it has then. It writes what each
// uploaded file is, where nobody wrote it yet, and suggests changes to the
// notes: where they say different things, are out of date or repeat each
// other, and what the agents learned in their own work that the whole
// company should know. It changes no note itself: people accept or decline
// its suggestions (Suggestion). It is off until an admin turns it on, and
// its runs count against the budgets as any other.
type Librarian struct {
	On        bool   `json:"on"`
	AgentID   string `json:"agent_id"`    // the agent that does the librarian's work; "" if none is picked yet
	NextAt    int64  `json:"next_at"`     // when it reviews the memory next, Unix milliseconds; 0 while it is off
	LastRunID int64  `json:"last_run_id"` // its last review's run; 0 if it has had none
	UpdatedBy string `json:"updated_by"`  // who turned it on or off last
	UserID    int64  `json:"user_id"`     // their user's ID: its weekly reviews are theirs, as a schedule's runs are its maker's
}

// LibrarianEvery is how often the librarian reviews the memory, in
// milliseconds: once a week.
const LibrarianEvery = 7 * 24 * 60 * 60 * 1000

// Suggestion is a change to the company memory that the librarian
// suggests, for a person to accept or decline.
type Suggestion struct {
	ID    int64  `json:"id"`
	RunID int64  `json:"run_id"` // the librarian's run that suggested it
	Name  string `json:"name"`   // the note or file it is about
	Kind  string `json:"kind"`   // one of the Suggest constants
	// Content is the note's text as it would be, for SuggestNote; and
	// Description its description, or a file's, for SuggestDescribe.
	Content     string `json:"content,omitempty"`
	Description string `json:"description,omitempty"`
	Reason      string `json:"reason"` // why, in the librarian's words
	// Current is the note's text, or the file's description, as it is now,
	// where open suggestions are listed: to see what would change.
	Current   string `json:"current"`
	Status    string `json:"status"`     // one of the Suggestion statuses
	DecidedBy string `json:"decided_by"` // who accepted or declined it
	CreatedAt int64  `json:"created_at"` // Unix milliseconds
	DecidedAt int64  `json:"decided_at"` // 0 while it is open
}

// The kinds of suggestion: a note made or changed, a note deleted, and an
// uploaded file's description changed.
const (
	SuggestNote     = "note"
	SuggestDelete   = "delete"
	SuggestDescribe = "describe"
)

// The statuses of a suggestion: open until someone accepts or declines it,
// or the librarian suggests something else for the same note.
const (
	SuggestionOpen     = "open"
	SuggestionAccepted = "accepted"
	SuggestionDeclined = "declined"
	SuggestionReplaced = "replaced"
)
