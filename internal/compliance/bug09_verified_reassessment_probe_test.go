package compliance

import (
	"testing"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/facility"
	"task125-carbonledger/internal/verify"
)

func TestBug09_VerifiedEmissionCannotBeReassessed(t *testing.T) {
	st := cnewStore(t)
	defer st.Close()
	fs := facility.New(st)
	cs := New(st)
	vs := verify.New(st)
	f := cmustFacility(t, fs, "BUG9")
	src := addCO2Source(t, fs, f, domain.Scale)
	if _, err := fs.RecordActivity(cctx(), src, 2026, 10*domain.Scale); err != nil { t.Fatalf("activity: %v", err) }
	if _, err := cs.Assess(cctx(), f.ID, 2026); err != nil { t.Fatalf("assess: %v", err) }
	vid, err := vs.CreateVerifier(cctx(), &domain.Verifier{Code: "BUG9-V", Name: "BUG9-V", Accreditation: "ISO14065", Active: true})
	if err != nil { t.Fatalf("verifier: %v", err) }
	if err := vs.Statement(cctx(), &domain.VerificationStatement{FacilityID: f.ID, Year: 2026, VerifierID: vid, Status: domain.VerifyVerified}); err != nil { t.Fatalf("verify: %v", err) }
	if _, err := cs.Assess(cctx(), f.ID, 2026); err == nil {
		t.Fatal("expected reassessment of a verified emission result to be rejected")
	}
}
