package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// PasswordReset is one row of the password_resets table. Only the SHA-256 hash
// of the token is stored.
type PasswordReset struct {
	TokenHash string
	UserID    int64
	CreatedAt int64
	ExpiresAt int64
	UsedAt    int64
	IP        string
}

// FindUserByEmail finds a user by e-mail address, case-insensitively.
func (s *Store) FindUserByEmail(ctx context.Context, email string) (*User, error) {
	email = strings.TrimSpace(email)
	if email == "" {
		return nil, ErrNotFound
	}
	row := s.DB.QueryRowContext(ctx,
		"SELECT "+userColumns+" FROM users WHERE lower(email) = lower(?) ORDER BY id LIMIT 1",
		email)
	return scanUser(row)
}

func (s *Store) CreatePasswordReset(ctx context.Context, r *PasswordReset) error {
	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO password_resets (token_hash, user_id, created_at, expires_at, ip)
		 VALUES (?, ?, ?, ?, ?)`,
		r.TokenHash, r.UserID, r.CreatedAt, r.ExpiresAt, r.IP)
	return err
}

func (s *Store) GetPasswordReset(ctx context.Context, tokenHash string) (*PasswordReset, error) {
	r := &PasswordReset{TokenHash: tokenHash}
	err := s.DB.QueryRowContext(ctx,
		`SELECT user_id, created_at, expires_at, used_at, ip
		 FROM password_resets WHERE token_hash = ?`, tokenHash).
		Scan(&r.UserID, &r.CreatedAt, &r.ExpiresAt, &r.UsedAt, &r.IP)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return r, nil
}

// ConsumePasswordReset atomically marks a valid token as used. It returns the
// user ID and true only for an unused, non-expired token.
func (s *Store) ConsumePasswordReset(ctx context.Context, tokenHash string, now int64) (int64, bool, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()

	var userID, expiresAt, usedAt int64
	err = tx.QueryRowContext(ctx,
		`SELECT user_id, expires_at, used_at FROM password_resets WHERE token_hash = ?`,
		tokenHash).Scan(&userID, &expiresAt, &usedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if usedAt != 0 || expiresAt <= now {
		return 0, false, nil
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE password_resets SET used_at = ? WHERE token_hash = ? AND used_at = 0`,
		now, tokenHash); err != nil {
		return 0, false, err
	}
	if err := tx.Commit(); err != nil {
		return 0, false, err
	}
	return userID, true, nil
}

func (s *Store) DeletePasswordResetsForUser(ctx context.Context, userID int64) error {
	_, err := s.DB.ExecContext(ctx, "DELETE FROM password_resets WHERE user_id = ?", userID)
	return err
}

// DeleteExpiredPasswordResets removes expired or already used tokens.
func (s *Store) DeleteExpiredPasswordResets(ctx context.Context, now int64) (int64, error) {
	res, err := s.DB.ExecContext(ctx,
		"DELETE FROM password_resets WHERE expires_at <= ? OR used_at > 0", now)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
