package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"golang.org/x/crypto/bcrypt"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/swarble/swarble/internal/models"
)

// People sign in to the server, and are members of organizations: their
// accounts, sign-ins and invites are in the home organization's database
// (s.acc), and their role and profile in each organization in its members
// table. A Store's User and Users are the members of its organization.

// ErrLastOwner means the change would leave the organization without an
// owner.
var ErrLastOwner = errors.New("there must be at least one owner")

// userColumns are a person's columns, as a member of the organization of the
// query's first argument: their role is "" where they aren't one.
const userColumns = "u.id, u.name, u.email, COALESCE(m.role, ''), COALESCE(m.title, ''), COALESCE(m.about, ''), u.created_at, u.last_active_at"

// userFrom joins each person with their membership of the organization given
// as the query's first argument.
const userFrom = " FROM users u LEFT JOIN members m ON m.user_id = u.id AND m.org_id = ? "

func scanUser(row scanner) (models.User, error) {
	var u models.User
	err := row.Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.Title, &u.About, &u.CreatedAt, &u.LastActiveAt)
	u.Gravatar = models.GravatarHash(u.Email)
	return u, err
}

// inserter runs an INSERT and returns the new row's ID: on the database, or
// in a transaction.
type inserter func(ctx context.Context, query string, args ...any) (int64, error)

// createUser adds the account of person u, who signs in with password, with
// insert. It returns ErrExists if someone has that email already.
func createUser(ctx context.Context, insert inserter, u models.User, password string) (int64, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return 0, err
	}
	id, err := insert(ctx, "INSERT INTO users (name, email, password_hash, created_at) VALUES (?, ?, ?, ?)",
		strings.TrimSpace(u.Name), strings.TrimSpace(u.Email), string(hash), now())
	if isUnique(err) {
		return 0, ErrExists
	}
	return id, err
}

// addMember makes person userID a member of organization org with role, and
// the profile of u, with db.
func addMember(ctx context.Context, db execer, org string, userID int64, role string, u models.User) error {
	_, err := db.ExecContext(ctx, "INSERT INTO members (org_id, user_id, role, title, about, created_at) VALUES (?, ?, ?, ?, ?, ?)",
		org, userID, role, strings.TrimSpace(u.Title), strings.TrimSpace(u.About), now())
	return err
}

// CreateUser adds person u, who signs in with password, as a member of the
// organization with u.Role, and returns them as stored. It returns ErrExists
// if someone has that email already.
func (s *Store) CreateUser(ctx context.Context, u models.User, password string) (models.User, error) {
	tx, err := s.acc.BeginTx(ctx, nil)
	if err != nil {
		return models.User{}, err
	}
	defer tx.Rollback() // if it didn't commit
	id, err := createUser(ctx, txInserter(tx), u, password)
	if err != nil {
		return models.User{}, err
	}
	if err := addMember(ctx, tx, s.org, id, u.Role, u); err != nil {
		return models.User{}, err
	}
	if err := tx.Commit(); err != nil {
		return models.User{}, err
	}
	return s.User(ctx, id)
}

// txInserter inserts in transaction tx.
func txInserter(tx *sql.Tx) inserter {
	return func(ctx context.Context, query string, args ...any) (int64, error) {
		return insertID(tx.ExecContext(ctx, query, args...))
	}
}

// insert runs an INSERT on the database and returns the new row's ID.
func (s *Store) insert(ctx context.Context, query string, args ...any) (int64, error) {
	return insertID(s.db.ExecContext(ctx, query, args...))
}

// insertID returns the ID of the row an INSERT added.
func insertID(res sql.Result, err error) (int64, error) {
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// User returns person id, a member of the organization. It returns
// ErrNotFound if there is no such member.
func (s *Store) User(ctx context.Context, id int64) (models.User, error) {
	u, err := s.account(ctx, "u.id = ?", id)
	if err == nil && u.Role == "" {
		err = ErrNotFound
	}
	return u, err
}

// account returns the person that where (on users u) finds, with their
// membership of the organization, if they have one: their Role is "" if they
// aren't a member.
func (s *Store) account(ctx context.Context, where string, arg any) (models.User, error) {
	u, err := scanUser(s.acc.QueryRowContext(ctx, "SELECT "+userColumns+userFrom+"WHERE "+where, s.org, arg))
	return u, notFound(err)
}

// Users returns the members of the organization, by name.
func (s *Store) Users(ctx context.Context) ([]models.User, error) {
	rows, err := s.acc.QueryContext(ctx, "SELECT "+userColumns+userFrom+"WHERE m.role IS NOT NULL ORDER BY u.name COLLATE NOCASE, u.id", s.org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := []models.User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// dummyHash is checked against when there is nobody of the email given, so
// that a wrong email takes as long as a wrong password.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("swarble dummy password"), bcrypt.DefaultCost)

// CheckPassword returns the person whose email and password these are, with
// their membership of the organization (a Role of "" if they aren't a
// member). It returns ErrNotFound if there is none, without saying which was
// wrong.
func (s *Store) CheckPassword(ctx context.Context, email, password string) (models.User, error) {
	var id int64
	var hash string
	err := s.acc.QueryRowContext(ctx, "SELECT id, password_hash FROM users WHERE email = ?", strings.TrimSpace(email)).Scan(&id, &hash)
	if err != nil {
		bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return models.User{}, notFound(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return models.User{}, ErrNotFound
	}
	return s.account(ctx, "u.id = ?", id)
}

// SetName gives person id the name name, in every organization.
func (s *Store) SetName(ctx context.Context, id int64, name string) (models.User, error) {
	if _, err := s.acc.ExecContext(ctx, "UPDATE users SET name = ? WHERE id = ?", strings.TrimSpace(name), id); err != nil {
		return models.User{}, err
	}
	return s.User(ctx, id)
}

// SetProfile gives member id the title and about of u, in the organization.
func (s *Store) SetProfile(ctx context.Context, id int64, u models.User) (models.User, error) {
	ok, err := changed(s.acc.ExecContext(ctx, "UPDATE members SET title = ?, about = ? WHERE org_id = ? AND user_id = ?",
		strings.TrimSpace(u.Title), strings.TrimSpace(u.About), s.org, id))
	if err != nil {
		return models.User{}, err
	}
	if !ok {
		return models.User{}, ErrNotFound
	}
	return s.User(ctx, id)
}

// SetPassword gives person id a new password, and signs them out
// everywhere: whoever knew the old one is out too.
func (s *Store) SetPassword(ctx context.Context, id int64, password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	tx, err := s.acc.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // if it didn't commit
	if _, err := tx.ExecContext(ctx, "UPDATE users SET password_hash = ? WHERE id = ?", string(hash), id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ?", id); err != nil {
		return err
	}
	return tx.Commit()
}

// SetRole gives member id role in the organization. It returns ErrLastOwner
// if they are its last owner and role isn't owner.
func (s *Store) SetRole(ctx context.Context, id int64, role string) (models.User, error) {
	u, err := s.User(ctx, id)
	if err != nil {
		return models.User{}, err
	}
	if u.Role == models.RoleOwner && role != models.RoleOwner {
		if err := s.checkNotLastOwner(ctx); err != nil {
			return models.User{}, err
		}
	}
	if _, err := s.acc.ExecContext(ctx, "UPDATE members SET role = ? WHERE org_id = ? AND user_id = ?", role, s.org, id); err != nil {
		return models.User{}, err
	}
	return s.User(ctx, id)
}

// DeleteUser takes member id out of the organization; a person who is then
// a member of none can't sign in anymore, and their account goes. Their runs
// stay. It returns ErrLastOwner if they are its last owner.
func (s *Store) DeleteUser(ctx context.Context, id int64) error {
	u, err := s.User(ctx, id)
	if err != nil {
		return err
	}
	if u.Role == models.RoleOwner {
		if err := s.checkNotLastOwner(ctx); err != nil {
			return err
		}
	}
	tx, err := s.acc.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // if it didn't commit
	if _, err := tx.ExecContext(ctx, "DELETE FROM members WHERE org_id = ? AND user_id = ?", s.org, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM users WHERE id = ? AND NOT EXISTS (SELECT 1 FROM members WHERE user_id = ?)", id, id); err != nil {
		return err
	}
	return tx.Commit()
}

// checkNotLastOwner returns ErrLastOwner if the organization has one owner
// or none.
func (s *Store) checkNotLastOwner(ctx context.Context) error {
	var owners int
	if err := s.acc.QueryRowContext(ctx, "SELECT COUNT(*) FROM members WHERE org_id = ? AND role = ?", s.org, models.RoleOwner).Scan(&owners); err != nil {
		return err
	}
	if owners <= 1 {
		return ErrLastOwner
	}
	return nil
}

// TouchUser records that person id used Swarble now. It writes at most once
// a minute, so it costs nothing on every request.
func (s *Store) TouchUser(ctx context.Context, id int64) error {
	t := now()
	_, err := s.acc.ExecContext(ctx, "UPDATE users SET last_active_at = ? WHERE id = ? AND last_active_at < ?", t, id, t-60_000)
	return err
}

// isUnique reports whether err is SQLite refusing a duplicate in a UNIQUE
// column.
func isUnique(err error) bool {
	var e *sqlite.Error
	return errors.As(err, &e) && (e.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE || e.Code() == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY)
}
