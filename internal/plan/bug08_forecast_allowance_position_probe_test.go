package plan

import (
	"testing"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/store"
)

func TestBug08_ForecastIncludesBankedAndBorrowedAllowance(t *testing.T) {
	st := pnewStore(t)
	defer st.Close()
	svc := New(st)
	f := &domain.Facility{Code: "BUG8", Name: "BUG8", Scheme: domain.SchemeETS, Sector: "p", BaselineEmission: 100 * domain.Scale, AllocMethod: domain.AllocGrandfather, AllocRate: 80, BankCapPct: 50, BorrowTerm: 2, GWPVersion: "AR5"}
	fid, err := st.CreateFacility(pctx(), f)
	if err != nil { t.Fatalf("facility: %v", err) }
	if err := st.UpsertEmissionResult(pctx(), &domain.EmissionResult{FacilityID: fid, Year: 2026, TotalCO2e: 10 * domain.Scale}); err != nil { t.Fatalf("emission: %v", err) }
	if err := st.InTx(pctx(), func(q store.DBTX) error {
		for _, a := range []*domain.Allowance{
			{FacilityID: fid, Year: 2026, Origin: domain.OriginAllocation, Quantity: 80 * domain.Scale, Status: domain.AllowAvailable},
			{FacilityID: fid, Year: 2026, Origin: domain.OriginBank, Quantity: 20 * domain.Scale, Status: domain.AllowAvailable},
			{FacilityID: fid, Year: 2026, Origin: domain.OriginBorrow, Quantity: 15 * domain.Scale, Status: domain.AllowAvailable},
		} {
			if _, err := store.CreateAllowanceTx(pctx(), q, a); err != nil { return err }
		}
		return nil
	}); err != nil { t.Fatalf("allowances: %v", err) }
	res, err := svc.Forecast(pctx(), fid, 2026, 1, 0)
	if err != nil { t.Fatalf("forecast: %v", err) }
	if res.Points[0].ProjectedAllowance != 115*domain.Scale {
		t.Fatalf("base projected allowance=%d, want %d including bank and borrow", res.Points[0].ProjectedAllowance, 115*domain.Scale)
	}
}
