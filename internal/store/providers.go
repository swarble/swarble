package store

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
)

// The API keys of the AI providers are encrypted in the database (see
// Store.seal). A copy of the database alone gives nobody the keys.

// Providers returns every AI provider Swarble knows, as an admin set it up.
func (s *Store) Providers(ctx context.Context) ([]models.Provider, error) {
	providers := make([]models.Provider, 0, len(models.Providers))
	for _, p := range models.Providers {
		p, err := s.Provider(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		providers = append(providers, p)
	}
	return providers, nil
}

// Provider returns AI provider id, as an admin set it up.
func (s *Store) Provider(ctx context.Context, id string) (models.Provider, error) {
	p, ok := models.ProviderByID(id)
	if !ok {
		return models.Provider{}, ErrNotFound
	}
	var secret []byte
	var hint, address, by string
	var at int64
	err := s.db.QueryRowContext(ctx,
		"SELECT p.secret, p.hint, p.address, COALESCE(u.name, ''), p.updated_at FROM providers p LEFT JOIN users u ON u.id = p.updated_by WHERE p.id = ?",
		id).Scan(&secret, &hint, &address, &by, &at)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return models.Provider{}, err
	}
	p.HasKey, p.KeyHint, p.UpdatedBy, p.UpdatedAt = len(secret) > 0, hint, by, at
	if address != "" {
		p.Address = address
	}
	p.Added = p.HasKey || (p.Local && err == nil)
	p.Ready = p.HasKey || p.Local
	return p, nil
}

// SetProviderKey saves key as the API key of AI provider id, set by person
// byUserID.
func (s *Store) SetProviderKey(ctx context.Context, id, key string, byUserID int64) (models.Provider, error) {
	if p, ok := models.ProviderByID(id); !ok || p.Local {
		return models.Provider{}, ErrNotFound
	}
	// The provider's ID goes into the seal: a key can't be moved to another
	// provider's row.
	secret := s.seal(key, id)
	_, err := s.db.ExecContext(ctx, `INSERT INTO providers (id, secret, hint, updated_by, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET secret = excluded.secret, hint = excluded.hint, updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
		id, secret, keyHint(key), byUserID, now())
	if err != nil {
		return models.Provider{}, err
	}
	return s.Provider(ctx, id)
}

// SetProviderAddress saves where local AI provider id answers, set by person
// byUserID.
func (s *Store) SetProviderAddress(ctx context.Context, id, address string, byUserID int64) (models.Provider, error) {
	if p, ok := models.ProviderByID(id); !ok || !p.Local {
		return models.Provider{}, ErrNotFound
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO providers (id, address, updated_by, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET address = excluded.address, updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
		id, address, byUserID, now())
	if err != nil {
		return models.Provider{}, err
	}
	return s.Provider(ctx, id)
}

// RemoveProvider forgets how AI provider id was set up: its API key, or a
// local one's address.
func (s *Store) RemoveProvider(ctx context.Context, id string) (models.Provider, error) {
	if _, ok := models.ProviderByID(id); !ok {
		return models.Provider{}, ErrNotFound
	}
	if _, err := s.db.ExecContext(ctx, "DELETE FROM providers WHERE id = ?", id); err != nil {
		return models.Provider{}, err
	}
	return s.Provider(ctx, id)
}

// ProviderKey returns the API key of AI provider id, for a run; "" if it has
// none.
func (s *Store) ProviderKey(ctx context.Context, id string) (string, error) {
	var secret []byte
	err := s.db.QueryRowContext(ctx, "SELECT secret FROM providers WHERE id = ?", id).Scan(&secret)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil || len(secret) == 0 {
		return "", err
	}
	key, err := s.unseal(secret, id)
	if err != nil {
		return "", i18n.Errorf("the key of %s can't be read with this secret.key: save it again in Settings → AI", id)
	}
	return key, nil
}

// keyHint returns enough of an API key to tell which it is, and not enough
// to use: its start, as providers print it, and its last 4 characters.
func keyHint(key string) string {
	if len(key) < 16 {
		return "…"
	}
	start := key[:6]
	if i := strings.LastIndexAny(key[:12], "-_"); i > 0 {
		start = key[:i+1] // "sk-ant-" or "sk-"
	}
	return start + "…" + key[len(key)-4:]
}

// loadSecret returns the cipher of the key at path, making the key if there
// is none yet.
func loadSecret(path string) (cipher.AEAD, error) {
	key, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		key = make([]byte, 32)
		rand.Read(key)
		err = os.WriteFile(path, key, 0o600)
	}
	if err != nil {
		return nil, err
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("%s should hold 32 bytes, not %d", path, len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
