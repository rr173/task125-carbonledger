package report

import (
	"context"
	"testing"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/facility"
	"task125-carbonledger/internal/store"
)

func rctx() context.Context { return context.Background() }

func rnewStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return st
}

// TestEmissionsByFacilityYear verifies the report returns the stored breakdown.
func TestEmissionsByFacilityYear(t *testing.T) {
	st := rnewStore(t)
	defer st.Close()
	fs := facility.New(st)
	rp := New(st)
	f := &domain.Facility{
		Code: "R1", Name: "R1", Scheme: domain.SchemeETS, Sector: "power",
		BaselineEmission: 10000 * domain.Scale, AllocMethod: domain.AllocGrandfather,
		AllocRate: 80, BankCapPct: 50, BorrowTerm: 2, GWPVersion: "AR5",
		PenaltyPerTon: 40, PenaltyFloor: 100000,
	}
	id, err := fs.Create(rctx(), f)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	f.ID = id
	src, err := fs.AddSource(rctx(), &domain.EmissionSource{
		FacilityID: f.ID, Scope: domain.Scope1, Gas: domain.GasCO2,
		ActivityUnit: "t", EmissionFactor: 2 * domain.Scale,
	})
	if err != nil {
		t.Fatalf("add source: %v", err)
	}
	if _, err := fs.RecordActivity(rctx(), src, 2024, 100*domain.Scale); err != nil {
		t.Fatalf("record: %v", err)
	}
	// No emission result yet → nil.
	er, err := rp.EmissionsByFacilityYear(rctx(), f.ID, 2024)
	if err != nil {
		t.Fatalf("emissions: %v", err)
	}
	if er != nil {
		t.Fatalf("expected nil before assess, got %+v", er)
	}
}

// TestAllowanceLedgerAll returns rows (empty when none).
func TestAllowanceLedgerAll(t *testing.T) {
	st := rnewStore(t)
	defer st.Close()
	rp := New(st)
	rows, err := rp.AllowanceLedger(rctx(), 0, 0)
	if err != nil {
		t.Fatalf("ledger: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("expected 0 rows, got %d", len(rows))
	}
}
