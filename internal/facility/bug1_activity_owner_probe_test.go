package facility

import (
	"testing"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/store"
)

func TestBug01_ActivityStaysWithSourceFacility(t *testing.T) {
	st := fnewStore(t)
	defer st.Close()
	svc := New(st)
	f1 := fmustFacility(t, svc, "BUG1-A", domain.SchemeETS)
	f2 := fmustFacility(t, svc, "BUG1-B", domain.SchemeETS)
	for i := 0; i < 2; i++ {
		if _, err := svc.AddSource(fctx(), &domain.EmissionSource{FacilityID: f1.ID, Scope: domain.Scope1, Gas: domain.GasCO2, ActivityUnit: "t", EmissionFactor: domain.Scale}); err != nil {
			t.Fatalf("seed source: %v", err)
		}
	}
	sourceID, err := svc.AddSource(fctx(), &domain.EmissionSource{FacilityID: f2.ID, Scope: domain.Scope1, Gas: domain.GasCO2, ActivityUnit: "t", EmissionFactor: domain.Scale})
	if err != nil {
		t.Fatalf("add source: %v", err)
	}
	if _, err := svc.RecordActivity(fctx(), sourceID, 2026, 7*domain.Scale); err != nil {
		t.Fatalf("record: %v", err)
	}
	rows, err := store.ListActivitiesByFacilityYear(fctx(), st.DB(), f2.ID, 2026)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(rows) != 1 || rows[0].SourceID != sourceID || rows[0].FacilityID != f2.ID {
		t.Fatalf("activity owner mismatch: %+v, want facility %d source %d", rows, f2.ID, sourceID)
	}
}
