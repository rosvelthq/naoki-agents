package llmusage

// Fixed-point money math for LLM usage.
//
// Contract:
//   - Message rows may keep catalog-native (scaled, factor) pairs.
//   - Turns, plates, period totals, and SSE always use DefaultScaleFactor /
//     DefaultCreditsScaleFactor after CanonicalCost / CanonicalCredits.
//   - Never SUM scaled values across rows that may differ in factor — always
//     Rescale first via these helpers (or the matching SQL function).

// Money is one fixed-point amount with its divisor.
type Money struct {
	Scaled int64
	Factor int64
}

// MulDivRound computes round(value * multiplier / divisor) in integer space.
// Non-positive inputs yield 0.
func MulDivRound(value, multiplier, divisor int64) int64 {
	if value <= 0 || multiplier <= 0 || divisor <= 0 {
		return 0
	}
	whole, remainder := value/divisor, value%divisor
	return whole*multiplier + (remainder*multiplier+divisor/2)/divisor
}

// Rescale converts scaled units from fromFactor to toFactor with MulDivRound.
func Rescale(scaled, fromFactor, toFactor int64) int64 {
	if scaled <= 0 || toFactor <= 0 {
		return 0
	}
	if fromFactor <= 0 {
		fromFactor = DefaultScaleFactor
	}
	if fromFactor == toFactor {
		return scaled
	}
	return MulDivRound(scaled, toFactor, fromFactor)
}

// NormalizeFactor returns factor when positive, otherwise DefaultScaleFactor.
func NormalizeFactor(factor int64) int64 {
	if factor <= 0 {
		return DefaultScaleFactor
	}
	return factor
}

// NormalizeCreditsFactor returns factor when positive, otherwise DefaultCreditsScaleFactor.
func NormalizeCreditsFactor(factor int64) int64 {
	if factor <= 0 {
		return DefaultCreditsScaleFactor
	}
	return factor
}

// CanonicalCost rescales cost into DefaultScaleFactor units.
func CanonicalCost(scaled, fromFactor int64) int64 {
	return Rescale(scaled, NormalizeFactor(fromFactor), DefaultScaleFactor)
}

// CanonicalCredits rescales credits into DefaultCreditsScaleFactor units.
func CanonicalCredits(scaled, fromFactor int64) int64 {
	return Rescale(scaled, NormalizeCreditsFactor(fromFactor), DefaultCreditsScaleFactor)
}

// CanonicalCostMoney returns cost money in the product aggregate scale.
func CanonicalCostMoney(m Money) Money {
	return Money{Scaled: CanonicalCost(m.Scaled, m.Factor), Factor: DefaultScaleFactor}
}

// CanonicalCreditsMoney returns credits money in the product aggregate scale.
func CanonicalCreditsMoney(m Money) Money {
	return Money{Scaled: CanonicalCredits(m.Scaled, m.Factor), Factor: DefaultCreditsScaleFactor}
}

// SumCanonicalCosts sums heterogeneous cost amounts into DefaultScaleFactor units.
func SumCanonicalCosts(parts ...Money) Money {
	var sum int64
	for _, p := range parts {
		sum += CanonicalCost(p.Scaled, p.Factor)
	}
	return Money{Scaled: sum, Factor: DefaultScaleFactor}
}

// SumCanonicalCredits sums heterogeneous credit amounts into DefaultCreditsScaleFactor units.
func SumCanonicalCredits(parts ...Money) Money {
	var sum int64
	for _, p := range parts {
		sum += CanonicalCredits(p.Scaled, p.Factor)
	}
	return Money{Scaled: sum, Factor: DefaultCreditsScaleFactor}
}

// DeltaCanonicalCost is Canonical(next) - Canonical(prev) for plate/turn corrections.
func DeltaCanonicalCost(next, prev Money) int64 {
	return CanonicalCost(next.Scaled, next.Factor) - CanonicalCost(prev.Scaled, prev.Factor)
}

// DeltaCanonicalCredits is Canonical(next) - Canonical(prev) for plate/turn corrections.
func DeltaCanonicalCredits(next, prev Money) int64 {
	return CanonicalCredits(next.Scaled, next.Factor) - CanonicalCredits(prev.Scaled, prev.Factor)
}
