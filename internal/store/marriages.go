package store

import (
	"context"
	"database/sql"
	"errors"
)

var (
	ErrMarriageConflict = errors.New("marriage conflict")
	ErrPendingProposal  = errors.New("pending proposal already exists")
)

type Marriage struct {
	ID            int64
	ProposerID    int64
	PartnerID     int64
	ProposerNick  string
	PartnerNick   string
	Message       string
	Status        string
	CreatedAt     int64
	AnsweredAt    int64
	DivorcedAt    int64
	DivorceReason string
}

const marriageColumns = `id, proposer_id, partner_id, proposer_nick, partner_nick,
	message, status, created_at, answered_at, divorced_at, divorce_reason`

func scanMarriage(row interface{ Scan(...any) error }) (*Marriage, error) {
	var m Marriage
	err := row.Scan(&m.ID, &m.ProposerID, &m.PartnerID, &m.ProposerNick,
		&m.PartnerNick, &m.Message, &m.Status, &m.CreatedAt, &m.AnsweredAt,
		&m.DivorcedAt, &m.DivorceReason)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (s *Store) GetMarriage(ctx context.Context, id int64) (*Marriage, error) {
	return scanMarriage(s.DB.QueryRowContext(ctx,
		"SELECT "+marriageColumns+" FROM marriages WHERE id = ?", id))
}

func (s *Store) ListMarriages(ctx context.Context, limit int) ([]Marriage, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.DB.QueryContext(ctx,
		"SELECT "+marriageColumns+" FROM marriages ORDER BY id DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Marriage
	for rows.Next() {
		m, err := scanMarriage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

func (s *Store) ListActiveMarriages(ctx context.Context, limit int) ([]Marriage, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.DB.QueryContext(ctx,
		"SELECT "+marriageColumns+" FROM marriages WHERE status = 'active' "+
			"ORDER BY answered_at DESC, id DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Marriage
	for rows.Next() {
		m, err := scanMarriage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

func (s *Store) ListPendingProposalsForPartner(ctx context.Context, partnerID int64) ([]Marriage, error) {
	rows, err := s.DB.QueryContext(ctx,
		"SELECT "+marriageColumns+" FROM marriages WHERE status = 'pending' AND partner_id = ? "+
			"ORDER BY created_at DESC, id DESC", partnerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Marriage
	for rows.Next() {
		m, err := scanMarriage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

func (s *Store) ListPendingProposalsFromProposer(ctx context.Context, proposerID int64) ([]Marriage, error) {
	rows, err := s.DB.QueryContext(ctx,
		"SELECT "+marriageColumns+" FROM marriages WHERE status = 'pending' AND proposer_id = ? "+
			"ORDER BY created_at DESC, id DESC", proposerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Marriage
	for rows.Next() {
		m, err := scanMarriage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

func (s *Store) ListRecentDivorces(ctx context.Context, limit int) ([]Marriage, error) {
	if limit <= 0 || limit > 200 {
		limit = 10
	}
	rows, err := s.DB.QueryContext(ctx,
		"SELECT "+marriageColumns+" FROM marriages WHERE status = 'divorced' "+
			"ORDER BY divorced_at DESC, id DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Marriage
	for rows.Next() {
		m, err := scanMarriage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

func (s *Store) ActiveMarriageForUser(ctx context.Context, userID int64) (*Marriage, error) {
	return scanMarriage(s.DB.QueryRowContext(ctx,
		"SELECT "+marriageColumns+" FROM marriages WHERE status = 'active' "+
			"AND (proposer_id = ? OR partner_id = ?) LIMIT 1", userID, userID))
}

func (s *Store) CreateMarriageProposal(ctx context.Context, m *Marriage) error {
	if m.CreatedAt == 0 {
		m.CreatedAt = nowUnix()
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var active int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM marriages
		 WHERE status = 'active' AND (proposer_id IN (?, ?) OR partner_id IN (?, ?))`,
		m.ProposerID, m.PartnerID, m.ProposerID, m.PartnerID).Scan(&active); err != nil {
		return err
	}
	if active > 0 {
		return ErrMarriageConflict
	}
	var pending int
	if err := tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM marriages WHERE status = 'pending' AND proposer_id = ?",
		m.ProposerID).Scan(&pending); err != nil {
		return err
	}
	if pending > 0 {
		return ErrPendingProposal
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO marriages
		 (proposer_id, partner_id, proposer_nick, partner_nick, message, status,
		  created_at, answered_at, divorced_at, divorce_reason)
		 VALUES (?, ?, ?, ?, ?, 'pending', ?, 0, 0, '')`,
		m.ProposerID, m.PartnerID, m.ProposerNick, m.PartnerNick, m.Message, m.CreatedAt)
	if err != nil {
		return err
	}
	m.ID, err = res.LastInsertId()
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) AcceptMarriageProposal(ctx context.Context, id, partnerID int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var proposerID int64
	var partner int64
	var status string
	if err := tx.QueryRowContext(ctx,
		"SELECT proposer_id, partner_id, status FROM marriages WHERE id = ?", id).
		Scan(&proposerID, &partner, &status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if status != "pending" || partner != partnerID {
		return ErrNotFound
	}
	var active int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM marriages
		 WHERE status = 'active' AND (proposer_id IN (?, ?) OR partner_id IN (?, ?))`,
		proposerID, partnerID, proposerID, partnerID).Scan(&active); err != nil {
		return err
	}
	if active > 0 {
		return ErrMarriageConflict
	}
	now := nowUnix()
	res, err := tx.ExecContext(ctx,
		"UPDATE marriages SET status = 'active', answered_at = ? WHERE id = ? AND status = 'pending'",
		now, id)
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
		`UPDATE marriages SET status = 'declined', answered_at = ?
		 WHERE status = 'pending' AND id != ?
		   AND (proposer_id IN (?, ?) OR partner_id IN (?, ?))`,
		now, id, proposerID, partnerID, proposerID, partnerID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeclineMarriageProposal(ctx context.Context, id, partnerID int64) error {
	res, err := s.DB.ExecContext(ctx,
		`UPDATE marriages SET status = 'declined', answered_at = ?
		 WHERE id = ? AND partner_id = ? AND status = 'pending'`,
		nowUnix(), id, partnerID)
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

func (s *Store) CancelMarriageProposal(ctx context.Context, id, proposerID int64) error {
	res, err := s.DB.ExecContext(ctx,
		`UPDATE marriages SET status = 'cancelled', answered_at = ?
		 WHERE id = ? AND proposer_id = ? AND status = 'pending'`,
		nowUnix(), id, proposerID)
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

func (s *Store) DivorceMarriage(ctx context.Context, id, userID int64, reason string) error {
	res, err := s.DB.ExecContext(ctx,
		`UPDATE marriages SET status = 'divorced', divorced_at = ?, divorce_reason = ?
		 WHERE id = ? AND status = 'active' AND (proposer_id = ? OR partner_id = ?)`,
		nowUnix(), reason, id, userID, userID)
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

func (s *Store) DeleteMarriage(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, "DELETE FROM marriages WHERE id = ?", id)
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
