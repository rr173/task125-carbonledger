package emission

import (
	"testing"

	"task125-carbonledger/internal/domain"
)

func TestRoundDiv(t *testing.T) {
	cases := []struct{ a, b, want int64 }{
		{10, 4, 3},   // 2.5 → 3 (half up for positive)
		{14, 10, 1},  // 1.4 → 1
		{15, 10, 2},  // 1.5 → 2
		{5, 10, 1},   // 0.5 → 1
		{0, 7, 0},
		{9, 1, 9},
		{-5, 10, -1}, // -0.5 → -1 (half down for negative → symmetric)
	}
	for _, c := range cases {
		got := domain.RoundDiv(c.a, c.b)
		if got != c.want {
			t.Errorf("RoundDiv(%d,%d) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestComputeCO2(t *testing.T) {
	// CO2 source: EF = 2 tCO2e/unit (×Scale), activity = 100 units (×Scale).
	src := &domain.EmissionSource{
		Scope: domain.Scope1, Gas: domain.GasCO2,
		EmissionFactor: 2 * domain.Scale, NeedsGWP: false,
	}
	st := openMemDB(t)
	defer st.Close()
	got, err := Compute(testCtx(), st.DB(), src, 100*domain.Scale)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	want := int64(200 * domain.Scale) // 100 × 2
	if got != want {
		t.Errorf("CO2 emission = %d, want %d", got, want)
	}
}

func TestComputeCH4(t *testing.T) {
	// CH4 source: EF = 0.001 t CH4/unit (×Scale = 1), activity = 1000 units (×Scale).
	// GWP AR5 CH4 = 28. CO2e = 1000 × 0.001 × 28 = 28 tCO2e.
	src := &domain.EmissionSource{
		Scope: domain.Scope1, Gas: domain.GasCH4,
		EmissionFactor: 1, NeedsGWP: true, GWPVersion: "AR5",
	}
	st := openMemDB(t)
	defer st.Close()
	got, err := Compute(testCtx(), st.DB(), src, 1000*domain.Scale)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	want := int64(28 * domain.Scale)
	if got != want {
		t.Errorf("CH4 emission = %d, want %d", got, want)
	}
}

func TestComputeGWPVersionMismatch(t *testing.T) {
	src := &domain.EmissionSource{
		Scope: domain.Scope1, Gas: domain.GasSF6,
		EmissionFactor: 1, NeedsGWP: true, GWPVersion: "BOGUS",
	}
	st := openMemDB(t)
	defer st.Close()
	_, err := Compute(testCtx(), st.DB(), src, 1*domain.Scale)
	if err == nil {
		t.Fatalf("expected GWP version mismatch error")
	}
}

func TestSumByScope(t *testing.T) {
	items := []ScopeItem{
		{domain.Scope1, 10},
		{domain.Scope2, 20},
		{domain.Scope3, 5},
		{domain.Scope1, 7},
	}
	tot := SumByScope(items)
	if tot.Scope1 != 17 || tot.Scope2 != 20 || tot.Scope3 != 5 || tot.TotalCO2e != 42 {
		t.Errorf("SumByScope = %+v, want {17,20,5,42}", tot)
	}
}

func TestAllocationGrandfather(t *testing.T) {
	// baseline 10000 t (×Scale), rate 80% → 8000 t.
	f := &domain.Facility{BaselineEmission: 10000 * domain.Scale, AllocRate: 80,
		AllocMethod: domain.AllocGrandfather}
	got := Allocation(f, 2024)
	want := int64(8000 * domain.Scale)
	if got != want {
		t.Errorf("Allocation = %d, want %d", got, want)
	}
}

func TestCreditFromBaseline(t *testing.T) {
	// baseline 10000, actual 7000, rate 80% → alloc 8000. reduction = 3000 < 8000 → credit 3000.
	f := &domain.Facility{BaselineEmission: 10000 * domain.Scale, AllocRate: 80}
	got := CreditFromBaseline(f, 7000*domain.Scale)
	want := int64(3000 * domain.Scale)
	if got != want {
		t.Errorf("Credit = %d, want %d", got, want)
	}
	// actual >= baseline → 0
	if got := CreditFromBaseline(f, 11000*domain.Scale); got != 0 {
		t.Errorf("Credit over baseline = %d, want 0", got)
	}
}

func TestPenalty(t *testing.T) {
	// shortfall 5000 t (×Scale), per_ton 40 cents, floor 100000 cents.
	got := Penalty(5000*domain.Scale, 40, 100000)
	want := int64(200000) // 5000 × 40 = 200000 > floor
	if got != want {
		t.Errorf("Penalty = %d, want %d", got, want)
	}
	// shortfall 100 t, per_ton 40 → 4000 < floor 100000 → floor
	got = Penalty(100*domain.Scale, 40, 100000)
	if got != 100000 {
		t.Errorf("Penalty floor = %d, want 100000", got)
	}
	// no shortfall → 0
	got = Penalty(-5*domain.Scale, 40, 100000)
	if got != 0 {
		t.Errorf("Penalty no shortfall = %d, want 0", got)
	}
}

func TestBankCap(t *testing.T) {
	// prior alloc 10000, cap 30% → 3000.
	got := BankCap(10000*domain.Scale, 30)
	want := int64(3000 * domain.Scale)
	if got != want {
		t.Errorf("BankCap = %d, want %d", got, want)
	}
	// cap clamped to 100%
	if got := BankCap(1000, 150); got != 1000 {
		t.Errorf("BankCap clamped = %d, want 1000", got)
	}
}
