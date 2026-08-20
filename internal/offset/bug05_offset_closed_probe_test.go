package offset

import (
	"testing"

	"task125-carbonledger/internal/compliance"
	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/facility"
)

func TestBug05_ClosedYearRejectsOffsetRetirement(t *testing.T) {
	st := onewStore(t)
	defer st.Close()
	fs := facility.New(st)
	cs := compliance.New(st)
	os := New(st)
	f := &domain.Facility{Code: "BUG5", Name: "BUG5", Scheme: domain.SchemeETS, Sector: "power", BaselineEmission: 100 * domain.Scale, AllocMethod: domain.AllocGrandfather, AllocRate: 1, BankCapPct: 0, BorrowTerm: 2, GWPVersion: "AR5", PenaltyPerTon: 1}
	fid, err := fs.Create(octx(), f)
	if err != nil { t.Fatalf("facility: %v", err) }
	src, err := fs.AddSource(octx(), &domain.EmissionSource{FacilityID: fid, Scope: domain.Scope1, Gas: domain.GasCO2, ActivityUnit: "t", EmissionFactor: domain.Scale})
	if err != nil { t.Fatalf("source: %v", err) }
	if _, err := fs.RecordActivity(octx(), src, 2026, 10*domain.Scale); err != nil { t.Fatalf("activity: %v", err) }
	if _, err := cs.Close(octx(), fid, 2026); err != nil { t.Fatalf("close: %v", err) }
	pid := mustProject(t, os, "BUG5-P")
	if err := os.SetProjectStatus(octx(), pid, domain.OffsetActive); err != nil { t.Fatalf("activate: %v", err) }
	if _, err := os.IssueCredits(octx(), pid, 2026, 20*domain.Scale); err != nil { t.Fatalf("issue: %v", err) }
	if _, _, err := os.RetireAgainstFacility(octx(), pid, fid, 2026, 5*domain.Scale, "late"); err == nil {
		t.Fatal("expected closed compliance year to reject offset retirement")
	}
}
