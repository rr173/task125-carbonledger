package trade

import (
	"testing"

	"task125-carbonledger/internal/compliance"
	"task125-carbonledger/internal/domain"
)

func TestBug06_ClosedYearRejectsNewTrade(t *testing.T) {
	st := tnewStore(t)
	defer st.Close()
	buyer := tmustFacility(t, st, "BUG6-B", domain.SchemeETS)
	seller := tmustFacility(t, st, "BUG6-S", domain.SchemeETS)
	cs := compliance.New(st)
	if _, err := cs.Close(tctx(), seller.ID, 2026); err != nil { t.Fatalf("close seller: %v", err) }
	svc := New(st, noopSettle)
	if _, err := svc.Create(tctx(), buyer.ID, seller.ID, 2026, 10*domain.Scale, 1); err == nil {
		t.Fatal("expected a new trade for a closed compliance year to be rejected")
	}
}
