package store

import (
	"context"
	"database/sql"
	"fmt"

	"task125-carbonledger/internal/domain"
)

// seedGWPTable seeds the built-in GWP coefficient table. Values are the
// well-known AR5/AR4 100-year global-warming-potentials (CO2=1). The table is
// the single source of truth for CO2e normalization: a scheme mandates one
// gwp_version, and every non-CO2 emission must be multiplied by the matching
// GWP. Inserting OR IGNORE makes the seed idempotent across restarts and
// never overwrites a row that a user updated.
func (s *Store) seedGWPTable() error {
	// gas -> {version: value×1000}
	type row struct {
		gas    domain.Gas
		ver    string
		value  int64
	}
	rows := []row{
		{domain.GasCO2, "AR5", domain.Scale * 1},
		{domain.GasCO2, "AR4", domain.Scale * 1},
		{domain.GasCH4, "AR5", domain.Scale * 28},  // 28 (fossil, 100yr)
		{domain.GasCH4, "AR4", domain.Scale * 25},  // 25
		{domain.GasN2O, "AR5", domain.Scale * 265}, // 265
		{domain.GasN2O, "AR4", domain.Scale * 298}, // 298
		{domain.GasHFC, "AR5", domain.Scale * 124},  // HFC-134a ~124 (representative)
		{domain.GasHFC, "AR4", domain.Scale * 1430}, // HFC-134a ~1430
		{domain.GasPFC, "AR5", domain.Scale * 6630},  // CF4 ~6630
		{domain.GasPFC, "AR4", domain.Scale * 7390}, // CF4 ~7390
		{domain.GasSF6, "AR5", domain.Scale * 23500},
		{domain.GasSF6, "AR4", domain.Scale * 22800},
	}
	for _, r := range rows {
		if _, err := s.db.Exec(
			`INSERT OR IGNORE INTO gwp_table(gas, gwp_version, value) VALUES(?, ?, ?)`,
			string(r.gas), r.ver, r.value); err != nil {
			return fmt.Errorf("seed gwp %s/%s: %w", r.gas, r.ver, err)
		}
	}
	return nil
}

// GWPValue returns the ×Scale GWP value for a gas under a version. CO2 always
// returns Scale (1) regardless of version. An unknown gas/version yields
// sql.ErrNoRows so callers can surface ErrGWPVersionMismatch.
func GWPValue(ctx context.Context, q DBTX, gas domain.Gas, version string) (int64, error) {
	if !gas.NeedsGWP() {
		return domain.Scale, nil
	}
	var v int64
	err := q.QueryRowContext(ctx,
		`SELECT value FROM gwp_table WHERE gas = ? AND gwp_version = ?`,
		string(gas), version).Scan(&v)
	if err == nil {
		return v, nil
	}
	if err == sql.ErrNoRows {
		return 0, fmt.Errorf("%w: gas %s not in GWP version %s", domain.ErrGWPVersionMismatch, gas, version)
	}
	return 0, fmt.Errorf("gwp lookup %s/%s: %w", gas, version, err)
}

// ListGWP returns all GWP rows (for admin/debug).
func (s *Store) ListGWP(ctx context.Context) ([]domain.GWPRow, error) {
	rs, err := s.db.QueryContext(ctx,
		`SELECT gas, gwp_version, value FROM gwp_table ORDER BY gwp_version, gas`)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []domain.GWPRow
	for rs.Next() {
		var r domain.GWPRow
		if err := rs.Scan(&r.Gas, &r.GWPVersion, &r.Value); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rs.Err()
}
