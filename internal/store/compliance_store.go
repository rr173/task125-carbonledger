package store

import (
	"context"
	"database/sql"
	"fmt"

	"task125-carbonledger/internal/domain"
)

// UpsertComplianceYear stores a compliance-year record. Idempotent: reassessing
// or re-reconciling overwrites the prior row.
func UpsertComplianceYearTx(ctx context.Context, q DBTX, c *domain.ComplianceYear) error {
	_, err := q.ExecContext(ctx, `
INSERT INTO compliance_years(year, facility_id, status, available_allowance, total_emission, shortfall, penalty, closed_at)
VALUES(?,?,?,?,?,?,?,?)
ON CONFLICT(year, facility_id) DO UPDATE SET
  status = excluded.status,
  available_allowance = excluded.available_allowance,
  total_emission = excluded.total_emission,
  shortfall = excluded.shortfall,
  penalty = excluded.penalty,
  closed_at = excluded.closed_at`,
		c.Year, c.FacilityID, string(c.Status), c.AvailableAllowance,
		c.TotalEmission, c.Shortfall, c.Penalty, c.ClosedAt)
	if err != nil {
		return fmt.Errorf("upsert compliance year: %w", err)
	}
	return nil
}

// GetComplianceYear returns a (facility, year) compliance record, or nil if none.
func (s *Store) GetComplianceYear(ctx context.Context, facilityID int64, year int) (*domain.ComplianceYear, error) {
	return getComplianceYear(ctx, s.db, facilityID, year)
}

// GetComplianceYearTx returns a compliance year inside a caller's transaction.
func GetComplianceYearTx(ctx context.Context, q DBTX, facilityID int64, year int) (*domain.ComplianceYear, error) {
	return getComplianceYear(ctx, q, facilityID, year)
}

func getComplianceYear(ctx context.Context, q DBTX, facilityID int64, year int) (*domain.ComplianceYear, error) {
	var c domain.ComplianceYear
	var status string
	err := q.QueryRowContext(ctx, `
SELECT year, facility_id, status, available_allowance, total_emission, shortfall, penalty, closed_at
FROM compliance_years WHERE year = ? AND facility_id = ?`, year, facilityID).Scan(
		&c.Year, &c.FacilityID, &status, &c.AvailableAllowance,
		&c.TotalEmission, &c.Shortfall, &c.Penalty, &c.ClosedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get compliance year: %w", err)
	}
	c.Status = domain.YearStatus(status)
	return &c, nil
}

// EnsureComplianceYearOpen creates an open compliance-year record if none exists.
// If one exists, it is returned unchanged. Returns the current record.
func EnsureComplianceYearOpenTx(ctx context.Context, q DBTX, facilityID int64, year int) (*domain.ComplianceYear, error) {
	existing, err := getComplianceYear(ctx, q, facilityID, year)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existing, nil
	}
	c := &domain.ComplianceYear{
		Year: year, FacilityID: facilityID, Status: domain.YearOpen,
	}
	if err := UpsertComplianceYearTx(ctx, q, c); err != nil {
		return nil, err
	}
	return c, nil
}

// ListComplianceYearsByYear returns all facilities' compliance records for a year.
func (s *Store) ListComplianceYearsByYear(ctx context.Context, year int) ([]domain.YearSummaryRow, error) {
	rs, err := s.db.QueryContext(ctx, `
SELECT cy.facility_id, f.code, cy.status, cy.total_emission, cy.available_allowance, cy.shortfall, cy.penalty
FROM compliance_years cy
JOIN facilities f ON f.id = cy.facility_id
WHERE cy.year = ? ORDER BY f.code`, year)
	if err != nil {
		return nil, fmt.Errorf("list compliance years: %w", err)
	}
	defer rs.Close()
	var out []domain.YearSummaryRow
	for rs.Next() {
		var r domain.YearSummaryRow
		if err := rs.Scan(&r.FacilityID, &r.FacilityCode, &r.Status, &r.TotalEmission,
			&r.AvailableAllowance, &r.Shortfall, &r.Penalty); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rs.Err()
}

// ListYears returns the distinct years that have any compliance record, ordered.
func (s *Store) ListYears(ctx context.Context) ([]int, error) {
	rs, err := s.db.QueryContext(ctx, `SELECT DISTINCT year FROM compliance_years ORDER BY year`)
	if err != nil {
		return nil, fmt.Errorf("list years: %w", err)
	}
	defer rs.Close()
	var out []int
	for rs.Next() {
		var y int
		if err := rs.Scan(&y); err != nil {
			return nil, err
		}
		out = append(out, y)
	}
	return out, rs.Err()
}

// HasLaterClosedYear reports whether any later year (strictly > year) for the
// facility is closed. Used to block reopen.
func HasLaterClosedYear(ctx context.Context, q DBTX, facilityID int64, year int) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, `
SELECT COUNT(*) FROM compliance_years
WHERE facility_id = ? AND year > ? AND status IN (?, ?)`,
		facilityID, year, string(domain.YearCompliant), string(domain.YearBreach)).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("has later closed year: %w", err)
	}
	return n > 0, nil
}

// IsYearClosedTx reports whether a facility/year is terminal inside the
// caller's transaction.
func IsYearClosedTx(ctx context.Context, q DBTX, facilityID int64, year int) (bool, error) {
	cy, err := GetComplianceYearTx(ctx, q, facilityID, year)
	if err != nil {
		return false, err
	}
	return cy != nil && cy.Status.IsClosed(), nil
}

// ListComplianceReport returns the compliance report rows for a year.
func (s *Store) ListComplianceReport(ctx context.Context, year int) ([]domain.ComplianceReportRow, error) {
	rs, err := s.db.QueryContext(ctx, `
SELECT cy.facility_id, f.code, cy.year,
  COALESCE(er.scope1, 0), COALESCE(er.scope2, 0), COALESCE(er.scope3, 0), COALESCE(er.total_co2e, 0),
  cy.available_allowance, cy.shortfall, cy.penalty, cy.status
FROM compliance_years cy
JOIN facilities f ON f.id = cy.facility_id
LEFT JOIN emission_results er ON er.facility_id = cy.facility_id AND er.year = cy.year
WHERE cy.year = ? ORDER BY f.code`, year)
	if err != nil {
		return nil, fmt.Errorf("compliance report: %w", err)
	}
	defer rs.Close()
	var out []domain.ComplianceReportRow
	for rs.Next() {
		var r domain.ComplianceReportRow
		if err := rs.Scan(&r.FacilityID, &r.FacilityCode, &r.Year, &r.Scope1, &r.Scope2,
			&r.Scope3, &r.TotalEmission, &r.AvailableAllowance, &r.Shortfall, &r.Penalty, &r.Status); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rs.Err()
}
