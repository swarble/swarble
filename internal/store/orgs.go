package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/swarble/swarble/internal/models"
)

// Organizations (models.Org) are kept with the accounts, in the home
// organization's database: their IDs and folders, and their members. Each
// has a database and a folder of its own, laid out as the data folder is:
// the home organization's are the data folder itself, another one's are
// orgs/<ID>/ in it, with its own swarble.db, secret.key, agents, workspaces,
// memory, files and artifacts. So one can be backed up, reset or deleted
// alone, and no query of one reaches another's data.
//
// Swarble serves the home organization only, for now: CreateOrg and OpenOrg
// are what serving more takes from the store. The people named in an
// organization's runs, schedules and the like are joined from its own
// database's users, which only the home organization's has: serving another
// one needs those names from the accounts.

// OrgID returns the ID of the store's organization.
func (s *Store) OrgID() string { return s.org }

// homeOrg returns the ID of the home organization, the one in the data
// folder itself, and makes it if there is none yet: on a new Swarble, or one
// from before organizations.
func (s *Store) homeOrg(ctx context.Context) (string, error) {
	var id string
	err := s.acc.QueryRowContext(ctx, "SELECT id FROM orgs WHERE folder = ''").Scan(&id)
	if !errors.Is(err, sql.ErrNoRows) {
		return id, err
	}
	id = newOrgID()
	_, err = s.acc.ExecContext(ctx, "INSERT INTO orgs (id, folder, created_at) VALUES (?, '', ?)", id, now())
	return id, err
}

// newOrgID returns a new random ID for an organization: 12 hex digits.
func newOrgID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// orgID matches the IDs Swarble gives organizations.
func validOrgID(id string) bool {
	if len(id) != 12 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil && strings.ToLower(id) == id
}

// MemberOrgs returns the organizations person userID is a member of, oldest
// first, each with their role there. Their names are in each organization's
// own settings (see Company): this leaves them out.
func (s *Store) MemberOrgs(ctx context.Context, userID int64) ([]models.Org, error) {
	rows, err := s.acc.QueryContext(ctx, `SELECT o.id, o.folder, m.role, o.created_at FROM orgs o
		JOIN members m ON m.org_id = o.id AND m.user_id = ? ORDER BY o.created_at, o.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	orgs := []models.Org{}
	for rows.Next() {
		var o models.Org
		if err := rows.Scan(&o.ID, &o.Folder, &o.Role, &o.CreatedAt); err != nil {
			return nil, err
		}
		orgs = append(orgs, o)
	}
	return orgs, rows.Err()
}

// CreateOrg makes a new organization named name, with person ownerID as its
// owner, in a folder of its own, and returns it with its store open. Call it
// on the home organization's store, which keeps the accounts.
func (s *Store) CreateOrg(ctx context.Context, name string, ownerID int64) (models.Org, *Store, error) {
	if s.acc != s.db {
		return models.Org{}, nil, errors.New("organizations are made from the home organization's store")
	}
	owner, err := s.account(ctx, "u.id = ?", ownerID)
	if err != nil {
		return models.Org{}, nil, err
	}
	o := models.Org{ID: newOrgID(), Name: strings.TrimSpace(name), CreatedAt: now()}
	o.Folder = filepath.ToSlash(filepath.Join(models.OrgsFolder, o.ID))
	if _, err := s.acc.ExecContext(ctx, "INSERT INTO orgs (id, folder, created_at) VALUES (?, ?, ?)", o.ID, o.Folder, o.CreatedAt); err != nil {
		return models.Org{}, nil, err
	}
	org, err := s.OpenOrg(ctx, o.ID)
	if err == nil {
		err = org.SetCompany(ctx, o.Name)
	}
	if err == nil {
		err = addMember(ctx, s.acc, o.ID, owner.ID, models.RoleOwner, models.User{})
	}
	if err != nil {
		if org != nil {
			org.Close()
		}
		s.acc.ExecContext(ctx, "DELETE FROM orgs WHERE id = ?", o.ID)
		os.RemoveAll(filepath.Join(s.dir, filepath.FromSlash(o.Folder)))
		return models.Org{}, nil, err
	}
	o.Role = models.RoleOwner
	return o, org, nil
}

// OpenOrg opens the store of organization id, which isn't the home one, in
// its folder, with the accounts of the home organization's store s. Close
// it when done.
func (s *Store) OpenOrg(ctx context.Context, id string) (*Store, error) {
	var folder string
	err := s.acc.QueryRowContext(ctx, "SELECT folder FROM orgs WHERE id = ?", id).Scan(&folder)
	if err != nil {
		return nil, notFound(err)
	}
	if folder == "" || !validOrgID(id) || folder != models.OrgsFolder+"/"+id {
		return nil, errors.New("organization " + id + " has no folder of its own")
	}
	org, err := openFolder(filepath.Join(s.dir, models.OrgsFolder, id), "", s.templates)
	if err != nil {
		return nil, err
	}
	org.acc, org.org = s.acc, id
	return org, nil
}
