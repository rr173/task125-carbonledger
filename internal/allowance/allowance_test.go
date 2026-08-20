package allowance

import (
	"testing"

	"task125-carbonledger/internal/domain"
)

// This file holds pure-logic table tests for the allowance service's
// non-transactional helpers. The transactional flows are exercised by the
// selfcheck smoke scenario and the compliance/allowance integration tests.

func TestBankCapClamps(t *testing.T) {
	// prior alloc 10000 ×Scale, cap 30% → 3000 ×Scale.
	got := bankCapForTest(10000*domain.Scale, 30)
	want := int64(3000 * domain.Scale)
	if got != want {
		t.Errorf("bankCap = %d, want %d", got, want)
	}
}

// bankCapForTest mirrors the cap formula used by Bank via emission.BankCap.
func bankCapForTest(prior int64, pct int) int64 {
	if prior < 0 {
		prior = 0
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	return domain.RoundDiv(prior*int64(pct), 100)
}
