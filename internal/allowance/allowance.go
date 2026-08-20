// Package allowance manages the carbon-allowance lifecycle: allocation, banking
// (carry surplus forward, capped), borrowing (pull from a future year with an
// ordered repayment obligation), repayment (oldest-first from later surplus),
// retirement (consume against emissions), and trade settlement between
// facilities. All mutations run inside a caller's transaction (store.DBTX) so
// compliance close / trade / bank / borrow stay atomic and restart-safe.
package allowance

import (
	"context"
	"fmt"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/emission"
	"task125-carbonledger/internal/store"
)

// Service orchestrates allowance movements. It owns no mutable state; every
// call takes a store.DBTX so it can run at top level or inside the caller's
// transaction (the latter is required for close/trade/bank/borrow atomicity).
type Service struct {
	st *store.Store
}

// New returns an allowance Service backed by st.
func New(st *store.Store) *Service { return &Service{st: st} }

// Store returns the underlying store (for callers that need DB() directly).
func (s *Service) Store() *store.Store { return s.st }

// Allocate credits a facility/year with the allocation quantity and records an
// inflow ledger entry of kind allocate. Idempotent only in that it always
// inserts a fresh allocation record (callers guard against double-allocation).
func (s *Service) Allocate(ctx context.Context, q store.DBTX, facilityID int64, year int, qty int64, refID int64) (int64, error) {
	if qty < 0 {
		return 0, fmt.Errorf("%w: allocate qty negative", domain.ErrInvariantViolation)
	}
	if qty == 0 {
		return 0, nil
	}
	id, err := store.CreateAllowanceTx(ctx, q, &domain.Allowance{
		FacilityID: facilityID, Year: year, Origin: domain.OriginAllocation,
		Quantity: qty, Status: domain.AllowAvailable,
	})
	if err != nil {
		return 0, err
	}
	if _, err := store.CreateLedgerTx(ctx, q, &domain.LedgerEntry{
		FacilityID: facilityID, Year: year, Direction: domain.LedInflow,
		Kind: domain.KindAllocate, Quantity: qty, RefID: refID,
	}); err != nil {
		return 0, err
	}
	return id, nil
}

// Available returns the total available (status=available) allowance for a
// facility/year.
func (s *Service) Available(ctx context.Context, q store.DBTX, facilityID int64, year int) (int64, error) {
	return store.SumAvailableAllowance(ctx, q, facilityID, year)
}

// Retire consumes up to `need` tons of available allowance for a facility/year,
// oldest-first, marking records retired. Returns the total retired quantity
// (which may be less than need if available is insufficient). Records a
// kind=retire outflow ledger entry for the retired amount.
func (s *Service) Retire(ctx context.Context, q store.DBTX, facilityID int64, year int, need int64) (int64, error) {
	if need <= 0 {
		return 0, nil
	}
	retired, err := store.RetireAvailableUpToWithReason(ctx, q, facilityID, year, need, store.RetirementReconcile)
	if err != nil {
		return 0, err
	}
	if retired <= 0 {
		return 0, nil
	}
	if _, err := store.CreateLedgerTx(ctx, q, &domain.LedgerEntry{
		FacilityID: facilityID, Year: year, Direction: domain.LedOutflow,
		Kind: domain.KindRetire, Quantity: retired,
	}); err != nil {
		return 0, err
	}
	return retired, nil
}

// Bank carries `qty` surplus allowance from fromYear to toYear for a facility,
// capped at BankCap(priorYearAllocation, facility.BankCapPct). The portion
// over the cap is forfeit (lost). Returns banked + forfeit. Rejects if the
// year is closed.
//
//	1. remove `qty` from available in fromYear (mark a bank-origin record
//	   status=banked in fromYear; the inflow origin=bank record is created in
//	   toYear).
//	2. cap = BankCap(priorYearAllocation, BankCapPct)
//	3. banked = min(qty, cap); forfeit = qty - banked
//	4. create available allowance (origin=bank) in toYear for banked
//	5. create forfeit record (status=forfeit) in toYear if forfeit>0
//	6. ledger: fromYear outflow bank-out (qty), toYear inflow bank-in (banked),
//	   toYear outflow forfeit (forfeit)
func (s *Service) Bank(ctx context.Context, q store.DBTX, f *domain.Facility, fromYear, toYear int, qty int64, priorYearAllocation int64) (banked, forfeit int64, err error) {
	if qty <= 0 {
		return 0, 0, fmt.Errorf("%w: bank qty must be positive", domain.ErrInvariantViolation)
	}
	if fromYear <= 0 || toYear <= 0 || toYear <= fromYear {
		return 0, 0, fmt.Errorf("%w: bank to-year must be after from-year", domain.ErrInvariantViolation)
	}
	// Reject if either year is closed.
	if closed, err := yearClosed(ctx, q, f.ID, fromYear); err != nil {
		return 0, 0, err
	} else if closed {
		return 0, 0, fmt.Errorf("%w: facility %d year %d", domain.ErrYearClosed, f.ID, fromYear)
	}
	if closed, err := yearClosed(ctx, q, f.ID, toYear); err != nil {
		return 0, 0, err
	} else if closed {
		return 0, 0, fmt.Errorf("%w: facility %d year %d", domain.ErrYearClosed, f.ID, toYear)
	}
	// Must have enough available in fromYear.
	avail, err := store.SumAvailableAllowance(ctx, q, f.ID, fromYear)
	if err != nil {
		return 0, 0, err
	}
	if qty > avail {
		return 0, 0, fmt.Errorf("%w: facility %d year %d has %d want %d", domain.ErrInsufficientAllowance, f.ID, fromYear, avail, qty)
	}
	cap := emission.BankCap(priorYearAllocation, f.BankCapPct)
	banked = qty
	if banked > cap {
		banked = cap
	}
	forfeit = qty - banked
	if banked < 0 {
		banked = 0
	}
	// Consume qty from fromYear available: create a status=banked record
	// (origin=bank) with negative effect via retiring `qty` available.
	if _, err := store.RetireAvailableUpToWithReason(ctx, q, f.ID, fromYear, qty, store.RetirementBank); err != nil {
		return 0, 0, err
	}
	// Create banked allowance available in toYear.
	if banked > 0 {
		if _, err := store.CreateAllowanceTx(ctx, q, &domain.Allowance{
			FacilityID: f.ID, Year: toYear, Origin: domain.OriginBank,
			Quantity: banked, Status: domain.AllowAvailable,
		}); err != nil {
			return 0, 0, err
		}
	}
	// Forfeit record (not available, just an audit trail).
	if forfeit > 0 {
		if _, err := store.CreateAllowanceTx(ctx, q, &domain.Allowance{
			FacilityID: f.ID, Year: toYear, Origin: domain.OriginBank,
			Quantity: forfeit, Status: domain.AllowForfeit,
		}); err != nil {
			return 0, 0, err
		}
	}
	// Ledger entries.
	if _, err := store.CreateLedgerTx(ctx, q, &domain.LedgerEntry{
		FacilityID: f.ID, Year: fromYear, Direction: domain.LedOutflow,
		Kind: domain.KindBankOut, Quantity: qty,
	}); err != nil {
		return 0, 0, err
	}
	if banked > 0 {
		if _, err := store.CreateLedgerTx(ctx, q, &domain.LedgerEntry{
			FacilityID: f.ID, Year: toYear, Direction: domain.LedInflow,
			Kind: domain.KindBankIn, Quantity: banked,
		}); err != nil {
			return 0, 0, err
		}
	}
	if forfeit > 0 {
		if _, err := store.CreateLedgerTx(ctx, q, &domain.LedgerEntry{
			FacilityID: f.ID, Year: toYear, Direction: domain.LedOutflow,
			Kind: domain.KindForfeit, Quantity: forfeit,
		}); err != nil {
			return 0, 0, err
		}
	}
	return banked, forfeit, nil
}

// Borrow pulls `qty` from a future year's allocation into the current year for
// a facility, creating a repayment obligation due at borrowYear+borrowTerm.
// The borrowed allowance is available in the current year. The repayment
// obligation is recorded; it will be auto-repaid from later-year surplus by
// RepayFromSurplus.
func (s *Service) Borrow(ctx context.Context, q store.DBTX, f *domain.Facility, year int, qty int64) (int64, error) {
	if qty <= 0 {
		return 0, fmt.Errorf("%w: borrow qty must be positive", domain.ErrInvariantViolation)
	}
	if f.BorrowTerm <= 0 {
		return 0, fmt.Errorf("%w: facility %d borrow_term not set", domain.ErrInvariantViolation, f.ID)
	}
	dueYear := year + f.BorrowTerm
	if closed, err := yearClosed(ctx, q, f.ID, year); err != nil {
		return 0, err
	} else if closed {
		return 0, fmt.Errorf("%w: facility %d year %d", domain.ErrYearClosed, f.ID, year)
	}
	// Create borrowed allowance available in the current year.
	id, err := store.CreateAllowanceTx(ctx, q, &domain.Allowance{
		FacilityID: f.ID, Year: year, Origin: domain.OriginBorrow,
		Quantity: qty, Status: domain.AllowAvailable,
	})
	if err != nil {
		return 0, err
	}
	// Repayment obligation: due at dueYear, outstanding.
	if _, err := store.CreateBorrowObligationTx(ctx, q, &domain.BorrowObligation{
		FacilityID: f.ID, BorrowYear: year, DueYear: dueYear,
		Quantity: qty, Status: domain.BorrowOutstanding,
	}); err != nil {
		return 0, err
	}
	// Ledger.
	if _, err := store.CreateLedgerTx(ctx, q, &domain.LedgerEntry{
		FacilityID: f.ID, Year: year, Direction: domain.LedInflow,
		Kind: domain.KindBorrowIn, Quantity: qty, RefID: id,
	}); err != nil {
		return 0, err
	}
	return id, nil
}

// RepayFromSurplus applies `surplus` tons of a facility's later-year surplus to
// outstanding borrow obligations, oldest-first (by borrow_year, then id).
// Returns the total repaid. Obligations fully repaid become status=repaid.
// This encodes the "borrow repayment is chronological" boundary constraint.
func (s *Service) RepayFromSurplus(ctx context.Context, q store.DBTX, facilityID int64, upToYear int, surplus int64) (int64, error) {
	if surplus <= 0 {
		return 0, nil
	}
	obs, err := store.ListOutstandingBorrowBefore(ctx, q, facilityID, upToYear)
	if err != nil {
		return 0, err
	}
	remaining := surplus
	var totalRepaid int64
	for _, o := range obs {
		if remaining <= 0 {
			break
		}
		applied, err := store.ApplyBorrowRepayment(ctx, q, o.ID, remaining)
		if err != nil {
			return totalRepaid, err
		}
		if applied > 0 {
			// Ledger the repayment in the obligation's due year (the year the
			// surplus was realized that repays it).
			if _, err := store.CreateLedgerTx(ctx, q, &domain.LedgerEntry{
				FacilityID: facilityID, Year: upToYear, Direction: domain.LedOutflow,
				Kind: domain.KindBorrowRepay, Quantity: applied, RefID: o.ID,
			}); err != nil {
				return totalRepaid, err
			}
		}
		remaining -= applied
		totalRepaid += applied
	}
	return totalRepaid, nil
}

// TradeSettle transfers `qty` available allowance from seller to buyer for a
// year. Both facilities must be in the same scheme (cross-scheme trades are
// rejected). Marks the trade settled and records ledger entries on both sides.
func (s *Service) TradeSettle(ctx context.Context, q store.DBTX, buyer, seller *domain.Facility, year int, qty int64, tradeID int64) error {
	if qty <= 0 {
		return fmt.Errorf("%w: trade qty must be positive", domain.ErrInvariantViolation)
	}
	if buyer.ID == seller.ID {
		return domain.ErrSelfTrade
	}
	if buyer.Scheme != seller.Scheme {
		return domain.ErrCrossSchemeTrade
	}
	// Both years must not be closed.
	if closed, err := yearClosed(ctx, q, buyer.ID, year); err != nil {
		return err
	} else if closed {
		return fmt.Errorf("%w: buyer %d year %d", domain.ErrYearClosed, buyer.ID, year)
	}
	if closed, err := yearClosed(ctx, q, seller.ID, year); err != nil {
		return err
	} else if closed {
		return fmt.Errorf("%w: seller %d year %d", domain.ErrYearClosed, seller.ID, year)
	}
	// Seller must have enough available.
	avail, err := store.SumAvailableAllowance(ctx, q, seller.ID, year)
	if err != nil {
		return err
	}
	if qty > avail {
		return fmt.Errorf("%w: seller %d has %d want %d", domain.ErrInsufficientAllowance, seller.ID, avail, qty)
	}
	// Remove from seller (retire available), add to buyer (trade origin available).
	if _, err := store.RetireAvailableUpToWithReason(ctx, q, seller.ID, year, qty, store.RetirementTrade); err != nil {
		return err
	}
	if _, err := store.CreateAllowanceTx(ctx, q, &domain.Allowance{
		FacilityID: buyer.ID, Year: year, Origin: domain.OriginTrade,
		Quantity: qty, Status: domain.AllowAvailable,
	}); err != nil {
		return err
	}
	// Ledger: seller outflow trade-out, buyer inflow trade-in.
	if _, err := store.CreateLedgerTx(ctx, q, &domain.LedgerEntry{
		FacilityID: seller.ID, Year: year, Direction: domain.LedOutflow,
		Kind: domain.KindTradeOut, Quantity: qty, RefID: tradeID,
	}); err != nil {
		return err
	}
	if _, err := store.CreateLedgerTx(ctx, q, &domain.LedgerEntry{
		FacilityID: buyer.ID, Year: year, Direction: domain.LedInflow,
		Kind: domain.KindTradeIn, Quantity: qty, RefID: tradeID,
	}); err != nil {
		return err
	}
	// Mark trade settled.
	if err := store.SettleTradeTx(ctx, q, tradeID); err != nil {
		return err
	}
	return nil
}

// yearClosed reports whether the (facility, year) compliance record is in a
// terminal (locked) state.
func yearClosed(ctx context.Context, q store.DBTX, facilityID int64, year int) (bool, error) {
	cy, err := store.GetComplianceYearTx(ctx, q, facilityID, year)
	if err != nil {
		return false, err
	}
	if cy == nil {
		return false, nil
	}
	return cy.Status.IsClosed(), nil
}
