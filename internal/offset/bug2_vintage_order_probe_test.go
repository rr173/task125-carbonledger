package offset

import (
	"testing"

	"task125-carbonledger/internal/domain"
)

func TestBug02_RetirementConsumesOldestVintageFirst(t *testing.T) {
	st := onewStore(t)
	defer st.Close()
	svc := New(st)
	f := &domain.Facility{Code: "BUG2-F", Name: "BUG2-F", Scheme: domain.SchemeETS, Sector: "p", BaselineEmission: 1000 * domain.Scale, AllocMethod: domain.AllocGrandfather, AllocRate: 80, BankCapPct: 50, BorrowTerm: 2, GWPVersion: "AR5"}
	fid, err := st.CreateFacility(octx(), f)
	if err != nil { t.Fatalf("facility: %v", err) }
	pid := mustProject(t, svc, "BUG2-P")
	if err := svc.SetProjectStatus(octx(), pid, domain.OffsetActive); err != nil { t.Fatalf("activate: %v", err) }
	if _, err := svc.IssueCredits(octx(), pid, 2023, 300*domain.Scale); err != nil { t.Fatalf("old vintage: %v", err) }
	if _, err := svc.IssueCredits(octx(), pid, 2024, 300*domain.Scale); err != nil { t.Fatalf("new vintage: %v", err) }
	if _, _, err := svc.RetireAgainstFacility(octx(), pid, fid, 2025, 100*domain.Scale, "compliance"); err != nil { t.Fatalf("retire: %v", err) }
	credits, err := svc.ListCredits(octx(), pid)
	if err != nil { t.Fatalf("list: %v", err) }
	if len(credits) != 2 || credits[0].VintageYear != 2023 || credits[0].Available != 200*domain.Scale || credits[1].VintageYear != 2024 || credits[1].Available != 300*domain.Scale {
		t.Fatalf("vintage order or balance wrong: %+v", credits)
	}
}
