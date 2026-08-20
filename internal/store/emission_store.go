package store

import (
	"context"
	"database/sql"
	"fmt"

	"task125-carbonledger/internal/domain"
)

// UpsertEmissionResult stores the aggregated emission result for a facility/year.
// It is idempotent: reassessing a year overwrites the prior result.
func (s *Store) UpsertEmissionResult(ctx context.Context, r *domain.EmissionResult) error {
	return upsertEmissionResult(ctx, s.db, r)
}

// UpsertEmissionResultTx stores an emission result inside a caller's transaction.
func UpsertEmissionResultTx(ctx context.Context, q DBTX, r *domain.EmissionResult) error {
	return upsertEmissionResult(ctx, q, r)
}

func upsertEmissionResult(ctx context.Context, q DBTX, r *domain.EmissionResult) error {
	_, err := q.ExecContext(ctx, `
INSERT INTO emission_results(facility_id, year, scope1, scope2, scope3, total_co2e, computed_at)
VALUES(?,?,?,?,?,?,?)
ON CONFLICT(facility_id, year) DO UPDATE SET
  scope1 = excluded.scope1, scope2 = excluded.scope2, scope3 = excluded.scope3,
  total_co2e = excluded.total_co2e, computed_at = excluded.computed_at`,
		r.FacilityID, r.Year, r.Scope1, r.Scope2, r.Scope3, r.TotalCO2e, nowStamp())
	if err != nil {
		return fmt.Errorf("upsert emission result: %w", err)
	}
	return nil
}

// GetEmissionResult returns the aggregated result for a facility/year.
func (s *Store) GetEmissionResult(ctx context.Context, facilityID int64, year int) (*domain.EmissionResult, error) {
	return getEmissionResult(ctx, s.db, facilityID, year)
}

// GetEmissionResultTx returns an emission result inside a caller's transaction.
func GetEmissionResultTx(ctx context.Context, q DBTX, facilityID int64, year int) (*domain.EmissionResult, error) {
	return getEmissionResult(ctx, q, facilityID, year)
}

func getEmissionResult(ctx context.Context, q DBTX, facilityID int64, year int) (*domain.EmissionResult, error) {
	var r domain.EmissionResult
	err := q.QueryRowContext(ctx, `
SELECT facility_id, year, scope1, scope2, scope3, total_co2e, computed_at
FROM emission_results WHERE facility_id = ? AND year = ?`, facilityID, year).Scan(
		&r.FacilityID, &r.Year, &r.Scope1, &r.Scope2, &r.Scope3, &r.TotalCO2e, &r.ComputedAt)
	if err == sql.ErrNoRows {
		return nil, nil // not assessed yet is not an error here
	}
	if err != nil {
		return nil, fmt.Errorf("get emission result: %w", err)
	}
	return &r, nil
}

// ListEmissionResultsByYear returns all facilities' results for a year.
func (s *Store) ListEmissionResultsByYear(ctx context.Context, year int) ([]domain.EmissionResult, error) {
	rs, err := s.db.QueryContext(ctx, `
SELECT facility_id, year, scope1, scope2, scope3, total_co2e, computed_at
FROM emission_results WHERE year = ? ORDER BY facility_id`, year)
	if err != nil {
		return nil, fmt.Errorf("list emission results: %w", err)
	}
	defer rs.Close()
	var out []domain.EmissionResult
	for rs.Next() {
		var r domain.EmissionResult
		if err := rs.Scan(&r.FacilityID, &r.Year, &r.Scope1, &r.Scope2, &r.Scope3, &r.TotalCO2e, &r.ComputedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rs.Err()
}

// ListEmissionTrend returns emission results across a year range [from, to].
func (s *Store) ListEmissionTrend(ctx context.Context, fromYear, toYear int) ([]domain.EmissionsTrendRow, error) {
	rs, err := s.db.QueryContext(ctx, `
SELECT er.facility_id, f.code, er.year, er.scope1, er.scope2, er.scope3, er.total_co2e
FROM emission_results er
JOIN facilities f ON f.id = er.facility_id
WHERE er.year BETWEEN ? AND ?
ORDER BY er.year, f.code`, fromYear, toYear)
	if err != nil {
		return nil, fmt.Errorf("list emission trend: %w", err)
	}
	defer rs.Close()
	var out []domain.EmissionsTrendRow
	for rs.Next() {
		var r domain.EmissionsTrendRow
		if err := rs.Scan(&r.FacilityID, &r.FacilityCode, &r.Year, &r.Scope1, &r.Scope2, &r.Scope3, &r.TotalCO2e); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rs.Err()
}
