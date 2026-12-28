package store

import (
	"context"
	"database/sql"
	"errors"
)

type ProfilePhoto struct {
	ID           int64
	UserID       int64
	Nick         string
	Sex          int
	Filename     string
	OriginalName string
	MIME         string
	Size         int64
	Width        int
	Height       int
	Views        int64
	VoteUsers    int
	VoteScore    int
	Comments     int
	CreatedAt    int64
}

type ProfilePhotoComment struct {
	ID        int64
	PhotoID   int64
	UserID    *int64
	Nick      string
	Body      string
	CreatedAt int64
}

type PhotoGalleryUser struct {
	UserID int64
	Nick   string
	Count  int
}

type PhotoGalleryStats struct {
	All    int
	Male   int
	Female int
}

const profilePhotoColumns = `p.id, p.user_id, COALESCE(u.nick, ''), p.sex,
	p.filename, p.original_name, p.mime, p.size, p.width, p.height,
	p.views, p.vote_users, p.vote_score, p.created_at,
	(SELECT COUNT(*) FROM profile_photo_comments c WHERE c.photo_id = p.id)`

func scanProfilePhoto(row interface{ Scan(...any) error }) (*ProfilePhoto, error) {
	var photo ProfilePhoto
	err := row.Scan(
		&photo.ID, &photo.UserID, &photo.Nick, &photo.Sex, &photo.Filename,
		&photo.OriginalName, &photo.MIME, &photo.Size, &photo.Width, &photo.Height,
		&photo.Views, &photo.VoteUsers, &photo.VoteScore, &photo.CreatedAt, &photo.Comments,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &photo, nil
}

func (s *Store) GetProfilePhoto(ctx context.Context, id int64) (*ProfilePhoto, error) {
	return scanProfilePhoto(s.DB.QueryRowContext(ctx,
		`SELECT `+profilePhotoColumns+`
		 FROM profile_photos p
		 LEFT JOIN users u ON u.id = p.user_id
		 WHERE p.id = ?`, id))
}

func (s *Store) ListProfilePhotosByUser(ctx context.Context, userID int64) ([]ProfilePhoto, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT `+profilePhotoColumns+`
		 FROM profile_photos p
		 LEFT JOIN users u ON u.id = p.user_id
		 WHERE p.user_id = ?
		 ORDER BY p.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var photos []ProfilePhoto
	for rows.Next() {
		photo, err := scanProfilePhoto(rows)
		if err != nil {
			return nil, err
		}
		photos = append(photos, *photo)
	}
	return photos, rows.Err()
}

func photoGalleryWhere(filter string) (string, []any) {
	switch filter {
	case "m":
		return " WHERE p.sex = 1", nil
	case "f":
		return " WHERE p.sex = 2", nil
	default:
		return "", nil
	}
}

func (s *Store) ListProfilePhotosGallery(ctx context.Context, filter string, offset, limit int) ([]ProfilePhoto, int, error) {
	where, args := photoGalleryWhere(filter)
	var total int
	if err := s.DB.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM profile_photos p"+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if limit <= 0 {
		limit = 30
	}
	if offset < 0 {
		offset = 0
	}
	order := " ORDER BY p.id DESC"
	if filter == "top" {
		order = ` ORDER BY
			CASE WHEN p.vote_users > 0 THEN CAST(p.vote_score AS REAL) / p.vote_users ELSE 0 END DESC,
			p.vote_users DESC, p.id DESC`
	}
	args = append(args, limit, offset)
	rows, err := s.DB.QueryContext(ctx,
		`SELECT `+profilePhotoColumns+`
		 FROM profile_photos p
		 LEFT JOIN users u ON u.id = p.user_id`+where+order+` LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var photos []ProfilePhoto
	for rows.Next() {
		photo, err := scanProfilePhoto(rows)
		if err != nil {
			return nil, 0, err
		}
		photos = append(photos, *photo)
	}
	return photos, total, rows.Err()
}

func (s *Store) ListPhotoGalleryUsers(ctx context.Context) ([]PhotoGalleryUser, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT p.user_id, COALESCE(u.nick, ''), COUNT(*)
		 FROM profile_photos p
		 LEFT JOIN users u ON u.id = p.user_id
		 GROUP BY p.user_id, u.nick
		 ORDER BY lower(COALESCE(u.nick, ''))`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []PhotoGalleryUser
	for rows.Next() {
		var user PhotoGalleryUser
		if err := rows.Scan(&user.UserID, &user.Nick, &user.Count); err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, rows.Err()
}

func (s *Store) PhotoGalleryStats(ctx context.Context) (PhotoGalleryStats, error) {
	var stats PhotoGalleryStats
	err := s.DB.QueryRowContext(ctx,
		`SELECT COUNT(*),
			COALESCE(SUM(CASE WHEN sex = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN sex = 2 THEN 1 ELSE 0 END), 0)
		 FROM profile_photos`).Scan(&stats.All, &stats.Male, &stats.Female)
	return stats, err
}

func (s *Store) CreateProfilePhoto(ctx context.Context, photo *ProfilePhoto) error {
	if photo.CreatedAt == 0 {
		photo.CreatedAt = nowUnix()
	}
	res, err := s.DB.ExecContext(ctx,
		`INSERT INTO profile_photos
		 (user_id, sex, filename, original_name, mime, size, width, height,
		  views, vote_users, vote_score, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		photo.UserID, photo.Sex, photo.Filename, photo.OriginalName, photo.MIME,
		photo.Size, photo.Width, photo.Height, photo.Views, photo.VoteUsers,
		photo.VoteScore, photo.CreatedAt)
	if err != nil {
		return err
	}
	photo.ID, err = res.LastInsertId()
	return err
}

func (s *Store) DeleteProfilePhoto(ctx context.Context, id int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "DELETE FROM profile_photos WHERE id = ?", id)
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
	if _, err := tx.ExecContext(ctx,
		"DELETE FROM profile_photo_comments WHERE photo_id = ?", id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		"DELETE FROM profile_photo_votes WHERE photo_id = ?", id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) IncrementProfilePhotoViews(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx,
		"UPDATE profile_photos SET views = views + 1 WHERE id = ?", id)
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

func (s *Store) CountProfilePhotoBytes(ctx context.Context, userID int64) (int64, error) {
	var total int64
	err := s.DB.QueryRowContext(ctx,
		"SELECT COALESCE(SUM(size), 0) FROM profile_photos WHERE user_id = ?", userID).Scan(&total)
	return total, err
}

func (s *Store) UpdateProfilePhotoSex(ctx context.Context, userID int64, sex int) error {
	_, err := s.DB.ExecContext(ctx,
		"UPDATE profile_photos SET sex = ? WHERE user_id = ?", sex, userID)
	return err
}

func (s *Store) ListProfilePhotoComments(ctx context.Context, photoID int64) ([]ProfilePhotoComment, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT id, photo_id, user_id, nick, body, created_at
		 FROM profile_photo_comments WHERE photo_id = ? ORDER BY id`, photoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var comments []ProfilePhotoComment
	for rows.Next() {
		var comment ProfilePhotoComment
		var userID sql.NullInt64
		if err := rows.Scan(&comment.ID, &comment.PhotoID, &userID, &comment.Nick,
			&comment.Body, &comment.CreatedAt); err != nil {
			return nil, err
		}
		if userID.Valid {
			id := userID.Int64
			comment.UserID = &id
		}
		comments = append(comments, comment)
	}
	return comments, rows.Err()
}

func (s *Store) AddProfilePhotoComment(ctx context.Context, comment *ProfilePhotoComment) error {
	if comment.CreatedAt == 0 {
		comment.CreatedAt = nowUnix()
	}
	res, err := s.DB.ExecContext(ctx,
		`INSERT INTO profile_photo_comments (photo_id, user_id, nick, body, created_at)
		 VALUES (?, ?, ?, ?, ?)`,
		comment.PhotoID, comment.UserID, comment.Nick, comment.Body, comment.CreatedAt)
	if err != nil {
		return err
	}
	comment.ID, err = res.LastInsertId()
	return err
}

func (s *Store) GetProfilePhotoComment(ctx context.Context, id int64) (*ProfilePhotoComment, error) {
	var comment ProfilePhotoComment
	var userID sql.NullInt64
	err := s.DB.QueryRowContext(ctx,
		`SELECT id, photo_id, user_id, nick, body, created_at
		 FROM profile_photo_comments WHERE id = ?`, id).
		Scan(&comment.ID, &comment.PhotoID, &userID, &comment.Nick,
			&comment.Body, &comment.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if userID.Valid {
		id := userID.Int64
		comment.UserID = &id
	}
	return &comment, nil
}

func (s *Store) DeleteProfilePhotoComment(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx,
		"DELETE FROM profile_photo_comments WHERE id = ?", id)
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

func (s *Store) VoteProfilePhoto(ctx context.Context, photoID, voterID int64, mark int) (bool, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRowContext(ctx,
		"SELECT 1 FROM profile_photos WHERE id = ?", photoID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, ErrNotFound
		}
		return false, err
	}
	res, err := tx.ExecContext(ctx,
		`INSERT OR IGNORE INTO profile_photo_votes
		 (photo_id, voter_user_id, mark, created_at) VALUES (?, ?, ?, ?)`,
		photoID, voterID, mark, nowUnix())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if n == 0 {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE profile_photos SET vote_users = vote_users + 1, vote_score = vote_score + ? WHERE id = ?",
		mark, photoID); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) GetProfilePhotoVote(ctx context.Context, photoID, voterID int64) (int, error) {
	var mark int
	err := s.DB.QueryRowContext(ctx,
		"SELECT mark FROM profile_photo_votes WHERE photo_id = ? AND voter_user_id = ?",
		photoID, voterID).Scan(&mark)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return mark, err
}
