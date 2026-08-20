package allowance

import (
	"context"
	"testing"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/store"
)

func ctx() context.Context { return context.Background() }

func newStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return st
}

func mustFacility(t *testing.T, st *store.Store, code string, bankCap, borrowTerm int, scheme domain.Scheme) *domain.Facility {
	t.Helper()
	f := &domain.Facility{
		Code: code, Name: code, Scheme: scheme, Sector: "power",
		BaselineEmission: 10000 * domain.Scale, AllocMethod: domain.AllocGrandfather,
		AllocRate: 80, BankCapPct: bankCap, BorrowTerm: borrowTerm, GWPVersion: "AR5",
		PenaltyPerTon: 40, PenaltyFloor: 100000,
	}
	id, err := st.CreateFacility(ctx(), f)
	if err != nil {
		t.Fatalf("create facility: %v", err)
	}
	f.ID = id
	return f
}

// TestBankAppliesCap verifies that banking surplus is capped by the facility's
// bank_cap_pct of the prior-year allocation, and the over-cap portion is forfeit.
func TestBankAppliesCap(t *testing.T) {
	st := newStore(t)
	defer st.Close()
	f := mustFacility(t, st, "F1", 30, 3, domain.SchemeETS)
	svc := New(st)

	// Allocate 8000 ×Scale to year 1, then bank 5000 ×Scale to year 2.
	// priorYearAllocation = 8000 ×Scale → cap = floor(8000 × 30%) = 2400.
	var banked, forfeit int64
	err := st.InTx(ctx(), func(q store.DBTX) error {
		if _, err := svc.Allocate(ctx(), q, f.ID, 1, 8000*domain.Scale, 0); err != nil {
			return err
		}
		var e error
		banked, forfeit, e = svc.Bank(ctx(), q, f, 1, 2, 5000*domain.Scale, 8000*domain.Scale)
		return e
	})
	if err != nil {
		t.Fatalf("InTx: %v", err)
	}
	// qty=5000 → cap 2400 → banked 2400, forfeit 2600.
	if banked != 2400*domain.Scale {
		t.Errorf("banked = %d, want %d", banked, 2400*domain.Scale)
	}
	if forfeit != 2600*domain.Scale {
		t.Errorf("forfeit = %d, want %d", forfeit, 2600*domain.Scale)
	}
	// Year 2 available should be exactly the banked amount.
	avail, err := svc.Available(ctx(), st.DB(), f.ID, 2)
	if err != nil {
		t.Fatalf("avail: %v", err)
	}
	if avail != 2400*domain.Scale {
		t.Errorf("year2 available = %d, want %d", avail, 2400*domain.Scale)
	}
}

// TestBorrowRepayChronological verifies that borrowed allowance creates a
// repayment obligation that is repaid oldest-first from later surplus, and a
// later borrow is untouched while an older one is still outstanding.
func TestBorrowRepayChronological(t *testing.T) {
	st := newStore(t)
	defer st.Close()
	f := mustFacility(t, st, "F2", 100, 2, domain.SchemeETS)
	svc := New(st)

	// Borrow 3000 in year 1 (due year 3). Borrow 2000 in year 2 (due year 4).
	err := st.InTx(ctx(), func(q store.DBTX) error {
		if _, err := svc.Borrow(ctx(), q, f, 1, 3000*domain.Scale); err != nil {
			return err
		}
		if _, err := svc.Borrow(ctx(), q, f, 2, 2000*domain.Scale); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatalf("borrow: %v", err)
	}
	// Repay 2500 from year-3 surplus: oldest (year1 borrow, due year3) repaid
	// 2500 of its 3000; remaining 500 still outstanding.
	var repaid int64
	err = st.InTx(ctx(), func(q store.DBTX) error {
		var e error
		repaid, e = svc.RepayFromSurplus(ctx(), q, f.ID, 3, 2500*domain.Scale)
		return e
	})
	if err != nil {
		t.Fatalf("repay: %v", err)
	}
	if repaid != 2500*domain.Scale {
		t.Fatalf("repaid = %d, want %d", repaid, 2500*domain.Scale)
	}
	obs, err := st.ListAllBorrowByFacility(ctx(), f.ID)
	if err != nil {
		t.Fatalf("list borrow: %v", err)
	}
	if len(obs) != 2 {
		t.Fatalf("expected 2 obligations, got %d", len(obs))
	}
	var y1, y2 *domain.BorrowObligation
	for i := range obs {
		if obs[i].BorrowYear == 1 {
			y1 = &obs[i]
		}
		if obs[i].BorrowYear == 2 {
			y2 = &obs[i]
		}
	}
	if y1 == nil || y2 == nil {
		t.Fatalf("missing obligations: y1=%v y2=%v", y1, y2)
	}
	if y1.Repaid != 2500*domain.Scale || y1.Status != domain.BorrowOutstanding {
		t.Errorf("y1 repaid=%d status=%v, want 2500 outstanding", y1.Repaid, y1.Status)
	}
	if y2.Repaid != 0 {
		t.Errorf("y2 repaid=%d, want 0 (later obligation untouched)", y2.Repaid)
	}
}

// TestTradeSettleRejectsCrossScheme verifies cross-scheme trades are rejected.
func TestTradeSettleRejectsCrossScheme(t *testing.T) {
	st := newStore(t)
	defer st.Close()
	f1 := mustFacility(t, st, "F3", 100, 3, domain.SchemeETS)
	f2 := mustFacility(t, st, "F4", 100, 3, domain.SchemeVCS)
	svc := New(st)
	err := st.InTx(ctx(), func(q store.DBTX) error {
		return svc.TradeSettle(ctx(), q, f1, f2, 1, 100*domain.Scale, 1)
	})
	if err == nil {
		t.Fatalf("expected cross-scheme trade error")
	}
}
