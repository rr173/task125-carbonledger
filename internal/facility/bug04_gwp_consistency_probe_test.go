package facility

import (
	"testing"

	"task125-carbonledger/internal/domain"
)

func TestBug04_FacilityRejectsSchemeGWPOverride(t *testing.T) {
	st := fnewStore(t)
	defer st.Close()
	svc := New(st)
	f := &domain.Facility{
		Code: "BUG4", Name: "BUG4", Scheme: domain.SchemeETS, Sector: "power",
		BaselineEmission: 100 * domain.Scale, AllocMethod: domain.AllocGrandfather,
		AllocRate: 80, BankCapPct: 50, BorrowTerm: 2, GWPVersion: "AR6",
	}
	if _, err := svc.Create(fctx(), f); err == nil {
		t.Fatal("expected facility with a scheme-incompatible GWP version to be rejected")
	}
}
