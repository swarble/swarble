package store

import (
	"context"

	"github.com/swarble/swarble/internal/models"
)

// The code repositories are kept in the database; a private one's token is
// encrypted (see Store.seal). Each agent's copy is in its workspace (see
// runner.SyncRepositories).

const repoColumns = "r.name, r.url, r.branch, r.token IS NOT NULL, COALESCE(u.name, ''), r.added_at"

func scanRepository(row scanner) (models.Repository, error) {
	var r models.Repository
	err := row.Scan(&r.Name, &r.URL, &r.Branch, &r.HasToken, &r.AddedBy, &r.AddedAt)
	return r, err
}

// Repositories returns every code repository, by name.
func (s *Store) Repositories(ctx context.Context) ([]models.Repository, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+repoColumns+" FROM repositories r LEFT JOIN users u ON u.id = r.added_by ORDER BY r.name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	repos := []models.Repository{}
	for rows.Next() {
		r, err := scanRepository(rows)
		if err != nil {
			return nil, err
		}
		repos = append(repos, r)
	}
	return repos, rows.Err()
}

// Repository returns code repository name.
func (s *Store) Repository(ctx context.Context, name string) (models.Repository, error) {
	r, err := scanRepository(s.db.QueryRowContext(ctx, "SELECT "+repoColumns+" FROM repositories r LEFT JOIN users u ON u.id = r.added_by WHERE r.name = ?", name))
	return r, notFound(err)
}

// AddRepository adds code repository r, with token for a private one ("" for
// none), added by person byUserID. It returns ErrExists if there is one of
// that name.
func (s *Store) AddRepository(ctx context.Context, r models.Repository, token string, byUserID int64) (models.Repository, error) {
	var sealed []byte
	if token != "" {
		sealed = s.seal(token, "repository:"+r.Name)
	}
	_, err := s.db.ExecContext(ctx, "INSERT INTO repositories (name, url, branch, token, added_by, added_at) VALUES (?, ?, ?, ?, ?, ?)",
		r.Name, r.URL, r.Branch, sealed, byUserID, now())
	if isUnique(err) {
		return models.Repository{}, ErrExists
	}
	if err != nil {
		return models.Repository{}, err
	}
	return s.Repository(ctx, r.Name)
}

// UpdateRepository saves the address and branch of code repository r.Name,
// and token if it isn't "": clear drops the token it has.
func (s *Store) UpdateRepository(ctx context.Context, r models.Repository, token string, clear bool) (models.Repository, error) {
	ok, err := changed(s.db.ExecContext(ctx, "UPDATE repositories SET url = ?, branch = ? WHERE name = ?", r.URL, r.Branch, r.Name))
	if err != nil {
		return models.Repository{}, err
	}
	if !ok {
		return models.Repository{}, ErrNotFound
	}
	switch {
	case token != "":
		_, err = s.db.ExecContext(ctx, "UPDATE repositories SET token = ? WHERE name = ?", s.seal(token, "repository:"+r.Name), r.Name)
	case clear:
		_, err = s.db.ExecContext(ctx, "UPDATE repositories SET token = NULL WHERE name = ?", r.Name)
	}
	if err != nil {
		return models.Repository{}, err
	}
	return s.Repository(ctx, r.Name)
}

// DeleteRepository deletes code repository name. The agents' copies stay in
// their workspaces.
func (s *Store) DeleteRepository(ctx context.Context, name string) error {
	ok, err := changed(s.db.ExecContext(ctx, "DELETE FROM repositories WHERE name = ?", name))
	if err == nil && !ok {
		err = ErrNotFound
	}
	return err
}

// RepositoryToken returns the token of code repository name; "" if it has
// none.
func (s *Store) RepositoryToken(ctx context.Context, name string) (string, error) {
	var sealed []byte
	if err := s.db.QueryRowContext(ctx, "SELECT token FROM repositories WHERE name = ?", name).Scan(&sealed); err != nil {
		return "", notFound(err)
	}
	if len(sealed) == 0 {
		return "", nil
	}
	token, err := s.unseal(sealed, "repository:"+name)
	if err != nil {
		return "", errNotReadable("the token of the repository " + name)
	}
	return token, nil
}

// errNotReadable says that what was encrypted can't be read with this
// secret.key anymore.
type errNotReadable string

func (e errNotReadable) Error() string {
	return string(e) + " can't be read with this secret.key: an admin saves it again"
}
