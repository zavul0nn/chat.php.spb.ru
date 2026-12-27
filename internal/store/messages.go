package store

import (
	"context"
	"database/sql"
)

type Message struct {
	ID        int64
	Room      string
	Kind      string
	FromID    *int64
	FromNick  string
	ToID      *int64
	ToNick    string
	Text      string
	MetaJSON  string
	CreatedAt int64
}

const messageColumns = `id, room, kind, from_id, from_nick, to_id, to_nick,
	text, meta_json, created_at`

func scanMessage(row interface{ Scan(...any) error }) (*Message, error) {
	var m Message
	var fromID, toID sql.NullInt64
	err := row.Scan(&m.ID, &m.Room, &m.Kind, &fromID, &m.FromNick, &toID,
		&m.ToNick, &m.Text, &m.MetaJSON, &m.CreatedAt)
	if err != nil {
		return nil, err
	}
	if fromID.Valid {
		id := fromID.Int64
		m.FromID = &id
	}
	if toID.Valid {
		id := toID.Int64
		m.ToID = &id
	}
	return &m, nil
}

func (s *Store) InsertMessage(ctx context.Context, m *Message) error {
	if m.MetaJSON == "" {
		m.MetaJSON = "{}"
	}
	if m.Room == "" {
		m.Room = "main"
	}
	if m.CreatedAt == 0 {
		m.CreatedAt = nowUnix()
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO messages
		(room, kind, from_id, from_nick, to_id, to_nick, text, meta_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.Room, m.Kind, m.FromID, m.FromNick, m.ToID, m.ToNick, m.Text,
		m.MetaJSON, m.CreatedAt)
	if err != nil {
		return err
	}
	m.ID, err = res.LastInsertId()
	return err
}

// InsertMessages inserts a batch of messages atomically. It is used for
// announcements that have to appear in every room at once.
func (s *Store) InsertMessages(ctx context.Context, msgs []*Message) error {
	if len(msgs) == 0 {
		return nil
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, m := range msgs {
		if m.MetaJSON == "" {
			m.MetaJSON = "{}"
		}
		if m.Room == "" {
			m.Room = "main"
		}
		if m.CreatedAt == 0 {
			m.CreatedAt = nowUnix()
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO messages
			(room, kind, from_id, from_nick, to_id, to_nick, text, meta_json, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			m.Room, m.Kind, m.FromID, m.FromNick, m.ToID, m.ToNick, m.Text,
			m.MetaJSON, m.CreatedAt)
		if err != nil {
			return err
		}
		m.ID, err = res.LastInsertId()
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// LastMessages returns the newest limit messages of a room ordered oldest to
// newest. Private messages are included; the caller filters them per viewer,
// matching the old daemon's "50-line buffer" semantics.
func (s *Store) LastMessages(ctx context.Context, room string, limit int) ([]Message, error) {
	if limit <= 0 {
		return nil, nil
	}
	rows, err := s.DB.QueryContext(ctx,
		"SELECT "+messageColumns+" FROM messages WHERE room = ? ORDER BY id DESC LIMIT ?",
		room, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var msgs []Message
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		msgs = append(msgs, *m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
		msgs[i], msgs[j] = msgs[j], msgs[i]
	}
	return msgs, nil
}

// UserMessages returns the last public messages of a user for the "Мои фразы"
// window. For guests the lookup is by nick.
func (s *Store) UserMessages(ctx context.Context, userID *int64, nick string, limit int) ([]Message, error) {
	if limit <= 0 {
		return nil, nil
	}
	var rows *sql.Rows
	var err error
	if userID != nil {
		rows, err = s.DB.QueryContext(ctx,
			"SELECT "+messageColumns+` FROM messages
			 WHERE from_id = ? AND kind IN ('public','action','big')
			 ORDER BY id DESC LIMIT ?`, *userID, limit)
	} else {
		rows, err = s.DB.QueryContext(ctx,
			"SELECT "+messageColumns+` FROM messages
			 WHERE from_id IS NULL AND from_nick = ? COLLATE NOCASE
			   AND kind IN ('public','action','big')
			 ORDER BY id DESC LIMIT ?`, nick, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var msgs []Message
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		msgs = append(msgs, *m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
		msgs[i], msgs[j] = msgs[j], msgs[i]
	}
	return msgs, nil
}

// LastPublicMessages returns the newest public, action and big messages
// across all rooms ordered oldest to newest. Private and service messages are
// deliberately excluded because the caller may expose this feed publicly.
func (s *Store) LastPublicMessages(ctx context.Context, limit int) ([]Message, error) {
	if limit <= 0 {
		return nil, nil
	}
	rows, err := s.DB.QueryContext(ctx,
		"SELECT "+messageColumns+` FROM messages
		 WHERE kind IN ('public','action','big')
		 ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var msgs []Message
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		msgs = append(msgs, *m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
		msgs[i], msgs[j] = msgs[j], msgs[i]
	}
	return msgs, nil
}

func (s *Store) ClearMessages(ctx context.Context, room string) (int64, error) {
	if room == "" {
		res, err := s.DB.ExecContext(ctx, "DELETE FROM messages")
		if err != nil {
			return 0, err
		}
		return res.RowsAffected()
	}
	res, err := s.DB.ExecContext(ctx, "DELETE FROM messages WHERE room = ?", room)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) DeleteOldMessages(ctx context.Context, before int64) (int64, error) {
	res, err := s.DB.ExecContext(ctx, "DELETE FROM messages WHERE created_at < ?", before)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
