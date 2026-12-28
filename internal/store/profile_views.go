package store

import (
	"context"
	"database/sql"
	"errors"
)

type ProfileView struct {
	ViewerKey    string
	ViewerUserID *int64
	ViewerNick   string
	Views        int
	LastViewedAt int64
}

// RecordProfileView stores one visit by a distinct viewer. The caller is
// responsible for not recording a profile owner's view of their own page.
func (s *Store) RecordProfileView(ctx context.Context, targetID int64, viewerKey string, viewerUserID *int64, viewerNick string, now int64) error {
	if now == 0 {
		now = nowUnix()
	}
	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO profile_views
		 (target_user_id, viewer_key, viewer_user_id, viewer_nick,
		  views, first_viewed_at, last_viewed_at)
		 VALUES (?, ?, ?, ?, 1, ?, ?)
		 ON CONFLICT(target_user_id, viewer_key) DO UPDATE SET
			viewer_user_id = excluded.viewer_user_id,
			viewer_nick = excluded.viewer_nick,
			views = profile_views.views + 1,
			last_viewed_at = excluded.last_viewed_at`,
		targetID, viewerKey, viewerUserID, viewerNick, now, now)
	return err
}

func (s *Store) ListProfileViewers(ctx context.Context, targetID int64, since int64, limit int) ([]ProfileView, error) {
	if limit <= 0 {
		limit = 25
	}
	rows, err := s.DB.QueryContext(ctx,
		`SELECT viewer_key, viewer_user_id, viewer_nick, views, last_viewed_at
		 FROM profile_views
		 WHERE target_user_id = ? AND last_viewed_at >= ?
		 ORDER BY last_viewed_at DESC, viewer_key
		 LIMIT ?`, targetID, since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var views []ProfileView
	for rows.Next() {
		var view ProfileView
		var userID sql.NullInt64
		if err := rows.Scan(&view.ViewerKey, &userID, &view.ViewerNick,
			&view.Views, &view.LastViewedAt); err != nil {
			return nil, err
		}
		if userID.Valid {
			id := userID.Int64
			view.ViewerUserID = &id
		}
		views = append(views, view)
	}
	return views, rows.Err()
}

func (s *Store) ProfileViewStats(ctx context.Context, targetID int64) (int64, int, error) {
	var totalViews int64
	var uniqueViewers int
	err := s.DB.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(views), 0), COUNT(*)
		 FROM profile_views WHERE target_user_id = ?`, targetID).
		Scan(&totalViews, &uniqueViewers)
	return totalViews, uniqueViewers, err
}

// GetProfileView is used by tests and potential cleanup jobs.
func (s *Store) GetProfileView(ctx context.Context, targetID int64, viewerKey string) (*ProfileView, error) {
	var view ProfileView
	var userID sql.NullInt64
	err := s.DB.QueryRowContext(ctx,
		`SELECT viewer_key, viewer_user_id, viewer_nick, views, last_viewed_at
		 FROM profile_views WHERE target_user_id = ? AND viewer_key = ?`,
		targetID, viewerKey).
		Scan(&view.ViewerKey, &userID, &view.ViewerNick, &view.Views, &view.LastViewedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if userID.Valid {
		id := userID.Int64
		view.ViewerUserID = &id
	}
	return &view, nil
}
