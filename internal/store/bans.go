package store

import (
	"context"
	"database/sql"
	"errors"
)

type Ban struct {
	ID        int64
	Nick      string
	Access    string
	Host      string
	BanLevel  int
	Reason    string
	CreatedBy string
	CreatedAt int64
	ExpiresAt int64
}

const banColumns = `id, nick, access, host, ban_level, reason, created_by,
	created_at, expires_at`

func scanBan(row interface{ Scan(...any) error }) (*Ban, error) {
	var b Ban
	err := row.Scan(&b.ID, &b.Nick, &b.Access, &b.Host, &b.BanLevel, &b.Reason,
		&b.CreatedBy, &b.CreatedAt, &b.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (s *Store) ListBans(ctx context.Context) ([]Ban, error) {
	rows, err := s.DB.QueryContext(ctx,
		"SELECT "+banColumns+" FROM bans ORDER BY created_at DESC, id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var bans []Ban
	for rows.Next() {
		b, err := scanBan(rows)
		if err != nil {
			return nil, err
		}
		bans = append(bans, *b)
	}
	return bans, rows.Err()
}

func (s *Store) ListActiveBans(ctx context.Context, now int64) ([]Ban, error) {
	rows, err := s.DB.QueryContext(ctx,
		"SELECT "+banColumns+" FROM bans WHERE expires_at = 0 OR expires_at > ?", now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var bans []Ban
	for rows.Next() {
		b, err := scanBan(rows)
		if err != nil {
			return nil, err
		}
		bans = append(bans, *b)
	}
	return bans, rows.Err()
}

func (s *Store) GetBan(ctx context.Context, id int64) (*Ban, error) {
	return scanBan(s.DB.QueryRowContext(ctx,
		"SELECT "+banColumns+" FROM bans WHERE id = ?", id))
}

func (s *Store) GetBanByMask(ctx context.Context, nick, access, host string) (*Ban, error) {
	return scanBan(s.DB.QueryRowContext(ctx,
		"SELECT "+banColumns+" FROM bans WHERE nick = ? AND access = ? AND host = ?",
		nick, access, host))
}

// UpsertBan inserts a ban or replaces the ban with the same mask. Permission
// checks (ban_level) must be done by the caller.
func (s *Store) UpsertBan(ctx context.Context, b *Ban) (int64, error) {
	if b.CreatedAt == 0 {
		b.CreatedAt = nowUnix()
	}
	if b.Nick == "" {
		b.Nick = "*"
	}
	if b.Access == "" {
		b.Access = "*"
	}
	if b.Host == "" {
		b.Host = "*"
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO bans
		(nick, access, host, ban_level, reason, created_by, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(nick, access, host) DO UPDATE SET
			ban_level = excluded.ban_level,
			reason = excluded.reason,
			created_by = excluded.created_by,
			created_at = excluded.created_at,
			expires_at = excluded.expires_at`,
		b.Nick, b.Access, b.Host, b.BanLevel, b.Reason, b.CreatedBy,
		b.CreatedAt, b.ExpiresAt)
	if err != nil {
		return 0, err
	}
	var id int64
	err = s.DB.QueryRowContext(ctx,
		"SELECT id FROM bans WHERE nick = ? AND access = ? AND host = ?",
		b.Nick, b.Access, b.Host).Scan(&id)
	return id, err
}

func (s *Store) DeleteBan(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, "DELETE FROM bans WHERE id = ?", id)
	return err
}

func (s *Store) DeleteExpiredBans(ctx context.Context, now int64) (int64, error) {
	res, err := s.DB.ExecContext(ctx,
		"DELETE FROM bans WHERE expires_at != 0 AND expires_at <= ?", now)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
