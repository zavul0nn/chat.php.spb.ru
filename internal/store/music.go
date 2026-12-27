package store

import (
	"context"
	"database/sql"
	"errors"
)

type MusicSection struct {
	ID        int64
	Name      string
	CreatedAt int64
}

type MusicTrack struct {
	ID           int64
	SectionID    *int64
	SectionName  string
	Title        string
	Artist       string
	Filename     string
	OriginalName string
	MIME         string
	Size         int64
	UploadedBy   *int64
	UploadedNick string
	CreatedAt    int64
	Active       bool
}

type MusicRequest struct {
	ID           int64
	Kind         string
	TrackID      *int64
	TrackTitle   string
	TrackArtist  string
	TrackSection string
	UserID       *int64
	SessionID    string
	Nick         string
	Title        string
	Artist       string
	URL          string
	Status       string
	HandledBy    string
	HandledAt    int64
	CreatedAt    int64
}

const musicTrackColumns = `t.id, t.section_id, COALESCE(s.name, ''),
	t.title, t.artist, t.filename, t.original_name, t.mime, t.size,
	t.uploaded_by, t.uploaded_nick, t.created_at, t.active`

const musicRequestColumns = `r.id, r.kind, r.track_id,
	COALESCE(t.title, ''), COALESCE(t.artist, ''), COALESCE(s.name, ''),
	r.user_id, r.session_id, r.nick, r.title, r.artist, r.url, r.status,
	r.handled_by, r.handled_at, r.created_at`

func (s *Store) ListMusicSections(ctx context.Context) ([]MusicSection, error) {
	rows, err := s.DB.QueryContext(ctx,
		"SELECT id, name, created_at FROM music_sections ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var sections []MusicSection
	for rows.Next() {
		var section MusicSection
		if err := rows.Scan(&section.ID, &section.Name, &section.CreatedAt); err != nil {
			return nil, err
		}
		sections = append(sections, section)
	}
	return sections, rows.Err()
}

func (s *Store) GetMusicSection(ctx context.Context, id int64) (*MusicSection, error) {
	var section MusicSection
	err := s.DB.QueryRowContext(ctx,
		"SELECT id, name, created_at FROM music_sections WHERE id = ?", id).
		Scan(&section.ID, &section.Name, &section.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &section, nil
}

func (s *Store) CreateMusicSection(ctx context.Context, name string) (*MusicSection, error) {
	section := &MusicSection{Name: name, CreatedAt: nowUnix()}
	res, err := s.DB.ExecContext(ctx,
		"INSERT INTO music_sections (name, created_at) VALUES (?, ?)",
		section.Name, section.CreatedAt)
	if err != nil {
		return nil, err
	}
	section.ID, err = res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return section, nil
}

func (s *Store) RenameMusicSection(ctx context.Context, id int64, name string) error {
	res, err := s.DB.ExecContext(ctx,
		"UPDATE music_sections SET name = ? WHERE id = ?", name, id)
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

func (s *Store) DeleteMusicSection(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, "DELETE FROM music_sections WHERE id = ?", id)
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

func scanMusicTrack(row interface{ Scan(...any) error }) (*MusicTrack, error) {
	var track MusicTrack
	var sectionID, uploadedBy sql.NullInt64
	var active int
	err := row.Scan(&track.ID, &sectionID, &track.SectionName,
		&track.Title, &track.Artist, &track.Filename, &track.OriginalName,
		&track.MIME, &track.Size, &uploadedBy, &track.UploadedNick,
		&track.CreatedAt, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if sectionID.Valid {
		id := sectionID.Int64
		track.SectionID = &id
	}
	if uploadedBy.Valid {
		id := uploadedBy.Int64
		track.UploadedBy = &id
	}
	track.Active = active != 0
	return &track, nil
}

func (s *Store) ListMusicTracks(ctx context.Context, includeInactive bool) ([]MusicTrack, error) {
	query := `SELECT ` + musicTrackColumns + `
		FROM music_tracks t
		LEFT JOIN music_sections s ON s.id = t.section_id`
	if !includeInactive {
		query += " WHERE t.active = 1"
	}
	query += " ORDER BY CASE WHEN t.section_id IS NULL THEN 1 ELSE 0 END, t.section_id, t.title COLLATE NOCASE, t.id"
	rows, err := s.DB.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tracks []MusicTrack
	for rows.Next() {
		track, err := scanMusicTrack(rows)
		if err != nil {
			return nil, err
		}
		tracks = append(tracks, *track)
	}
	return tracks, rows.Err()
}

func (s *Store) GetMusicTrack(ctx context.Context, id int64) (*MusicTrack, error) {
	return scanMusicTrack(s.DB.QueryRowContext(ctx,
		`SELECT `+musicTrackColumns+`
		 FROM music_tracks t
		 LEFT JOIN music_sections s ON s.id = t.section_id
		 WHERE t.id = ?`, id))
}

func (s *Store) CreateMusicTrack(ctx context.Context, track *MusicTrack) error {
	if track.CreatedAt == 0 {
		track.CreatedAt = nowUnix()
	}
	if !track.Active {
		track.Active = true
	}
	res, err := s.DB.ExecContext(ctx,
		`INSERT INTO music_tracks
		 (section_id, title, artist, filename, original_name, mime, size,
		  uploaded_by, uploaded_nick, created_at, active)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		track.SectionID, track.Title, track.Artist, track.Filename,
		track.OriginalName, track.MIME, track.Size, track.UploadedBy,
		track.UploadedNick, track.CreatedAt, boolInt(track.Active))
	if err != nil {
		return err
	}
	track.ID, err = res.LastInsertId()
	return err
}

func (s *Store) UpdateMusicTrack(ctx context.Context, track *MusicTrack) error {
	res, err := s.DB.ExecContext(ctx,
		`UPDATE music_tracks SET
		 section_id = ?, title = ?, artist = ?
		 WHERE id = ? AND active = 1`,
		track.SectionID, track.Title, track.Artist, track.ID)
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

// DeactivateMusicTrack removes a track from the library while keeping its
// file so already-posted music messages can continue to play. Pending playback
// requests for that track are rejected.
func (s *Store) DeactivateMusicTrack(ctx context.Context, id int64, handledBy string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		"UPDATE music_tracks SET active = 0 WHERE id = ? AND active = 1", id)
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
		`UPDATE music_requests SET status = 'rejected',
		 handled_by = ?, handled_at = ?
		 WHERE kind = 'play' AND status = 'pending' AND track_id = ?`,
		handledBy, nowUnix(), id); err != nil {
		return err
	}
	return tx.Commit()
}

func scanMusicRequest(row interface{ Scan(...any) error }) (*MusicRequest, error) {
	var request MusicRequest
	var trackID, userID sql.NullInt64
	err := row.Scan(&request.ID, &request.Kind, &trackID,
		&request.TrackTitle, &request.TrackArtist, &request.TrackSection,
		&userID, &request.SessionID, &request.Nick, &request.Title,
		&request.Artist, &request.URL, &request.Status, &request.HandledBy,
		&request.HandledAt, &request.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if trackID.Valid {
		id := trackID.Int64
		request.TrackID = &id
	}
	if userID.Valid {
		id := userID.Int64
		request.UserID = &id
	}
	return &request, nil
}

func musicRequestOwner(userID *int64, sessionID string) (string, []any) {
	if userID != nil {
		return "user_id = ?", []any{*userID}
	}
	return "user_id IS NULL AND session_id = ?", []any{sessionID}
}

func (s *Store) CountPendingMusicRequests(ctx context.Context, kind string, userID *int64, sessionID string) (int, error) {
	owner, ownerArgs := musicRequestOwner(userID, sessionID)
	args := append([]any{kind}, ownerArgs...)
	var count int
	err := s.DB.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM music_requests WHERE kind = ? AND status = 'pending' AND "+owner,
		args...).Scan(&count)
	return count, err
}

func (s *Store) PendingMusicPlayTrackIDs(ctx context.Context, userID *int64, sessionID string) ([]int64, error) {
	owner, ownerArgs := musicRequestOwner(userID, sessionID)
	rows, err := s.DB.QueryContext(ctx,
		`SELECT DISTINCT track_id FROM music_requests
		 WHERE kind = 'play' AND status = 'pending' AND track_id IS NOT NULL AND `+owner,
		ownerArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) CreateMusicRequest(ctx context.Context, request *MusicRequest) error {
	if request.CreatedAt == 0 {
		request.CreatedAt = nowUnix()
	}
	if request.Status == "" {
		request.Status = "pending"
	}
	res, err := s.DB.ExecContext(ctx,
		`INSERT INTO music_requests
		 (kind, track_id, user_id, session_id, nick, title, artist, url,
		  status, handled_by, handled_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		request.Kind, request.TrackID, request.UserID, request.SessionID,
		request.Nick, request.Title, request.Artist, request.URL,
		request.Status, request.HandledBy, request.HandledAt, request.CreatedAt)
	if err != nil {
		return err
	}
	request.ID, err = res.LastInsertId()
	return err
}

func (s *Store) GetMusicRequest(ctx context.Context, id int64) (*MusicRequest, error) {
	return scanMusicRequest(s.DB.QueryRowContext(ctx,
		`SELECT `+musicRequestColumns+`
		 FROM music_requests r
		 LEFT JOIN music_tracks t ON t.id = r.track_id
		 LEFT JOIN music_sections s ON s.id = t.section_id
		 WHERE r.id = ?`, id))
}

func (s *Store) ListPendingMusicRequests(ctx context.Context, kind string, limit int) ([]MusicRequest, error) {
	query := `SELECT ` + musicRequestColumns + `
		 FROM music_requests r
		 LEFT JOIN music_tracks t ON t.id = r.track_id
		 LEFT JOIN music_sections s ON s.id = t.section_id
		 WHERE r.kind = ? AND r.status = 'pending'
		 ORDER BY r.id ASC`
	args := []any{kind}
	if limit > 0 {
		query += " LIMIT ?"
		args = append(args, limit)
	}
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var requests []MusicRequest
	for rows.Next() {
		request, err := scanMusicRequest(rows)
		if err != nil {
			return nil, err
		}
		requests = append(requests, *request)
	}
	return requests, rows.Err()
}

func (s *Store) SetMusicRequestStatus(ctx context.Context, id int64, status, handledBy string) error {
	res, err := s.DB.ExecContext(ctx,
		`UPDATE music_requests SET status = ?, handled_by = ?, handled_at = ?
		 WHERE id = ? AND status = 'pending'`,
		status, handledBy, nowUnix(), id)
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

func (s *Store) MarkMusicPlayRequestsPlayed(ctx context.Context, trackID int64, handledBy string) error {
	_, err := s.DB.ExecContext(ctx,
		`UPDATE music_requests SET status = 'played',
		 handled_by = ?, handled_at = ?
		 WHERE kind = 'play' AND status = 'pending' AND track_id = ?`,
		handledBy, nowUnix(), trackID)
	return err
}
