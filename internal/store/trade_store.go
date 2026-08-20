package store

import (
	"context"
	"database/sql"
	"fmt"

	"task125-carbonledger/internal/domain"
)

// CreateTrade inserts a trade record.
func CreateTradeTx(ctx context.Context, q DBTX, t *domain.Trade) (int64, error) {
	res, err := q.ExecContext(ctx, `
INSERT INTO trades(buyer_facility_id, seller_facility_id, year, quantity, price, status, created_at, settled_at)
VALUES(?,?,?,?,?,?,?,?)`,
		t.BuyerFacilityID, t.SellerFacilityID, t.Year, t.Quantity, t.Price,
		string(t.Status), nowStamp(), "")
	if err != nil {
		return 0, fmt.Errorf("insert trade: %w", err)
	}
	id, _ := res.LastInsertId()
	return id, nil
}

// GetTrade returns a trade by id.
func (s *Store) GetTrade(ctx context.Context, id int64) (*domain.Trade, error) {
	return getTrade(ctx, s.db, id)
}

// GetTradeTx returns a trade inside a caller's transaction.
func GetTradeTx(ctx context.Context, q DBTX, id int64) (*domain.Trade, error) {
	return getTrade(ctx, q, id)
}

func getTrade(ctx context.Context, q DBTX, id int64) (*domain.Trade, error) {
	var t domain.Trade
	var status string
	err := q.QueryRowContext(ctx, `
SELECT id, buyer_facility_id, seller_facility_id, year, quantity, price, status, created_at, settled_at
FROM trades WHERE id = ?`, id).Scan(
		&t.ID, &t.BuyerFacilityID, &t.SellerFacilityID, &t.Year, &t.Quantity, &t.Price,
		&status, &t.CreatedAt, &t.SettledAt)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("%w: id %d", domain.ErrTradeNotFound, id)
	}
	if err != nil {
		return nil, fmt.Errorf("get trade: %w", err)
	}
	t.Status = domain.TradeStatus(status)
	return &t, nil
}

// SettleTrade marks a trade settled with the given settled_at stamp.
func SettleTradeTx(ctx context.Context, q DBTX, id int64) error {
	res, err := q.ExecContext(ctx, `
UPDATE trades SET status = ?, settled_at = ? WHERE id = ? AND status = ?`,
		string(domain.TradeSettled), nowStamp(), id, string(domain.TradePending))
	if err != nil {
		return fmt.Errorf("settle trade: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("%w: id %d", domain.ErrTradeAlreadySettled, id)
	}
	return nil
}

// CancelTrade marks a trade cancelled.
func CancelTradeTx(ctx context.Context, q DBTX, id int64) error {
	_, err := q.ExecContext(ctx,
		`UPDATE trades SET status = ? WHERE id = ? AND status = ?`,
		string(domain.TradeCanceled), id, string(domain.TradePending))
	if err != nil {
		return fmt.Errorf("cancel trade: %w", err)
	}
	return nil
}

// ListTrades returns all trades, optionally filtered by status.
func (s *Store) ListTrades(ctx context.Context, status string) ([]domain.Trade, error) {
	q := `SELECT id, buyer_facility_id, seller_facility_id, year, quantity, price, status, created_at, settled_at FROM trades`
	var args []any
	if status != "" {
		q += " WHERE status = ?"
		args = append(args, status)
	}
	q += " ORDER BY id"
	rs, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list trades: %w", err)
	}
	defer rs.Close()
	var out []domain.Trade
	for rs.Next() {
		var t domain.Trade
		var st string
		if err := rs.Scan(&t.ID, &t.BuyerFacilityID, &t.SellerFacilityID, &t.Year,
			&t.Quantity, &t.Price, &st, &t.CreatedAt, &t.SettledAt); err != nil {
			return nil, err
		}
		t.Status = domain.TradeStatus(st)
		out = append(out, t)
	}
	return out, rs.Err()
}
