package eflib

import (
	"context"
	"testing"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/store"
)

func ectx() context.Context { return context.Background() }

func enewStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return st
}

// TestCreateAndGet verifies an EF entry round-trips.
func TestCreateAndGet(t *testing.T) {
	st := enewStore(t)
	defer st.Close()
	s := New(st)
	e := &domain.EFEntry{
		Name: "ng_combustion", Fuel: "natural_gas", ActivityUnit: "GJ",
		EmissionFactor: 56 * domain.Scale, Gas: domain.GasCO2,
		Version: "v1", Scope: domain.Scope1,
	}
	id, err := s.Create(ectx(), e)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if id <= 0 {
		t.Fatalf("bad id %d", id)
	}
	got, err := s.Get(ectx(), "ng_combustion", "v1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.EmissionFactor != 56*domain.Scale {
		t.Errorf("ef = %d, want %d", got.EmissionFactor, 56*domain.Scale)
	}
}

// TestReviseSupersedes verifies a revision creates a new version and supersedes the old.
func TestReviseSupersedes(t *testing.T) {
	st := enewStore(t)
	defer st.Close()
	s := New(st)
	if _, err := s.Create(ectx(), &domain.EFEntry{
		Name: "coal_combustion", Fuel: "coal", ActivityUnit: "GJ",
		EmissionFactor: 95 * domain.Scale, Gas: domain.GasCO2,
		Version: "v1", Scope: domain.Scope1,
	}); err != nil {
		t.Fatalf("create v1: %v", err)
	}
	if _, err := s.Revise(ectx(), "coal_combustion", "v2", 90*domain.Scale); err != nil {
		t.Fatalf("revise: %v", err)
	}
	latest, err := s.Latest(ectx(), "coal_combustion")
	if err != nil {
		t.Fatalf("latest: %v", err)
	}
	if latest.Version != "v2" {
		t.Errorf("latest version = %s, want v2", latest.Version)
	}
	if latest.EmissionFactor != 90*domain.Scale {
		t.Errorf("latest ef = %d, want %d", latest.EmissionFactor, 90*domain.Scale)
	}
	// old version is now superseded → Get rejects.
	if _, err := s.Get(ectx(), "coal_combustion", "v1"); err == nil {
		t.Fatalf("expected superseded error for v1")
	}
}

// TestCreateRejectsInvalidGas verifies invalid gas is rejected.
func TestCreateRejectsInvalidGas(t *testing.T) {
	st := enewStore(t)
	defer st.Close()
	s := New(st)
	_, err := s.Create(ectx(), &domain.EFEntry{
		Name: "x", Version: "v1", Gas: "bogus", Scope: domain.Scope1, EmissionFactor: 1,
	})
	if err == nil {
		t.Fatalf("expected invalid gas error")
	}
}
