package store

import (
	"context"

	"github.com/swarble/swarble/internal/models"
)

// Invites are kept with the accounts (s.acc), each to an organization.

const inviteColumns = "i.id, i.role, COALESCE(u.name, ''), i.created_at, i.expires_at"
const inviteFrom = " FROM invites i LEFT JOIN users u ON u.id = i.created_by "

func scanInvite(row scanner) (models.Invite, error) {
	var in models.Invite
	err := row.Scan(&in.ID, &in.Role, &in.InvitedBy, &in.CreatedAt, &in.ExpiresAt)
	return in, err
}

// CreateInvite makes an invite link for a person to join the organization
// with role, made by byUserID. It returns the invite and the token of its
// link, which it doesn't keep.
func (s *Store) CreateInvite(ctx context.Context, role string, byUserID int64) (models.Invite, string, error) {
	token := newToken()
	t := now()
	id, err := insertID(s.acc.ExecContext(ctx, "INSERT INTO invites (token_hash, role, org_id, created_by, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?)",
		hashToken(token), role, s.org, byUserID, t, t+models.InviteLifetime))
	if err != nil {
		return models.Invite{}, "", err
	}
	in, err := scanInvite(s.acc.QueryRowContext(ctx, "SELECT "+inviteColumns+inviteFrom+"WHERE i.id = ?", id))
	return in, token, err
}

// Invites returns the invites to the organization nobody has used yet that
// still work, newest first.
func (s *Store) Invites(ctx context.Context) ([]models.Invite, error) {
	rows, err := s.acc.QueryContext(ctx, "SELECT "+inviteColumns+inviteFrom+"WHERE i.org_id = ? AND i.used_at = 0 AND i.expires_at > ? ORDER BY i.id DESC", s.org, now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	invites := []models.Invite{}
	for rows.Next() {
		in, err := scanInvite(rows)
		if err != nil {
			return nil, err
		}
		invites = append(invites, in)
	}
	return invites, rows.Err()
}

// Invite returns the invite to the organization of token, if it still works.
func (s *Store) Invite(ctx context.Context, token string) (models.Invite, error) {
	in, err := scanInvite(s.acc.QueryRowContext(ctx, "SELECT "+inviteColumns+inviteFrom+"WHERE i.token_hash = ? AND i.org_id = ? AND i.used_at = 0 AND i.expires_at > ?",
		hashToken(token), s.org, now()))
	return in, notFound(err)
}

// CancelInvite makes invite id, to the organization, stop working.
func (s *Store) CancelInvite(ctx context.Context, id int64) error {
	ok, err := changed(s.acc.ExecContext(ctx, "DELETE FROM invites WHERE id = ? AND org_id = ? AND used_at = 0", id, s.org))
	if err == nil && !ok {
		err = ErrNotFound
	}
	return err
}

// AcceptInvite adds person u, who signs in with password, to the
// organization by the invite of token, with the invite's role. The invite
// works only once. It returns ErrNotFound if the invite doesn't work, and
// ErrExists if someone has u's email already.
func (s *Store) AcceptInvite(ctx context.Context, token string, u models.User, password string) (models.User, error) {
	tx, err := s.acc.BeginTx(ctx, nil)
	if err != nil {
		return models.User{}, err
	}
	defer tx.Rollback() // if it didn't commit
	var inviteID int64
	var role string
	err = tx.QueryRowContext(ctx, "SELECT id, role FROM invites WHERE token_hash = ? AND org_id = ? AND used_at = 0 AND expires_at > ?",
		hashToken(token), s.org, now()).Scan(&inviteID, &role)
	if err != nil {
		return models.User{}, notFound(err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE invites SET used_at = ? WHERE id = ?", now(), inviteID); err != nil {
		return models.User{}, err
	}
	id, err := createUser(ctx, txInserter(tx), u, password)
	if err != nil {
		return models.User{}, err
	}
	if err := addMember(ctx, tx, s.org, id, role, models.User{}); err != nil {
		return models.User{}, err
	}
	if err := tx.Commit(); err != nil {
		return models.User{}, err
	}
	return s.User(ctx, id)
}
