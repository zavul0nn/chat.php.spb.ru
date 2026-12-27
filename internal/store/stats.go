package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// StatsRow is one day or month of aggregated chat statistics.
type StatsRow struct {
	Period          string
	Joins           int64
	RegisteredJoins int64
	Messages        int64
	PrivateMessages int64
	Bytes           int64
	OnlineSeconds   int64
	PeakOnline      int64
	Bans            int64
	Registrations   int64
}

// UserStatsRow is one day or month of statistics for a single user.
type UserStatsRow struct {
	Period          string
	Joins           int64
	Messages        int64
	PrivateMessages int64
	Bytes           int64
	OnlineSeconds   int64
}

// StatsDelta is one additive row for stats_daily or stats_monthly. Period is
// the day ("2006-01-02") or month ("2006-01"), depending on the target table.
// PeakOnline is a maximum; every other field is added to the stored value.
type StatsDelta struct {
	Period          string
	Joins           int64
	RegisteredJoins int64
	Messages        int64
	PrivateMessages int64
	Bytes           int64
	OnlineSeconds   int64
	PeakOnline      int64
	Bans            int64
	Registrations   int64
}

// UserStatsDelta is one additive row for user_stats_daily or
// user_stats_monthly. Period is the day or month, as for StatsDelta.
type UserStatsDelta struct {
	UserID          int64
	Period          string
	Joins           int64
	Messages        int64
	PrivateMessages int64
	Bytes           int64
	OnlineSeconds   int64
}

// StatsCountersDelta holds additive increments for stats_counters. PeakOnline
// and PeakOnlineAt (unix seconds) are a candidate maximum, not an increment.
type StatsCountersDelta struct {
	Joins           int64
	RegisteredJoins int64
	Messages        int64
	PrivateMessages int64
	Bytes           int64
	OnlineSeconds   int64
	Bans            int64
	Registrations   int64
	PeakOnline      int64
	PeakOnlineAt    int64
}

// StatsBatch is one accumulated statistics flush produced by the stats
// package and applied in a single transaction by ApplyStats. All slices are
// additive deltas.
type StatsBatch struct {
	Daily       []StatsDelta
	Monthly     []StatsDelta
	UserDaily   []UserStatsDelta
	UserMonthly []UserStatsDelta
	Counters    StatsCountersDelta
}

const (
	statsCounterKeys = `key, value`

	statsDailySelect = `day, joins, registered_joins, messages, private_messages,
		bytes, online_seconds, peak_online, bans, registrations`

	statsMonthlySelect = `month, joins, registered_joins, messages, private_messages,
		bytes, online_seconds, peak_online, bans, registrations`

	userStatsSelect = `joins, messages, private_messages, bytes, online_seconds`
)

// GetStatsCounters returns the global counters keyed by name. A key that has
// never been written (for example after ClearStats) is simply absent; callers
// should treat a missing key as zero.
func (s *Store) GetStatsCounters(ctx context.Context) (map[string]int64, error) {
	rows, err := s.DB.QueryContext(ctx,
		"SELECT "+statsCounterKeys+" FROM stats_counters")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]int64)
	for rows.Next() {
		var key string
		var value int64
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		out[key] = value
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// ListStatsDaily returns daily rows with day >= fromDay in ascending order.
// An empty fromDay returns all rows.
func (s *Store) ListStatsDaily(ctx context.Context, fromDay string) ([]StatsRow, error) {
	rows, err := s.DB.QueryContext(ctx,
		"SELECT "+statsDailySelect+" FROM stats_daily WHERE day >= ? ORDER BY day",
		fromDay)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StatsRow
	for rows.Next() {
		var r StatsRow
		if err := rows.Scan(&r.Period, &r.Joins, &r.RegisteredJoins, &r.Messages,
			&r.PrivateMessages, &r.Bytes, &r.OnlineSeconds, &r.PeakOnline,
			&r.Bans, &r.Registrations); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListStatsMonthly returns monthly rows with month >= fromMonth in ascending
// order. An empty fromMonth returns all rows.
func (s *Store) ListStatsMonthly(ctx context.Context, fromMonth string) ([]StatsRow, error) {
	rows, err := s.DB.QueryContext(ctx,
		"SELECT "+statsMonthlySelect+" FROM stats_monthly WHERE month >= ? ORDER BY month",
		fromMonth)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StatsRow
	for rows.Next() {
		var r StatsRow
		if err := rows.Scan(&r.Period, &r.Joins, &r.RegisteredJoins, &r.Messages,
			&r.PrivateMessages, &r.Bytes, &r.OnlineSeconds, &r.PeakOnline,
			&r.Bans, &r.Registrations); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListUserStatsDaily returns one user's daily rows with day >= fromDay in
// ascending order. An empty fromDay returns all rows.
func (s *Store) ListUserStatsDaily(ctx context.Context, userID int64, fromDay string) ([]UserStatsRow, error) {
	rows, err := s.DB.QueryContext(ctx,
		"SELECT day, "+userStatsSelect+` FROM user_stats_daily
		WHERE user_id = ? AND day >= ? ORDER BY day`,
		userID, fromDay)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UserStatsRow
	for rows.Next() {
		var r UserStatsRow
		if err := rows.Scan(&r.Period, &r.Joins, &r.Messages,
			&r.PrivateMessages, &r.Bytes, &r.OnlineSeconds); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListUserStatsMonthly returns one user's monthly rows with month >= fromMonth
// in ascending order. An empty fromMonth returns all rows.
func (s *Store) ListUserStatsMonthly(ctx context.Context, userID int64, fromMonth string) ([]UserStatsRow, error) {
	rows, err := s.DB.QueryContext(ctx,
		"SELECT month, "+userStatsSelect+` FROM user_stats_monthly
		WHERE user_id = ? AND month >= ? ORDER BY month`,
		userID, fromMonth)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UserStatsRow
	for rows.Next() {
		var r UserStatsRow
		if err := rows.Scan(&r.Period, &r.Joins, &r.Messages,
			&r.PrivateMessages, &r.Bytes, &r.OnlineSeconds); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ClearStats removes all statistics rows and global counters. It is used by
// the admin "delstat" action. The join history is not touched.
func (s *Store) ClearStats(ctx context.Context) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, table := range []string{
		"stats_daily", "stats_monthly", "user_stats_daily",
		"user_stats_monthly", "stats_counters",
	} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table); err != nil {
			return fmt.Errorf("clear %s: %w", table, err)
		}
	}
	return tx.Commit()
}

// GetUserTotals returns the sum of all monthly rows for one user. A user with
// no rows gets a zero row with an empty Period. Daily rows are not included
// because every collected event is written to both tables.
func (s *Store) GetUserTotals(ctx context.Context, userID int64) (UserStatsRow, error) {
	var r UserStatsRow
	err := s.DB.QueryRowContext(ctx, `SELECT
		COALESCE(SUM(joins), 0), COALESCE(SUM(messages), 0),
		COALESCE(SUM(private_messages), 0), COALESCE(SUM(bytes), 0),
		COALESCE(SUM(online_seconds), 0)
		FROM user_stats_monthly WHERE user_id = ?`, userID).Scan(
		&r.Joins, &r.Messages, &r.PrivateMessages, &r.Bytes, &r.OnlineSeconds)
	if err != nil {
		return UserStatsRow{}, err
	}
	return r, nil
}

// ApplyStats applies one statistics batch in a single transaction. Additive
// fields use UPSERT with arithmetic; peak_online keeps the maximum. Per-user
// rows for users that no longer exist are skipped, so a late flush cannot fail
// on the user_stats_* foreign key.
func (s *Store) ApplyStats(ctx context.Context, batch StatsBatch) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin stats transaction: %w", err)
	}
	defer tx.Rollback()

	c := batch.Counters
	additive := []struct {
		key   string
		value int64
	}{
		{"joins", c.Joins},
		{"registered_joins", c.RegisteredJoins},
		{"messages", c.Messages},
		{"private_messages", c.PrivateMessages},
		{"bytes", c.Bytes},
		{"online_seconds", c.OnlineSeconds},
		{"bans", c.Bans},
		{"registrations", c.Registrations},
	}
	for _, kv := range additive {
		if _, err := tx.ExecContext(ctx, `INSERT INTO stats_counters (key, value)
			VALUES (?, ?)
			ON CONFLICT(key) DO UPDATE SET value = stats_counters.value + excluded.value`,
			kv.key, kv.value); err != nil {
			return fmt.Errorf("upsert counter %s: %w", kv.key, err)
		}
	}

	// The peak needs a conditional update rather than arithmetic, so read the
	// current values inside the transaction and keep the higher one.
	var peak, peakAt int64
	err = tx.QueryRowContext(ctx,
		`SELECT value FROM stats_counters WHERE key = 'peak_online'`).Scan(&peak)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("read peak_online: %w", err)
	}
	err = tx.QueryRowContext(ctx,
		`SELECT value FROM stats_counters WHERE key = 'peak_online_at'`).Scan(&peakAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("read peak_online_at: %w", err)
	}
	if c.PeakOnline > peak {
		peak = c.PeakOnline
		if c.PeakOnlineAt > 0 {
			peakAt = c.PeakOnlineAt
		}
	}
	for _, kv := range []struct {
		key   string
		value int64
	}{{"peak_online", peak}, {"peak_online_at", peakAt}} {
		if _, err := tx.ExecContext(ctx, `INSERT INTO stats_counters (key, value)
			VALUES (?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
			kv.key, kv.value); err != nil {
			return fmt.Errorf("upsert counter %s: %w", kv.key, err)
		}
	}

	for _, r := range batch.Daily {
		if _, err := tx.ExecContext(ctx, `INSERT INTO stats_daily
			(day, joins, registered_joins, messages, private_messages, bytes,
			 online_seconds, peak_online, bans, registrations)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(day) DO UPDATE SET
				joins = stats_daily.joins + excluded.joins,
				registered_joins = stats_daily.registered_joins + excluded.registered_joins,
				messages = stats_daily.messages + excluded.messages,
				private_messages = stats_daily.private_messages + excluded.private_messages,
				bytes = stats_daily.bytes + excluded.bytes,
				online_seconds = stats_daily.online_seconds + excluded.online_seconds,
				peak_online = MAX(stats_daily.peak_online, excluded.peak_online),
				bans = stats_daily.bans + excluded.bans,
				registrations = stats_daily.registrations + excluded.registrations`,
			r.Period, r.Joins, r.RegisteredJoins, r.Messages, r.PrivateMessages,
			r.Bytes, r.OnlineSeconds, r.PeakOnline, r.Bans, r.Registrations); err != nil {
			return fmt.Errorf("upsert stats_daily %s: %w", r.Period, err)
		}
	}

	for _, r := range batch.Monthly {
		if _, err := tx.ExecContext(ctx, `INSERT INTO stats_monthly
			(month, joins, registered_joins, messages, private_messages, bytes,
			 online_seconds, peak_online, bans, registrations)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(month) DO UPDATE SET
				joins = stats_monthly.joins + excluded.joins,
				registered_joins = stats_monthly.registered_joins + excluded.registered_joins,
				messages = stats_monthly.messages + excluded.messages,
				private_messages = stats_monthly.private_messages + excluded.private_messages,
				bytes = stats_monthly.bytes + excluded.bytes,
				online_seconds = stats_monthly.online_seconds + excluded.online_seconds,
				peak_online = MAX(stats_monthly.peak_online, excluded.peak_online),
				bans = stats_monthly.bans + excluded.bans,
				registrations = stats_monthly.registrations + excluded.registrations`,
			r.Period, r.Joins, r.RegisteredJoins, r.Messages, r.PrivateMessages,
			r.Bytes, r.OnlineSeconds, r.PeakOnline, r.Bans, r.Registrations); err != nil {
			return fmt.Errorf("upsert stats_monthly %s: %w", r.Period, err)
		}
	}

	for _, r := range batch.UserDaily {
		if _, err := tx.ExecContext(ctx, `INSERT INTO user_stats_daily
			(user_id, day, joins, messages, private_messages, bytes, online_seconds)
			SELECT id, ?, ?, ?, ?, ?, ? FROM users WHERE id = ?
			ON CONFLICT(user_id, day) DO UPDATE SET
				joins = user_stats_daily.joins + excluded.joins,
				messages = user_stats_daily.messages + excluded.messages,
				private_messages = user_stats_daily.private_messages + excluded.private_messages,
				bytes = user_stats_daily.bytes + excluded.bytes,
				online_seconds = user_stats_daily.online_seconds + excluded.online_seconds`,
			r.Period, r.Joins, r.Messages, r.PrivateMessages, r.Bytes,
			r.OnlineSeconds, r.UserID); err != nil {
			return fmt.Errorf("upsert user_stats_daily user %d %s: %w",
				r.UserID, r.Period, err)
		}
	}

	for _, r := range batch.UserMonthly {
		if _, err := tx.ExecContext(ctx, `INSERT INTO user_stats_monthly
			(user_id, month, joins, messages, private_messages, bytes, online_seconds)
			SELECT id, ?, ?, ?, ?, ?, ? FROM users WHERE id = ?
			ON CONFLICT(user_id, month) DO UPDATE SET
				joins = user_stats_monthly.joins + excluded.joins,
				messages = user_stats_monthly.messages + excluded.messages,
				private_messages = user_stats_monthly.private_messages + excluded.private_messages,
				bytes = user_stats_monthly.bytes + excluded.bytes,
				online_seconds = user_stats_monthly.online_seconds + excluded.online_seconds`,
			r.Period, r.Joins, r.Messages, r.PrivateMessages, r.Bytes,
			r.OnlineSeconds, r.UserID); err != nil {
			return fmt.Errorf("upsert user_stats_monthly user %d %s: %w",
				r.UserID, r.Period, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit stats: %w", err)
	}
	return nil
}

// PruneStats deletes rows older than the given period boundaries. A boundary
// is the first period to keep: daily tables delete day < boundary, monthly
// tables delete month < boundary. An empty boundary disables pruning for that
// table.
func (s *Store) PruneStats(ctx context.Context, minDay, minMonth, minUserDay, minUserMonth string) error {
	prune := []struct {
		table   string
		column  string
		minimum string
	}{
		{"stats_daily", "day", minDay},
		{"stats_monthly", "month", minMonth},
		{"user_stats_daily", "day", minUserDay},
		{"user_stats_monthly", "month", minUserMonth},
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, p := range prune {
		if p.minimum == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			"DELETE FROM "+p.table+" WHERE "+p.column+" < ?", p.minimum); err != nil {
			return fmt.Errorf("prune %s: %w", p.table, err)
		}
	}
	return tx.Commit()
}
