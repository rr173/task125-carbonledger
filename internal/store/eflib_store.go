package store

import (
	"context"
	"database/sql"
	"fmt"

	"task125-carbonledger/internal/domain"
)

// --- emission factor library ---

// CreateEF inserts an emission-factor entry. Returns ErrEFSuperseded-wrapped
// error is the caller's responsibility; the store only persists.
func (s *Store) CreateEF(ctx context.Context, e *domain.EFEntry) (int64, error) {
	res, err := s.db.ExecContext(ctx, `
INSERT INTO ef_entries(name, fuel, activity_unit, emission_factor, gas, gwp_version, version, scope, superseded, created_at)
VALUES(?,?,?,?,?,?,?,?,?,?)`,
		e.Name, e.Fuel, e.ActivityUnit, e.EmissionFactor, string(e.Gas),
		e.GWPVersion, e.Version, int(e.Scope), btoi(e.Superseded), nowStamp())
	if err != nil {
		if isUniqueViolation(err) {
			return 0, fmt.Errorf("%w: ef %s/%s", domain.ErrEFNotFound, e.Name, e.Version)
		}
		return 0, fmt.Errorf("insert ef: %w", err)
	}
	id, _ := res.LastInsertId()
	return id, nil
}

// GetEFByNameVersion returns the EF entry for a name+version.
func (s *Store) GetEFByNameVersion(ctx context.Context, name, version string) (*domain.EFEntry, error) {
	var e domain.EFEntry
	var gas string
	var scope, sup int
	err := s.db.QueryRowContext(ctx, `
SELECT id, name, fuel, activity_unit, emission_factor, gas, gwp_version, version, scope, superseded, created_at
FROM ef_entries WHERE name = ? AND version = ?`, name, version).Scan(
		&e.ID, &e.Name, &e.Fuel, &e.ActivityUnit, &e.EmissionFactor, &gas,
		&e.GWPVersion, &e.Version, &scope, &sup, &e.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("%w: %s/%s", domain.ErrEFNotFound, name, version)
	}
	if err != nil {
		return nil, fmt.Errorf("get ef: %w", err)
	}
	e.Gas = domain.Gas(gas)
	e.Scope = domain.Scope(scope)
	e.Superseded = sup != 0
	return &e, nil
}

// GetEFLatestVersion returns the newest non-superseded EF entry for a name.
func (s *Store) GetEFLatestVersion(ctx context.Context, name string) (*domain.EFEntry, error) {
	var e domain.EFEntry
	var gas string
	var scope, sup int
	err := s.db.QueryRowContext(ctx, `
SELECT id, name, fuel, activity_unit, emission_factor, gas, gwp_version, version, scope, superseded, created_at
FROM ef_entries WHERE name = ? AND superseded = 0
ORDER BY id DESC LIMIT 1`, name).Scan(
		&e.ID, &e.Name, &e.Fuel, &e.ActivityUnit, &e.EmissionFactor, &gas,
		&e.GWPVersion, &e.Version, &scope, &sup, &e.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("%w: %s", domain.ErrEFNotFound, name)
	}
	if err != nil {
		return nil, fmt.Errorf("get ef latest: %w", err)
	}
	e.Gas = domain.Gas(gas)
	e.Scope = domain.Scope(scope)
	e.Superseded = sup != 0
	return &e, nil
}

// ListEFs returns all EF entries, optionally filtered by fuel.
func (s *Store) ListEFs(ctx context.Context, fuel string) ([]domain.EFEntry, error) {
	q := `SELECT id, name, fuel, activity_unit, emission_factor, gas, gwp_version, version, scope, superseded, created_at FROM ef_entries`
	var args []any
	if fuel != "" {
		q += " WHERE fuel = ?"
		args = append(args, fuel)
	}
	q += " ORDER BY name, id"
	rs, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list efs: %w", err)
	}
	defer rs.Close()
	var out []domain.EFEntry
	for rs.Next() {
		var e domain.EFEntry
		var gas string
		var scope, sup int
		if err := rs.Scan(&e.ID, &e.Name, &e.Fuel, &e.ActivityUnit, &e.EmissionFactor,
			&gas, &e.GWPVersion, &e.Version, &scope, &sup, &e.CreatedAt); err != nil {
			return nil, err
		}
		e.Gas = domain.Gas(gas)
		e.Scope = domain.Scope(scope)
		e.Superseded = sup != 0
		out = append(out, e)
	}
	return out, rs.Err()
}

// SupersedeEF marks an EF entry superseded (a newer version replaces it).
func (s *Store) SupersedeEF(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE ef_entries SET superseded = 1 WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("supersede ef: %w", err)
	}
	return nil
}
