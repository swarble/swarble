package models

// Invite is a link an admin made for a person to join. It works once, until
// ExpiresAt. The link holds a secret token that only its maker sees, once:
// the store keeps a hash of it.
type Invite struct {
	ID        int64  `json:"id"`
	Role      string `json:"role"`       // the role of the person who joins by it
	InvitedBy string `json:"invited_by"` // the name of the admin who made it
	CreatedAt int64  `json:"created_at"` // Unix milliseconds
	ExpiresAt int64  `json:"expires_at"` // Unix milliseconds
}

// InviteLifetime is how long an invite link works, in milliseconds: 7 days.
const InviteLifetime = 7 * 24 * 60 * 60 * 1000
