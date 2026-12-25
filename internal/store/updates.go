package store

import "context"

// UpdateCheck reports whether Swarble checks for new releases, for the web
// UI (see update.Checker): on unless an admin turned it off.
func (s *Store) UpdateCheck(ctx context.Context) (bool, error) {
	value, err := s.setting(ctx, "update_check")
	return value != "off", err
}

// SetUpdateCheck turns the check for new releases on or off.
func (s *Store) SetUpdateCheck(ctx context.Context, on bool) error {
	value := "on"
	if !on {
		value = "off"
	}
	return setSetting(ctx, s.db, "update_check", value)
}
