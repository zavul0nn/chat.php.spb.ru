package store

import (
	"context"
	"database/sql"
	"errors"
)

type GraphicNick struct {
	UserID       int64
	Nick         string
	Filename     string
	OriginalName string
	MIME         string
	Size         int64
	Width        int
	Height       int
	UpdatedAt    int64
}

func (s *Store) GetGraphicNick(ctx context.Context, userID int64) (*GraphicNick, error) {
	var nick GraphicNick
	err := s.DB.QueryRowContext(ctx,
		`SELECT g.user_id, COALESCE(u.nick, ''), g.filename, g.original_name,
			g.mime, g.size, g.width, g.height, g.updated_at
		 FROM graphic_nicks g
		 LEFT JOIN users u ON u.id = g.user_id
		 WHERE g.user_id = ?`, userID).
		Scan(&nick.UserID, &nick.Nick, &nick.Filename, &nick.OriginalName,
			&nick.MIME, &nick.Size, &nick.Width, &nick.Height, &nick.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &nick, nil
}

func (s *Store) SetGraphicNick(ctx context.Context, nick *GraphicNick) error {
	if nick.UpdatedAt == 0 {
		nick.UpdatedAt = nowUnix()
	}
	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO graphic_nicks
		 (user_id, filename, original_name, mime, size, width, height, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(user_id) DO UPDATE SET
			filename = excluded.filename,
			original_name = excluded.original_name,
			mime = excluded.mime,
			size = excluded.size,
			width = excluded.width,
			height = excluded.height,
			updated_at = excluded.updated_at`,
		nick.UserID, nick.Filename, nick.OriginalName, nick.MIME, nick.Size,
		nick.Width, nick.Height, nick.UpdatedAt)
	return err
}

func (s *Store) DeleteGraphicNick(ctx context.Context, userID int64) (*GraphicNick, error) {
	current, err := s.GetGraphicNick(ctx, userID)
	if err != nil {
		return nil, err
	}
	res, err := s.DB.ExecContext(ctx,
		"DELETE FROM graphic_nicks WHERE user_id = ?", userID)
	if err != nil {
		return nil, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, ErrNotFound
	}
	return current, nil
}

func (s *Store) ListGraphicNicks(ctx context.Context) ([]GraphicNick, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT g.user_id, COALESCE(u.nick, ''), g.filename, g.original_name,
			g.mime, g.size, g.width, g.height, g.updated_at
		 FROM graphic_nicks g
		 LEFT JOIN users u ON u.id = g.user_id
		 ORDER BY lower(COALESCE(u.nick, ''))`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var nicks []GraphicNick
	for rows.Next() {
		var nick GraphicNick
		if err := rows.Scan(&nick.UserID, &nick.Nick, &nick.Filename,
			&nick.OriginalName, &nick.MIME, &nick.Size, &nick.Width,
			&nick.Height, &nick.UpdatedAt); err != nil {
			return nil, err
		}
		nicks = append(nicks, nick)
	}
	return nicks, rows.Err()
}
