// Package domain holds the shared types, enums, integer math helpers and
// sentinel errors for the carbon emissions accounting & allowance trading
// engine. It is a leaf package: it imports no other internal package so the
// emission math (and the store) can depend on it without forming cycles with
// the business services.
package domain

import "errors"

// Scheme is a regulatory compliance program (e.g. cap-and-trade plan).
type Scheme string

const (
	SchemeETS  Scheme = "ets"  // emissions trading scheme
	SchemeCCS  Scheme = "ccs"  // carbon credit scheme
	SchemeVCS  Scheme = "vcs"  // voluntary carbon standard
)

// IsValid reports whether s is a recognized scheme.
func (s Scheme) IsValid() bool {
	switch s {
	case SchemeETS, SchemeCCS, SchemeVCS:
		return true
	}
	return false
}

// Scope is the GHG Protocol emissions scope.
type Scope int

const (
	Scope1 Scope = 1 // direct combustion/process
	Scope2 Scope = 2 // purchased electricity/heat
	Scope3 Scope = 3 // value chain
)

// IsValid reports whether sc is a recognized scope.
func (sc Scope) IsValid() bool {
	return sc == Scope1 || sc == Scope2 || sc == Scope3
}

// Gas is a greenhouse gas type.
type Gas string

const (
	GasCO2  Gas = "co2"
	GasCH4  Gas = "ch4"
	GasN2O  Gas = "n2o"
	GasHFC Gas = "hfc"
	GasPFC Gas = "pfc"
	GasSF6 Gas = "sf6"
)

// NeedsGWP reports whether the gas must be multiplied by a GWP factor to be
// expressed in CO2e. CO2 is already the reference gas (GWP=1).
func (g Gas) NeedsGWP() bool { return g != GasCO2 }

// IsValid reports whether g is a recognized gas type.
func (g Gas) IsValid() bool {
	switch g {
	case GasCO2, GasCH4, GasN2O, GasHFC, GasPFC, GasSF6:
		return true
	}
	return false
}

// AllocationMethod is how a facility's allowance is derived.
type AllocationMethod string

const (
	AllocGrandfather AllocationMethod = "grandfather" // historical_emission × rate
	AllocBaseline    AllocationMethod = "baseline"    // baseline_emission × rate
)

// IsValid reports whether m is a recognized allocation method.
func (m AllocationMethod) IsValid() bool {
	switch m {
	case AllocGrandfather, AllocBaseline:
		return true
	}
	return false
}

// YearStatus is the lifecycle state of a (facility, year) compliance pair.
type YearStatus string

const (
	YearOpen       YearStatus = "open"        // accepting activity data, trades, bank/borrow
	YearAssessing  YearStatus = "assessing"   // emissions computed, allowance available
	YearReconciled YearStatus = "reconciled"  // allowance retired against emissions
	YearCompliant  YearStatus = "compliant"   // closed: allowance >= emissions
	YearBreach     YearStatus = "breach"      // closed: allowance < emissions, penalty
)

// IsClosed reports whether the year is in a terminal (locked) state.
func (s YearStatus) IsClosed() bool {
	return s == YearCompliant || s == YearBreach
}

// AllowanceOrigin is how a quantity of allowance came to a facility/year.
type AllowanceOrigin string

const (
	OriginAllocation AllowanceOrigin = "allocation" // allocated by the scheme
	OriginBank       AllowanceOrigin = "bank"       // banked (carried) from prior year
	OriginBorrow     AllowanceOrigin = "borrow"     // borrowed from a future year
	OriginTrade      AllowanceOrigin = "trade"      // acquired via trade
	OriginCredit     AllowanceOrigin = "credit"     // credit from over-baseline reduction
)

// AllowanceStatus is the lifecycle state of an allowance record.
type AllowanceStatus string

const (
	AllowAvailable AllowanceStatus = "available"
	AllowRetired   AllowanceStatus = "retired"   // consumed by reconciliation
	AllowBanked    AllowanceStatus = "banked"    // carried to next year
	AllowBorrowed  AllowanceStatus = "borrowed"  // owed back; not freely available
	AllowForfeit   AllowanceStatus = "forfeit"   // expired (over bank cap)
)

// LedgerDirection is the sign of a ledger entry.
type LedgerDirection string

const (
	LedInflow  LedgerDirection = "inflow"
	LedOutflow LedgerDirection = "outflow"
)

// LedgerKind is the business reason for an allowance movement.
type LedgerKind string

const (
	KindAllocate    LedgerKind = "allocate"
	KindBankIn      LedgerKind = "bank-in"
	KindBankOut     LedgerKind = "bank-out"
	KindBorrowIn    LedgerKind = "borrow-in"
	KindBorrowRepay LedgerKind = "borrow-repay"
	KindRetire      LedgerKind = "retire"
	KindTradeIn     LedgerKind = "trade-in"
	KindTradeOut    LedgerKind = "trade-out"
	KindForfeit     LedgerKind = "forfeit"
	KindPenaltyAdj  LedgerKind = "penalty-adj"
)

// TradeStatus is the lifecycle state of a trade.
type TradeStatus string

const (
	TradePending  TradeStatus = "pending"
	TradeSettled  TradeStatus = "settled"
	TradeCanceled TradeStatus = "cancelled"
)

// BorrowStatus is the repayment state of a borrow obligation.
type BorrowStatus string

const (
	BorrowOutstanding BorrowStatus = "outstanding"
	BorrowRepaid      BorrowStatus = "repaid"
	BorrowOverdue     BorrowStatus = "overdue"
)

// Sentinel errors used across the engine. The httpapi package maps each to an
// HTTP status; callers wrap with %w to preserve the chain.
var (
	ErrFacilityNotFound      = errors.New("facility not found")
	ErrFacilityExists        = errors.New("facility code already exists")
	ErrSourceNotFound        = errors.New("emission source not found")
	ErrActivityNotFound      = errors.New("activity record not found")
	ErrTradeNotFound         = errors.New("trade not found")
	ErrYearClosed            = errors.New("compliance year is closed")
	ErrYearReopenBlocked     = errors.New("reopen blocked by later closed year")
	ErrYearNotClosed         = errors.New("compliance year is not closed")
	ErrGWPVersionMismatch    = errors.New("gwp version mismatch with scheme")
	ErrBankCapExceeded       = errors.New("bank cap exceeded")
	ErrBorrowTermExceeded    = errors.New("borrow repayment overdue")
	ErrInsufficientAllowance = errors.New("insufficient allowance")
	ErrCrossSchemeTrade      = errors.New("cross-scheme trade not allowed")
	ErrAlreadyReconciled     = errors.New("year already reconciled")
	ErrNotAssessingYet       = errors.New("year not assessed yet")
	ErrInvalidAllocationMethod = errors.New("invalid allocation method")
	ErrInvalidScope          = errors.New("invalid emissions scope")
	ErrInvalidGas            = errors.New("invalid gas type")
	ErrInvalidScheme         = errors.New("invalid scheme")
	ErrTradeAlreadySettled   = errors.New("trade already settled")
	ErrSelfTrade             = errors.New("buyer and seller must differ")
	ErrOffsetProjectNotFound = errors.New("offset project not found")
	ErrOffsetCreditNotFound  = errors.New("offset credit not found")
	ErrOffsetSuspended       = errors.New("offset project suspended")
	ErrOffsetInsufficient    = errors.New("insufficient offset credits")
	ErrEFNotFound            = errors.New("emission factor not found")
	ErrEFSuperseded          = errors.New("emission factor superseded")
	ErrVerifierNotFound      = errors.New("verifier not found")
	ErrAlreadyVerified       = errors.New("emission result already verified")
	ErrResultNotVerified     = errors.New("emission result not verified")
	ErrVerifierInactive      = errors.New("verifier inactive")
	ErrTargetNotFound        = errors.New("net-zero target not found")
	ErrInvariantViolation    = errors.New("invariant violation")
)
