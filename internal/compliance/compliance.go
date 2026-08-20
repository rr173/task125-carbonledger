// Package compliance runs the per-facility, per-year compliance state machine:
// assess (compute emissions + allocate allowance + apply bank/borrow/repay)
// → reconcile (retire allowance against emissions) → close (judgment +
// penalty + lock) → reopen (if no later year is closed). It is the richest
// business service and depends on store, emission and allowance.
package compliance

import (
	"context"
	"fmt"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/emission"
	"task125-carbonledger/internal/store"
)
type Service struct {
	st *store.Store
	// sc resolves the tiered penalty schedule for a scheme. nil → fall back to
	// the flat emission.Penalty using the facility's PenaltyPerTon.
	sc schemeResolver
	// ofs sums offsets retired against a facility/year to reduce the shortfall
	// at close. nil → offsets not applied.
	ofs offsetSummer
}

// schemeResolver is the subset of scheme.Service used by compliance, kept as
// an interface so compliance doesn't hard-depend on scheme (testable in
// isolation) while the full app wires the real service.
type schemeResolver interface {
	Penalty(sc domain.Scheme, shortfallTons int64, floor int64) (int64, error)
}

// offsetSummer is the subset of offset.Service used by compliance.
type offsetSummer interface {
	SumRetiredTx(ctx context.Context, q store.DBTX, facilityID int64, year int) (int64, error)
}

// New returns a compliance Service with no auxiliary services (flat penalty,
// no offset reduction). Suitable for unit tests.
func New(st *store.Store) *Service { return &Service{st: st} }

// NewWithAux returns a compliance Service wired to the tiered-penalty scheme
// resolver and the offset retirement summer. Both may be nil to disable.
func NewWithAux(st *store.Store, sc schemeResolver, ofs offsetSummer) *Service {
	return &Service{st: st, sc: sc, ofs: ofs}
}

// Store exposes the underlying store.
func (s *Service) Store() *store.Store { return s.st }

// AssessResult is the outcome of Assess for one facility/year.
type AssessResult struct {
	FacilityID        int64 `json:"facility_id"`
	Year              int   `json:"year"`
	TotalEmission     int64 `json:"total_emission"`
	AvailableAllowance int64 `json:"available_allowance"`
	Shortfall         int64 `json:"shortfall"`
	Status            string `json:"status"`
}

// Assess computes the facility's emissions for the year, allocates the year's
// allowance (if not already allocated), auto-repays outstanding borrows from the
// year's available surplus, advances the year status to assessing, and stores
// the emission result + compliance year record.
//
// Steps (all in one transaction):
//  1. ensure compliance_year exists & is open (closed → ErrYearClosed).
//  2. sum each scope's activity CO2e; store emission_results.
//  3. allocate = emission.Allocation(facility, year); if no allocation record
//     exists yet for the year, credit it (idempotent: skip if present).
//  4. compute available = sum available allowance.
//  5. if available > emission, surplus = available - emission; use it to repay
//     outstanding borrows due <= year (oldest-first).
//  6. recompute available after repayment; shortfall = emission - available.
//  7. store compliance_year(status=assessing, available, total, shortfall).
func (s *Service) Assess(ctx context.Context, facilityID int64, year int) (*AssessResult, error) {
	if year <= 0 {
		return nil, fmt.Errorf("%w: year must be positive", domain.ErrInvariantViolation)
	}
	var out *AssessResult
	err := s.st.InTx(ctx, func(q store.DBTX) error {
		locked, err := store.IsVerificationLockedTx(ctx, q, facilityID, year)
		if err != nil {
			return err
		}
		if locked {
			return fmt.Errorf("%w: facility %d year %d is verified", domain.ErrAlreadyVerified, facilityID, year)
		}
		f, err := store.GetFacilityTx(ctx, q, facilityID)
		if err != nil {
			return err
		}
		cy, err := store.EnsureComplianceYearOpenTx(ctx, q, facilityID, year)
		if err != nil {
			return err
		}
		if cy.Status.IsClosed() {
			return fmt.Errorf("%w: facility %d year %d", domain.ErrYearClosed, facilityID, year)
		}
		// Sum activity CO2e by scope for this facility/year.
		totals, err := sumScopeEmissions(ctx, q, facilityID, year)
		if err != nil {
			return err
		}
		// Store emission result.
		er := &domain.EmissionResult{
			FacilityID: facilityID, Year: year,
			Scope1: totals.Scope1, Scope2: totals.Scope2, Scope3: totals.Scope3,
			TotalCO2e: totals.TotalCO2e,
		}
		if err := store.UpsertEmissionResultTx(ctx, q, er); err != nil {
			return err
		}
		// Allocate the year's allowance if not yet allocated.
		if err := allocateIfMissing(ctx, q, f, year); err != nil {
			return err
		}
		// Compute available after allocation.
		avail, err := store.SumAvailableAllowance(ctx, q, facilityID, year)
		if err != nil {
			return err
		}
		// Repay outstanding borrows from surplus, oldest-first.
		if avail > totals.TotalCO2e {
			surplus := avail - totals.TotalCO2e
			if _, err := repayFromSurplus(ctx, q, facilityID, year, surplus); err != nil {
				return err
			}
			// recompute available after repayment
			avail, err = store.SumAvailableAllowance(ctx, q, facilityID, year)
			if err != nil {
				return err
			}
		}
		shortfall := emission.Shortfall(totals.TotalCO2e, avail)
		cy = &domain.ComplianceYear{
			Year: year, FacilityID: facilityID, Status: domain.YearAssessing,
			AvailableAllowance: avail, TotalEmission: totals.TotalCO2e,
			Shortfall: shortfall,
		}
		if err := store.UpsertComplianceYearTx(ctx, q, cy); err != nil {
			return err
		}
		out = &AssessResult{
			FacilityID: facilityID, Year: year,
			TotalEmission: totals.TotalCO2e, AvailableAllowance: avail,
			Shortfall: shortfall, Status: string(domain.YearAssessing),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ReconcileResult is the outcome of Reconcile for one facility/year.
type ReconcileResult struct {
	FacilityID    int64 `json:"facility_id"`
	Year          int   `json:"year"`
	AvailableBefore int64 `json:"available_before"`
	AvailableAfter int64 `json:"available_after"`
	Shortfall     int64 `json:"shortfall"`
	Status        string `json:"status"`
}

// Reconcile retires available allowance against the year's emissions. If the
// year was not assessed, it assesses first. Advances status to reconciled.
// Surplus (available > emission) is left available (carry/bank later); a
// shortfall means available < emission — the gap is recorded for the close
// step to penalize.
func (s *Service) Reconcile(ctx context.Context, facilityID int64, year int) (*ReconcileResult, error) {
	if year <= 0 {
		return nil, fmt.Errorf("%w: year must be positive", domain.ErrInvariantViolation)
	}
	var out *ReconcileResult
	err := s.st.InTx(ctx, func(q store.DBTX) error {
		cy, err := store.GetComplianceYearTx(ctx, q, facilityID, year)
		if err != nil {
			return err
		}
		if cy == nil || cy.Status == domain.YearOpen {
			// Auto-assess if not yet assessed.
			if _, err := s.assessTx(ctx, q, facilityID, year); err != nil {
				return err
			}
			cy, err = store.GetComplianceYearTx(ctx, q, facilityID, year)
			if err != nil {
				return err
			}
		}
		if cy == nil {
			return fmt.Errorf("%w: facility %d year %d not assessed", domain.ErrNotAssessingYet, facilityID, year)
		}
		if cy.Status.IsClosed() {
			return fmt.Errorf("%w: facility %d year %d", domain.ErrYearClosed, facilityID, year)
		}
		if cy.Status == domain.YearReconciled {
			return fmt.Errorf("%w: facility %d year %d", domain.ErrAlreadyReconciled, facilityID, year)
		}
		availableBefore := cy.AvailableAllowance
		em := cy.TotalEmission
		// Retire up to emission tons.
		retired, err := store.RetireAvailableUpTo(ctx, q, facilityID, year, em)
		if err != nil {
			return err
		}
		if retired > 0 {
			if _, err := store.CreateLedgerTx(ctx, q, &domain.LedgerEntry{
				FacilityID: facilityID, Year: year, Direction: domain.LedOutflow,
				Kind: domain.KindRetire, Quantity: retired,
			}); err != nil {
				return err
			}
		}
		availableAfter, err := store.SumAvailableAllowance(ctx, q, facilityID, year)
		if err != nil {
			return err
		}
		// Reconciliation consumes allowance records, so availableAfter is the
		// unconsumed balance rather than the amount that covered emissions.
		// Base shortfall on the pre-retirement balance to avoid charging the
		// same emissions twice during Close.
		shortfall := emission.Shortfall(em, availableBefore)
		cy2 := &domain.ComplianceYear{
			Year: year, FacilityID: facilityID, Status: domain.YearReconciled,
			AvailableAllowance: availableAfter, TotalEmission: em, Shortfall: shortfall,
			ClosedAt: cy.ClosedAt,
		}
		if err := store.UpsertComplianceYearTx(ctx, q, cy2); err != nil {
			return err
		}
		out = &ReconcileResult{
			FacilityID: facilityID, Year: year,
			AvailableBefore: availableBefore, AvailableAfter: availableAfter,
			Shortfall: shortfall, Status: string(domain.YearReconciled),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// CloseResult is the outcome of Close for one facility/year.
type CloseResult struct {
	FacilityID int64 `json:"facility_id"`
	Year       int   `json:"year"`
	Status     string `json:"status"`
	Shortfall  int64 `json:"shortfall"`
	Penalty    int64 `json:"penalty"`
}

// Close judges the year: compliant (available >= emission after reconcile) or
// breach (shortfall > 0). Marks outstanding borrows due <= year as overdue if
// still unrepaid. Computes penalty for breaches. Locks the year (terminal).
// Requires the year to be reconciled first.
func (s *Service) Close(ctx context.Context, facilityID int64, year int) (*CloseResult, error) {
	if year <= 0 {
		return nil, fmt.Errorf("%w: year must be positive", domain.ErrInvariantViolation)
	}
	var out *CloseResult
	err := s.st.InTx(ctx, func(q store.DBTX) error {
		f, err := store.GetFacilityTx(ctx, q, facilityID)
		if err != nil {
			return err
		}
		cy, err := store.GetComplianceYearTx(ctx, q, facilityID, year)
		if err != nil {
			return err
		}
		if cy == nil {
			if _, err := s.assessTx(ctx, q, facilityID, year); err != nil {
				return err
			}
			cy, err = store.GetComplianceYearTx(ctx, q, facilityID, year)
			if err != nil {
				return err
			}
		}
		if cy.Status.IsClosed() {
			return fmt.Errorf("%w: facility %d year %d", domain.ErrYearClosed, facilityID, year)
		}
		if cy.Status != domain.YearReconciled {
			// Auto-reconcile before close (so callers can assess→close).
			if _, err := s.reconcileTx(ctx, q, facilityID, year); err != nil {
				return err
			}
			cy, err = store.GetComplianceYearTx(ctx, q, facilityID, year)
			if err != nil {
				return err
			}
		}
		// Mark overdue any outstanding borrows due <= year (chronological
		// boundary: an obligation whose due_year has passed and was not
		// repaid becomes overdue → contributes to breach).
		if err := markOverdueDueBy(ctx, q, facilityID, year); err != nil {
			return err
		}
		available := cy.AvailableAllowance
		em := cy.TotalEmission
		// Reconcile has already applied allowance coverage and persisted the
		// residual shortfall. Apply offsets to that residual; do not subtract the
		// post-retirement available balance a second time.
		offsets := int64(0)
		if s.ofs != nil {
			offsets, err = s.ofs.SumRetiredTx(ctx, q, facilityID, year)
			if err != nil {
				return err
			}
		}
		shortfall := cy.Shortfall - offsets
		if shortfall < 0 {
			shortfall = 0
		}
		var status domain.YearStatus
		var penalty int64
		if shortfall <= 0 {
			status = domain.YearCompliant
		} else {
			status = domain.YearBreach
			shortfallTons := domain.RoundDiv(shortfall, domain.Scale)
			if s.sc != nil {
				penalty, err = s.sc.Penalty(f.Scheme, shortfallTons, f.PenaltyFloor)
				if err != nil {
					return err
				}
			} else {
				penalty = emission.Penalty(shortfall, f.PenaltyPerTon, f.PenaltyFloor)
			}
		}
		cy2 := &domain.ComplianceYear{
			Year: year, FacilityID: facilityID, Status: status,
			AvailableAllowance: available, TotalEmission: em,
			Shortfall: shortfall, Penalty: penalty, ClosedAt: nowStamp(),
		}
		if err := store.UpsertComplianceYearTx(ctx, q, cy2); err != nil {
			return err
		}
		out = &CloseResult{
			FacilityID: facilityID, Year: year,
			Status: string(status), Shortfall: shortfall, Penalty: penalty,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Reopen unlocks a closed year, but only if no strictly-later year for the
// facility is closed (the "no later closed year" boundary). Returns the year
// to assessing so it can be re-reconciled.
func (s *Service) Reopen(ctx context.Context, facilityID int64, year int) error {
	if year <= 0 {
		return fmt.Errorf("%w: year must be positive", domain.ErrInvariantViolation)
	}
	return s.st.InTx(ctx, func(q store.DBTX) error {
		cy, err := store.GetComplianceYearTx(ctx, q, facilityID, year)
		if err != nil {
			return err
		}
		if cy == nil {
			return fmt.Errorf("%w: facility %d year %d", domain.ErrYearNotClosed, facilityID, year)
		}
		if !cy.Status.IsClosed() {
			return fmt.Errorf("%w: facility %d year %d", domain.ErrYearNotClosed, facilityID, year)
		}
		later, err := store.HasLaterClosedYear(ctx, q, facilityID, year)
		if err != nil {
			return err
		}
		if later {
			return fmt.Errorf("%w: facility %d year %d (later year closed)", domain.ErrYearReopenBlocked, facilityID, year)
		}
		if err := store.RestoreRetiredAllocationsTx(ctx, q, facilityID, year); err != nil {
			return err
		}
		available, err := store.SumAvailableAllowance(ctx, q, facilityID, year)
		if err != nil {
			return err
		}
		// Revert to assessing and rebuild the allowance balance after restoring
		// the reconciliation tranche; this keeps a second reconciliation from
		// treating the previously consumed balance as zero.
		cy2 := &domain.ComplianceYear{
			Year: year, FacilityID: facilityID, Status: domain.YearAssessing,
			AvailableAllowance: available, TotalEmission: cy.TotalEmission,
			Shortfall: emission.Shortfall(cy.TotalEmission, available), ClosedAt: "",
		}
		return store.UpsertComplianceYearTx(ctx, q, cy2)
	})
}

// ListYears returns the distinct years with any compliance record.
func (s *Service) ListYears(ctx context.Context) ([]int, error) { return s.st.ListYears(ctx) }

// YearSummary returns one facility's summaries for a year.
func (s *Service) YearSummary(ctx context.Context, year int) ([]domain.YearSummaryRow, error) {
	return s.st.ListComplianceYearsByYear(ctx, year)
}

// ComplianceReport returns the report rows for a year.
func (s *Service) ComplianceReport(ctx context.Context, year int) ([]domain.ComplianceReportRow, error) {
	return s.st.ListComplianceReport(ctx, year)
}

// EmissionsTrend returns emission results across a year range.
func (s *Service) EmissionsTrend(ctx context.Context, fromYear, toYear int) ([]domain.EmissionsTrendRow, error) {
	return s.st.ListEmissionTrend(ctx, fromYear, toYear)
}

// --- internal tx-bound variants (used by Reconcile/Close auto-steps) ---

func (s *Service) assessTx(ctx context.Context, q store.DBTX, facilityID int64, year int) (*AssessResult, error) {
	locked, err := store.IsVerificationLockedTx(ctx, q, facilityID, year)
	if err != nil {
		return nil, err
	}
	if locked {
		return nil, fmt.Errorf("%w: facility %d year %d is verified", domain.ErrAlreadyVerified, facilityID, year)
	}
	f, err := store.GetFacilityTx(ctx, q, facilityID)
	if err != nil {
		return nil, err
	}
	cy, err := store.EnsureComplianceYearOpenTx(ctx, q, facilityID, year)
	if err != nil {
		return nil, err
	}
	if cy.Status.IsClosed() {
		return nil, fmt.Errorf("%w: facility %d year %d", domain.ErrYearClosed, facilityID, year)
	}
	totals, err := sumScopeEmissions(ctx, q, facilityID, year)
	if err != nil {
		return nil, err
	}
	er := &domain.EmissionResult{
		FacilityID: facilityID, Year: year,
		Scope1: totals.Scope1, Scope2: totals.Scope2, Scope3: totals.Scope3,
		TotalCO2e: totals.TotalCO2e,
	}
	if err := store.UpsertEmissionResultTx(ctx, q, er); err != nil {
		return nil, err
	}
	if err := allocateIfMissing(ctx, q, f, year); err != nil {
		return nil, err
	}
	avail, err := store.SumAvailableAllowance(ctx, q, facilityID, year)
	if err != nil {
		return nil, err
	}
	if avail > totals.TotalCO2e {
		surplus := avail - totals.TotalCO2e
		if _, err := repayFromSurplus(ctx, q, facilityID, year, surplus); err != nil {
			return nil, err
		}
		avail, err = store.SumAvailableAllowance(ctx, q, facilityID, year)
		if err != nil {
			return nil, err
		}
	}
	shortfall := emission.Shortfall(totals.TotalCO2e, avail)
	cy2 := &domain.ComplianceYear{
		Year: year, FacilityID: facilityID, Status: domain.YearAssessing,
		AvailableAllowance: avail, TotalEmission: totals.TotalCO2e, Shortfall: shortfall,
	}
	if err := store.UpsertComplianceYearTx(ctx, q, cy2); err != nil {
		return nil, err
	}
	return &AssessResult{
		FacilityID: facilityID, Year: year, TotalEmission: totals.TotalCO2e,
		AvailableAllowance: avail, Shortfall: shortfall, Status: string(domain.YearAssessing),
	}, nil
}

func (s *Service) reconcileTx(ctx context.Context, q store.DBTX, facilityID int64, year int) (*ReconcileResult, error) {
	cy, err := store.GetComplianceYearTx(ctx, q, facilityID, year)
	if err != nil {
		return nil, err
	}
	if cy == nil || cy.Status == domain.YearOpen {
		if _, err := s.assessTx(ctx, q, facilityID, year); err != nil {
			return nil, err
		}
		cy, err = store.GetComplianceYearTx(ctx, q, facilityID, year)
		if err != nil {
			return nil, err
		}
	}
	if cy == nil {
		return nil, fmt.Errorf("%w: facility %d year %d", domain.ErrNotAssessingYet, facilityID, year)
	}
	if cy.Status.IsClosed() {
		return nil, fmt.Errorf("%w: facility %d year %d", domain.ErrYearClosed, facilityID, year)
	}
	if cy.Status == domain.YearReconciled {
		return nil, fmt.Errorf("%w: facility %d year %d", domain.ErrAlreadyReconciled, facilityID, year)
	}
	availableBefore := cy.AvailableAllowance
	em := cy.TotalEmission
	retired, err := store.RetireAvailableUpTo(ctx, q, facilityID, year, em)
	if err != nil {
		return nil, err
	}
	if retired > 0 {
		if _, err := store.CreateLedgerTx(ctx, q, &domain.LedgerEntry{
			FacilityID: facilityID, Year: year, Direction: domain.LedOutflow,
			Kind: domain.KindRetire, Quantity: retired,
		}); err != nil {
			return nil, err
		}
	}
	availableAfter, err := store.SumAvailableAllowance(ctx, q, facilityID, year)
	if err != nil {
		return nil, err
	}
	// Reconciliation consumes allowance records, so availableAfter is the
	// unconsumed balance rather than the amount that covered emissions.
	// Base shortfall on the pre-retirement balance to avoid charging the
	// same emissions twice during Close.
	shortfall := emission.Shortfall(em, availableBefore)
	cy2 := &domain.ComplianceYear{
		Year: year, FacilityID: facilityID, Status: domain.YearReconciled,
		AvailableAllowance: availableAfter, TotalEmission: em, Shortfall: shortfall,
		ClosedAt: cy.ClosedAt,
	}
	if err := store.UpsertComplianceYearTx(ctx, q, cy2); err != nil {
		return nil, err
	}
	return &ReconcileResult{
		FacilityID: facilityID, Year: year, AvailableBefore: availableBefore,
		AvailableAfter: availableAfter, Shortfall: shortfall, Status: string(domain.YearReconciled),
	}, nil
}

// --- helpers ---

// sumScopeEmissions sums the computed_emission of all activity records for a
// facility/year grouped by scope (resolved via the source's scope).
func sumScopeEmissions(ctx context.Context, q store.DBTX, facilityID int64, year int) (emission.ScopeTotals, error) {
	acts, err := store.ListActivitiesByFacilityYear(ctx, q, facilityID, year)
	if err != nil {
		return emission.ScopeTotals{}, err
	}
	// Build a sourceID→scope map for this facility.
	srcScopes := make(map[int64]domain.Scope, len(acts))
	for _, a := range acts {
		if _, ok := srcScopes[a.SourceID]; ok {
			continue
		}
		src, err := store.GetSourceTx(ctx, q, a.SourceID)
		if err != nil {
			return emission.ScopeTotals{}, err
		}
		srcScopes[a.SourceID] = src.Scope
	}
	items := make([]emission.ScopeItem, 0, len(acts))
	for _, a := range acts {
		items = append(items, emission.ScopeItem{Scope: srcScopes[a.SourceID], CO2e: a.ComputedEmission})
	}
	return emission.SumByScope(items), nil
}

// allocateIfMissing credits the year's allocation if no allocation-origin
// allowance exists yet for the facility/year. Idempotent across reassessment.
func allocateIfMissing(ctx context.Context, q store.DBTX, f *domain.Facility, year int) error {
	alloc := emission.Allocation(f, year)
	if alloc <= 0 {
		return nil
	}
	existing, err := store.SumAllowanceByOriginStatus(ctx, q, f.ID, year,
		domain.OriginAllocation, domain.AllowAvailable)
	if err != nil {
		return err
	}
	retired, err := store.SumAllowanceByOriginStatus(ctx, q, f.ID, year,
		domain.OriginAllocation, domain.AllowRetired)
	if err != nil {
		return err
	}
	if existing+retired > 0 {
		return nil // already allocated
	}
	if _, err := store.CreateAllowanceTx(ctx, q, &domain.Allowance{
		FacilityID: f.ID, Year: year, Origin: domain.OriginAllocation,
		Quantity: alloc, Status: domain.AllowAvailable,
	}); err != nil {
		return err
	}
	if _, err := store.CreateLedgerTx(ctx, q, &domain.LedgerEntry{
		FacilityID: f.ID, Year: year, Direction: domain.LedInflow,
		Kind: domain.KindAllocate, Quantity: alloc,
	}); err != nil {
		return err
	}
	return nil
}

// repayFromSurplus applies facility surplus to outstanding borrow obligations
// due <= year, oldest-first. Mirrors allowance.RepayFromSurplus but kept local
// to avoid an allowance→compliance import cycle.
func repayFromSurplus(ctx context.Context, q store.DBTX, facilityID int64, upToYear int, surplus int64) (int64, error) {
	if surplus <= 0 {
		return 0, nil
	}
	obs, err := store.ListOutstandingBorrowBefore(ctx, q, facilityID, upToYear)
	if err != nil {
		return 0, err
	}
	remaining := surplus
	var total int64
	for _, o := range obs {
		if remaining <= 0 {
			break
		}
		applied, err := store.ApplyBorrowRepayment(ctx, q, o.ID, remaining)
		if err != nil {
			return total, err
		}
		if applied > 0 {
			if _, err := store.CreateLedgerTx(ctx, q, &domain.LedgerEntry{
				FacilityID: facilityID, Year: upToYear, Direction: domain.LedOutflow,
				Kind: domain.KindBorrowRepay, Quantity: applied, RefID: o.ID,
			}); err != nil {
				return total, err
			}
		}
		remaining -= applied
		total += applied
	}
	return total, nil
}

// markOverdueDueBy marks all outstanding borrow obligations with due_year <=
// year as overdue (they failed to repay in time). This is the chronological
// boundary: a late unrepaid obligation becomes overdue → breach.
func markOverdueDueBy(ctx context.Context, q store.DBTX, facilityID int64, year int) error {
	obs, err := store.ListOutstandingBorrowBefore(ctx, q, facilityID, year)
	if err != nil {
		return err
	}
	for _, o := range obs {
		if o.DueYear <= year {
			if err := store.MarkOverdueBorrowTx(ctx, q, o.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// nowStamp returns an RFC3339 UTC timestamp for closed_at, delegating to the
// shared store stamp so audit fields are consistent across packages.
func nowStamp() string {
	return store.NowStamp()
}
