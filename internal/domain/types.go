package domain

// Facility is a regulated installation under a compliance scheme.
type Facility struct {
	ID               int64           `json:"id"`
	Code             string          `json:"code"`               // unique label
	Name             string          `json:"name"`
	Scheme           Scheme          `json:"scheme"`
	Sector           string          `json:"sector"`
	BaselineEmission int64           `json:"baseline_emission"`  // tCO2e reference
	AllocMethod      AllocationMethod `json:"alloc_method"`
	AllocRate        int             `json:"alloc_rate"`         // percentage 0..100 of baseline
	BankCapPct       int             `json:"bank_cap_pct"`       // max bankable fraction of prior-year allocation (0..100)
	BorrowTerm       int             `json:"borrow_term"`        // repayment window in years
	GWPVersion       string          `json:"gwp_version"`       // GWP version the scheme mandates
	PenaltyPerTon    int64           `json:"penalty_per_ton"`   // cents per shortfall ton
	PenaltyFloor     int64           `json:"penalty_floor"`     // min penalty cents
	CreatedAt        string          `json:"created_at"`
}

// EmissionSource is a single GHG-producing activity at a facility.
type EmissionSource struct {
	ID            int64  `json:"id"`
	FacilityID    int64  `json:"facility_id"`
	Scope         Scope  `json:"scope"`
	Gas           Gas    `json:"gas"`
	ActivityUnit  string `json:"activity_unit"`
	EmissionFactor int64  `json:"emission_factor"` // tCO2e (or t gas when needs_gwp) per activity unit × 1000
	NeedsGWP      bool   `json:"needs_gwp"`
	GWPVersion    string `json:"gwp_version"`
	CreatedAt     string `json:"created_at"`
}

// ActivityRecord is one year's activity data for a source.
type ActivityRecord struct {
	ID                int64  `json:"id"`
	SourceID          int64  `json:"source_id"`
	FacilityID        int64  `json:"facility_id"`
	Year              int    `json:"year"`
	ActivityValue     int64  `json:"activity_value"`     // raw activity amount × 1000
	ComputedEmission  int64  `json:"computed_emission"`  // tCO2e × 1000
	RecordedAt       string `json:"recorded_at"`
}

// EmissionResult is the aggregated emission for a facility in a year.
type EmissionResult struct {
	FacilityID int64 `json:"facility_id"`
	Year       int   `json:"year"`
	Scope1     int64 `json:"scope1"`
	Scope2     int64 `json:"scope2"`
	Scope3     int64 `json:"scope3"`
	TotalCO2e  int64 `json:"total_co2e"`
	ComputedAt string `json:"computed_at"`
}

// Allowance is a quantity of emission allowance at a facility/year.
type Allowance struct {
	ID         int64           `json:"id"`
	FacilityID int64           `json:"facility_id"`
	Year       int             `json:"year"`
	Origin     AllowanceOrigin `json:"origin"`
	Quantity   int64           `json:"quantity"` // tCO2e × 1000
	Status     AllowanceStatus `json:"status"`
	CreatedAt  string          `json:"created_at"`
}

// LedgerEntry records one allowance movement for a facility/year.
type LedgerEntry struct {
	ID         int64           `json:"id"`
	FacilityID int64           `json:"facility_id"`
	Year       int             `json:"year"`
	Direction  LedgerDirection `json:"direction"`
	Kind       LedgerKind      `json:"kind"`
	Quantity   int64           `json:"quantity"`
	RefID      int64           `json:"ref_id"`
	CreatedAt  string          `json:"created_at"`
}

// Trade is a pending/settled allowance transfer between two facilities.
type Trade struct {
	ID               int64        `json:"id"`
	BuyerFacilityID  int64        `json:"buyer_facility_id"`
	SellerFacilityID int64        `json:"seller_facility_id"`
	Year             int          `json:"year"`
	Quantity         int64        `json:"quantity"`
	Price            int64        `json:"price"` // cents
	Status           TradeStatus  `json:"status"`
	CreatedAt        string       `json:"created_at"`
	SettledAt        string       `json:"settled_at"`
}

// ComplianceYear is the state of a (facility, year) compliance pair.
type ComplianceYear struct {
	Year              int         `json:"year"`
	FacilityID        int64       `json:"facility_id"`
	Status            YearStatus  `json:"status"`
	AvailableAllowance int64      `json:"available_allowance"` // tCO2e × 1000
	TotalEmission      int64      `json:"total_emission"`      // tCO2e × 1000
	Shortfall          int64      `json:"shortfall"`           // emission - available; >0 shortfall, <0 surplus
	Penalty            int64      `json:"penalty"`            // cents
	ClosedAt           string     `json:"closed_at"`
}

// BorrowObligation is a future-year repayment owed from a borrow.
type BorrowObligation struct {
	ID         int64        `json:"id"`
	FacilityID int64        `json:"facility_id"`
	BorrowYear int          `json:"borrow_year"` // year the borrow happened
	DueYear    int          `json:"due_year"`   // year it must be repaid from
	Quantity   int64        `json:"quantity"`   // tCO2e × 1000 still owed
	Repaid     int64        `json:"repaid"`
	Status     BorrowStatus `json:"status"`
	CreatedAt  string       `json:"created_at"`
}

// GWPRow is a row of the global-warming-potential table.
type GWPRow struct {
	Gas        string `json:"gas"`
	GWPVersion string `json:"gwp_version"`
	Value      int64  `json:"value"` // ×1000
}

// ComplianceReportRow is one facility's compliance summary for a year.
type ComplianceReportRow struct {
	FacilityID        int64  `json:"facility_id"`
	FacilityCode      string `json:"facility_code"`
	Year              int    `json:"year"`
	Scope1            int64  `json:"scope1"`
	Scope2            int64  `json:"scope2"`
	Scope3            int64  `json:"scope3"`
	TotalEmission      int64  `json:"total_emission"`
	AvailableAllowance int64 `json:"available_allowance"`
	Shortfall         int64  `json:"shortfall"`
	Penalty           int64  `json:"penalty"`
	Status            string `json:"status"`
}

// EmissionsTrendRow is one facility-year in an emissions trend report.
type EmissionsTrendRow struct {
	FacilityID   int64  `json:"facility_id"`
	FacilityCode string `json:"facility_code"`
	Year        int    `json:"year"`
	Scope1      int64  `json:"scope1"`
	Scope2      int64  `json:"scope2"`
	Scope3      int64  `json:"scope3"`
	TotalCO2e   int64  `json:"total_co2e"`
}

// AllowanceLedgerRow is one row of the per-facility allowance ledger report.
type AllowanceLedgerRow struct {
	FacilityID int64           `json:"facility_id"`
	FacilityCode string        `json:"facility_code"`
	Year       int            `json:"year"`
	Origin     AllowanceOrigin `json:"origin"`
	Status     AllowanceStatus `json:"status"`
	Quantity   int64           `json:"quantity"`
}

// YearSummaryRow is one facility's summary in a year.
type YearSummaryRow struct {
	FacilityID        int64  `json:"facility_id"`
	FacilityCode      string `json:"facility_code"`
	Status            string `json:"status"`
	TotalEmission     int64  `json:"total_emission"`
	AvailableAllowance int64 `json:"available_allowance"`
	Shortfall         int64  `json:"shortfall"`
	Penalty           int64  `json:"penalty"`
}

// FacilityDetail bundles a facility with its allowance summary.
type FacilityDetail struct {
	Facility          Facility  `json:"facility"`
	SourceCount       int       `json:"source_count"`
	TotalAllowance    int64     `json:"total_allowance"`
	RetiredAllowance  int64     `json:"retired_allowance"`
}
