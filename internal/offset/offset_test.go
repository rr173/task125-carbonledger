package offset

import (
	"context"
	"testing"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/store"
)

func octx() context.Context { return context.Background() }

func onewStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return st
}

func mustProject(t *testing.T, s *Service, code string) int64 {
	t.Helper()
	id, err := s.CreateProject(octx(), &domain.OffsetProject{
		RegistryCode: code, Name: code, Methodology: "ACM0001",
		Country: "BR", VintageYear: 2024, Status: domain.OffsetRegistered,
	})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	return id
}

// TestCreateAndIssue verifies a project round-trips and credits issue.
func TestCreateAndIssue(t *testing.T) {
	st := onewStore(t)
	defer st.Close()
	s := New(st)
	pid := mustProject(t, s, "REG-1")
	if err := s.SetProjectStatus(octx(), pid, domain.OffsetActive); err != nil {
		t.Fatalf("activate: %v", err)
	}
	cid, err := s.IssueCredits(octx(), pid, 2024, 500*domain.Scale)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if cid <= 0 {
		t.Fatalf("bad credit id %d", cid)
	}
	credits, err := s.ListCredits(octx(), pid)
	if err != nil {
		t.Fatalf("list credits: %v", err)
	}
	if len(credits) != 1 || credits[0].Available != 500*domain.Scale {
		t.Fatalf("credit = %+v, want 1 credit avail 500000", credits)
	}
}

// TestIssueRejectsSuspended verifies credits cannot be issued to a suspended project.
func TestIssueRejectsSuspended(t *testing.T) {
	st := onewStore(t)
	defer st.Close()
	s := New(st)
	pid := mustProject(t, s, "REG-2")
	if err := s.SetProjectStatus(octx(), pid, domain.OffsetActive); err != nil {
		t.Fatalf("activate: %v", err)
	}
	if err := s.SetProjectStatus(octx(), pid, domain.OffsetSuspended); err != nil {
		t.Fatalf("suspend: %v", err)
	}
	_, err := s.IssueCredits(octx(), pid, 2024, 100*domain.Scale)
	if err == nil {
		t.Fatalf("expected suspended error")
	}
}

// TestRetireAgainstFacility verifies retirement consumes credits oldest-first.
func TestRetireAgainstFacility(t *testing.T) {
	st := onewStore(t)
	defer st.Close()
	s := New(st)
	// Create a facility to retire against.
	f := &domain.Facility{Code: "F1", Name: "F1", Scheme: domain.SchemeETS, Sector: "p",
		BaselineEmission: 1000 * domain.Scale, AllocMethod: domain.AllocGrandfather,
		AllocRate: 80, BankCapPct: 50, BorrowTerm: 2, GWPVersion: "AR5",
		PenaltyPerTon: 40, PenaltyFloor: 0}
	fid, err := st.CreateFacility(octx(), f)
	if err != nil {
		t.Fatalf("create facility: %v", err)
	}
	pid := mustProject(t, s, "REG-3")
	_ = s.SetProjectStatus(octx(), pid, domain.OffsetActive)
	// Issue two vintages: 2023 (older) 300, 2024 (newer) 200.
	if _, err := s.IssueCredits(octx(), pid, 2023, 300*domain.Scale); err != nil {
		t.Fatalf("issue 2023: %v", err)
	}
	if _, err := s.IssueCredits(octx(), pid, 2024, 200*domain.Scale); err != nil {
		t.Fatalf("issue 2024: %v", err)
	}
	// Retire 350: oldest-first consumes all 300 from 2023 + 50 from 2024.
	retired, _, err := s.RetireAgainstFacility(octx(), pid, fid, 2024, 350*domain.Scale, "cover")
	if err != nil {
		t.Fatalf("retire: %v", err)
	}
	if retired != 350*domain.Scale {
		t.Errorf("retired = %d, want %d", retired, 350*domain.Scale)
	}
	// Sum retired should equal 350.
	sum, err := s.SumRetired(octx(), fid, 2024)
	if err != nil {
		t.Fatalf("sum retired: %v", err)
	}
	if sum != 350*domain.Scale {
		t.Errorf("sum retired = %d, want %d", sum, 350*domain.Scale)
	}
	// 2023 credit fully retired; 2024 has 150 left.
	credits, _ := s.ListCredits(octx(), pid)
	got2023 := credits[0].Available
	got2024 := credits[1].Available
	if credits[0].VintageYear > credits[1].VintageYear {
		got2023, got2024 = got2024, got2023
	}
	if got2023 != 0 {
		t.Errorf("2023 available = %d, want 0", got2023)
	}
	if got2024 != 150*domain.Scale {
		t.Errorf("2024 available = %d, want %d", got2024, 150*domain.Scale)
	}
}

// TestRetireInsufficient verifies retiring more than available fails.
func TestRetireInsufficient(t *testing.T) {
	st := onewStore(t)
	defer st.Close()
	s := New(st)
	f := &domain.Facility{Code: "F2", Name: "F2", Scheme: domain.SchemeETS, Sector: "p",
		BaselineEmission: 1000 * domain.Scale, AllocMethod: domain.AllocGrandfather,
		AllocRate: 80, BankCapPct: 50, BorrowTerm: 2, GWPVersion: "AR5"}
	fid, _ := st.CreateFacility(octx(), f)
	pid := mustProject(t, s, "REG-4")
	_ = s.SetProjectStatus(octx(), pid, domain.OffsetActive)
	if _, err := s.IssueCredits(octx(), pid, 2024, 100*domain.Scale); err != nil {
		t.Fatalf("issue: %v", err)
	}
	_, _, err := s.RetireAgainstFacility(octx(), pid, fid, 2024, 500*domain.Scale, "")
	if err == nil {
		t.Fatalf("expected insufficient error")
	}
}
