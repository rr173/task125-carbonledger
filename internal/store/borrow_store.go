package store

import (
	"context"
	"database/sql"
	"fmt"

	"task125-carbonledger/internal/domain"
)

// CreateBorrowObligation inserts a borrow obligation.
func CreateBorrowObligationTx(ctx context.Context, q DBTX, o *domain.BorrowObligation) (int64, error) {
	res, err := q.ExecContext(ctx, `
INSERT INTO borrow_obligations(facility_id, borrow_year, due_year, quantity, repaid, status, created_at)
VALUES(?,?,?,?,?,?,?)`,
		o.FacilityID, o.BorrowYear, o.DueYear, o.Quantity, o.Repaid, string(o.Status), nowStamp())
	if err != nil {
		return 0, fmt.Errorf("insert borrow obligation: %w", err)
	}
	id, _ := res.LastInsertId()
	return id, nil
}

// ListOutstandingBorrowBefore returns outstanding (not fully repaid) borrow
// obligations for a facility with due_year <= upToYear, ordered oldest-first
// (borrow_year, then id) so repayment applies to the oldest obligation first.
func ListOutstandingBorrowBefore(ctx context.Context, q DBTX, facilityID int64, upToYear int) ([]domain.BorrowObligation, error) {
	rs, err := q.QueryContext(ctx, `
SELECT id, facility_id, borrow_year, due_year, quantity, repaid, status, created_at
FROM borrow_obligations
WHERE facility_id = ? AND status = ? AND due_year <= ? AND repaid < quantity
ORDER BY borrow_year ASC, id ASC`, facilityID, string(domain.BorrowOutstanding), upToYear)
	if err != nil {
		return nil, fmt.Errorf("list outstanding borrow: %w", err)
	}
	defer rs.Close()
	var out []domain.BorrowObligation
	for rs.Next() {
		var o domain.BorrowObligation
		var status string
		if err := rs.Scan(&o.ID, &o.FacilityID, &o.BorrowYear, &o.DueYear,
			&o.Quantity, &o.Repaid, &status, &o.CreatedAt); err != nil {
			return nil, err
		}
		o.Status = domain.BorrowStatus(status)
		out = append(out, o)
	}
	return out, rs.Err()
}

// ListAllBorrowByFacility returns all borrow obligations for a facility.
func (s *Store) ListAllBorrowByFacility(ctx context.Context, facilityID int64) ([]domain.BorrowObligation, error) {
	rs, err := s.db.QueryContext(ctx, `
SELECT id, facility_id, borrow_year, due_year, quantity, repaid, status, created_at
FROM borrow_obligations WHERE facility_id = ? ORDER BY borrow_year, id`, facilityID)
	if err != nil {
		return nil, fmt.Errorf("list borrow by facility: %w", err)
	}
	defer rs.Close()
	var out []domain.BorrowObligation
	for rs.Next() {
		var o domain.BorrowObligation
		var status string
		if err := rs.Scan(&o.ID, &o.FacilityID, &o.BorrowYear, &o.DueYear,
			&o.Quantity, &o.Repaid, &status, &o.CreatedAt); err != nil {
			return nil, err
		}
		o.Status = domain.BorrowStatus(status)
		out = append(out, o)
	}
	return out, rs.Err()
}

// ApplyBorrowRepayment credits `repay` tons against obligation `id` (oldest-first).
// Returns the amount actually applied (clamped to remaining). Marks repaid when
// fully repaid.
func ApplyBorrowRepayment(ctx context.Context, q DBTX, id int64, repay int64) (int64, error) {
	if repay <= 0 {
		return 0, nil
	}
	var remaining int64
	err := q.QueryRowContext(ctx,
		`SELECT quantity - repaid FROM borrow_obligations WHERE id = ?`, id).Scan(&remaining)
	if err == sql.ErrNoRows {
		return 0, fmt.Errorf("%w: borrow obligation %d", domain.ErrInvariantViolation, id)
	}
	if err != nil {
		return 0, fmt.Errorf("read borrow remaining: %w", err)
	}
	applied := repay
	if applied > remaining {
		applied = remaining
	}
	// Fully repaid iff applied consumes all remaining quantity.
	newStatus := string(domain.BorrowOutstanding)
	if applied == remaining {
		newStatus = string(domain.BorrowRepaid)
	}
	_, err = q.ExecContext(ctx,
		`UPDATE borrow_obligations SET repaid = repaid + ?, status = ? WHERE id = ?`,
		applied, newStatus, id)
	if err != nil {
		return 0, fmt.Errorf("update borrow repayment: %w", err)
	}
	return applied, nil
}

// MarkOverdueBorrow marks an obligation overdue.
func MarkOverdueBorrowTx(ctx context.Context, q DBTX, id int64) error {
	_, err := q.ExecContext(ctx,
		`UPDATE borrow_obligations SET status = ? WHERE id = ? AND status = ?`,
		string(domain.BorrowOverdue), id, string(domain.BorrowOutstanding))
	if err != nil {
		return fmt.Errorf("mark overdue borrow: %w", err)
	}
	return nil
}

// SumOutstandingBorrowDueBy returns the total outstanding (unrepaid) quantity
// for a facility whose due_year is <= upToYear.
func SumOutstandingBorrowDueBy(ctx context.Context, q DBTX, facilityID int64, upToYear int) (int64, error) {
	var sum sql.NullInt64
	err := q.QueryRowContext(ctx, `
SELECT COALESCE(SUM(quantity - repaid), 0) FROM borrow_obligations
WHERE facility_id = ? AND status = ? AND due_year <= ?`,
		facilityID, string(domain.BorrowOutstanding), upToYear).Scan(&sum)
	if err != nil {
		return 0, fmt.Errorf("sum outstanding borrow: %w", err)
	}
	if !sum.Valid {
		return 0, nil
	}
	return sum.Int64, nil
}
