package domain

// OffsetProject is a carbon-credit-generating project (removal/reduction).
// Credits issued from a project can be retired against a facility's emissions
// shortfall as an alternative compliance instrument to allowances.
type OffsetProject struct {
	ID            int64   `json:"id"`
	RegistryCode  string  `json:"registry_code"`  // unique registry serial
	Name          string  `json:"name"`
	Methodology   string  `json:"methodology"`    // e.g. A/R, REDD+, ACM0001
	Country       string  `json:"country"`
	VintageYear   int     `json:"vintage_year"`
	TotalIssued  int64   `json:"total_issued"`    // tCO2e ×Scale issued
	Status        OffsetProjectStatus `json:"status"`
	CreatedAt     string  `json:"created_at"`
}

// OffsetProjectStatus is the lifecycle state of an offset project.
type OffsetProjectStatus string

const (
	OffsetRegistered OffsetProjectStatus = "registered"
	OffsetActive      OffsetProjectStatus = "active"
	OffsetSuspended   OffsetProjectStatus = "suspended"
	OffsetRetired     OffsetProjectStatus = "retired" // project-level retirement
)

// IsValid reports whether s is a recognized offset project status.
func (s OffsetProjectStatus) IsValid() bool {
	switch s {
	case OffsetRegistered, OffsetActive, OffsetSuspended, OffsetRetired:
		return true
	}
	return false
}

// OffsetCredit is a vintage batch of credits from a project. Credits are
// available until retired against a facility's shortfall.
type OffsetCredit struct {
	ID         int64  `json:"id"`
	ProjectID  int64  `json:"project_id"`
	VintageYear int   `json:"vintage_year"`
	Quantity   int64 `json:"quantity"`   // tCO2e ×Scale
	Retired    int64 `json:"retired"`   // retired quantity
	Available  int64 `json:"available"` // quantity - retired
	CreatedAt  string `json:"created_at"`
}

// OffsetRetirement records a credit retirement against a facility/year shortfall.
type OffsetRetirement struct {
	ID         int64  `json:"id"`
	CreditID   int64  `json:"credit_id"`
	FacilityID int64  `json:"facility_id"`
	Year       int    `json:"year"`
	Quantity   int64  `json:"quantity"` // tCO2e ×Scale retired
	Note       string `json:"note"`
	CreatedAt  string `json:"created_at"`
}
