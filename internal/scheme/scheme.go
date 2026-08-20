// Package scheme holds the compliance-program rule registry. Each scheme
// mandates a GWP version (for CO2e normalization), default bank/borrow
// parameters, a default allocation rate, and a tiered penalty schedule.
// Facilities inherit these defaults on creation when they don't override them.
// The package is a leaf over domain + store (read-mostly); it seeds the
// built-in scheme configs and resolves a penalty from the schedule.
package scheme

import (
	"fmt"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/store"
)

// Service resolves scheme rules.
type Service struct {
	st *store.Store
	// configs is the in-memory registry of built-in scheme configs. Seeded
	// once; lookups never touch the DB.
	configs map[domain.Scheme]domain.SchemeConfig
}

// New returns a scheme Service with the built-in configs seeded.
func New(st *store.Store) *Service {
	s := &Service{st: st, configs: map[domain.Scheme]domain.SchemeConfig{}}
	s.seedDefaults()
	return s
}

// Store exposes the underlying store.
func (s *Service) Store() *store.Store { return s.st }

// seedDefaults populates the built-in scheme configurations. These mirror the
// real-world shape of an ETS (tight bank cap, steep penalty), a CCS (moderate),
// and a VCS (lenient, voluntary so no statutory penalty).
func (s *Service) seedDefaults() {
	s.configs[domain.SchemeETS] = domain.SchemeConfig{
		Scheme: domain.SchemeETS, GWPVersion: "AR5",
		DefaultBankCapPct: 30, DefaultBorrowTerm: 2, DefaultAllocRate: 80,
		PenaltySchedule: []domain.PenaltyTier{
			{FromTon: 0, ToTon: 1000, PerTonCents: 4000},
			{FromTon: 1000, ToTon: 0, PerTonCents: 8000}, // open-ended
		},
	}
	s.configs[domain.SchemeCCS] = domain.SchemeConfig{
		Scheme: domain.SchemeCCS, GWPVersion: "AR5",
		DefaultBankCapPct: 50, DefaultBorrowTerm: 3, DefaultAllocRate: 90,
		PenaltySchedule: []domain.PenaltyTier{
			{FromTon: 0, ToTon: 0, PerTonCents: 3000},
		},
	}
	s.configs[domain.SchemeVCS] = domain.SchemeConfig{
		Scheme: domain.SchemeVCS, GWPVersion: "AR5",
		DefaultBankCapPct: 100, DefaultBorrowTerm: 0, DefaultAllocRate: 100,
		PenaltySchedule: nil, // voluntary: no statutory penalty
	}
}

// Config returns the config for a scheme. Unknown schemes yield an error.
func (s *Service) Config(sc domain.Scheme) (domain.SchemeConfig, error) {
	c, ok := s.configs[sc]
	if !ok {
		return domain.SchemeConfig{}, fmt.Errorf("%w: scheme %s", domain.ErrInvalidScheme, sc)
	}
	return c, nil
}

// ApplyDefaults fills a facility's unset scheme-derived fields from the
// scheme config: GWPVersion, BankCapPct (if 0), BorrowTerm (if 0), AllocRate
// (if 0), PenaltyPerTon (set from the first tier's rate), PenaltyFloor (0).
// This is called at facility creation.
func (s *Service) ApplyDefaults(f *domain.Facility) error {
	cfg, err := s.Config(f.Scheme)
	if err != nil {
		return err
	}
	f.GWPVersion = cfg.GWPVersion
	if f.BankCapPct == 0 {
		f.BankCapPct = cfg.DefaultBankCapPct
	}
	if f.BorrowTerm == 0 {
		f.BorrowTerm = cfg.DefaultBorrowTerm
	}
	if f.AllocRate == 0 {
		f.AllocRate = cfg.DefaultAllocRate
	}
	if len(cfg.PenaltySchedule) > 0 && f.PenaltyPerTon == 0 {
		f.PenaltyPerTon = cfg.PenaltySchedule[0].PerTonCents
	}
	return nil
}

// Penalty computes the tiered penalty (cents) for a shortfall given the
// scheme's schedule. Shortfall tons in each tier [FromTon, ToTon) are charged
// that tier's rate. ToTon==0 means open-ended. The floor (facility's
// PenaltyFloor) is applied as a lower bound after the tiered sum.
func (s *Service) Penalty(sc domain.Scheme, shortfallTons int64, floor int64) (int64, error) {
	cfg, err := s.Config(sc)
	if err != nil {
		return 0, err
	}
	if shortfallTons <= 0 {
		return 0, nil
	}
	if len(cfg.PenaltySchedule) == 0 {
		// voluntary scheme: no statutory penalty.
		return 0, nil
	}
	var penalty int64
	remaining := shortfallTons
	for _, tier := range cfg.PenaltySchedule {
		if remaining <= 0 {
			break
		}
		// tons in this tier = min(remaining, tier width). width = ToTon-FromTon
		// if ToTon>0 else remaining (open-ended).
		width := remaining
		if tier.ToTon > 0 {
			cap := tier.ToTon - tier.FromTon
			if cap < width {
				width = cap
			}
		}
		if width < 0 {
			width = 0
		}
		penalty += width * tier.PerTonCents
		remaining -= width
	}
	if penalty < floor {
		penalty = floor
	}
	return penalty, nil
}

// GWPVersionFor resolves the mandated GWP version for a scheme (the single
// source of truth for CO2e normalization within a scheme).
func (s *Service) GWPVersionFor(sc domain.Scheme) (string, error) {
	cfg, err := s.Config(sc)
	if err != nil {
		return "", err
	}
	return cfg.GWPVersion, nil
}

// ListSchemes returns all registered scheme configs (for the admin UI).
func (s *Service) ListSchemes() []domain.SchemeConfig {
	out := make([]domain.SchemeConfig, 0, len(s.configs))
	for _, c := range s.configs {
		out = append(out, c)
	}
	return out
}

// EnsureSchemeConsistent verifies a facility's declared GWPVersion matches the
// scheme's mandated version. This enforces the "single GWP version per scheme"
// boundary: a facility declaring a different version is a核算 error.
func (s *Service) EnsureSchemeConsistent(f *domain.Facility) error {
	want, err := s.GWPVersionFor(f.Scheme)
	if err != nil {
		return err
	}
	if f.GWPVersion != "" && f.GWPVersion != want {
		return fmt.Errorf("%w: facility %s declares %s, scheme mandates %s",
			domain.ErrGWPVersionMismatch, f.Code, f.GWPVersion, want)
	}
	return nil
}

// ValidateFacility enforces scheme-owned invariants at every registration
// boundary, including callers that do not pass through the HTTP defaults
// handler.
func ValidateFacility(f *domain.Facility) error {
	var want string
	switch f.Scheme {
	case domain.SchemeETS, domain.SchemeCCS, domain.SchemeVCS:
		want = "AR5"
	default:
		return fmt.Errorf("%w: scheme %s", domain.ErrInvalidScheme, f.Scheme)
	}
	if f.GWPVersion != want {
		return fmt.Errorf("%w: facility %s declares %s, scheme mandates %s", domain.ErrGWPVersionMismatch, f.Code, f.GWPVersion, want)
	}
	return nil
}
