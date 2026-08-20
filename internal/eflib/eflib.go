// Package eflib manages the emission-factor library: a versioned catalog of
// per-fuel, per-activity emission factors keyed by (name, version). Sources
// can be registered against an EF entry so the whole fleet updates when a
// factor is revised. The package depends on domain + store only.
package eflib

import (
	"context"
	"fmt"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/store"
)

// Service manages emission-factor entries.
type Service struct {
	st *store.Store
}

// New returns an eflib Service.
func New(st *store.Store) *Service { return &Service{st: st} }

// Store exposes the underlying store.
func (s *Service) Store() *store.Store { return s.st }

// Create registers a new EF entry. A duplicate (name, version) is rejected.
func (s *Service) Create(ctx context.Context, e *domain.EFEntry) (int64, error) {
	if err := validateEF(e); err != nil {
		return 0, err
	}
	return s.st.CreateEF(ctx, e)
}

// Get returns an EF entry by name+version.
func (s *Service) Get(ctx context.Context, name, version string) (*domain.EFEntry, error) {
	if name == "" {
		return nil, fmt.Errorf("%w: name required", domain.ErrInvariantViolation)
	}
	e, err := s.st.GetEFByNameVersion(ctx, name, version)
	if err != nil {
		return nil, err
	}
	if e.Superseded {
		return nil, fmt.Errorf("%w: %s/%s", domain.ErrEFSuperseded, name, version)
	}
	return e, nil
}

// Latest returns the newest non-superseded EF entry for a name.
func (s *Service) Latest(ctx context.Context, name string) (*domain.EFEntry, error) {
	return s.st.GetEFLatestVersion(ctx, name)
}

// List returns EF entries, optionally filtered by fuel.
func (s *Service) List(ctx context.Context, fuel string) ([]domain.EFEntry, error) {
	return s.st.ListEFs(ctx, fuel)
}

// Revise creates a new version of an EF entry and marks the previous one
// superseded. This is the factor-revision workflow: a new version supersedes
// the old so future sources pick up the new factor.
func (s *Service) Revise(ctx context.Context, oldName, newVersion string, newFactor int64) (*domain.EFEntry, error) {
	if newFactor < 0 {
		return nil, fmt.Errorf("%w: emission factor must be non-negative", domain.ErrInvariantViolation)
	}
	if newVersion == "" {
		return nil, fmt.Errorf("%w: version required", domain.ErrInvariantViolation)
	}
	if _, err := s.st.GetEFByNameVersion(ctx, oldName, newVersion); err == nil {
		// same name+version exists; reject to avoid silent overwrite.
		return nil, fmt.Errorf("%w: %s/%s already exists", domain.ErrInvariantViolation, oldName, newVersion)
	}
	latest, err := s.st.GetEFLatestVersion(ctx, oldName)
	if err != nil {
		return nil, err
	}
	newE := &domain.EFEntry{
		Name: oldName, Fuel: latest.Fuel, ActivityUnit: latest.ActivityUnit,
		EmissionFactor: newFactor, Gas: latest.Gas, GWPVersion: latest.GWPVersion,
		Version: newVersion, Scope: latest.Scope,
	}
	id, err := s.st.CreateEF(ctx, newE)
	if err != nil {
		return nil, err
	}
	// Supersede the previous latest so lookups resolve to the new one.
	if err := s.st.SupersedeEF(ctx, latest.ID); err != nil {
		return nil, err
	}
	newE.ID = id
	return newE, nil
}

// validateEF checks the fields required at creation.
func validateEF(e *domain.EFEntry) error {
	if e.Name == "" {
		return fmt.Errorf("%w: name required", domain.ErrInvariantViolation)
	}
	if e.Version == "" {
		return fmt.Errorf("%w: version required", domain.ErrInvariantViolation)
	}
	if e.EmissionFactor < 0 {
		return fmt.Errorf("%w: emission factor must be non-negative", domain.ErrInvariantViolation)
	}
	if !e.Gas.IsValid() {
		return fmt.Errorf("%w: gas %s", domain.ErrInvalidGas, e.Gas)
	}
	if !e.Scope.IsValid() {
		return fmt.Errorf("%w: scope %d", domain.ErrInvalidScope, e.Scope)
	}
	return nil
}
