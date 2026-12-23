package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"

	"github.com/swarble/swarble/internal/models"
)

// SessionLifetime is how long a sign-in lasts, in milliseconds: 30 days.
const SessionLifetime = 30 * 24 * 60 * 60 * 1000

// CreateSession signs person userID in: it returns the token their browser
// keeps in a cookie. The store keeps only the token's hash, so a copy of the
// database signs nobody in.
func (s *Store) CreateSession(ctx context.Context, userID int64) (string, error) {
	token := newToken()
	t := now()
	_, err := s.acc.ExecContext(ctx, "INSERT INTO sessions (token_hash, user_id, created_at, expires_at) VALUES (?, ?, ?, ?)",
		hashToken(token), userID, t, t+SessionLifetime)
	return token, err
}

// SessionUser returns the person signed in with token, with their
// membership of the organization: their Role is "" if they aren't a member.
// It returns ErrNotFound if the token signs nobody in.
func (s *Store) SessionUser(ctx context.Context, token string) (models.User, error) {
	u, err := scanUser(s.acc.QueryRowContext(ctx,
		"SELECT "+userColumns+userFrom+"WHERE u.id = (SELECT user_id FROM sessions WHERE token_hash = ? AND expires_at > ?)",
		s.org, hashToken(token), now()))
	return u, notFound(err)
}

// DeleteSession signs out the browser that has token, and clears away the
// sign-ins that have run out.
func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.acc.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash = ? OR expires_at <= ?", hashToken(token), now())
	return err
}

// newToken returns a new random token: 32 bytes, in URL-safe base64.
func newToken() string {
	b := make([]byte, 32)
	rand.Read(b) // it never fails: see crypto/rand
	return base64.RawURLEncoding.EncodeToString(b)
}

// hashToken returns the hash of token that the store keeps.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
