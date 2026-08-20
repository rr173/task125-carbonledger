package domain

// RoundDiv performs deterministic integer rounding of numerator/denominator.
// For non-negative numerators it rounds half-up (when 2*remainder >= divisor);
// for negative numerators it rounds half-down so the result is symmetric
// about zero. Used for emission/allowance/penalty math so totals stay integral
// and reproducible across restarts.
func RoundDiv(num, den int64) int64 {
	if den == 0 {
		return 0
	}
	q := num / den
	r := num % den
	if r < 0 {
		// negative numerator: round toward the nearer integer.
		if -2*r >= den {
			q--
		}
		return q
	}
	if 2*r >= den {
		q++
	}
	return q
}

// Scale is the fixed-point scale for emissions/allowances (tCO2e × 1000) and
// for money (cents). Activity values and emission factors are stored in the
// same ×1000 scale so emission = activity × EF / 1000 stays integral.
const Scale = int64(1000)

// MultFixed multiplies two fixed-point (×Scale) values and returns the result
// in the same scale: (a×b)/Scale, using RoundDiv.
func MultFixed(a, b int64) int64 {
	return RoundDiv(a*b, Scale)
}

// ToScaled converts an unscaled integer (e.g. a whole ton) to the ×Scale value.
func ToScaled(v int64) int64 { return v * Scale }

// FromScaled converts a ×Scale value back to whole units (rounded).
func FromScaled(v int64) int64 { return RoundDiv(v, Scale) }

// Clamp returns v clamped to [lo, hi].
func Clamp(v, lo, hi int64) int64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Max returns the larger of two int64 values.
func Max(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// Min returns the smaller of two int64 values.
func Min(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}
