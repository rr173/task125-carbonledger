package trade

import (
	"context"
	"testing"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/store"
)

func tctx() context.Context { return context.Background() }

func tnewStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return st
}

func tmustFacility(t *testing.T, st *store.Store, code string, scheme domain.Scheme) *domain.Facility {
	t.Helper()
	f := &domain.Facility{
		Code: code, Name: code, Scheme: scheme, Sector: "power",
		BaselineEmission: 10000 * domain.Scale, AllocMethod: domain.AllocGrandfather,
		AllocRate: 80, BankCapPct: 100, BorrowTerm: 2, GWPVersion: "AR5",
		PenaltyPerTon: 40, PenaltyFloor: 100000,
	}
	id, err := st.CreateFacility(tctx(), f)
	if err != nil {
		t.Fatalf("create facility: %v", err)
	}
	f.ID = id
	return f
}

// no-op settle for Create validation tests
func noopSettle(context.Context, store.DBTX, *domain.Facility, *domain.Facility, int, int64, int64) error {
	return nil
}

// TestCreateRejectsSelfTrade verifies a trade where buyer==seller is rejected.
func TestCreateRejectsSelfTrade(t *testing.T) {
	st := tnewStore(t)
	defer st.Close()
	f := tmustFacility(t, st, "S1", domain.SchemeETS)
	s := New(st, noopSettle)
	_, err := s.Create(tctx(), f.ID, f.ID, 2024, 100, 10)
	if err == nil {
		t.Fatalf("expected self-trade error")
	}
}

// TestCreateRejectsCrossScheme verifies cross-scheme trades are rejected at create.
func TestCreateRejectsCrossScheme(t *testing.T) {
	st := tnewStore(t)
	defer st.Close()
	f1 := tmustFacility(t, st, "S1", domain.SchemeETS)
	f2 := tmustFacility(t, st, "S2", domain.SchemeVCS)
	s := New(st, noopSettle)
	_, err := s.Create(tctx(), f1.ID, f2.ID, 2024, 100, 10)
	if err == nil {
		t.Fatalf("expected cross-scheme error")
	}
}

// TestCreateNegativeQty verifies negative qty is rejected.
func TestCreateNegativeQty(t *testing.T) {
	st := tnewStore(t)
	defer st.Close()
	f1 := tmustFacility(t, st, "S1", domain.SchemeETS)
	f2 := tmustFacility(t, st, "S2", domain.SchemeETS)
	s := New(st, noopSettle)
	_, err := s.Create(tctx(), f1.ID, f2.ID, 2024, -1, 10)
	if err == nil {
		t.Fatalf("expected negative qty error")
	}
}
