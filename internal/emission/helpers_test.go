package emission

import (
	"context"
	"testing"

	"task125-carbonledger/internal/store"
)

// testCtx returns a background context.
func testCtx() context.Context { return context.Background() }

// openMemDB opens an in-memory SQLite store for tests.
func openMemDB(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return st
}
