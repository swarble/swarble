package models

// Unread is what an agent said that a person hasn't read yet: how many of
// its replies, and the oldest of them, in the post it is in.
type Unread struct {
	Count  int    `json:"count"`
	RunID  int64  `json:"run_id"`  // the oldest unread reply
	RootID int64  `json:"root_id"` // its post
	Text   string `json:"text"`    // what it says, cut short
}
