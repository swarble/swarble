package store

import (
	"context"
	"encoding/json"
	"slices"
)

// The runners an admin turned off are a setting: their IDs, in JSON. Every
// runner is on until then.

// RunnersOff returns the IDs of the runners an admin turned off.
func (s *Store) RunnersOff(ctx context.Context) ([]string, error) {
	value, err := s.setting(ctx, "runners_off")
	off := []string{}
	if err != nil || value == "" {
		return off, err
	}
	if json.Unmarshal([]byte(value), &off) != nil {
		return []string{}, nil // written by a newer Swarble: all on until it is saved again
	}
	return off, nil
}

// RunnerOn reports whether runner id is on.
func (s *Store) RunnerOn(ctx context.Context, id string) (bool, error) {
	off, err := s.RunnersOff(ctx)
	return !slices.Contains(off, id), err
}

// RunnersPay returns how the runners an admin chose a way for pay for
// their own provider's models, models.PayKey or models.PayPlan, by their
// IDs (see models.PaysWith).
func (s *Store) RunnersPay(ctx context.Context) (map[string]string, error) {
	value, err := s.setting(ctx, "runners_pay")
	pays := map[string]string{}
	if err != nil || value == "" {
		return pays, err
	}
	if json.Unmarshal([]byte(value), &pays) != nil {
		return map[string]string{}, nil // written by a newer Swarble: as if none chose
	}
	return pays, nil
}

// SetRunnerPay sets how runner id pays: models.PayKey, models.PayPlan, or
// "" for the key if there is one, else its sign-in.
func (s *Store) SetRunnerPay(ctx context.Context, id, pay string) error {
	pays, err := s.RunnersPay(ctx)
	if err != nil {
		return err
	}
	if pay == "" {
		delete(pays, id)
	} else {
		pays[id] = pay
	}
	data, err := json.Marshal(pays)
	if err != nil {
		return err
	}
	return setSetting(ctx, s.db, "runners_pay", string(data))
}

// SetRunnerOn turns runner id on or off.
func (s *Store) SetRunnerOn(ctx context.Context, id string, on bool) error {
	off, err := s.RunnersOff(ctx)
	if err != nil {
		return err
	}
	off = slices.DeleteFunc(off, func(r string) bool { return r == id })
	if !on {
		off = append(off, id)
	}
	data, err := json.Marshal(off)
	if err != nil {
		return err
	}
	return setSetting(ctx, s.db, "runners_off", string(data))
}
