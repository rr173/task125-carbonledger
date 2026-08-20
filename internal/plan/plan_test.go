package plan

import (
	"context"
	"testing"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/facility"
	"task125-carbonledger/internal/store"
)

func pctx() context.Context { return context.Background() }

func pnewStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return st
}

// TestScaleGrowth verifies compound growth over years.
func TestScaleGrowth(t *testing.T) {
	// 1000 × 1.1^2 = 1210.
	got := scaleGrowth(1000*domain.Scale, 10, 2)
	want := int64(1210 * domain.Scale)
	if got != want {
		t.Errorf("scaleGrowth = %d, want %d", got, want)
	}
	// 0 years → unchanged.
	if got := scaleGrowth(500*domain.Scale, 10, 0); got != 500*domain.Scale {
		t.Errorf("scaleGrowth year 0 = %d, want %d", got, 500*domain.Scale)
	}
}

// TestForecastProjects verifies the projection produces points + a gap.
func TestForecastProjects(t *testing.T) {
	st := pnewStore(t)
	defer st.Close()
	fs := facility.New(st)
	ps := New(st)
	f := &domain.Facility{Code: "P1", Name: "P1", Scheme: domain.SchemeETS, Sector: "p",
		BaselineEmission: 10000 * domain.Scale, AllocMethod: domain.AllocGrandfather,
		AllocRate: 80, BankCapPct: 50, BorrowTerm: 2, GWPVersion: "AR5"}
	id, err := fs.Create(pctx(), f)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	f.ID = id
	// assess year 2024 via the compliance service to seed an emission result.
	// (use facility to record activity, then the store to upsert a result).
	src, _ := fs.AddSource(pctx(), &domain.EmissionSource{
		FacilityID: f.ID, Scope: domain.Scope1, Gas: domain.GasCO2,
		ActivityUnit: "t", EmissionFactor: domain.Scale,
	})
	if _, err := fs.RecordActivity(pctx(), src, 2024, 100*domain.Scale); err != nil {
		t.Fatalf("record: %v", err)
	}
	// store an emission result so Forecast has a base.
	if err := st.UpsertEmissionResult(pctx(), &domain.EmissionResult{
		FacilityID: f.ID, Year: 2024, Scope1: 100 * domain.Scale, TotalCO2e: 100 * domain.Scale,
	}); err != nil {
		t.Fatalf("upsert result: %v", err)
	}
	res, err := ps.Forecast(pctx(), f.ID, 2024, 3, 5)
	if err != nil {
		t.Fatalf("forecast: %v", err)
	}
	if len(res.Points) != 4 {
		t.Fatalf("expected 4 points, got %d", len(res.Points))
	}
	// base year projection should equal base emission (100 t).
	if res.Points[0].ProjectedEmission != 100*domain.Scale {
		t.Errorf("base projection = %d, want %d", res.Points[0].ProjectedEmission, 100*domain.Scale)
	}
	// with 5% growth and emission > allowance (80% of 10000=8000... no, allowance 8000 > emission 100)
	// so cumulative is positive → on_track.
	if res.Recommendation != "on_track" {
		t.Errorf("recommendation = %s, want on_track", res.Recommendation)
	}
}

// TestSetNetZeroTarget verifies the linear annual reduction is computed.
func TestSetNetZeroTarget(t *testing.T) {
	st := pnewStore(t)
	defer st.Close()
	ps := New(st)
	// facility must exist for FK? netzero_targets has no FK in schema. But we
	// still create one for realism.
	f := &domain.Facility{Code: "N1", Name: "N1", Scheme: domain.SchemeETS, Sector: "p",
		BaselineEmission: 1000 * domain.Scale, AllocMethod: domain.AllocGrandfather,
		AllocRate: 80, BankCapPct: 50, BorrowTerm: 2, GWPVersion: "AR5"}
	id, err := st.CreateFacility(pctx(), f)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	tid, err := ps.SetNetZeroTarget(pctx(), &domain.NetZeroTarget{
		FacilityID: id, BaseYear: 2024, BaseEmission: 1000 * domain.Scale,
		TargetYear: 2034, TargetEmission: 0,
	})
	if err != nil {
		t.Fatalf("set target: %v", err)
	}
	if tid <= 0 {
		t.Fatalf("bad id %d", tid)
	}
	got, err := ps.GetNetZeroTarget(pctx(), id)
	if err != nil {
		t.Fatalf("get target: %v", err)
	}
	// 1000 / 10 = 100 t/year.
	if got.LinearAnnualReduction != 100*domain.Scale {
		t.Errorf("annual reduction = %d, want %d", got.LinearAnnualReduction, 100*domain.Scale)
	}
}

// TestSetNetZeroTargetRejectsBadSpan verifies a non-positive span is rejected.
func TestSetNetZeroTargetRejectsBadSpan(t *testing.T) {
	st := pnewStore(t)
	defer st.Close()
	ps := New(st)
	_, err := ps.SetNetZeroTarget(pctx(), &domain.NetZeroTarget{
		FacilityID: 1, BaseYear: 2030, TargetYear: 2024, BaseEmission: 1000, TargetEmission: 0,
	})
	if err == nil {
		t.Fatalf("expected bad span error")
	}
}
