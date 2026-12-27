package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

type Room struct {
	Name           string
	Title          string
	Description    string
	Persistent     bool
	TopicHTML      string
	TopicText      string
	TopicAuthor    string
	TopicUpdatedAt int64
	CreatedAt      int64
	SortOrder      int
}

const roomColumns = `name, title, description, persistent, topic_html, topic_text,
	topic_author, topic_updated_at, created_at, sort_order`

func scanRoom(row interface{ Scan(...any) error }) (*Room, error) {
	var r Room
	var persistent int
	err := row.Scan(&r.Name, &r.Title, &r.Description, &persistent, &r.TopicHTML,
		&r.TopicText, &r.TopicAuthor, &r.TopicUpdatedAt, &r.CreatedAt, &r.SortOrder)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	r.Persistent = persistent != 0
	return &r, nil
}

func (s *Store) ListRooms(ctx context.Context) ([]Room, error) {
	rows, err := s.DB.QueryContext(ctx,
		"SELECT "+roomColumns+" FROM rooms ORDER BY sort_order, name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var rooms []Room
	for rows.Next() {
		r, err := scanRoom(rows)
		if err != nil {
			return nil, err
		}
		rooms = append(rooms, *r)
	}
	return rooms, rows.Err()
}

func (s *Store) GetRoom(ctx context.Context, name string) (*Room, error) {
	return scanRoom(s.DB.QueryRowContext(ctx,
		"SELECT "+roomColumns+" FROM rooms WHERE name = ?", name))
}

func (s *Store) CreateRoom(ctx context.Context, r *Room) error {
	if r.CreatedAt == 0 {
		r.CreatedAt = nowUnix()
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO rooms
		(name, title, description, persistent, topic_html, topic_text,
		 topic_author, topic_updated_at, created_at, sort_order)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.Name, r.Title, r.Description, boolInt(r.Persistent), r.TopicHTML,
		r.TopicText, r.TopicAuthor, r.TopicUpdatedAt, r.CreatedAt, r.SortOrder)
	return err
}

func (s *Store) UpdateRoom(ctx context.Context, r *Room) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE rooms SET
		title = ?, description = ?, persistent = ?, sort_order = ?
		WHERE name = ?`,
		r.Title, r.Description, boolInt(r.Persistent), r.SortOrder, r.Name)
	return err
}

func (s *Store) UpdateRoomTopic(ctx context.Context, name, html, text, author string, ts int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE rooms SET
		topic_html = ?, topic_text = ?, topic_author = ?, topic_updated_at = ?
		WHERE name = ?`, html, text, author, ts, name)
	return err
}

// RenameRoom changes a room name and moves its message history to the new
// name in one transaction. Rooms are referenced by name from messages.room,
// so both tables must be updated together.
func (s *Store) RenameRoom(ctx context.Context, oldName, newName string) error {
	if oldName == newName {
		return nil
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var oldExists, newExists int
	if err := tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM rooms WHERE name = ?", oldName).Scan(&oldExists); err != nil {
		return err
	}
	if oldExists == 0 {
		return ErrNotFound
	}
	if err := tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM rooms WHERE name = ?", newName).Scan(&newExists); err != nil {
		return err
	}
	if newExists > 0 {
		return fmt.Errorf("room %q already exists", newName)
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE rooms SET name = ? WHERE name = ?", newName, oldName); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE messages SET room = ? WHERE room = ?", newName, oldName); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeleteRoom(ctx context.Context, name string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM rooms WHERE name = ?", name); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM messages WHERE room = ?", name); err != nil {
		return err
	}
	return tx.Commit()
}
