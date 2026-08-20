package compliance

import (
	"context"
	"testing"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/facility"
	"task125-carbonledger/internal/store"
)

func cctx() context.Context { return context.Background() }

func cnewStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return st
}

func cmustFacility(t *testing.T, fs *facility.Service, code string) *domain.Facility {
	t.Helper()
	f := &domain.Facility{
		Code: code, Name: code, Scheme: domain.SchemeETS, Sector: "power",
		BaselineEmission: 10000 * domain.Scale, AllocMethod: domain.AllocGrandfather,
		AllocRate: 80, BankCapPct: 50, BorrowTerm: 2, GWPVersion: "AR5",
		PenaltyPerTon: 40, PenaltyFloor: 100000,
	}
	id, err := fs.Create(cctx(), f)
	if err != nil {
		t.Fatalf("create facility: %v", err)
	}
	f.ID = id
	return f
}

func addCO2Source(t *testing.T, fs *facility.Service, fac *domain.Facility, ef int64) int64 {
	t.Helper()
	id, err := fs.AddSource(cctx(), &domain.EmissionSource{
		FacilityID: fac.ID, Scope: domain.Scope1, Gas: domain.GasCO2,
		ActivityUnit: "t", EmissionFactor: ef,
	})
	if err != nil {
		t.Fatalf("add source: %v", err)
	}
	return id
}

// TestAssessAllocatesAndComputes verifies assess sums emissions and allocates
// the year's allowance, leaving a surplus when allocation > emission.
func TestAssessAllocatesAndComputes(t *testing.T) {
	st := cnewStore(t)
	defer st.Close()
	fs := facility.New(st)
	s := New(st)
	f := cmustFacility(t, fs, "F1")
	src := addCO2Source(t, fs, f, 2*domain.Scale)
	if _, err := fs.RecordActivity(cctx(), src, 2024, 100*domain.Scale); err != nil {
		t.Fatalf("record: %v", err)
	}
	// emission = 100 × 2 = 200 t. allocation = 10000 × 80% = 8000 t. surplus = 7800.
	res, err := s.Assess(cctx(), f.ID, 2024)
	if err != nil {
		t.Fatalf("assess: %v", err)
	}
	if res.TotalEmission != 200*domain.Scale {
		t.Errorf("emission = %d, want %d", res.TotalEmission, 200*domain.Scale)
	}
	if res.AvailableAllowance != 8000*domain.Scale {
		t.Errorf("available = %d, want %d", res.AvailableAllowance, 8000*domain.Scale)
	}
	if res.Status != string(domain.YearAssessing) {
		t.Errorf("status = %s, want assessing", res.Status)
	}
}

// TestCloseBreachPenalty verifies a shortfall yields breach + penalty = max(
// shortfall×per_ton, floor).
func TestCloseBreachPenalty(t *testing.T) {
	st := cnewStore(t)
	defer st.Close()
	fs := facility.New(st)
	s := New(st)
	// Low allocation so emission exceeds allowance: baseline 100, rate 1% →
	// alloc 1 t; emit 10 t (EF 1, activity 10) → shortfall 9 t.
	f := &domain.Facility{
		Code: "B", Name: "B", Scheme: domain.SchemeETS, Sector: "power",
		BaselineEmission: 100 * domain.Scale, AllocMethod: domain.AllocGrandfather,
		AllocRate: 1, BankCapPct: 0, BorrowTerm: 2, GWPVersion: "AR5",
		PenaltyPerTon: 50, PenaltyFloor: 100000,
	}
	id, err := fs.Create(cctx(), f)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	f.ID = id
	src := addCO2Source(t, fs, f, 1*domain.Scale)
	if _, err := fs.RecordActivity(cctx(), src, 2024, 10*domain.Scale); err != nil {
		t.Fatalf("record: %v", err)
	}
	// emission 10 t, alloc 1 t, shortfall 9 t → penalty = 9 × 50 = 450 < floor 100000 → floor.
	res, err := s.Close(cctx(), f.ID, 2024)
	if err != nil {
		t.Fatalf("close: %v", err)
	}
	if res.Status != string(domain.YearBreach) {
		t.Fatalf("status = %s, want breach", res.Status)
	}
	if res.Penalty != 100000 {
		t.Errorf("penalty = %d, want 100000 (floor)", res.Penalty)
	}
}

// TestCloseCompliant verifies a surplus yields compliant + zero penalty.
func TestCloseCompliant(t *testing.T) {
	st := cnewStore(t)
	defer st.Close()
	fs := facility.New(st)
	s := New(st)
	f := cmustFacility(t, fs, "C")
	src := addCO2Source(t, fs, f, 1*domain.Scale)
	if _, err := fs.RecordActivity(cctx(), src, 2024, 100*domain.Scale); err != nil {
		t.Fatalf("record: %v", err)
	}
	// emission 100 t, alloc 8000 t → compliant.
	res, err := s.Close(cctx(), f.ID, 2024)
	if err != nil {
		t.Fatalf("close: %v", err)
	}
	if res.Status != string(domain.YearCompliant) {
		t.Errorf("status = %s, want compliant", res.Status)
	}
	if res.Penalty != 0 {
		t.Errorf("penalty = %d, want 0", res.Penalty)
	}
}

// TestReopenBlockedByLaterYear verifies reopening a year with a later closed
// year is rejected.
func TestReopenBlockedByLaterYear(t *testing.T) {
	st := cnewStore(t)
	defer st.Close()
	fs := facility.New(st)
	s := New(st)
	f := cmustFacility(t, fs, "D")
	src := addCO2Source(t, fs, f, 1*domain.Scale)
	if _, err := fs.RecordActivity(cctx(), src, 2024, 1*domain.Scale); err != nil {
		t.Fatalf("record: %v", err)
	}
	if _, err := fs.RecordActivity(cctx(), src, 2025, 1*domain.Scale); err != nil {
		t.Fatalf("record 2025: %v", err)
	}
	if _, err := s.Close(cctx(), f.ID, 2024); err != nil {
		t.Fatalf("close 2024: %v", err)
	}
	if _, err := s.Close(cctx(), f.ID, 2025); err != nil {
		t.Fatalf("close 2025: %v", err)
	}
	// Reopen 2024 blocked by 2025.
	if err := s.Reopen(cctx(), f.ID, 2024); err == nil {
		t.Fatalf("expected reopen blocked error")
	}
	// Reopen 2025 ok (no later closed year).
	if err := s.Reopen(cctx(), f.ID, 2025); err != nil {
		t.Fatalf("reopen 2025: %v", err)
	}
}

// TestReopenRevertsToAssessing verifies a reopened year returns to assessing.
func TestReopenRevertsToAssessing(t *testing.T) {
	st := cnewStore(t)
	defer st.Close()
	fs := facility.New(st)
	s := New(st)
	f := cmustFacility(t, fs, "E")
	src := addCO2Source(t, fs, f, 1*domain.Scale)
	if _, err := fs.RecordActivity(cctx(), src, 2024, 1*domain.Scale); err != nil {
		t.Fatalf("record: %v", err)
	}
	if _, err := s.Close(cctx(), f.ID, 2024); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := s.Reopen(cctx(), f.ID, 2024); err != nil {
		t.Fatalf("reopen: %v", err)
	}
	cy, err := st.GetComplianceYear(cctx(), f.ID, 2024)
	if err != nil {
		t.Fatalf("get cy: %v", err)
	}
	if cy.Status != domain.YearAssessing {
		t.Errorf("status = %s, want assessing", cy.Status)
	}
	if cy.Penalty != 0 {
		t.Errorf("penalty = %d, want 0", cy.Penalty)
	}
}

// TestRecordActivityClosedYearRejected verifies recording activity into a
// closed year is rejected (the closed-year boundary).
func TestRecordActivityClosedYearRejected(t *testing.T) {
	st := cnewStore(t)
	defer st.Close()
	fs := facility.New(st)
	s := New(st)
	f := cmustFacility(t, fs, "F")
	src := addCO2Source(t, fs, f, 1*domain.Scale)
	if _, err := fs.RecordActivity(cctx(), src, 2024, 1*domain.Scale); err != nil {
		t.Fatalf("record: %v", err)
	}
	if _, err := s.Close(cctx(), f.ID, 2024); err != nil {
		t.Fatalf("close: %v", err)
	}
	// Now recording into 2024 must fail.
	if _, err := fs.RecordActivity(cctx(), src, 2024, 5*domain.Scale); err == nil {
		t.Fatalf("expected closed-year error")
	}
}
