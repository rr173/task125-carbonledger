package store

import (
	"context"
	"database/sql"
	"fmt"

	"task125-carbonledger/internal/domain"
)

// CreateSource inserts an emission source.
func (s *Store) CreateSource(ctx context.Context, src *domain.EmissionSource) (int64, error) {
	res, err := s.db.ExecContext(ctx, `
INSERT INTO emission_sources(facility_id, scope, gas, activity_unit, emission_factor, needs_gwp, gwp_version, created_at)
VALUES(?,?,?,?,?,?,?,?)`,
		src.FacilityID, int(src.Scope), string(src.Gas), src.ActivityUnit,
		src.EmissionFactor, btoi(src.NeedsGWP), src.GWPVersion, nowStamp())
	if err != nil {
		return 0, fmt.Errorf("insert source: %w", err)
	}
	id, _ := res.LastInsertId()
	return id, nil
}

// CreateSourceTx inserts an emission source inside a caller's transaction.
func CreateSourceTx(ctx context.Context, q DBTX, src *domain.EmissionSource) (int64, error) {
	res, err := q.ExecContext(ctx, `
INSERT INTO emission_sources(facility_id, scope, gas, activity_unit, emission_factor, needs_gwp, gwp_version, created_at)
VALUES(?,?,?,?,?,?,?,?)`,
		src.FacilityID, int(src.Scope), string(src.Gas), src.ActivityUnit,
		src.EmissionFactor, btoi(src.NeedsGWP), src.GWPVersion, nowStamp())
	if err != nil {
		return 0, fmt.Errorf("insert source: %w", err)
	}
	id, _ := res.LastInsertId()
	return id, nil
}

// GetSource returns an emission source by id.
func (s *Store) GetSource(ctx context.Context, id int64) (*domain.EmissionSource, error) {
	return getSource(ctx, s.db, id)
}

// GetSourceTx returns an emission source inside a caller's transaction.
func GetSourceTx(ctx context.Context, q DBTX, id int64) (*domain.EmissionSource, error) {
	return getSource(ctx, q, id)
}

func getSource(ctx context.Context, q DBTX, id int64) (*domain.EmissionSource, error) {
	var src domain.EmissionSource
	var scope int
	var gas string
	var ng int
	err := q.QueryRowContext(ctx, `
SELECT id, facility_id, scope, gas, activity_unit, emission_factor, needs_gwp, gwp_version, created_at
FROM emission_sources WHERE id = ?`, id).Scan(
		&src.ID, &src.FacilityID, &scope, &gas, &src.ActivityUnit,
		&src.EmissionFactor, &ng, &src.GWPVersion, &src.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("%w: id %d", domain.ErrSourceNotFound, id)
	}
	if err != nil {
		return nil, fmt.Errorf("get source: %w", err)
	}
	src.Scope = domain.Scope(scope)
	src.Gas = domain.Gas(gas)
	src.NeedsGWP = ng != 0
	return &src, nil
}

// ListSourcesByFacility returns all sources for a facility.
func (s *Store) ListSourcesByFacility(ctx context.Context, facilityID int64) ([]domain.EmissionSource, error) {
	rs, err := s.db.QueryContext(ctx, `
SELECT id, facility_id, scope, gas, activity_unit, emission_factor, needs_gwp, gwp_version, created_at
FROM emission_sources WHERE facility_id = ? ORDER BY id`, facilityID)
	if err != nil {
		return nil, fmt.Errorf("list sources: %w", err)
	}
	defer rs.Close()
	var out []domain.EmissionSource
	for rs.Next() {
		var src domain.EmissionSource
		var scope int
		var gas string
		var ng int
		if err := rs.Scan(&src.ID, &src.FacilityID, &scope, &gas, &src.ActivityUnit,
			&src.EmissionFactor, &ng, &src.GWPVersion, &src.CreatedAt); err != nil {
			return nil, err
		}
		src.Scope = domain.Scope(scope)
		src.Gas = domain.Gas(gas)
		src.NeedsGWP = ng != 0
		out = append(out, src)
	}
	return out, rs.Err()
}

// CountSourcesByFacility returns the source count for a facility.
func (s *Store) CountSourcesByFacility(ctx context.Context, facilityID int64) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM emission_sources WHERE facility_id = ?`, facilityID).Scan(&n)
	return n, err
}

// btoi converts a bool to the integer used in SQLite (0/1).
func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}
