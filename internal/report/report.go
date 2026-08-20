// Package report assembles the read-side reports: compliance summary per
// year, emissions trend across years, and the per-facility allowance ledger.
// It depends only on domain + store (read-only), so it never mutates state.
package report

import (
	"context"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/store"
)

// Service builds reports.
type Service struct {
	st *store.Store
}

// New returns a report Service.
func New(st *store.Store) *Service { return &Service{st: st} }

// Store exposes the underlying store.
func (s *Service) Store() *store.Store { return s.st }

// Compliance returns the compliance report for a year (all facilities).
func (s *Service) Compliance(ctx context.Context, year int) ([]domain.ComplianceReportRow, error) {
	return s.st.ListComplianceReport(ctx, year)
}

// EmissionsTrend returns emission results across [from, to].
func (s *Service) EmissionsTrend(ctx context.Context, fromYear, toYear int) ([]domain.EmissionsTrendRow, error) {
	return s.st.ListEmissionTrend(ctx, fromYear, toYear)
}

// AllowanceLedger returns the allowance ledger rows for a facility/year
// (facilityID=0 or year=0 means "all").
func (s *Service) AllowanceLedger(ctx context.Context, facilityID int64, year int) ([]domain.AllowanceLedgerRow, error) {
	return s.st.ListAllowanceLedgerReport(ctx, facilityID, year)
}

// EmissionsByFacilityYear returns the per-scope emission breakdown for a
// facility/year, including a computed total. Returns nil if not assessed.
func (s *Service) EmissionsByFacilityYear(ctx context.Context, facilityID int64, year int) (*domain.EmissionResult, error) {
	return s.st.GetEmissionResult(ctx, facilityID, year)
}
