package store

import (
	"context"
	"fmt"
)

type UserRating struct {
	UserID int64
	Nick   string
	Value  int64
}

// TopUserRatings returns users ordered by a retained monthly metric. The
// metric names match the legacy top.php categories.
func (s *Store) TopUserRatings(ctx context.Context, metric string, limit int) ([]UserRating, error) {
	var column string
	switch metric {
	case "time":
		column = "online_seconds"
	case "all":
		column = "messages"
	case "priv":
		column = "private_messages"
	case "in":
		column = "joins"
	default:
		return nil, fmt.Errorf("unknown rating metric %q", metric)
	}
	if limit < 1 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}
	rows, err := s.DB.QueryContext(ctx, fmt.Sprintf(
		`SELECT u.id, u.nick, COALESCE(SUM(s.%s), 0) AS value
		 FROM users u
		 JOIN user_stats_monthly s ON s.user_id = u.id
		 GROUP BY u.id, u.nick
		 HAVING value > 0
		 ORDER BY value DESC, lower(u.nick), u.id
		 LIMIT ?`, column), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UserRating
	for rows.Next() {
		var rating UserRating
		if err := rows.Scan(&rating.UserID, &rating.Nick, &rating.Value); err != nil {
			return nil, err
		}
		out = append(out, rating)
	}
	return out, rows.Err()
}
