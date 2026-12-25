package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
)

// The integrations are kept in the database: their settings as JSON, and
// their secret settings as JSON too, encrypted (see Store.seal), for their
// row only. Which settings are secret is up to their kind (see the
// integrations package): the store keeps what it is given.

const integrationColumns = "i.id, i.type, i.name, i.settings, i.secrets, COALESCE(u.name, ''), i.updated_at"

// scanIntegration reads an integration's row. Secrets that can't be read
// with this secret.key are left out, and its Problem says so.
func (s *Store) scanIntegration(row scanner) (models.Integration, error) {
	var in models.Integration
	var settings string
	var sealed []byte
	if err := row.Scan(&in.ID, &in.Type, &in.Name, &settings, &sealed, &in.UpdatedBy, &in.UpdatedAt); err != nil {
		return in, err
	}
	in.Values, in.Secrets = map[string]string{}, map[string]string{}
	if err := json.Unmarshal([]byte(settings), &in.Values); err != nil {
		return in, fmt.Errorf("the settings of the integration %s: %w", in.ID, err)
	}
	if len(sealed) > 0 {
		plain, err := s.unseal(sealed, "integration:"+in.ID)
		if err == nil {
			err = json.Unmarshal([]byte(plain), &in.Secrets)
		}
		if err != nil {
			in.Secrets = map[string]string{}
			in.Problem = i18n.Mark("Its secrets can't be read with this server's secret.key: an admin enters them again.")
		}
	}
	return in, nil
}

// Integrations returns every integration, by name, with its secrets.
func (s *Store) Integrations(ctx context.Context) ([]models.Integration, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+integrationColumns+" FROM integrations i LEFT JOIN users u ON u.id = i.updated_by ORDER BY i.name COLLATE NOCASE")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []models.Integration{}
	for rows.Next() {
		in, err := s.scanIntegration(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, in)
	}
	return list, rows.Err()
}

// Integration returns integration id, with its secrets.
func (s *Store) Integration(ctx context.Context, id string) (models.Integration, error) {
	in, err := s.scanIntegration(s.db.QueryRowContext(ctx, "SELECT "+integrationColumns+" FROM integrations i LEFT JOIN users u ON u.id = i.updated_by WHERE i.id = ?", id))
	return in, notFound(err)
}

// AddIntegration adds integration in, with its Values and Secrets, added by
// person byUserID. Its ID is made from its name, as a folder name is:
// "Acme Jira" is acme-jira, and a second one is acme-jira-2. An ID that was
// used before is never used again, so that agents that had a removed
// integration don't get a new one of its name.
func (s *Store) AddIntegration(ctx context.Context, in models.Integration, byUserID int64) (models.Integration, error) {
	base := folderNameOf(in.Name)
	if base == "agent" { // a name without a letter or a digit
		base = folderNameOf(in.Type)
	}
	at := now()
	for n := 1; ; n++ {
		in.ID = base
		if n > 1 {
			in.ID = fmt.Sprintf("%s-%d", base, n)
		}
		if used, err := s.setting(ctx, usedIntegrationKey(in.ID)); err != nil {
			return models.Integration{}, err
		} else if used != "" {
			continue
		}
		settings, sealed, err := s.integrationRow(in)
		if err != nil {
			return models.Integration{}, err
		}
		_, err = s.db.ExecContext(ctx, "INSERT INTO integrations (id, type, name, settings, secrets, updated_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
			in.ID, in.Type, in.Name, settings, sealed, byUserID, at, at)
		if isUnique(err) {
			continue
		}
		if err != nil {
			return models.Integration{}, err
		}
		if err := setSetting(ctx, s.db, usedIntegrationKey(in.ID), "1"); err != nil {
			return models.Integration{}, err
		}
		return s.Integration(ctx, in.ID)
	}
}

// usedIntegrationKey is the setting that says an integration had ID id.
func usedIntegrationKey(id string) string { return "integration_id:" + id }

// UpdateIntegration saves the name, Values and Secrets of integration in.ID,
// changed by person byUserID.
func (s *Store) UpdateIntegration(ctx context.Context, in models.Integration, byUserID int64) (models.Integration, error) {
	settings, sealed, err := s.integrationRow(in)
	if err != nil {
		return models.Integration{}, err
	}
	ok, err := changed(s.db.ExecContext(ctx, "UPDATE integrations SET name = ?, settings = ?, secrets = ?, updated_by = ?, updated_at = ? WHERE id = ?",
		in.Name, settings, sealed, byUserID, now(), in.ID))
	if err != nil {
		return models.Integration{}, err
	}
	if !ok {
		return models.Integration{}, ErrNotFound
	}
	return s.Integration(ctx, in.ID)
}

// SetIntegrationValue sets one setting of integration id that isn't
// secret, as Swarble finds it out by itself (the chats a Telegram bot was
// added to), without changing who changed it last.
func (s *Store) SetIntegrationValue(ctx context.Context, id, key, value string) error {
	in, err := s.Integration(ctx, id)
	if err != nil {
		return err
	}
	if value == "" {
		delete(in.Values, key)
	} else {
		in.Values[key] = value
	}
	data, err := json.Marshal(in.Values)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, "UPDATE integrations SET settings = ? WHERE id = ?", string(data), id)
	return err
}

// integrationRow is what the row of integration in keeps: its settings, as
// JSON, and its secret settings, encrypted for its ID; nil if it has none.
func (s *Store) integrationRow(in models.Integration) (settings string, sealed []byte, err error) {
	values := in.Values
	if values == nil {
		values = map[string]string{}
	}
	data, err := json.Marshal(values)
	if err != nil {
		return "", nil, err
	}
	if len(in.Secrets) > 0 && in.ID != "" {
		secrets, err := json.Marshal(in.Secrets)
		if err != nil {
			return "", nil, err
		}
		sealed = s.seal(string(secrets), "integration:"+in.ID)
	}
	return string(data), sealed, nil
}

// DeleteIntegration deletes integration id, and what was said in its
// Telegram chats.
func (s *Store) DeleteIntegration(ctx context.Context, id string) error {
	ok, err := changed(s.db.ExecContext(ctx, "DELETE FROM integrations WHERE id = ?", id))
	if err == nil && !ok {
		err = ErrNotFound
	}
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, "DELETE FROM telegram_messages WHERE integration_id = ?", id)
	return err
}

// SaveTelegramMessage keeps m, said in a chat linked to a Telegram
// integration, and forgets what is older than models.TelegramKeep.
func (s *Store) SaveTelegramMessage(ctx context.Context, m models.TelegramMessage) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO telegram_messages (integration_id, chat, chat_name, message_id, sender, text, file, reply_to, at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		m.IntegrationID, m.Chat, m.ChatName, m.ID, m.From, m.Text, m.File, m.ReplyTo, m.At)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, "DELETE FROM telegram_messages WHERE at < ?", now()-models.TelegramKeep.Milliseconds())
	return err
}

// TelegramMessages returns what was said in the chats of Telegram
// integration id within models.TelegramKeep, in chat only unless it is "",
// oldest first: the last limit messages.
func (s *Store) TelegramMessages(ctx context.Context, id, chat string, limit int) ([]models.TelegramMessage, error) {
	q := `SELECT integration_id, chat, chat_name, message_id, sender, text, file, reply_to, at FROM telegram_messages
		WHERE integration_id = ? AND at >= ?`
	args := []any{id, now() - models.TelegramKeep.Milliseconds()}
	if chat != "" {
		q += " AND chat = ?"
		args = append(args, chat)
	}
	q += " ORDER BY at DESC, message_id DESC LIMIT ?"
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.TelegramMessage
	for rows.Next() {
		var m models.TelegramMessage
		if err := rows.Scan(&m.IntegrationID, &m.Chat, &m.ChatName, &m.ID, &m.From, &m.Text, &m.File, &m.ReplyTo, &m.At); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	// Oldest first.
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, rows.Err()
}

// ForgetTelegramChat forgets what was said in chat of Telegram integration
// id, which was unlinked.
func (s *Store) ForgetTelegramChat(ctx context.Context, id, chat string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM telegram_messages WHERE integration_id = ? AND chat = ?", id, chat)
	return err
}
