package verify

import (
	"context"
	"testing"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/store"
)

func vctx() context.Context { return context.Background() }

func vnewStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return st
}

func mustVerifier(t *testing.T, s *Service, code string) int64 {
	t.Helper()
	id, err := s.CreateVerifier(vctx(), &domain.Verifier{Code: code, Name: code, Accreditation: "ISO14065", Active: true})
	if err != nil {
		t.Fatalf("create verifier: %v", err)
	}
	return id
}

// TestStatementLocks verifies a verified statement locks the result.
func TestStatementLocks(t *testing.T) {
	st := vnewStore(t)
	defer st.Close()
	s := New(st)
	vid := mustVerifier(t, s, "V1")
	// facility needed? No — verification_statements has no FK to facilities.
	err := s.Statement(vctx(), &domain.VerificationStatement{
		FacilityID: 1, Year: 2024, VerifierID: vid,
		Status: domain.VerifyVerified, Opinion: "reasonable",
	})
	if err != nil {
		t.Fatalf("statement: %v", err)
	}
	locked, err := s.IsVerified(vctx(), 1, 2024)
	if err != nil {
		t.Fatalf("is verified: %v", err)
	}
	if !locked {
		t.Fatalf("expected locked")
	}
	// Re-verifying (non-withdrawn) is rejected.
	err = s.Statement(vctx(), &domain.VerificationStatement{
		FacilityID: 1, Year: 2024, VerifierID: vid,
		Status: domain.VerifyRejected,
	})
	if err == nil {
		t.Fatalf("expected already-verified error")
	}
}

// TestWithdrawUnlocks verifies withdrawal removes the lock.
func TestWithdrawUnlocks(t *testing.T) {
	st := vnewStore(t)
	defer st.Close()
	s := New(st)
	vid := mustVerifier(t, s, "V2")
	_ = s.Statement(vctx(), &domain.VerificationStatement{
		FacilityID: 2, Year: 2024, VerifierID: vid, Status: domain.VerifyVerified,
	})
	if err := s.Withdraw(vctx(), 2, 2024, "recheck"); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	locked, _ := s.IsVerified(vctx(), 2, 2024)
	if locked {
		t.Fatalf("expected unlocked after withdraw")
	}
}

// TestStatementRejectsInactiveVerifier verifies an inactive verifier is rejected.
func TestStatementRejectsInactiveVerifier(t *testing.T) {
	st := vnewStore(t)
	defer st.Close()
	s := New(st)
	// Create verifier then deactivate via direct store update (no service method).
	id, err := s.CreateVerifier(vctx(), &domain.Verifier{Code: "V3", Name: "V3", Accreditation: "x", Active: false})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	err = s.Statement(vctx(), &domain.VerificationStatement{
		FacilityID: 3, Year: 2024, VerifierID: id, Status: domain.VerifyVerified,
	})
	if err == nil {
		t.Fatalf("expected inactive verifier error")
	}
}

// TestWithdrawNotVerified verifies withdrawing a non-verified result errors.
func TestWithdrawNotVerified(t *testing.T) {
	st := vnewStore(t)
	defer st.Close()
	s := New(st)
	if err := s.Withdraw(vctx(), 99, 2024, ""); err == nil {
		t.Fatalf("expected not-verified error")
	}
}
