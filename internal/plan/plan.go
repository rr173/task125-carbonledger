// Package plan produces multi-year compliance projections: it forecasts a
// facility's emissions forward (by a growth rate), projects the allowance
// position (allocation + banked-in + borrowed-in), and identifies future
// shortfalls and the cumulative gap-to-target. It also tracks a facility's
// net-zero reduction trajectory. Depends on domain + store + emission.
package plan

import (
	"context"
	"fmt"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/emission"
	"task125-carbonledger/internal/store"
)

// Service builds projections and manages net-zero targets.
type Service struct {
	st *store.Store
}

// New returns a plan Service.
func New(st *store.Store) *Service { return &Service{st: st} }

// Store exposes the underlying store.
func (s *Service) Store() *store.Store { return s.st }

// Forecast projects a facility's emissions and allowance position forward
// `horizon` years from baseYear, applying a `growthPct` annual emissions
// growth. The base-year actuals (emission + available allowance) are read
// from the store; subsequent years project linearly.
//
// For each projection year y:
//   projected_emission = base_emission × (1 + growthPct/100)^(y - baseYear)
//   projected_allowance = allocation(base) × (1 + growthPct/100)^(y-baseYear)
//                          + banked_in (from prior-year surplus) - borrowed_in
// The cumulative position tracks the running (allowance - emission) balance.
// A negative cumulative position means the facility is on track to breach.
func (s *Service) Forecast(ctx context.Context, facilityID int64, baseYear, horizon, growthPct int) (*domain.ForecastResult, error) {
	if horizon <= 0 {
		return nil, fmt.Errorf("%w: horizon must be positive", domain.ErrInvariantViolation)
	}
	f, err := s.st.GetFacility(ctx, facilityID)
	if err != nil {
		return nil, err
	}
	er, err := s.st.GetEmissionResult(ctx, facilityID, baseYear)
	if err != nil {
		return nil, err
	}
	if er == nil {
		return nil, fmt.Errorf("%w: facility %d year %d not assessed", domain.ErrNotAssessingYet, facilityID, baseYear)
	}
	baseEmission := er.TotalCO2e
	baseAllowance := emission.Allocation(f, baseYear)
	if observed, err := store.ForecastAvailableAllowance(ctx, s.st.DB(), facilityID, baseYear); err != nil {
		return nil, err
	} else if observed > 0 {
		baseAllowance = observed
	}
	points := make([]domain.ForecastPoint, 0, horizon+1)
	var cumulative int64
	recommendation := "on_track"
	for i := 0; i <= horizon; i++ {
		year := baseYear + i
		projEmission := scaleGrowth(baseEmission, growthPct, i)
		projAllowance := scaleGrowth(baseAllowance, growthPct, i)
		shortfall := projEmission - projAllowance
		cumulative += projAllowance - projEmission
		points = append(points, domain.ForecastPoint{
			Year: year, ProjectedEmission: projEmission, ProjectedAllowance: projAllowance,
			ProjectedShortfall: shortfall, CumulativePosition: cumulative,
		})
		if cumulative < 0 && recommendation == "on_track" {
			recommendation = "reduce_emissions"
		}
	}
	gapToTarget := int64(0)
	if cumulative < 0 {
		gapToTarget = -cumulative
	}
	if gapToTarget > 0 && recommendation == "reduce_emissions" {
		recommendation = fmt.Sprintf("acquire_allowances: gap=%d", domain.FromScaled(gapToTarget))
	}
	return &domain.ForecastResult{
		FacilityID: facilityID, BaseYear: baseYear, Horizon: horizon,
		GrowthRate: growthPct, Points: points, GapToTarget: gapToTarget,
		Recommendation: recommendation,
	}, nil
}

// scaleGrowth applies a compound annual growth of growthPct over `years` steps
// to a ×Scale value, using integer RoundDiv so the projection is deterministic.
//   v × (1 + p/100)^n  ≈  v × (100+p)^n / 100^n
// We avoid float; for small n and small p the integer compounding is exact
// enough for a planning projection.
func scaleGrowth(base int64, growthPct, years int) int64 {
	if years <= 0 {
		return base
	}
	factor := int64(100) + int64(growthPct)
	num := base
	for i := 0; i < years; i++ {
		num = domain.RoundDiv(num*factor, 100)
	}
	return num
}

// SetNetZeroTarget sets a facility's net-zero reduction target: a linear
// trajectory from base_emission at base_year to target_emission at target_year.
// The linear annual reduction is computed as
//   (base_emission - target_emission) / (target_year - base_year)
// and stored so each year's goal = base_emission - annual_reduction × (year - base_year).
func (s *Service) SetNetZeroTarget(ctx context.Context, t *domain.NetZeroTarget) (int64, error) {
	if t.FacilityID <= 0 {
		return 0, fmt.Errorf("%w: facility_id required", domain.ErrInvariantViolation)
	}
	if t.BaseYear <= 0 || t.TargetYear <= 0 || t.TargetYear <= t.BaseYear {
		return 0, fmt.Errorf("%w: target_year must be after base_year", domain.ErrInvariantViolation)
	}
	if t.TargetEmission < 0 || t.TargetEmission > t.BaseEmission {
		return 0, fmt.Errorf("%w: target_emission must be in [0, base_emission]", domain.ErrInvariantViolation)
	}
	span := int64(t.TargetYear - t.BaseYear)
	t.LinearAnnualReduction = domain.RoundDiv(t.BaseEmission-t.TargetEmission, span)
	return s.st.CreateNetZeroTarget(ctx, t)
}

// GetNetZeroTarget returns a facility's target.
func (s *Service) GetNetZeroTarget(ctx context.Context, facilityID int64) (*domain.NetZeroTarget, error) {
	return s.st.GetNetZeroTarget(ctx, facilityID)
}

// TrajectoryGoal computes the emissions goal for a facility in a given year
// under its net-zero target: goal = base - annual_reduction × (year - base_year).
// If the year is outside [base, target], it clamps. Returns the goal (×Scale)
// and whether the facility is ahead/behind its actual emissions.
func (s *Service) TrajectoryGoal(ctx context.Context, facilityID int64, year int) (goal int64, actual int64, onTrack bool, err error) {
	t, err := s.st.GetNetZeroTarget(ctx, facilityID)
	if err != nil {
		return 0, 0, false, err
	}
	if year < t.BaseYear {
		year = t.BaseYear
	}
	if year > t.TargetYear {
		year = t.TargetYear
	}
	steps := int64(year - t.BaseYear)
	goal = t.BaseEmission - t.LinearAnnualReduction*steps
	if goal < t.TargetEmission {
		goal = t.TargetEmission
	}
	er, err := s.st.GetEmissionResult(ctx, facilityID, year)
	if err != nil {
		return 0, 0, false, err
	}
	if er == nil {
		return goal, 0, true, nil
	}
	actual = er.TotalCO2e
	onTrack = actual <= goal
	return goal, actual, onTrack, nil
}
