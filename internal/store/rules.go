package store

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/swarble/swarble/internal/models"
)

// The company's rules are a setting: who saved them last and when, with
// their text, as JSON.

// Rules returns the company's rules; empty ones if nobody wrote any yet.
func (s *Store) Rules(ctx context.Context) (models.Rules, error) {
	var r models.Rules
	value, err := s.setting(ctx, "rules")
	if err != nil || value == "" {
		return r, err
	}
	err = json.Unmarshal([]byte(value), &r)
	return r, err
}

// SaveRules saves content as the company's rules, written by the person
// named by, and returns them.
func (s *Store) SaveRules(ctx context.Context, content, by string) (models.Rules, error) {
	r := models.Rules{Content: strings.TrimSpace(content), UpdatedBy: by, UpdatedAt: time.Now().UnixMilli()}
	if r.Content != "" {
		r.Content += "\n"
	}
	data, err := json.Marshal(r)
	if err != nil {
		return models.Rules{}, err
	}
	return r, setSetting(ctx, s.db, "rules", string(data))
}
