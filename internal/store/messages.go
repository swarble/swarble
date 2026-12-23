package store

import (
	"context"
	"strconv"
	"strings"

	"github.com/swarble/swarble/internal/models"
)

// Messages are what people say to each other on Home (models.Message).

const messageColumns = "m.id, m.user_id, COALESCE(u.name, ''), m.text, m.files, m.mentions, m.created_at"

const messageFrom = " FROM messages m LEFT JOIN users u ON u.id = m.user_id "

func scanMessage(row scanner) (models.Message, error) {
	var m models.Message
	var files, mentions string
	err := row.Scan(&m.ID, &m.UserID, &m.UserName, &m.Text, &files, &mentions, &m.CreatedAt)
	m.Files, m.Mentions = lines(files), []int64{}
	for _, line := range lines(mentions) {
		if id, err := strconv.ParseInt(line, 10, 64); err == nil {
			m.Mentions = append(m.Mentions, id)
		}
	}
	return m, err
}

// CreateMessage saves message m, and returns it as stored.
func (s *Store) CreateMessage(ctx context.Context, m models.Message) (models.Message, error) {
	mentions := make([]string, len(m.Mentions))
	for i, id := range m.Mentions {
		mentions[i] = strconv.FormatInt(id, 10)
	}
	id, err := s.insert(ctx, "INSERT INTO messages (user_id, text, files, mentions, created_at) VALUES (?, ?, ?, ?, ?)",
		m.UserID, strings.TrimSpace(m.Text), strings.Join(m.Files, "\n"), strings.Join(mentions, "\n"), now())
	if err != nil {
		return models.Message{}, err
	}
	return s.Message(ctx, id)
}

// Message returns message id.
func (s *Store) Message(ctx context.Context, id int64) (models.Message, error) {
	m, err := scanMessage(s.db.QueryRowContext(ctx, "SELECT "+messageColumns+messageFrom+"WHERE m.id = ?", id))
	return m, notFound(err)
}

// Messages returns the messages said before before (Unix milliseconds; 0 for
// now), the newest first, at most limit of them.
func (s *Store) Messages(ctx context.Context, before int64, limit int) ([]models.Message, error) {
	if before <= 0 {
		before = 1 << 62
	}
	rows, err := s.db.QueryContext(ctx, "SELECT "+messageColumns+messageFrom+"WHERE m.created_at < ? ORDER BY m.created_at DESC, m.id DESC LIMIT ?", before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []models.Message{}
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

// DeleteMessage deletes message id. Its files stay in the company's files.
func (s *Store) DeleteMessage(ctx context.Context, id int64) error {
	ok, err := changed(s.db.ExecContext(ctx, "DELETE FROM messages WHERE id = ?", id))
	if err == nil && !ok {
		err = ErrNotFound
	}
	return err
}
