package store

import (
	"context"
	"database/sql"
	"fmt"

	"task125-carbonledger/internal/domain"
)

// CreateAllowance inserts an allowance record.
func CreateAllowanceTx(ctx context.Context, q DBTX, a *domain.Allowance) (int64, error) {
	res, err := q.ExecContext(ctx, `
INSERT INTO allowances(facility_id, year, origin, quantity, status, created_at)
VALUES(?,?,?,?,?,?)`,
		a.FacilityID, a.Year, string(a.Origin), a.Quantity, string(a.Status), nowStamp())
	if err != nil {
		return 0, fmt.Errorf("insert allowance: %w", err)
	}
	id, _ := res.LastInsertId()
	return id, nil
}

// ListAllowancesByFacilityYear returns all allowances for a facility/year.
func ListAllowancesByFacilityYear(ctx context.Context, q DBTX, facilityID int64, year int) ([]domain.Allowance, error) {
	rs, err := q.QueryContext(ctx, `
SELECT id, facility_id, year, origin, quantity, status, created_at
FROM allowances WHERE facility_id = ? AND year = ? ORDER BY id`, facilityID, year)
	if err != nil {
		return nil, fmt.Errorf("list allowances: %w", err)
	}
	defer rs.Close()
	var out []domain.Allowance
	for rs.Next() {
		var a domain.Allowance
		var origin, status string
		if err := rs.Scan(&a.ID, &a.FacilityID, &a.Year, &origin, &a.Quantity, &status, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.Origin = domain.AllowanceOrigin(origin)
		a.Status = domain.AllowanceStatus(status)
		out = append(out, a)
	}
	return out, rs.Err()
}

// ListAllowancesByFacility returns all allowances for a facility (all years).
func (s *Store) ListAllowancesByFacility(ctx context.Context, facilityID int64) ([]domain.Allowance, error) {
	rs, err := s.db.QueryContext(ctx, `
SELECT id, facility_id, year, origin, quantity, status, created_at
FROM allowances WHERE facility_id = ? ORDER BY year, id`, facilityID)
	if err != nil {
		return nil, fmt.Errorf("list allowances by facility: %w", err)
	}
	defer rs.Close()
	var out []domain.Allowance
	for rs.Next() {
		var a domain.Allowance
		var origin, status string
		if err := rs.Scan(&a.ID, &a.FacilityID, &a.Year, &origin, &a.Quantity, &status, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.Origin = domain.AllowanceOrigin(origin)
		a.Status = domain.AllowanceStatus(status)
		out = append(out, a)
	}
	return out, rs.Err()
}

// SumAvailableAllowance returns the total available (status='available') quantity
// for a facility/year, in the ×Scale fixed-point unit.
func SumAvailableAllowance(ctx context.Context, q DBTX, facilityID int64, year int) (int64, error) {
	var sum sql.NullInt64
	err := q.QueryRowContext(ctx, `
SELECT COALESCE(SUM(quantity), 0) FROM allowances
WHERE facility_id = ? AND year = ? AND status = ?`, facilityID, year, string(domain.AllowAvailable)).Scan(&sum)
	if err != nil {
		return 0, fmt.Errorf("sum available allowance: %w", err)
	}
	if !sum.Valid {
		return 0, nil
	}
	return sum.Int64, nil
}

// ForecastAvailableAllowance returns the live allowance position for a
// facility/year, including allocation, bank, borrow and trade tranches that
// are still available to cover emissions.
func ForecastAvailableAllowance(ctx context.Context, q DBTX, facilityID int64, year int) (int64, error) {
	return SumAvailableAllowance(ctx, q, facilityID, year)
}

// SumAllowanceByOriginStatus returns the total quantity for a facility/year/origin/status.
func SumAllowanceByOriginStatus(ctx context.Context, q DBTX, facilityID int64, year int, origin domain.AllowanceOrigin, status domain.AllowanceStatus) (int64, error) {
	var sum sql.NullInt64
	err := q.QueryRowContext(ctx, `
SELECT COALESCE(SUM(quantity), 0) FROM allowances
WHERE facility_id = ? AND year = ? AND origin = ? AND status = ?`,
		facilityID, year, string(origin), string(status)).Scan(&sum)
	if err != nil {
		return 0, fmt.Errorf("sum allowance by origin/status: %w", err)
	}
	if !sum.Valid {
		return 0, nil
	}
	return sum.Int64, nil
}

// RetireAllowance marks a single allowance record as retired and returns its quantity.
func RetireAllowanceTx(ctx context.Context, q DBTX, id int64) (int64, error) {
	var qty int64
	err := q.QueryRowContext(ctx, `
UPDATE allowances SET status = ? WHERE id = ? AND status = ? RETURNING quantity`,
		string(domain.AllowRetired), id, string(domain.AllowAvailable)).Scan(&qty)
	if err == sql.ErrNoRows {
		return 0, nil // already retired or not available
	}
	if err != nil {
		return 0, fmt.Errorf("retire allowance: %w", err)
	}
	return qty, nil
}

// RetireAvailableUpTo retires available allowance records for a facility/year
// oldest-first until `need` is satisfied. Returns the total retired quantity.
func RetireAvailableUpTo(ctx context.Context, q DBTX, facilityID int64, year int, need int64) (int64, error) {
	if need <= 0 {
		return 0, nil
	}
	rs, err := q.QueryContext(ctx, `
SELECT id, quantity FROM allowances
WHERE facility_id = ? AND year = ? AND status = ? ORDER BY id`, facilityID, year, string(domain.AllowAvailable))
	if err != nil {
		return 0, fmt.Errorf("retire available list: %w", err)
	}
	defer rs.Close()
	type rec struct {
		id  int64
		qty int64
	}
	var recs []rec
	for rs.Next() {
		var r rec
		if err := rs.Scan(&r.id, &r.qty); err != nil {
			return 0, err
		}
		recs = append(recs, r)
	}
	if err := rs.Err(); err != nil {
		return 0, err
	}
	var retired int64
	for _, r := range recs {
		if retired >= need {
			break
		}
		remaining := need - retired
		if r.qty <= remaining {
			if _, err := q.ExecContext(ctx,
				`UPDATE allowances SET status = ? WHERE id = ? AND status = ?`,
				string(domain.AllowRetired), r.id, string(domain.AllowAvailable)); err != nil {
				return retired, fmt.Errorf("retire allowance id %d: %w", r.id, err)
			}
			retired += r.qty
			continue
		}
		// Retire only the required part and keep the remainder available.
		if _, err := q.ExecContext(ctx,
			`UPDATE allowances SET quantity = quantity - ? WHERE id = ? AND status = ?`,
			remaining, r.id, string(domain.AllowAvailable)); err != nil {
			return retired, fmt.Errorf("reduce allowance id %d: %w", r.id, err)
		}
		if _, err := q.ExecContext(ctx, `
INSERT INTO allowances(facility_id, year, origin, quantity, status, created_at)
SELECT facility_id, year, origin, ?, ?, created_at FROM allowances WHERE id = ?`,
			remaining, string(domain.AllowRetired), r.id); err != nil {
			return retired, fmt.Errorf("record partial retirement id %d: %w", r.id, err)
		}
		retired += remaining
	}
	return retired, nil
}

// SetAllowanceStatus updates the status of a single allowance record.
func SetAllowanceStatusTx(ctx context.Context, q DBTX, id int64, status domain.AllowanceStatus) error {
	_, err := q.ExecContext(ctx, `UPDATE allowances SET status = ? WHERE id = ?`, string(status), id)
	if err != nil {
		return fmt.Errorf("set allowance status: %w", err)
	}
	return nil
}

// RestoreRetiredAllocationsTx makes the allocation tranche available again
// when a closed compliance year is reopened. Reconciliation creates retired
// allocation rows (including a separate row for partial retirement); restoring
// those rows lets the year be reconciled exactly once after new activity or
// offset data is applied.
func RestoreRetiredAllocationsTx(ctx context.Context, q DBTX, facilityID int64, year int) error {
	_, err := q.ExecContext(ctx, `
UPDATE allowances SET status = ?
WHERE facility_id = ? AND year = ? AND origin = ? AND status = ?`,
		string(domain.AllowAvailable), facilityID, year,
		string(domain.OriginAllocation), string(domain.AllowRetired))
	if err != nil {
		return fmt.Errorf("restore retired allocations: %w", err)
	}
	return nil
}

// ListAllowanceLedgerReport returns the allowance ledger rows for a facility/year.
func (s *Store) ListAllowanceLedgerReport(ctx context.Context, facilityID int64, year int) ([]domain.AllowanceLedgerRow, error) {
	q := `
SELECT a.facility_id, f.code, a.year, a.origin, a.status, a.quantity
FROM allowances a JOIN facilities f ON f.id = a.facility_id WHERE 1=1`
	var args []any
	if facilityID > 0 {
		q += " AND a.facility_id = ?"
		args = append(args, facilityID)
	}
	if year > 0 {
		q += " AND a.year = ?"
		args = append(args, year)
	}
	q += " ORDER BY a.year, a.id"
	rs, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("allowance ledger report: %w", err)
	}
	defer rs.Close()
	var out []domain.AllowanceLedgerRow
	for rs.Next() {
		var r domain.AllowanceLedgerRow
		var origin, status string
		if err := rs.Scan(&r.FacilityID, &r.FacilityCode, &r.Year, &origin, &status, &r.Quantity); err != nil {
			return nil, err
		}
		r.Origin = domain.AllowanceOrigin(origin)
		r.Status = domain.AllowanceStatus(status)
		out = append(out, r)
	}
	return out, rs.Err()
}
