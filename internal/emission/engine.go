// Package emission is the pure CO2e computation engine. It takes activity
// data plus emission factors and GWP coefficients and yields CO2e, without
// touching any business state. It depends only on domain + the store DBTX
// interface (for GWP lookups), so services can depend on it without cycles.
package emission

import (
	"context"
	"fmt"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/store"
)

// Compute computes the CO2e (×domain.Scale) for a single activity record
// against its source, looking up the GWP from the database so the
// scheme-mandated gwp_version is enforced server-side.
//
//	emission = activity_value × EF × GWP(gas, version)
//
// CO2 (NeedsGWP=false) skips the GWP factor. activity and EF are ×Scale
// fixed-point, so raw = (activity × EF)/Scale, and CO2e = (raw × gwp)/Scale.
// A gas/version absent from the GWP table is a核算 error (ErrGWPVersionMismatch).
func Compute(ctx context.Context, q store.DBTX, src *domain.EmissionSource, activityValue int64) (int64, error) {
	if activityValue < 0 {
		return 0, fmt.Errorf("%w: activity value must be non-negative", domain.ErrInvariantViolation)
	}
	raw := domain.MultFixed(activityValue, src.EmissionFactor)
	if !src.NeedsGWP {
		return raw, nil
	}
	if src.GWPVersion == "" {
		return 0, fmt.Errorf("%w: source %d has no gwp version", domain.ErrGWPVersionMismatch, src.ID)
	}
	gwp, err := store.GWPValue(ctx, q, src.Gas, src.GWPVersion)
	if err != nil {
		return 0, err
	}
	return domain.MultFixed(raw, gwp), nil
}

// ScopeItem pairs a scope with its computed CO2e for aggregation.
type ScopeItem struct {
	Scope domain.Scope
	CO2e  int64
}

// ScopeTotals is per-scope + total CO2e for a facility-year.
type ScopeTotals struct {
	Scope1    int64
	Scope2    int64
	Scope3    int64
	TotalCO2e int64
}

// SumByScope reduces facility-year activity emissions into per-scope totals.
func SumByScope(items []ScopeItem) ScopeTotals {
	var t ScopeTotals
	for _, it := range items {
		switch it.Scope {
		case domain.Scope1:
			t.Scope1 += it.CO2e
		case domain.Scope2:
			t.Scope2 += it.CO2e
		case domain.Scope3:
			t.Scope3 += it.CO2e
		}
	}
	t.TotalCO2e = t.Scope1 + t.Scope2 + t.Scope3
	return t
}

// Allocation computes the allowance quantity (×Scale) a facility is granted
// for a year: alloc = baseline_emission × alloc_rate / 100.
func Allocation(f *domain.Facility, year int) int64 {
	base := f.BaselineEmission // already ×Scale
	alloc := domain.RoundDiv(base*int64(f.AllocRate), 100)
	if alloc < 0 {
		alloc = 0
	}
	_ = year
	return alloc
}

// CreditFromBaseline computes the over-baseline reduction credit: if actual <
// baseline, credit = baseline - actual, capped at the allocation (you cannot
// credit more than you were allocated).
func CreditFromBaseline(f *domain.Facility, actualCO2e int64) int64 {
	if actualCO2e >= f.BaselineEmission {
		return 0
	}
	reduction := f.BaselineEmission - actualCO2e
	alloc := Allocation(f, 0)
	if reduction > alloc {
		reduction = alloc
	}
	if reduction < 0 {
		reduction = 0
	}
	return reduction
}

// Shortfall computes the emissions gap: emission - available. Positive means a
// shortfall (breach), negative means surplus.
func Shortfall(emission, available int64) int64 {
	return emission - available
}

// Penalty computes the penalty (cents) for a shortfall: max(shortfall×per_ton, floor).
// shortfall is ×Scale tons; per_ton is cents per ton (unscaled); floor is cents.
func Penalty(shortfall int64, perTonCents int64, floor int64) int64 {
	if shortfall <= 0 {
		return 0
	}
	tons := domain.RoundDiv(shortfall, domain.Scale)
	p := tons * perTonCents
	if p < floor {
		p = floor
	}
	if p < 0 {
		p = 0
	}
	return p
}

// BankCap computes the max bankable quantity:
// floor(priorYearAllocation × bankCapPct / 100), with pct clamped to [0,100].
func BankCap(priorYearAllocation int64, bankCapPct int) int64 {
	if priorYearAllocation < 0 {
		priorYearAllocation = 0
	}
	if bankCapPct < 0 {
		bankCapPct = 0
	}
	if bankCapPct > 100 {
		bankCapPct = 100
	}
	return domain.RoundDiv(priorYearAllocation*int64(bankCapPct), 100)
}
