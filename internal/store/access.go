package store

import (
	"context"
	"encoding/json"

	"github.com/swarble/swarble/internal/models"
)

// What agents may do on this computer is a setting, in JSON.

// Access returns what agents may do on this computer: models.DefaultAccess
// until an admin changes it.
func (s *Store) Access(ctx context.Context) (models.Access, error) {
	value, err := s.setting(ctx, "access")
	if err != nil {
		return models.DefaultAccess, err
	}
	a := models.DefaultAccess
	if value != "" && json.Unmarshal([]byte(value), &a) != nil {
		a = models.DefaultAccess // written by a newer Swarble: the default until it is saved again
	}
	a, _ = a.Clean()
	return a, nil
}

// SetAccess saves what agents may do on this computer, cleaned (see
// models.Access.Clean), and returns it.
func (s *Store) SetAccess(ctx context.Context, a models.Access) (models.Access, error) {
	a, err := a.Clean()
	if err != nil {
		return a, err
	}
	data, err := json.Marshal(a)
	if err != nil {
		return a, err
	}
	return a, setSetting(ctx, s.db, "access", string(data))
}
