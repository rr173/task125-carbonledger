// Package verify manages third-party verification of emission results.
// A verification statement attests to a facility/year emission result; a
// verified result is LOCKED: it cannot be reassessed (the verified emissions
// are authoritative). This is the verification-status machine, the counterpart
// to the compliance-year machine. Depends on domain + store.
package verify

import (
	"context"
	"fmt"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/store"
)

// Service manages verifiers and verification statements.
type Service struct {
	st *store.Store
}

// New returns a verify Service.
func New(st *store.Store) *Service { return &Service{st: st} }

// Store exposes the underlying store.
func (s *Service) Store() *store.Store { return s.st }

// CreateVerifier registers an accredited verifier.
func (s *Service) CreateVerifier(ctx context.Context, v *domain.Verifier) (int64, error) {
	if v.Code == "" || v.Name == "" {
		return 0, fmt.Errorf("%w: code and name required", domain.ErrInvariantViolation)
	}
	return s.st.CreateVerifier(ctx, v)
}

// GetVerifier returns a verifier by id.
func (s *Service) GetVerifier(ctx context.Context, id int64) (*domain.Verifier, error) {
	return s.st.GetVerifier(ctx, id)
}

// ListVerifiers returns verifiers, optionally active-only.
func (s *Service) ListVerifiers(ctx context.Context, activeOnly bool) ([]domain.Verifier, error) {
	return s.st.ListVerifiers(ctx, activeOnly)
}

// Statement records a verification statement for a facility/year. The verifier
// must be active. A previously verified result cannot be re-verified to a
// non-verified status (verified is terminal for the lock) unless explicitly
// withdrawn. Returns ErrAlreadyVerified if the result is already verified.
//
// Locking semantics: a verified (status=verified) statement locks the emission
// result from reassessment. Callers (compliance) check IsVerified before
// allowing reassessment.
func (s *Service) Statement(ctx context.Context, vs *domain.VerificationStatement) error {
	if vs.FacilityID <= 0 || vs.Year <= 0 {
		return fmt.Errorf("%w: facility_id and year required", domain.ErrInvariantViolation)
	}
	if !vs.Status.IsValid() {
		return fmt.Errorf("%w: status %s", domain.ErrInvariantViolation, vs.Status)
	}
	return s.st.InTx(ctx, func(q store.DBTX) error {
		// Verifier must exist and be active.
		v, err := store.GetVerifierTx(ctx, q, vs.VerifierID)
		if err != nil {
			return err
		}
		if !v.Active {
			return fmt.Errorf("%w: verifier %d", domain.ErrVerifierInactive, v.ID)
		}
		// Existing statement: if already verified, only withdrawal is allowed
		// (and withdrawal unlocks). Re-verifying to verified again is idempotent-ok.
		existing, err := store.GetVerificationStatementTx(ctx, q, vs.FacilityID, vs.Year)
		if err != nil {
			return err
		}
		if existing != nil && existing.Status.IsLocking() && vs.Status != domain.VerifyWithdrawn {
			return fmt.Errorf("%w: facility %d year %d already verified", domain.ErrAlreadyVerified, vs.FacilityID, vs.Year)
		}
		return store.UpsertVerificationStatementTx(ctx, q, vs)
	})
}

// GetStatement returns the verification statement for a facility/year.
func (s *Service) GetStatement(ctx context.Context, facilityID int64, year int) (*domain.VerificationStatement, error) {
	return s.st.GetVerificationStatement(ctx, facilityID, year)
}

// IsVerified reports whether a facility/year emission result is verified (locked).
func (s *Service) IsVerified(ctx context.Context, facilityID int64, year int) (bool, error) {
	vs, err := s.st.GetVerificationStatement(ctx, facilityID, year)
	if err != nil {
		return false, err
	}
	return vs != nil && vs.Status.IsLocking(), nil
}

// Withdraw removes a verification lock (sets status to withdrawn), allowing
// reassessment. Only the facility owner can withdraw (caller checks).
func (s *Service) Withdraw(ctx context.Context, facilityID int64, year int, note string) error {
	return s.st.InTx(ctx, func(q store.DBTX) error {
		existing, err := store.GetVerificationStatementTx(ctx, q, facilityID, year)
		if err != nil {
			return err
		}
		if existing == nil {
			return fmt.Errorf("%w: facility %d year %d", domain.ErrResultNotVerified, facilityID, year)
		}
		if !existing.Status.IsLocking() {
			return fmt.Errorf("%w: facility %d year %d", domain.ErrResultNotVerified, facilityID, year)
		}
		return store.UpsertVerificationStatementTx(ctx, q, &domain.VerificationStatement{
			FacilityID: facilityID, Year: year, VerifierID: existing.VerifierID,
			Status: domain.VerifyWithdrawn, Opinion: existing.Opinion, Note: note,
		})
	})
}
