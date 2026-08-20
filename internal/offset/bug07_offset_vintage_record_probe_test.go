package offset

import (
	"testing"

	"task125-carbonledger/internal/domain"
)

func TestBug07_RetirementRecordsEachConsumedVintage(t *testing.T) {
	st := onewStore(t)
	defer st.Close()
	svc := New(st)
	f := &domain.Facility{Code: "BUG7-F", Name: "BUG7-F", Scheme: domain.SchemeETS, Sector: "p", BaselineEmission: 1000 * domain.Scale, AllocMethod: domain.AllocGrandfather, AllocRate: 80, BankCapPct: 50, BorrowTerm: 2, GWPVersion: "AR5"}
	fid, err := st.CreateFacility(octx(), f)
	if err != nil { t.Fatalf("facility: %v", err) }
	pid := mustProject(t, svc, "BUG7-P")
	if err := svc.SetProjectStatus(octx(), pid, domain.OffsetActive); err != nil { t.Fatalf("activate: %v", err) }
	if _, err := svc.IssueCredits(octx(), pid, 2023, 50*domain.Scale); err != nil { t.Fatalf("old credit: %v", err) }
	if _, err := svc.IssueCredits(octx(), pid, 2024, 100*domain.Scale); err != nil { t.Fatalf("new credit: %v", err) }
	if _, _, err := svc.RetireAgainstFacility(octx(), pid, fid, 2026, 80*domain.Scale, "split"); err != nil { t.Fatalf("retire: %v", err) }
	rows, err := st.ListOffsetRetirementsByFacilityYear(octx(), fid, 2026)
	if err != nil { t.Fatalf("retirements: %v", err) }
	if len(rows) != 2 || rows[0].Quantity != 50*domain.Scale || rows[1].Quantity != 30*domain.Scale || rows[0].CreditID == rows[1].CreditID {
		t.Fatalf("retirement provenance = %+v, want 50 from old and 30 from new vintage", rows)
	}
}
