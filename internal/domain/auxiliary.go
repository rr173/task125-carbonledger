package domain

// EFEntry is an emission-factor library record. Sources can reference an EF
// entry by name+version rather than hardcoding a factor, so the whole fleet
// updates when a factor is revised.
type EFEntry struct {
	ID            int64   `json:"id"`
	Name          string  `json:"name"`            // e.g. "natural_gas_combustion"
	Fuel          string  `json:"fuel"`           // e.g. "natural_gas"
	ActivityUnit  string  `json:"activity_unit"`   // e.g. "GJ"
	EmissionFactor int64  `json:"emission_factor"` // tCO2e (or t gas) per activity unit ×Scale
	Gas           Gas     `json:"gas"`
	GWPVersion    string  `json:"gwp_version"`     // "" for CO2 (no GWP needed)
	Version       string  `json:"version"`        // EF revision label
	Scope         Scope   `json:"scope"`
	Superseded    bool    `json:"superseded"`     // true if a newer version supersedes it
	CreatedAt     string  `json:"created_at"`
}

// Verifier is an accredited third-party verifier of emission results.
type Verifier struct {
	ID        int64  `json:"id"`
	Code      string `json:"code"`      // unique
	Name      string `json:"name"`
	Accreditation string `json:"accreditation"`
	Active    bool   `json:"active"`
	CreatedAt string `json:"created_at"`
}

// VerificationStatement is a verifier's attestation on a facility/year emission
// result. A verified result is locked: it cannot be reassessed.
type VerificationStatement struct {
	ID         int64               `json:"id"`
	FacilityID int64               `json:"facility_id"`
	Year       int                 `json:"year"`
	VerifierID int64               `json:"verifier_id"`
	Status     VerificationStatus  `json:"status"`
	Opinion    string             `json:"opinion"`    // reasonable_limited / reasonable / adverse
	Note       string             `json:"note"`
	CreatedAt  string             `json:"created_at"`
}

// VerificationStatus is the state of a verification statement.
type VerificationStatus string

const (
	VerifyPending  VerificationStatus = "pending"
	VerifyVerified VerificationStatus = "verified"
	VerifyRejected VerificationStatus = "rejected"
	VerifyWithdrawn VerificationStatus = "withdrawn"
)

// IsValid reports whether s is a recognized verification status.
func (s VerificationStatus) IsValid() bool {
	switch s {
	case VerifyPending, VerifyVerified, VerifyRejected, VerifyWithdrawn:
		return true
	}
	return false
}

// IsLocking reports whether the status locks the emission result from reassessment.
func (s VerificationStatus) IsLocking() bool { return s == VerifyVerified }

// AuditEvent records one state transition in the compliance lifecycle. The
// audit log is append-only; state can be reconstructed from the event stream.
type AuditEvent struct {
	ID         int64  `json:"id"`
	FacilityID int64  `json:"facility_id"`
	Year       int    `json:"year"`
	Actor      string `json:"actor"` // operation that caused the event
	Kind       AuditKind `json:"kind"`
	Detail     string `json:"detail"` // JSON-encoded payload
	CreatedAt  string `json:"created_at"`
}

// AuditKind is the category of an audit event.
type AuditKind string

const (
	AuditAssess    AuditKind = "assess"
	AuditReconcile AuditKind = "reconcile"
	AuditClose     AuditKind = "close"
	AuditReopen    AuditKind = "reopen"
	AuditBank      AuditKind = "bank"
	AuditBorrow    AuditKind = "borrow"
	AuditTrade     AuditKind = "trade"
	AuditOffset    AuditKind = "offset"
	AuditVerify    AuditKind = "verify"
	AuditAllocate  AuditKind = "allocate"
)
