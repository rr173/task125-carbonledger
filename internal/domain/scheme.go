package domain

// SchemeConfig holds the compliance rules a scheme mandates: the GWP version
// used to normalize non-CO2 gases, default bank/borrow parameters, the
// penalty schedule (tiered), and the default allocation rate. Facilities
// inherit these defaults on creation when they don't override them.
type SchemeConfig struct {
	Scheme        Scheme `json:"scheme"`
	GWPVersion    string `json:"gwp_version"`
	DefaultBankCapPct  int   `json:"default_bank_cap_pct"`
	DefaultBorrowTerm  int   `json:"default_borrow_term"`
	DefaultAllocRate   int   `json:"default_alloc_rate"`
	PenaltySchedule []PenaltyTier `json:"penalty_schedule"`
}

// PenaltyTier is one band of a tiered penalty schedule. Shortfall tons in
// [FromTon, ToTon) are charged PerTonCents. ToTon==0 means open-ended upper.
type PenaltyTier struct {
	FromTon      int64 `json:"from_ton"`
	ToTon        int64 `json:"to_ton"`        // 0 = open-ended
	PerTonCents  int64 `json:"per_ton_cents"`
}

// ForecastPoint is one year's projected emissions vs allowance position.
type ForecastPoint struct {
	Year                  int    `json:"year"`
	ProjectedEmission     int64  `json:"projected_emission"`
	ProjectedAllowance    int64  `json:"projected_allowance"`
	BankedIn              int64  `json:"banked_in"`
	BorrowedIn            int64  `json:"borrowed_in"`
	ProjectedShortfall    int64  `json:"projected_shortfall"` // emission - allowance
	CumulativePosition    int64  `json:"cumulative_position"`
}

// ForecastResult is a multi-year compliance projection for a facility.
type ForecastResult struct {
	FacilityID int64           `json:"facility_id"`
	BaseYear   int             `json:"base_year"`
	Horizon    int             `json:"horizon"`
	GrowthRate int             `json:"growth_rate"` // percent/year emission growth
	Points     []ForecastPoint `json:"points"`
	GapToTarget int64          `json:"gap_to_target"` // cumulative shortfall over horizon
	Recommendation string      `json:"recommendation"`
}

// NetZeroTarget is a facility's emissions-reduction trajectory target.
type NetZeroTarget struct {
	ID         int64 `json:"id"`
	FacilityID int64 `json:"facility_id"`
	BaseYear   int   `json:"base_year"`
	BaseEmission int64 `json:"base_emission"`
	TargetYear int   `json:"target_year"`
	TargetEmission int64 `json:"target_emission"` // goal at target_year (0 = net zero)
	LinearAnnualReduction int64 `json:"linear_annual_reduction"`
	CreatedAt string `json:"created_at"`
}
