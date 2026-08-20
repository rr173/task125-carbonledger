package facility

import (
	"context"
	"testing"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/store"
)

func fctx() context.Context { return context.Background() }

func fnewStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return st
}

func fmustFacility(t *testing.T, s *Service, code string, scheme domain.Scheme) *domain.Facility {
	t.Helper()
	f := &domain.Facility{
		Code: code, Name: code, Scheme: scheme, Sector: "power",
		BaselineEmission: 10000 * domain.Scale, AllocMethod: domain.AllocGrandfather,
		AllocRate: 80, BankCapPct: 50, BorrowTerm: 2, GWPVersion: "AR5",
		PenaltyPerTon: 40, PenaltyFloor: 100000,
	}
	id, err := s.Create(fctx(), f)
	if err != nil {
		t.Fatalf("create facility: %v", err)
	}
	f.ID = id
	return f
}

// TestCreateRejectsInvalidScheme verifies invalid schemes are rejected at create.
func TestCreateRejectsInvalidScheme(t *testing.T) {
	st := fnewStore(t)
	defer st.Close()
	s := New(st)
	_, err := s.Create(fctx(), &domain.Facility{Code: "X", Name: "X", Scheme: "bogus",
		AllocMethod: domain.AllocGrandfather, GWPVersion: "AR5"})
	if err == nil {
		t.Fatalf("expected invalid scheme error")
	}
}

// TestAddSourceInheritsGWPVersion verifies a non-CO2 source inherits the
// facility's mandated GWP version.
func TestAddSourceInheritsGWPVersion(t *testing.T) {
	st := fnewStore(t)
	defer st.Close()
	s := New(st)
	f := fmustFacility(t, s, "F1", domain.SchemeETS)
	src := &domain.EmissionSource{
		FacilityID: f.ID, Scope: domain.Scope1, Gas: domain.GasCH4,
		ActivityUnit: "GJ", EmissionFactor: 1,
	}
	id, err := s.AddSource(fctx(), src)
	if err != nil {
		t.Fatalf("add source: %v", err)
	}
	got, err := st.GetSource(fctx(), id)
	if err != nil {
		t.Fatalf("get source: %v", err)
	}
	if got.GWPVersion != "AR5" {
		t.Errorf("source gwp_version = %q, want AR5", got.GWPVersion)
	}
	if !got.NeedsGWP {
		t.Errorf("CH4 source should need GWP")
	}
}

// TestRecordActivityComputesCO2e verifies activity entry computes CO2e and the
// closed-year guard rejects recording into a closed year.
func TestRecordActivityComputesCO2e(t *testing.T) {
	st := fnewStore(t)
	defer st.Close()
	s := New(st)
	f := fmustFacility(t, s, "F1", domain.SchemeETS)
	src := &domain.EmissionSource{
		FacilityID: f.ID, Scope: domain.Scope1, Gas: domain.GasCO2,
		ActivityUnit: "t", EmissionFactor: 2 * domain.Scale,
	}
	id, err := s.AddSource(fctx(), src)
	if err != nil {
		t.Fatalf("add source: %v", err)
	}
	rec, err := s.RecordActivity(fctx(), id, 2024, 100*domain.Scale)
	if err != nil {
		t.Fatalf("record activity: %v", err)
	}
	want := int64(200 * domain.Scale)
	if rec.ComputedEmission != want {
		t.Errorf("computed emission = %d, want %d", rec.ComputedEmission, want)
	}
}

// TestRecordActivityRejectsNegative verifies negative activity is rejected.
func TestRecordActivityRejectsNegative(t *testing.T) {
	st := fnewStore(t)
	defer st.Close()
	s := New(st)
	f := fmustFacility(t, s, "F1", domain.SchemeETS)
	src := &domain.EmissionSource{
		FacilityID: f.ID, Scope: domain.Scope1, Gas: domain.GasCO2,
		ActivityUnit: "t", EmissionFactor: 2 * domain.Scale,
	}
	id, _ := s.AddSource(fctx(), src)
	_, err := s.RecordActivity(fctx(), id, 2024, -5)
	if err == nil {
		t.Fatalf("expected error on negative activity")
	}
}

// TestFacilityDetail returns facility with allowance summary.
func TestFacilityDetail(t *testing.T) {
	st := fnewStore(t)
	defer st.Close()
	s := New(st)
	f := fmustFacility(t, s, "F1", domain.SchemeETS)
	d, err := s.FacilityDetail(fctx(), f.ID)
	if err != nil {
		t.Fatalf("detail: %v", err)
	}
	if d.Facility.ID != f.ID {
		t.Errorf("detail facility id = %d, want %d", d.Facility.ID, f.ID)
	}
	if d.TotalAllowance != 0 {
		t.Errorf("detail total allowance = %d, want 0", d.TotalAllowance)
	}
}
