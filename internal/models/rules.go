package models

// Rules are the company's rules: what every agent follows in everything it
// does, such as "never promise a customer a date". Admins write them, in
// Markdown, in the settings; every agent is told them before every task,
// ahead of its own instructions.
type Rules struct {
	Content   string `json:"content"`
	UpdatedBy string `json:"updated_by"` // the name of who saved them last; "" if nobody has yet
	UpdatedAt int64  `json:"updated_at"` // Unix milliseconds; 0 if nobody has saved them yet
}

// MaxRules is the longest the rules can be, in bytes: all of them go into
// every run.
const MaxRules = 16 << 10
