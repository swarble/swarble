package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/swarble/swarble/internal/models"
)

// A new Swarble has nobody who can sign in: the first person to open it
// sets it up, and becomes the owner of its home organization.

// ErrSetupDone means Swarble has its first owner already.
var ErrSetupDone = errors.New("setup is done")

// SetupNeeded reports whether nobody can sign in yet.
func (s *Store) SetupNeeded(ctx context.Context) (bool, error) {
	var n int
	err := s.acc.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&n)
	return n == 0, err
}

// Setup makes person u, who signs in with password, the owner of the
// organization, company, and returns them.
func (s *Store) Setup(ctx context.Context, company string, u models.User, password string) (models.User, error) {
	// One transaction: of two people setting up at once, one is the owner.
	// The home organization's database is the accounts' too.
	tx, err := s.acc.BeginTx(ctx, nil)
	if err != nil {
		return models.User{}, err
	}
	defer tx.Rollback() // if it didn't commit
	var n int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&n); err != nil {
		return models.User{}, err
	}
	if n > 0 {
		return models.User{}, ErrSetupDone
	}
	id, err := createUser(ctx, txInserter(tx), u, password)
	if err != nil {
		return models.User{}, err
	}
	if err := addMember(ctx, tx, s.org, id, models.RoleOwner, u); err != nil {
		return models.User{}, err
	}
	if err := setSetting(ctx, tx, "company", strings.TrimSpace(company)); err != nil {
		return models.User{}, err
	}
	if err := tx.Commit(); err != nil {
		return models.User{}, err
	}
	return s.User(ctx, id)
}

// UserByEmail returns the person whose email this is, in any case.
func (s *Store) UserByEmail(ctx context.Context, email string) (models.User, error) {
	var id int64
	err := s.acc.QueryRowContext(ctx, "SELECT id FROM users WHERE email = ?", strings.TrimSpace(email)).Scan(&id)
	if err != nil {
		return models.User{}, notFound(err)
	}
	return s.account(ctx, "u.id = ?", id)
}

// Company returns the company's name; "" if it has none.
func (s *Store) Company(ctx context.Context) (string, error) {
	return s.setting(ctx, "company")
}

// SetCompany saves the company's name.
func (s *Store) SetCompany(ctx context.Context, name string) error {
	return setSetting(ctx, s.db, "company", strings.TrimSpace(name))
}

// setting returns the value of setting key; "" if it has none.
func (s *Store) setting(ctx context.Context, key string) (string, error) {
	var value string
	err := s.db.QueryRowContext(ctx, "SELECT value FROM settings WHERE key = ?", key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return value, err
}

// execer is the database, or a transaction.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// setSetting saves value as setting key, with db.
func setSetting(ctx context.Context, db execer, key, value string) error {
	_, err := db.ExecContext(ctx, "INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value", key, value)
	return err
}
