package store

import (
	"context"
	"slices"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
)

// Secrets are kept in the database, each value encrypted (see Store.seal).
// A secret restored from a backup has an empty value (see Store.Backup).

const secretColumns = "s.name, s.description, s.hint, length(s.secret) = 0, COALESCE(u.name, ''), s.updated_at"

func scanSecret(row scanner) (models.Secret, error) {
	var sec models.Secret
	err := row.Scan(&sec.Name, &sec.Description, &sec.Hint, &sec.Missing, &sec.UpdatedBy, &sec.UpdatedAt)
	return sec, err
}

// secretHint returns enough of a secret's value to tell which it is, and
// not enough to guess it: its last 4 characters, of a value of 16 or more.
// Unlike an API key's (see keyHint), a secret's start can be most of it.
func secretHint(value string) string {
	r := []rune(value)
	if len(r) < 16 {
		return "…"
	}
	return "…" + string(r[len(r)-4:])
}

// Secrets returns every secret, by name, without its value.
func (s *Store) Secrets(ctx context.Context) ([]models.Secret, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+secretColumns+" FROM secrets s LEFT JOIN users u ON u.id = s.updated_by ORDER BY s.name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	secrets := []models.Secret{}
	for rows.Next() {
		sec, err := scanSecret(rows)
		if err != nil {
			return nil, err
		}
		secrets = append(secrets, sec)
	}
	return secrets, rows.Err()
}

// Secret returns secret name, without its value.
func (s *Store) Secret(ctx context.Context, name string) (models.Secret, error) {
	sec, err := scanSecret(s.db.QueryRowContext(ctx, "SELECT "+secretColumns+" FROM secrets s LEFT JOIN users u ON u.id = s.updated_by WHERE s.name = ?", name))
	return sec, notFound(err)
}

// SaveSecret saves secret sec, set by person byUserID, with value. An empty
// value keeps the one it has; a new secret needs one.
func (s *Store) SaveSecret(ctx context.Context, sec models.Secret, value string, byUserID int64) (models.Secret, error) {
	if value == "" {
		ok, err := changed(s.db.ExecContext(ctx, "UPDATE secrets SET description = ?, updated_by = ?, updated_at = ? WHERE name = ?",
			sec.Description, byUserID, now(), sec.Name))
		if err != nil {
			return models.Secret{}, err
		}
		if !ok {
			return models.Secret{}, ErrNotFound
		}
		return s.Secret(ctx, sec.Name)
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO secrets (name, description, secret, hint, updated_by, updated_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (name) DO UPDATE SET description = excluded.description, secret = excluded.secret, hint = excluded.hint,
		updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
		sec.Name, sec.Description, s.seal(value, "secret:"+sec.Name), secretHint(value), byUserID, now())
	if err != nil {
		return models.Secret{}, err
	}
	return s.Secret(ctx, sec.Name)
}

// DeleteSecret deletes secret name.
func (s *Store) DeleteSecret(ctx context.Context, name string) error {
	ok, err := changed(s.db.ExecContext(ctx, "DELETE FROM secrets WHERE name = ?", name))
	if err == nil && !ok {
		err = ErrNotFound
	}
	return err
}

// SecretValue is a secret with its value, for a run: none if it is Missing.
type SecretValue struct {
	models.Secret
	Value string
}

// SecretValues returns the secrets of names with their values, by name, for
// a run of an agent they were picked for (see models.Agent). Names of no
// secret are left out.
func (s *Store) SecretValues(ctx context.Context, names []string) ([]SecretValue, error) {
	if len(names) == 0 {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, "SELECT name, description, secret FROM secrets ORDER BY name")
	if err != nil {
		return nil, err
	}
	type row struct {
		sec    models.Secret
		sealed []byte
	}
	var all []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.sec.Name, &r.sec.Description, &r.sealed); err != nil {
			rows.Close()
			return nil, err
		}
		if slices.Contains(names, r.sec.Name) {
			all = append(all, r)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []SecretValue
	for _, r := range all {
		if len(r.sealed) == 0 {
			r.sec.Missing = true
			out = append(out, SecretValue{Secret: r.sec})
			continue
		}
		value, err := s.unseal(r.sealed, "secret:"+r.sec.Name)
		if err != nil {
			return nil, i18n.Errorf("The secret %s can't be read with this secret.key: an admin saves it again in Settings → Secrets.", r.sec.Name)
		}
		out = append(out, SecretValue{Secret: r.sec, Value: value})
	}
	return out, nil
}
