package models

// The kinds of an event.
const (
	EventText = "text" // something the agent said
	EventTool = "tool" // a tool the agent used, e.g. "Write post.md"
)

// Event is one step of a run, saved as it happens.
type Event struct {
	ID        int64  `json:"id"`
	RunID     int64  `json:"run_id"`
	Kind      string `json:"kind"` // EventText or EventTool
	Text      string `json:"text"`
	CreatedAt int64  `json:"created_at"` // Unix milliseconds
}
