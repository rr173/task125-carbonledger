// Package facility manages facility and emission-source registration and
// activity-data entry. Activity entry computes CO2e via the emission engine
// (enforcing the scheme-mandated GWP version) and persists the result. The
// facility package depends on domain, store and emission (no business cycles).
package facility

import (
	"context"
	"fmt"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/emission"
	"task125-carbonledger/internal/scheme"
	"task125-carbonledger/internal/store"
)

// Service registers facilities/sources and records activity data.
type Service struct {
	st *store.Store
}

// New returns a facility Service.
func New(st *store.Store) *Service { return &Service{st: st} }

// Store exposes the underlying store.
func (s *Service) Store() *store.Store { return s.st }

// Create registers a facility, validating scheme and allocation method.
func (s *Service) Create(ctx context.Context, f *domain.Facility) (int64, error) {
	if err := validateNewFacility(f); err != nil {
		return 0, err
	}
	if err := scheme.ValidateFacility(f); err != nil {
		return 0, err
	}
	return s.st.CreateFacility(ctx, f)
}

// Get returns a facility by id.
func (s *Service) Get(ctx context.Context, id int64) (*domain.Facility, error) {
	return s.st.GetFacility(ctx, id)
}

// List returns facilities filtered by scheme/sector.
func (s *Service) List(ctx context.Context, scheme, sector string) ([]domain.Facility, error) {
	return s.st.ListFacilities(ctx, scheme, sector)
}

// UpdateMeta updates mutable facility metadata (name/sector).
func (s *Service) UpdateMeta(ctx context.Context, id int64, name, sector string) error {
	if name == "" {
		return fmt.Errorf("%w: name required", domain.ErrInvariantViolation)
	}
	return s.st.UpdateFacilityMeta(ctx, id, name, sector)
}

// AddSource registers an emission source under a facility, validating scope/gas
// and inheriting the facility's GWP version for non-CO2 gases so emissions are
// always computed under the scheme-mandated version.
func (s *Service) AddSource(ctx context.Context, src *domain.EmissionSource) (int64, error) {
	if src.FacilityID <= 0 {
		return 0, fmt.Errorf("%w: facility_id required", domain.ErrInvariantViolation)
	}
	if !src.Scope.IsValid() {
		return 0, fmt.Errorf("%w: scope %d", domain.ErrInvalidScope, src.Scope)
	}
	if !src.Gas.IsValid() {
		return 0, fmt.Errorf("%w: gas %s", domain.ErrInvalidGas, src.Gas)
	}
	f, err := s.st.GetFacility(ctx, src.FacilityID)
	if err != nil {
		return 0, err
	}
	src.NeedsGWP = src.Gas.NeedsGWP()
	if src.NeedsGWP {
		// Inherit the facility's mandated GWP version so all non-CO2 emissions
		// are normalized under one version. A source declaring a different
		// version would later fail the GWP lookup; we forbid it at registration.
		src.GWPVersion = f.GWPVersion
	}
	return s.st.CreateSource(ctx, src)
}

// ListSources returns the emission sources for a facility.
func (s *Service) ListSources(ctx context.Context, facilityID int64) ([]domain.EmissionSource, error) {
	return s.st.ListSourcesByFacility(ctx, facilityID)
}

// RecordActivity stores activity data for a source/year, computing the CO2e via
// the emission engine. The year must be open (not closed); a closed year is
// rejected. Re-recording overwrites the prior value (idempotent reassessment
// support as long as the year is open).
func (s *Service) RecordActivity(ctx context.Context, sourceID int64, year int, activityValue int64) (*domain.ActivityRecord, error) {
	if year <= 0 {
		return nil, fmt.Errorf("%w: year must be positive", domain.ErrInvariantViolation)
	}
	if activityValue < 0 {
		return nil, fmt.Errorf("%w: activity value must be non-negative", domain.ErrInvariantViolation)
	}
	var rec *domain.ActivityRecord
	err := s.st.InTx(ctx, func(q store.DBTX) error {
		src, err := store.GetSourceTx(ctx, q, sourceID)
		if err != nil {
			return err
		}
		// Closed-year guard: cannot record activity into a closed year.
		cy, err := store.GetComplianceYearTx(ctx, q, src.FacilityID, year)
		if err != nil {
			return err
		}
		if cy != nil && cy.Status.IsClosed() {
			return fmt.Errorf("%w: facility %d year %d", domain.ErrYearClosed, src.FacilityID, year)
		}
		co2e, err := emission.Compute(ctx, q, src, activityValue)
		if err != nil {
			return err
		}
		rec = &domain.ActivityRecord{
			SourceID: sourceID, FacilityID: src.FacilityID, Year: year,
			ActivityValue: activityValue, ComputedEmission: co2e,
		}
		_, err = store.UpsertActivityTx(ctx, q, rec)
		return err
	})
	if err != nil {
		return nil, err
	}
	return rec, nil
}

// ListActivities returns activity records for a source.
func (s *Service) ListActivities(ctx context.Context, sourceID int64) ([]domain.ActivityRecord, error) {
	return s.st.ListActivitiesBySource(ctx, sourceID)
}

// FacilityDetail returns a facility with its allowance summary.
func (s *Service) FacilityDetail(ctx context.Context, id int64) (*domain.FacilityDetail, error) {
	f, err := s.st.GetFacility(ctx, id)
	if err != nil {
		return nil, err
	}
	srcCount, err := s.st.CountSourcesByFacility(ctx, id)
	if err != nil {
		return nil, err
	}
	allowances, err := s.st.ListAllowancesByFacility(ctx, id)
	if err != nil {
		return nil, err
	}
	var total, retired int64
	for _, a := range allowances {
		total += a.Quantity
		if a.Status == domain.AllowRetired {
			retired += a.Quantity
		}
	}
	return &domain.FacilityDetail{Facility: *f, SourceCount: srcCount, TotalAllowance: total, RetiredAllowance: retired}, nil
}

// validateNewFacility checks the facility fields required at registration.
func validateNewFacility(f *domain.Facility) error {
	if f.Code == "" {
		return fmt.Errorf("%w: code required", domain.ErrInvariantViolation)
	}
	if f.Name == "" {
		return fmt.Errorf("%w: name required", domain.ErrInvariantViolation)
	}
	if !f.Scheme.IsValid() {
		return fmt.Errorf("%w: scheme %s", domain.ErrInvalidScheme, f.Scheme)
	}
	if !f.AllocMethod.IsValid() {
		return fmt.Errorf("%w: %s", domain.ErrInvalidAllocationMethod, f.AllocMethod)
	}
	if f.AllocRate < 0 || f.AllocRate > 100 {
		return fmt.Errorf("%w: alloc_rate must be 0..100", domain.ErrInvariantViolation)
	}
	if f.BankCapPct < 0 || f.BankCapPct > 100 {
		return fmt.Errorf("%w: bank_cap_pct must be 0..100", domain.ErrInvariantViolation)
	}
	if f.BorrowTerm < 0 {
		return fmt.Errorf("%w: borrow_term must be non-negative", domain.ErrInvariantViolation)
	}
	if f.GWPVersion == "" {
		return fmt.Errorf("%w: gwp_version required", domain.ErrInvariantViolation)
	}
	return nil
}

// IsValidGas is exported for tests and httpapi to validate gas input without
// importing domain's method set indirectly.
func IsValidGas(g string) bool { return domain.Gas(g).IsValid() }
