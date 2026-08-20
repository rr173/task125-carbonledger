package compliance

import (
	"testing"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/facility"
)

func TestBug03_ReopenRestoresPartiallyRetiredAllocation(t *testing.T) {
	st := cnewStore(t)
	defer st.Close()
	fs := facility.New(st)
	svc := New(st)
	f := &domain.Facility{Code: "BUG3", Name: "BUG3", Scheme: domain.SchemeETS, Sector: "power", BaselineEmission: 100 * domain.Scale, AllocMethod: domain.AllocGrandfather, AllocRate: 80, BankCapPct: 50, BorrowTerm: 2, GWPVersion: "AR5", PenaltyPerTon: 1}
	id, err := fs.Create(cctx(), f)
	if err != nil { t.Fatalf("facility: %v", err) }
	f.ID = id
	src := addCO2Source(t, fs, f, domain.Scale)
	if _, err := fs.RecordActivity(cctx(), src, 2026, 40*domain.Scale); err != nil { t.Fatalf("activity: %v", err) }
	if _, err := svc.Close(cctx(), f.ID, 2026); err != nil { t.Fatalf("close: %v", err) }
	if err := svc.Reopen(cctx(), f.ID, 2026); err != nil { t.Fatalf("reopen: %v", err) }
	cy, err := st.GetComplianceYear(cctx(), f.ID, 2026)
	if err != nil { t.Fatalf("year: %v", err) }
	if cy.AvailableAllowance != 80*domain.Scale || cy.Shortfall != -40*domain.Scale {
		t.Fatalf("reopened balance = available %d shortfall %d, want 80000/-40000", cy.AvailableAllowance, cy.Shortfall)
	}
}
