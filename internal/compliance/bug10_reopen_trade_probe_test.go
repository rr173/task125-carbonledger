package compliance

import (
	"testing"

	"task125-carbonledger/internal/allowance"
	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/facility"
	"task125-carbonledger/internal/store"
	"task125-carbonledger/internal/trade"
)

func TestBug10_ReopenDoesNotRestoreTradedAllocation(t *testing.T) {
	st := cnewStore(t)
	defer st.Close()
	fs := facility.New(st)
	allow := allowance.New(st)
	ts := trade.New(st, allow.TradeSettle)
	seller := &domain.Facility{Code: "BUG10-S", Name: "BUG10-S", Scheme: domain.SchemeETS, Sector: "p", BaselineEmission: 100 * domain.Scale, AllocMethod: domain.AllocGrandfather, AllocRate: 80, BankCapPct: 50, BorrowTerm: 2, GWPVersion: "AR5"}
	buyer := &domain.Facility{Code: "BUG10-B", Name: "BUG10-B", Scheme: domain.SchemeETS, Sector: "p", BaselineEmission: 100 * domain.Scale, AllocMethod: domain.AllocGrandfather, AllocRate: 80, BankCapPct: 50, BorrowTerm: 2, GWPVersion: "AR5"}
	seller.ID, _ = fs.Create(cctx(), seller)
	buyer.ID, _ = fs.Create(cctx(), buyer)
	if err := st.InTx(cctx(), func(q store.DBTX) error { _, err := allow.Allocate(cctx(), q, seller.ID, 2026, 80*domain.Scale, 0); return err }); err != nil { t.Fatalf("allocate: %v", err) }
	tid, err := ts.Create(cctx(), buyer.ID, seller.ID, 2026, 30*domain.Scale, 1)
	if err != nil { t.Fatalf("trade create: %v", err) }
	if err := ts.Settle(cctx(), tid); err != nil { t.Fatalf("settle: %v", err) }
	cs := New(st)
	if _, err := cs.Close(cctx(), seller.ID, 2026); err != nil { t.Fatalf("close: %v", err) }
	if err := cs.Reopen(cctx(), seller.ID, 2026); err != nil { t.Fatalf("reopen: %v", err) }
	avail, err := store.SumAvailableAllowance(cctx(), st.DB(), seller.ID, 2026)
	if err != nil { t.Fatalf("available: %v", err) }
	if avail != 50*domain.Scale { t.Fatalf("reopened seller allowance=%d, want %d after trade", avail, 50*domain.Scale) }
}
