package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

var ErrNotFound = errors.New("not found")

type User struct {
	ID             int64
	Nick           string
	NickLower      string
	NickConfusable string
	Email          string
	PasswordHash   string
	Access         int
	EditLevel      int
	SuspendLevel   int
	AdminBlocked   bool
	AdminBlockedBy string
	AdminBlockedAt int64
	AdminNote      string
	AdminSince     int64
	AdminBy        string
	Good           int
	CreatedAt      int64
	LastLoginAt    int64
	LastSeenAt     int64
	LastIP         string
	LastHost       string
	IsBanned       bool
	BanReason      string
	ProfileJSON    string
	SettingsJSON   string
}

const userColumns = `id, nick, nick_lower, nick_confusable, email, password_hash,
	access, edit_level, suspend_level, admin_blocked, admin_blocked_by,
	admin_blocked_at, admin_note, admin_since, admin_by, good,
	created_at, last_login_at, last_seen_at, last_ip, last_host,
	is_banned, ban_reason, profile_json, settings_json`

func scanUser(row interface{ Scan(...any) error }) (*User, error) {
	var u User
	var banned int
	var adminBlocked int
	err := row.Scan(&u.ID, &u.Nick, &u.NickLower, &u.NickConfusable, &u.Email,
		&u.PasswordHash, &u.Access, &u.EditLevel, &u.SuspendLevel,
		&adminBlocked, &u.AdminBlockedBy, &u.AdminBlockedAt, &u.AdminNote,
		&u.AdminSince, &u.AdminBy, &u.Good, &u.CreatedAt, &u.LastLoginAt,
		&u.LastSeenAt, &u.LastIP, &u.LastHost, &banned, &u.BanReason,
		&u.ProfileJSON, &u.SettingsJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u.IsBanned = banned != 0
	u.AdminBlocked = adminBlocked != 0
	return &u, nil
}

func (s *Store) CreateUser(ctx context.Context, u *User) (int64, error) {
	u.NickLower = strings.ToLower(u.Nick)
	if u.CreatedAt == 0 {
		u.CreatedAt = nowUnix()
	}
	if u.ProfileJSON == "" {
		u.ProfileJSON = "{}"
	}
	if u.SettingsJSON == "" {
		u.SettingsJSON = "{}"
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO users
		(nick, nick_lower, nick_confusable, email, password_hash, access,
		 created_at, profile_json, settings_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		u.Nick, u.NickLower, u.NickConfusable, u.Email, u.PasswordHash,
		u.Access, u.CreatedAt,
		u.ProfileJSON, u.SettingsJSON)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) GetUserByNick(ctx context.Context, nick string) (*User, error) {
	return scanUser(s.DB.QueryRowContext(ctx,
		"SELECT "+userColumns+" FROM users WHERE nick_lower = ?",
		strings.ToLower(nick)))
}

func (s *Store) GetUserByID(ctx context.Context, id int64) (*User, error) {
	return scanUser(s.DB.QueryRowContext(ctx,
		"SELECT "+userColumns+" FROM users WHERE id = ?", id))
}

// ListUsers returns users ordered by nick, optionally filtered by a
// case-insensitive substring of the nick, plus the total count.
func (s *Store) ListUsers(ctx context.Context, search string, offset, limit int) ([]User, int, error) {
	where := ""
	args := []any{}
	if search != "" {
		where = " WHERE nick_lower LIKE ?"
		args = append(args, "%"+strings.ToLower(search)+"%")
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM users"+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	args = append(args, limit, offset)
	rows, err := s.DB.QueryContext(ctx,
		"SELECT "+userColumns+" FROM users"+where+" ORDER BY nick_lower LIMIT ? OFFSET ?", args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var users []User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		users = append(users, *u)
	}
	return users, total, rows.Err()
}

func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&n)
	return n, err
}

// ListAdmins returns every user with a non-zero stored access level, ordered
// from the highest level down. Users are listed even when their admin access
// is currently blocked; the caller decides how to present the effective level.
func (s *Store) ListAdmins(ctx context.Context) ([]User, error) {
	rows, err := s.DB.QueryContext(ctx,
		"SELECT "+userColumns+" FROM users WHERE access > 0 ORDER BY access DESC, nick_lower ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var admins []User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		admins = append(admins, *u)
	}
	return admins, rows.Err()
}

// FindUserNicksByConfusable returns registered nicks with the same
// confusable key. It is used by registration to prevent "D1MA" vs "DiMA".
func (s *Store) FindUserNicksByConfusable(ctx context.Context, key string) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx,
		"SELECT nick FROM users WHERE nick_confusable = ? ORDER BY id", key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var nicks []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		nicks = append(nicks, n)
	}
	return nicks, rows.Err()
}

func (s *Store) UpdateUserLastIPHost(ctx context.Context, id int64, ip, host string) error {
	_, err := s.DB.ExecContext(ctx,
		"UPDATE users SET last_ip = ?, last_host = ? WHERE id = ?", ip, host, id)
	return err
}

func (s *Store) UpdateUserGood(ctx context.Context, id int64, good int) error {
	_, err := s.DB.ExecContext(ctx, "UPDATE users SET good = ? WHERE id = ?", good, id)
	return err
}

// UpdateUserAdmin updates the admin-related fields of a user.
func (s *Store) UpdateUserAdmin(ctx context.Context, u *User) error {
	adminBlocked := 0
	if u.AdminBlocked {
		adminBlocked = 1
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE users SET
		access = ?, edit_level = ?, suspend_level = ?,
		admin_blocked = ?, admin_blocked_by = ?, admin_blocked_at = ?,
		admin_note = ?, admin_since = ?, admin_by = ?, good = ?
		WHERE id = ?`,
		u.Access, u.EditLevel, u.SuspendLevel, adminBlocked,
		u.AdminBlockedBy, u.AdminBlockedAt, u.AdminNote, u.AdminSince,
		u.AdminBy, u.Good, u.ID)
	return err
}

func (s *Store) UpdateUserLastLogin(ctx context.Context, id int64, ts int64) error {
	_, err := s.DB.ExecContext(ctx,
		"UPDATE users SET last_login_at = ?, last_seen_at = ? WHERE id = ?", ts, ts, id)
	return err
}

func (s *Store) UpdateUserLastSeen(ctx context.Context, id int64, ts int64) error {
	_, err := s.DB.ExecContext(ctx, "UPDATE users SET last_seen_at = ? WHERE id = ?", ts, id)
	return err
}

func (s *Store) UpdateUserPassword(ctx context.Context, id int64, hash string) error {
	_, err := s.DB.ExecContext(ctx, "UPDATE users SET password_hash = ? WHERE id = ?", hash, id)
	return err
}

func (s *Store) UpdateUserAccess(ctx context.Context, id int64, access int) error {
	if access < 0 || access > 1000 {
		return fmt.Errorf("access level out of range: %d", access)
	}
	_, err := s.DB.ExecContext(ctx, "UPDATE users SET access = ? WHERE id = ?", access, id)
	return err
}

func (s *Store) SetUserBanned(ctx context.Context, id int64, banned bool, reason string) error {
	b := 0
	if banned {
		b = 1
	}
	_, err := s.DB.ExecContext(ctx,
		"UPDATE users SET is_banned = ?, ban_reason = ? WHERE id = ?", b, reason, id)
	return err
}

func (s *Store) UpdateUserProfileJSON(ctx context.Context, id int64, profileJSON string) error {
	_, err := s.DB.ExecContext(ctx, "UPDATE users SET profile_json = ? WHERE id = ?", profileJSON, id)
	return err
}

func (s *Store) UpdateUserSettingsJSON(ctx context.Context, id int64, settingsJSON string) error {
	_, err := s.DB.ExecContext(ctx, "UPDATE users SET settings_json = ? WHERE id = ?", settingsJSON, id)
	return err
}

func (s *Store) UpdateUserEmail(ctx context.Context, id int64, email string) error {
	_, err := s.DB.ExecContext(ctx, "UPDATE users SET email = ? WHERE id = ?", email, id)
	return err
}

// DeleteUser removes the account. The chat's old "delete login" feature only
// cleared the profile; here we remove the row and detach sessions.
func (s *Store) DeleteUser(ctx context.Context, id int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "UPDATE sessions SET user_id = NULL, auth = 0 WHERE user_id = ?", id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM users WHERE id = ?", id); err != nil {
		return err
	}
	return tx.Commit()
}
