package store

import (
	"context"
	"database/sql"
)

type JoinRecord struct {
	ID         int64
	CreatedAt  int64
	Nick       string
	UserID     *int64
	Registered bool
	Access     int
	IP         string
	Host       string
	Room       string
	Result     string
	Reason     string
	UserAgent  string
}

func (s *Store) InsertJoinRecord(ctx context.Context, j *JoinRecord) error {
	if j.CreatedAt == 0 {
		j.CreatedAt = nowUnix()
	}
	if j.Room == "" {
		j.Room = "main"
	}
	if j.Result == "" {
		j.Result = "ok"
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO join_log
		(created_at, nick, user_id, registered, access, ip, host, room, result, reason, user_agent)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		j.CreatedAt, j.Nick, j.UserID, boolInt(j.Registered), j.Access, j.IP,
		j.Host, j.Room, j.Result, j.Reason, j.UserAgent)
	if err != nil {
		return err
	}
	j.ID, err = res.LastInsertId()
	return err
}

func (s *Store) ListJoinLog(ctx context.Context, onlyResult string, offset, limit int) ([]JoinRecord, int, error) {
	where := ""
	args := []any{}
	if onlyResult != "" {
		if onlyResult == "failed" {
			where = " WHERE result != 'ok'"
		} else {
			where = " WHERE result = ?"
			args = append(args, onlyResult)
		}
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM join_log"+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if limit <= 0 {
		limit = 50
	}
	args = append(args, limit, offset)
	rows, err := s.DB.QueryContext(ctx, `SELECT id, created_at, nick, user_id,
		registered, access, ip, host, room, result, reason, user_agent
		FROM join_log`+where+` ORDER BY id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []JoinRecord
	for rows.Next() {
		var j JoinRecord
		var uid sql.NullInt64
		var registered int
		if err := rows.Scan(&j.ID, &j.CreatedAt, &j.Nick, &uid, &registered,
			&j.Access, &j.IP, &j.Host, &j.Room, &j.Result, &j.Reason,
			&j.UserAgent); err != nil {
			return nil, 0, err
		}
		if uid.Valid {
			id := uid.Int64
			j.UserID = &id
		}
		j.Registered = registered != 0
		out = append(out, j)
	}
	return out, total, rows.Err()
}

func (s *Store) PruneJoinLog(ctx context.Context, okKeep, failedKeep int) error {
	if okKeep >= 0 {
		if _, err := s.DB.ExecContext(ctx, `DELETE FROM join_log
			WHERE result = 'ok' AND id NOT IN (
				SELECT id FROM join_log WHERE result = 'ok' ORDER BY id DESC LIMIT ?)`, okKeep); err != nil {
			return err
		}
	}
	if failedKeep >= 0 {
		if _, err := s.DB.ExecContext(ctx, `DELETE FROM join_log
			WHERE result != 'ok' AND id NOT IN (
				SELECT id FROM join_log WHERE result != 'ok' ORDER BY id DESC LIMIT ?)`, failedKeep); err != nil {
			return err
		}
	}
	return nil
}
