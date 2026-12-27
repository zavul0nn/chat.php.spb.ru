package store

import (
	"context"
	"strings"
)

type Ignore struct {
	OwnerID    int64
	TargetNick string
	CreatedAt  int64
}

func (s *Store) ListIgnores(ctx context.Context, ownerID int64) ([]Ignore, error) {
	rows, err := s.DB.QueryContext(ctx,
		"SELECT owner_id, target_nick, created_at FROM user_ignores WHERE owner_id = ? ORDER BY target_nick",
		ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Ignore
	for rows.Next() {
		var it Ignore
		if err := rows.Scan(&it.OwnerID, &it.TargetNick, &it.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) AddIgnore(ctx context.Context, ownerID int64, targetNick string, now int64) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO user_ignores (owner_id, target_nick, created_at)
		VALUES (?, ?, ?)
		ON CONFLICT(owner_id, target_nick) DO UPDATE SET created_at = excluded.created_at`,
		ownerID, strings.ToLower(targetNick), now)
	return err
}

func (s *Store) RemoveIgnore(ctx context.Context, ownerID int64, targetNick string) error {
	_, err := s.DB.ExecContext(ctx,
		"DELETE FROM user_ignores WHERE owner_id = ? AND target_nick = ?",
		ownerID, strings.ToLower(targetNick))
	return err
}

func (s *Store) ClearIgnores(ctx context.Context, ownerID int64) error {
	_, err := s.DB.ExecContext(ctx, "DELETE FROM user_ignores WHERE owner_id = ?", ownerID)
	return err
}

func (s *Store) CountIgnores(ctx context.Context, ownerID int64) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM user_ignores WHERE owner_id = ?", ownerID).Scan(&n)
	return n, err
}

func (s *Store) DeleteExpiredIgnores(ctx context.Context, before int64) (int64, error) {
	res, err := s.DB.ExecContext(ctx, "DELETE FROM user_ignores WHERE created_at < ?", before)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
