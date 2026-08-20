package scheme

import (
	"testing"

	"task125-carbonledger/internal/domain"
)

// TestApplyDefaults verifies scheme defaults fill a facility's unset fields.
func TestApplyDefaults(t *testing.T) {
	s := New(nil) // no store needed for pure config ops
	f := &domain.Facility{Code: "F", Name: "F", Scheme: domain.SchemeETS,
		AllocMethod: domain.AllocGrandfather, BaselineEmission: 1000 * domain.Scale}
	if err := s.ApplyDefaults(f); err != nil {
		t.Fatalf("apply defaults: %v", err)
	}
	if f.GWPVersion != "AR5" {
		t.Errorf("gwp = %s, want AR5", f.GWPVersion)
	}
	if f.BankCapPct != 30 {
		t.Errorf("bank_cap = %d, want 30", f.BankCapPct)
	}
	if f.BorrowTerm != 2 {
		t.Errorf("borrow_term = %d, want 2", f.BorrowTerm)
	}
	if f.AllocRate != 80 {
		t.Errorf("alloc_rate = %d, want 80", f.AllocRate)
	}
	if f.PenaltyPerTon != 4000 {
		t.Errorf("penalty_per_ton = %d, want 4000", f.PenaltyPerTon)
	}
}

// TestPenaltyTiered verifies the ETS tiered penalty: first 1000 t at 4000,
// above at 8000.
func TestPenaltyTiered(t *testing.T) {
	s := New(nil)
	// 1500 t shortfall: 1000 × 4000 + 500 × 8000 = 4_000_000 + 4_000_000 = 8_000_000.
	p, err := s.Penalty(domain.SchemeETS, 1500, 0)
	if err != nil {
		t.Fatalf("penalty: %v", err)
	}
	want := int64(8_000_000)
	if p != want {
		t.Errorf("penalty = %d, want %d", p, want)
	}
	// 500 t (within first tier): 500 × 4000 = 2_000_000.
	p, _ = s.Penalty(domain.SchemeETS, 500, 0)
	if p != 2_000_000 {
		t.Errorf("penalty = %d, want 2_000_000", p)
	}
	// floor applied.
	p, _ = s.Penalty(domain.SchemeETS, 1, 100_000_000)
	if p != 100_000_000 {
		t.Errorf("penalty floor = %d, want 100_000_000", p)
	}
	// no shortfall → 0.
	p, _ = s.Penalty(domain.SchemeETS, 0, 0)
	if p != 0 {
		t.Errorf("penalty no shortfall = %d, want 0", p)
	}
}

// TestPenaltyVoluntaryNoPenalty verifies VCS (voluntary) yields 0 statutory penalty.
func TestPenaltyVoluntaryNoPenalty(t *testing.T) {
	s := New(nil)
	p, err := s.Penalty(domain.SchemeVCS, 5000, 0)
	if err != nil {
		t.Fatalf("penalty: %v", err)
	}
	if p != 0 {
		t.Errorf("voluntary penalty = %d, want 0", p)
	}
}

// TestEnsureSchemeConsistent verifies a mismatched GWP version is rejected.
func TestEnsureSchemeConsistent(t *testing.T) {
	s := New(nil)
	f := &domain.Facility{Code: "F", Scheme: domain.SchemeETS, GWPVersion: "AR4"}
	if err := s.EnsureSchemeConsistent(f); err == nil {
		t.Fatalf("expected GWP version mismatch error")
	}
	// empty version is allowed (will be filled by ApplyDefaults).
	f.GWPVersion = ""
	if err := s.EnsureSchemeConsistent(f); err != nil {
		t.Fatalf("unexpected error for empty version: %v", err)
	}
}

// TestUnknownScheme rejects an unknown scheme.
func TestUnknownScheme(t *testing.T) {
	s := New(nil)
	if _, err := s.Config(domain.Scheme("bogus")); err == nil {
		t.Fatalf("expected unknown scheme error")
	}
}
