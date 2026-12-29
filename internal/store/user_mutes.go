package store

import (
	"context"
	"database/sql"
	"errors"
)

type UserMute struct {
	TargetKey  string
	UserID     *int64
	Nick       string
	MutedUntil int64
	MutedBy    string
	Reason     string
	CreatedAt  int64
}

func (s *Store) SetMute(ctx context.Context, m *UserMute) error {
	if m.CreatedAt == 0 {
		m.CreatedAt = nowUnix()
	}
	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO user_mutes
		 (target_key, user_id, nick, muted_until, muted_by, reason, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(target_key) DO UPDATE SET
			user_id = excluded.user_id,
			nick = excluded.nick,
			muted_until = excluded.muted_until,
			muted_by = excluded.muted_by,
			reason = excluded.reason,
			created_at = excluded.created_at`,
		m.TargetKey, m.UserID, m.Nick, m.MutedUntil, m.MutedBy, m.Reason, m.CreatedAt)
	return err
}

func (s *Store) GetMuteUntil(ctx context.Context, key string) (int64, error) {
	var until int64
	err := s.DB.QueryRowContext(ctx,
		"SELECT muted_until FROM user_mutes WHERE target_key = ?", key).Scan(&until)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return until, err
}

func (s *Store) GetMute(ctx context.Context, key string) (*UserMute, error) {
	var m UserMute
	var userID sql.NullInt64
	err := s.DB.QueryRowContext(ctx,
		`SELECT target_key, user_id, nick, muted_until, muted_by, reason, created_at
		 FROM user_mutes WHERE target_key = ?`, key).
		Scan(&m.TargetKey, &userID, &m.Nick, &m.MutedUntil, &m.MutedBy, &m.Reason, &m.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if userID.Valid {
		id := userID.Int64
		m.UserID = &id
	}
	return &m, nil
}

func (s *Store) DeleteMute(ctx context.Context, key string) error {
	res, err := s.DB.ExecContext(ctx,
		"DELETE FROM user_mutes WHERE target_key = ?", key)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
