package store

import (
	"context"
	"database/sql"
	"errors"
)

type Session struct {
	ID         string
	UserID     *int64
	Nick       string
	Auth       bool
	CreatedAt  int64
	LastSeenAt int64
	ExpiresAt  int64
	IP         string
	UserAgent  string
	DataJSON   string
	CSRF       string
	Remember   bool
}

const sessionColumns = `id, user_id, nick, auth, created_at, last_seen_at,
	expires_at, ip, user_agent, data_json, csrf, remember`

func scanSession(row interface{ Scan(...any) error }) (*Session, error) {
	var s Session
	var uid sql.NullInt64
	var authFlag int
	var remember int
	err := row.Scan(&s.ID, &uid, &s.Nick, &authFlag, &s.CreatedAt,
		&s.LastSeenAt, &s.ExpiresAt, &s.IP, &s.UserAgent, &s.DataJSON, &s.CSRF, &remember)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if uid.Valid {
		id := uid.Int64
		s.UserID = &id
	}
	s.Auth = authFlag != 0
	s.Remember = remember != 0
	return &s, nil
}

func (s *Store) CreateSession(ctx context.Context, sess *Session) error {
	if sess.DataJSON == "" {
		sess.DataJSON = "{}"
	}
	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO sessions (id, user_id, nick, auth, created_at, last_seen_at,
			expires_at, ip, user_agent, data_json, csrf, remember)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sess.ID, sess.UserID, sess.Nick, boolInt(sess.Auth), sess.CreatedAt,
		sess.LastSeenAt, sess.ExpiresAt, sess.IP, sess.UserAgent, sess.DataJSON, sess.CSRF,
		boolInt(sess.Remember))
	return err
}

func (s *Store) GetSession(ctx context.Context, id string) (*Session, error) {
	return scanSession(s.DB.QueryRowContext(ctx,
		"SELECT "+sessionColumns+" FROM sessions WHERE id = ?", id))
}

func (s *Store) UpdateSession(ctx context.Context, sess *Session) error {
	_, err := s.DB.ExecContext(ctx,
		`UPDATE sessions SET user_id = ?, nick = ?, auth = ?, last_seen_at = ?,
			expires_at = ?, data_json = ?, csrf = ?, remember = ? WHERE id = ?`,
		sess.UserID, sess.Nick, boolInt(sess.Auth), sess.LastSeenAt,
		sess.ExpiresAt, sess.DataJSON, sess.CSRF, boolInt(sess.Remember), sess.ID)
	return err
}

func (s *Store) UpdateSessionActivity(ctx context.Context, id string, lastSeen, expires int64) error {
	_, err := s.DB.ExecContext(ctx,
		"UPDATE sessions SET last_seen_at = ?, expires_at = ? WHERE id = ?",
		lastSeen, expires, id)
	return err
}

func (s *Store) DeleteSession(ctx context.Context, id string) error {
	_, err := s.DB.ExecContext(ctx, "DELETE FROM sessions WHERE id = ?", id)
	return err
}

func (s *Store) CleanupSessions(ctx context.Context, now int64) (int64, error) {
	res, err := s.DB.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at < ?", now)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) UpdateSessionData(ctx context.Context, id, dataJSON string) error {
	_, err := s.DB.ExecContext(ctx, "UPDATE sessions SET data_json = ? WHERE id = ?", dataJSON, id)
	return err
}

// ClearGuestSessionNick removes the guest nickname after the user leaves the
// chat, while keeping the rest of the anonymous session.
func (s *Store) ClearGuestSessionNick(ctx context.Context, id string) error {
	_, err := s.DB.ExecContext(ctx,
		"UPDATE sessions SET nick = '', auth = 0, user_id = NULL WHERE id = ?", id)
	return err
}

// DeleteOtherSessions revokes all sessions of a user except the current one.
func (s *Store) DeleteOtherSessions(ctx context.Context, userID int64, keepID string) (int64, error) {
	res, err := s.DB.ExecContext(ctx,
		"DELETE FROM sessions WHERE user_id = ? AND id != ?", userID, keepID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
