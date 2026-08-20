package audit

import (
	"context"
	"testing"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/store"
)

func actx() context.Context { return context.Background() }

func anewStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return st
}

// TestLogAndList verifies events append and list in order.
func TestLogAndList(t *testing.T) {
	st := anewStore(t)
	defer st.Close()
	s := New(st)
	if err := s.LogSimple(actx(), 1, 2024, "assess-op", domain.AuditAssess, `{}`); err != nil {
		t.Fatalf("log: %v", err)
	}
	if err := s.LogSimple(actx(), 1, 2024, "close-op", domain.AuditClose, `{}`); err != nil {
		t.Fatalf("log: %v", err)
	}
	evs, err := s.List(actx(), 1, 2024)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(evs) != 2 {
		t.Fatalf("expected 2 events, got %d", len(evs))
	}
	if evs[0].Kind != domain.AuditAssess || evs[1].Kind != domain.AuditClose {
		t.Errorf("order = %s,%s, want assess,close", evs[0].Kind, evs[1].Kind)
	}
}

// TestCount verifies the count.
func TestCount(t *testing.T) {
	st := anewStore(t)
	defer st.Close()
	s := New(st)
	_ = s.LogSimple(actx(), 1, 2024, "x", domain.AuditBank, `{}`)
	_ = s.LogSimple(actx(), 2, 2025, "y", domain.AuditTrade, `{}`)
	n, err := s.Count(actx())
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 2 {
		t.Errorf("count = %d, want 2", n)
	}
}
