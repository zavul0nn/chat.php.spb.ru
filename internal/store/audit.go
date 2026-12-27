package store

import "context"

type AdminLogEntry struct {
	ID        int64
	CreatedAt int64
	AdminID   *int64
	AdminNick string
	Action    string
	Target    string
	Details   string
	IP        string
}

func (s *Store) InsertAdminLog(ctx context.Context, e *AdminLogEntry) error {
	if e.CreatedAt == 0 {
		e.CreatedAt = nowUnix()
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO admin_log
		(created_at, admin_id, admin_nick, action, target, details, ip)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		e.CreatedAt, e.AdminID, e.AdminNick, e.Action, e.Target, e.Details, e.IP)
	if err != nil {
		return err
	}
	e.ID, err = res.LastInsertId()
	return err
}

func (s *Store) ListAdminLog(ctx context.Context, search string, offset, limit int) ([]AdminLogEntry, int, error) {
	where := ""
	args := []any{}
	if search != "" {
		where = " WHERE admin_nick LIKE ? OR action LIKE ? OR target LIKE ? OR details LIKE ?"
		pat := "%" + search + "%"
		args = append(args, pat, pat, pat, pat)
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM admin_log"+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if limit <= 0 {
		limit = 50
	}
	args = append(args, limit, offset)
	rows, err := s.DB.QueryContext(ctx, `SELECT id, created_at, admin_id, admin_nick,
		action, target, details, ip FROM admin_log`+where+` ORDER BY id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []AdminLogEntry
	for rows.Next() {
		var e AdminLogEntry
		var aid *int64
		var id int64
		if err := rows.Scan(&e.ID, &e.CreatedAt, &aid, &e.AdminNick, &e.Action,
			&e.Target, &e.Details, &e.IP); err != nil {
			return nil, 0, err
		}
		if aid != nil {
			v := *aid
			e.AdminID = &v
		} else if id != 0 {
			e.AdminID = &id
		}
		out = append(out, e)
	}
	return out, total, rows.Err()
}
