package store

import (
	"context"
	"database/sql"
	"fmt"

	"task125-carbonledger/internal/domain"
)

// CreateLedgerTx inserts a ledger entry recording one allowance movement.
func CreateLedgerTx(ctx context.Context, q DBTX, e *domain.LedgerEntry) (int64, error) {
	res, err := q.ExecContext(ctx, `
INSERT INTO ledger_entries(facility_id, year, direction, kind, quantity, ref_id, created_at)
VALUES(?,?,?,?,?,?,?)`,
		e.FacilityID, e.Year, string(e.Direction), string(e.Kind), e.Quantity, e.RefID, nowStamp())
	if err != nil {
		return 0, fmt.Errorf("insert ledger: %w", err)
	}
	id, _ := res.LastInsertId()
	return id, nil
}

// ListLedgerByFacilityYear returns the ledger entries for a facility/year.
func ListLedgerByFacilityYear(ctx context.Context, q DBTX, facilityID int64, year int) ([]domain.LedgerEntry, error) {
	rs, err := q.QueryContext(ctx, `
SELECT id, facility_id, year, direction, kind, quantity, ref_id, created_at
FROM ledger_entries WHERE facility_id = ? AND year = ? ORDER BY id`, facilityID, year)
	if err != nil {
		return nil, fmt.Errorf("list ledger: %w", err)
	}
	defer rs.Close()
	var out []domain.LedgerEntry
	for rs.Next() {
		var e domain.LedgerEntry
		var dir, kind string
		if err := rs.Scan(&e.ID, &e.FacilityID, &e.Year, &dir, &kind, &e.Quantity, &e.RefID, &e.CreatedAt); err != nil {
			return nil, err
		}
		e.Direction = domain.LedgerDirection(dir)
		e.Kind = domain.LedgerKind(kind)
		out = append(out, e)
	}
	return out, rs.Err()
}

// ListLedgerByFacility returns all ledger entries for a facility.
func (s *Store) ListLedgerByFacility(ctx context.Context, facilityID int64) ([]domain.LedgerEntry, error) {
	rs, err := s.db.QueryContext(ctx, `
SELECT id, facility_id, year, direction, kind, quantity, ref_id, created_at
FROM ledger_entries WHERE facility_id = ? ORDER BY year, id`, facilityID)
	if err != nil {
		return nil, fmt.Errorf("list ledger by facility: %w", err)
	}
	defer rs.Close()
	var out []domain.LedgerEntry
	for rs.Next() {
		var e domain.LedgerEntry
		var dir, kind string
		if err := rs.Scan(&e.ID, &e.FacilityID, &e.Year, &dir, &kind, &e.Quantity, &e.RefID, &e.CreatedAt); err != nil {
			return nil, err
		}
		e.Direction = domain.LedgerDirection(dir)
		e.Kind = domain.LedgerKind(kind)
		out = append(out, e)
	}
	return out, rs.Err()
}

// SumLedgerByKindDirection returns the net quantity for a facility/year/kind/direction.
func SumLedgerByKindDirection(ctx context.Context, q DBTX, facilityID int64, year int, kind domain.LedgerKind, dir domain.LedgerDirection) (int64, error) {
	var sum sql.NullInt64
	err := q.QueryRowContext(ctx, `
SELECT COALESCE(SUM(quantity), 0) FROM ledger_entries
WHERE facility_id = ? AND year = ? AND kind = ? AND direction = ?`,
		facilityID, year, string(kind), string(dir)).Scan(&sum)
	if err != nil {
		return 0, fmt.Errorf("sum ledger: %w", err)
	}
	if !sum.Valid {
		return 0, nil
	}
	return sum.Int64, nil
}
