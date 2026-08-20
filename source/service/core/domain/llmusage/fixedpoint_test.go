package llmusage_test

import (
	"fmt"
	"math/big"
	"testing"

	"naokiagents/service/core/domain/llmusage"
)

// refMulDivRound is an independent oracle: round_half_up(value*multiplier/divisor)
// using the same integer half as Go's divisor/2 (truncates toward zero for odds).
func refMulDivRound(value, multiplier, divisor int64) int64 {
	if value <= 0 || multiplier <= 0 || divisor <= 0 {
		return 0
	}
	num := new(big.Int).Mul(big.NewInt(value), big.NewInt(multiplier))
	num.Add(num, big.NewInt(divisor/2))
	num.Div(num, big.NewInt(divisor))
	if !num.IsInt64() {
		panic(fmt.Sprintf("ref overflow: %s", num.String()))
	}
	return num.Int64()
}

func TestMulDivRound_NonPositiveInputs(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name                        string
		value, multiplier, divisor int64
	}{
		{"zero_value", 0, 7, 3},
		{"neg_value", -11, 7, 3},
		{"zero_mult", 11, 0, 3},
		{"neg_mult", 11, -7, 3},
		{"zero_div", 11, 7, 0},
		{"neg_div", 11, 7, -3},
		{"all_neg", -2, -5, -7},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := llmusage.MulDivRound(tc.value, tc.multiplier, tc.divisor); got != 0 {
				t.Fatalf("got %d, want 0", got)
			}
		})
	}
}

func TestMulDivRound_PrimeFactorsExactAndRounded(t *testing.T) {
	t.Parallel()
	cases := []struct {
		value, multiplier, divisor, want int64
		note                             string
	}{
		// Exact with primes.
		{15, 7, 5, 21, "15*7/5 exact"},
		{21, 5, 7, 15, "inverse of above"},
		{11, 13, 11, 13, "cancel value==divisor"},
		{1, 1, 1, 1, "unit"},

		// Odd divisors: half = divisor/2 truncates (7→3, 5→2, 3→1).
		{1, 1, 3, 0, "1/3 rounds down (1+1)/3=0"},
		{2, 1, 3, 1, "2/3 rounds up (2+1)/3=1"},
		{1, 1, 5, 0, "1/5 down"},
		{2, 1, 5, 0, "2/5 down (2+2)/5=0"},
		{3, 1, 5, 1, "3/5 up (3+2)/5=1"},
		{1, 1, 7, 0, "1/7 down"},
		{3, 1, 7, 0, "3/7 exact half? (3+3)/7=0"},
		{4, 1, 7, 1, "4/7 up (4+3)/7=1"},

		// Remainder path only (value < divisor).
		{2, 5, 7, 1, "(10+3)/7=1"},
		{3, 5, 7, 2, "(15+3)/7=2"},
		{5, 7, 11, 3, "(35+5)/11=3"},
		{6, 7, 11, 4, "(42+5)/11=4"},
		{1, 11, 13, 1, "(11+6)/13=1"},
		{6, 11, 13, 5, "(66+6)/13=5"},
		{7, 11, 13, 6, "(77+6)/13=6"},

		// Whole + remainder (value > divisor).
		{10, 3, 7, 4, "whole=1 rem=3 → 3 + (9+3)/7 = 3+1=4"},
		{17, 5, 7, 12, "whole=2 rem=3 → 10 + (15+3)/7 = 10+2=12"},
		{23, 11, 13, 19, "whole=1 rem=10 → 11 + (110+6)/13 = 11+8=19"},

		// Rescale-shaped: odd → DefaultScaleFactor.
		{2, 1_000_000, 3, 666_667, "2/3 of 1e6"},
		{4, 1_000_000, 7, 571_429, "4/7 of 1e6"},
		{5, 1_000_000, 11, 454_545, "5/11 of 1e6"},
		{1, 1_000_000, 17, 58_824, "1/17 of 1e6"},
		{9, 1_000_000, 13, 692_308, "9/13 of 1e6"},

		// Upscale from tiny odd factor.
		{1, 7, 3, 2, "1*(7/3) → (7+1)/3=2"},
		{2, 11, 5, 4, "(22+2)/5=4"},
		{3, 13, 7, 6, "(39+3)/7=6"},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.note, func(t *testing.T) {
			t.Parallel()
			got := llmusage.MulDivRound(tc.value, tc.multiplier, tc.divisor)
			if got != tc.want {
				t.Fatalf("MulDivRound(%d,%d,%d)=%d want %d (%s)",
					tc.value, tc.multiplier, tc.divisor, got, tc.want, tc.note)
			}
			if ref := refMulDivRound(tc.value, tc.multiplier, tc.divisor); ref != got {
				t.Fatalf("oracle mismatch: impl=%d ref=%d", got, ref)
			}
		})
	}
}

func TestMulDivRound_HalfUpBoundaryMatrix(t *testing.T) {
	t.Parallel()
	// For each odd prime divisor, probe remainders around the rounding threshold.
	divisors := []int64{3, 5, 7, 11, 13, 17, 19, 23}
	multipliers := []int64{1, 2, 3, 5, 7, 11, 1_000_000}
	for _, div := range divisors {
		for _, mult := range multipliers {
			for rem := int64(0); rem < div; rem++ {
				// value = rem keeps whole=0 so only remainder rounding applies.
				value := rem
				if value == 0 {
					continue
				}
				got := llmusage.MulDivRound(value, mult, div)
				want := refMulDivRound(value, mult, div)
				if got != want {
					t.Fatalf("MulDivRound(%d,%d,%d)=%d want %d", value, mult, div, got, want)
				}
			}
			// Also value = k*div + rem for k in {1,2,5}.
			for _, k := range []int64{1, 2, 5} {
				for _, rem := range []int64{1, div / 2, div - 1} {
					if rem <= 0 {
						continue
					}
					value := k*div + rem
					got := llmusage.MulDivRound(value, mult, div)
					want := refMulDivRound(value, mult, div)
					if got != want {
						t.Fatalf("MulDivRound(%d,%d,%d)=%d want %d", value, mult, div, got, want)
					}
				}
			}
		}
	}
}

func TestRescale_IdentityAndGuards(t *testing.T) {
	t.Parallel()
	if got := llmusage.Rescale(41, 7, 7); got != 41 {
		t.Fatalf("identity = %d", got)
	}
	if got := llmusage.Rescale(0, 7, 3); got != 0 {
		t.Fatalf("zero scaled = %d", got)
	}
	if got := llmusage.Rescale(-9, 7, 3); got != 0 {
		t.Fatalf("neg scaled = %d", got)
	}
	if got := llmusage.Rescale(9, 7, 0); got != 0 {
		t.Fatalf("zero toFactor = %d", got)
	}
	if got := llmusage.Rescale(9, 7, -3); got != 0 {
		t.Fatalf("neg toFactor = %d", got)
	}
	// fromFactor<=0 falls back to DefaultScaleFactor before rescale.
	got := llmusage.Rescale(2_000_000, 0, 7)
	want := llmusage.MulDivRound(2_000_000, 7, llmusage.DefaultScaleFactor)
	if got != want {
		t.Fatalf("fromFactor=0: got %d want %d", got, want)
	}
	got = llmusage.Rescale(2_000_000, -5, 7)
	if got != want {
		t.Fatalf("fromFactor<0: got %d want %d", got, want)
	}
}

func TestRescale_PrimePairsLossyRoundTrip(t *testing.T) {
	t.Parallel()
	pairs := []struct{ from, to int64 }{
		{3, 5}, {5, 3}, {7, 11}, {11, 7}, {13, 17}, {17, 13},
		{3, 1_000_000}, {7, 1_000_000}, {11, 1_000_000},
		{1_000_000, 3}, {1_000_000, 7}, {1_000_000, 11},
	}
	for _, p := range pairs {
		for _, scaled := range []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 11, 13, 17, 19, 23, 29, 97, 101} {
			mid := llmusage.Rescale(scaled, p.from, p.to)
			back := llmusage.Rescale(mid, p.to, p.from)
			// Round-trip is not required to be lossless; assert oracle + monotonic direction.
			if mid != refMulDivRound(scaled, p.to, p.from) {
				t.Fatalf("Rescale(%d,%d→%d)=%d oracle=%d", scaled, p.from, p.to, mid, refMulDivRound(scaled, p.to, p.from))
			}
			if mid > 0 && back != refMulDivRound(mid, p.from, p.to) {
				t.Fatalf("back Rescale(%d,%d→%d)=%d", mid, p.to, p.from, back)
			}
			// Document loss: many small odd amounts collapse when downscaling hard.
			if p.from < p.to && scaled == 1 && mid == 0 {
				t.Fatalf("unexpected total loss upsizing 1 from %d to %d", p.from, p.to)
			}
		}
	}
}

func TestCanonicalCost_OddCatalogFactors(t *testing.T) {
	t.Parallel()
	cases := []struct {
		scaled, factor, want int64
	}{
		{2, 3, 666_667},
		{1, 3, 333_333},
		{4, 7, 571_429},
		{1, 7, 142_857},
		{5, 11, 454_545},
		{1, 11, 90_909},
		{9, 13, 692_308},
		{1, 17, 58_824},
		{0, 7, 0},
		{5, 0, 5}, // factor<=0 → treat as Default; identity at Default
		{5, -3, 5},
		{7, llmusage.DefaultScaleFactor, 7},
	}
	for _, tc := range cases {
		got := llmusage.CanonicalCost(tc.scaled, tc.factor)
		if got != tc.want {
			t.Fatalf("CanonicalCost(%d,%d)=%d want %d", tc.scaled, tc.factor, got, tc.want)
		}
	}
}

func TestCanonicalCredits_OddCatalogFactors(t *testing.T) {
	t.Parallel()
	cases := []struct {
		scaled, factor, want int64
	}{
		{2, 3, 666_667},
		{4, 7, 571_429},
		{5, 11, 454_545},
		{1, 0, 1},
	}
	for _, tc := range cases {
		got := llmusage.CanonicalCredits(tc.scaled, tc.factor)
		if got != tc.want {
			t.Fatalf("CanonicalCredits(%d,%d)=%d want %d", tc.scaled, tc.factor, got, tc.want)
		}
	}
}

func TestSumCanonicalCosts_NaiveSumIsWrongWithOddFactors(t *testing.T) {
	t.Parallel()
	parts := []llmusage.Money{
		{Scaled: 2, Factor: 3},  // → 666_667
		{Scaled: 4, Factor: 7},  // → 571_429
		{Scaled: 5, Factor: 11}, // → 454_545
		{Scaled: 1, Factor: 13}, // → 76_923
	}
	var naive int64
	for _, p := range parts {
		naive += p.Scaled
	}
	sum := llmusage.SumCanonicalCosts(parts...)
	if sum.Factor != llmusage.DefaultScaleFactor {
		t.Fatalf("factor=%d", sum.Factor)
	}
	want := int64(666_667 + 571_429 + 454_545 + 76_923)
	if sum.Scaled != want {
		t.Fatalf("scaled=%d want %d", sum.Scaled, want)
	}
	if naive == sum.Scaled {
		t.Fatalf("naive sum %d must not equal canonical %d", naive, sum.Scaled)
	}
	// Empty / all-zero.
	if z := llmusage.SumCanonicalCosts(); z.Scaled != 0 || z.Factor != llmusage.DefaultScaleFactor {
		t.Fatalf("empty = %+v", z)
	}
	if z := llmusage.SumCanonicalCosts(
		llmusage.Money{Scaled: 0, Factor: 7},
		llmusage.Money{Scaled: -3, Factor: 5},
	); z.Scaled != 0 {
		t.Fatalf("non-positive parts = %+v", z)
	}
}

func TestSumCanonicalCredits_MixedOddFactors(t *testing.T) {
	t.Parallel()
	sum := llmusage.SumCanonicalCredits(
		llmusage.Money{Scaled: 3, Factor: 5},  // → 600_000
		llmusage.Money{Scaled: 2, Factor: 7},  // → 285_714
		llmusage.Money{Scaled: 1, Factor: 11}, // → 90_909
	)
	want := int64(600_000 + 285_714 + 90_909)
	if sum.Scaled != want || sum.Factor != llmusage.DefaultCreditsScaleFactor {
		t.Fatalf("got %+v want scaled=%d", sum, want)
	}
}

func TestDeltaCanonicalCost_OddFactorsAndSign(t *testing.T) {
	t.Parallel()
	// Same major via different odd factors: 2/3 vs rescale of that canon back — use known equals.
	// 2 @ 3 → 666667; construct next that canonicalizes to same.
	prev := llmusage.Money{Scaled: 2, Factor: 3}
	nextSame := llmusage.Money{Scaled: 666_667, Factor: llmusage.DefaultScaleFactor}
	if d := llmusage.DeltaCanonicalCost(nextSame, prev); d != 0 {
		t.Fatalf("equivalent delta=%d", d)
	}

	nextUp := llmusage.Money{Scaled: 4, Factor: 7} // 571429
	if d := llmusage.DeltaCanonicalCost(nextUp, prev); d != 571_429-666_667 {
		t.Fatalf("down delta=%d", d)
	}

	nextDownFromCanon := llmusage.Money{Scaled: 1, Factor: 11} // 90909
	if d := llmusage.DeltaCanonicalCost(nextDownFromCanon, prev); d != 90_909-666_667 {
		t.Fatalf("further down delta=%d", d)
	}

	// Correction upward across primes.
	if d := llmusage.DeltaCanonicalCost(
		llmusage.Money{Scaled: 5, Factor: 3}, // 1_666_667
		llmusage.Money{Scaled: 2, Factor: 3}, // 666_667
	); d != 1_000_000 {
		t.Fatalf("up delta=%d want 1000000", d)
	}
}

func TestDeltaCanonicalCredits_OddFactors(t *testing.T) {
	t.Parallel()
	d := llmusage.DeltaCanonicalCredits(
		llmusage.Money{Scaled: 4, Factor: 5}, // 800_000
		llmusage.Money{Scaled: 1, Factor: 7}, // 142_857
	)
	if d != 800_000-142_857 {
		t.Fatalf("delta=%d", d)
	}
}

func TestCanonicalMoneyHelpers(t *testing.T) {
	t.Parallel()
	cost := llmusage.CanonicalCostMoney(llmusage.Money{Scaled: 2, Factor: 3})
	if cost.Scaled != 666_667 || cost.Factor != llmusage.DefaultScaleFactor {
		t.Fatalf("cost=%+v", cost)
	}
	cred := llmusage.CanonicalCreditsMoney(llmusage.Money{Scaled: 4, Factor: 7})
	if cred.Scaled != 571_429 || cred.Factor != llmusage.DefaultCreditsScaleFactor {
		t.Fatalf("credits=%+v", cred)
	}
}

func TestNormalizeFactors(t *testing.T) {
	t.Parallel()
	if got := llmusage.NormalizeFactor(0); got != llmusage.DefaultScaleFactor {
		t.Fatalf("NormalizeFactor(0)=%d", got)
	}
	if got := llmusage.NormalizeFactor(-11); got != llmusage.DefaultScaleFactor {
		t.Fatalf("NormalizeFactor(-11)=%d", got)
	}
	if got := llmusage.NormalizeFactor(17); got != 17 {
		t.Fatalf("NormalizeFactor(17)=%d", got)
	}
	if got := llmusage.NormalizeCreditsFactor(0); got != llmusage.DefaultCreditsScaleFactor {
		t.Fatalf("NormalizeCreditsFactor(0)=%d", got)
	}
	if got := llmusage.NormalizeCreditsFactor(19); got != 19 {
		t.Fatalf("NormalizeCreditsFactor(19)=%d", got)
	}
}

func TestScaledToMajorWithFactor_OddDivisors(t *testing.T) {
	t.Parallel()
	if got := llmusage.ScaledToMajorWithFactor(2, 5); got != 0.4 {
		t.Fatalf("2/5 = %v", got)
	}
	if got := llmusage.ScaledToMajorWithFactor(1, 7); got != float64(1)/7 {
		t.Fatalf("1/7 = %v", got)
	}
	if got := llmusage.ScaledToMajorWithFactor(0, 7); got != 0 {
		t.Fatalf("zero = %v", got)
	}
	if got := llmusage.ScaledToMajorWithFactor(-3, 7); got != 0 {
		t.Fatalf("neg = %v", got)
	}
	// Invalid factor falls back to Default — 7 / 1e6.
	if got := llmusage.ScaledToMajorWithFactor(7, 0); got != 7.0/float64(llmusage.DefaultScaleFactor) {
		t.Fatalf("factor0 = %v", got)
	}
	if got := llmusage.CreditsToMajor(2, 5); got != 0.4 {
		t.Fatalf("credits 2/5 = %v", got)
	}
	if got := llmusage.CreditsToMajor(1, 0); got != 1.0/float64(llmusage.DefaultCreditsScaleFactor) {
		t.Fatalf("credits factor0 = %v", got)
	}
}

func TestSumCanonical_ManyTinyOddAmountsVsOneBucket(t *testing.T) {
	t.Parallel()
	// Each 1@17 → 58824; seven of them → 411768.
	// One shot 7@17 → MulDivRound(7,1e6,17)=411765 — per-row rounding drifts.
	var parts []llmusage.Money
	for i := 0; i < 7; i++ {
		parts = append(parts, llmusage.Money{Scaled: 1, Factor: 17})
	}
	perRow := llmusage.SumCanonicalCosts(parts...)
	oneShot := llmusage.CanonicalCost(7, 17)
	if perRow.Scaled != 7*58_824 {
		t.Fatalf("per-row sum=%d", perRow.Scaled)
	}
	if oneShot != 411_765 {
		t.Fatalf("one-shot=%d want 411765", oneShot)
	}
	if perRow.Scaled == oneShot {
		t.Fatal("expected per-row vs one-shot rounding drift with factor 17")
	}
	if perRow.Scaled-oneShot != 3 {
		t.Fatalf("drift=%d want 3", perRow.Scaled-oneShot)
	}
}

func TestSQLRescaleFormulaMatchesMulDivRound(t *testing.T) {
	t.Parallel()
	// Inline copy of orc_llm_rescale_scaled from
	// supabase/migrations/20260820042340_llm_usage_credits_compat.sql
	sqlRescale := func(scaled, fromFactor, toFactor int64) int64 {
		if scaled <= 0 || toFactor <= 0 {
			return 0
		}
		from := fromFactor
		if from == 0 {
			from = 1_000_000
		}
		if from == toFactor {
			return scaled
		}
		return (scaled/from)*toFactor + ((scaled%from)*toFactor+from/2)/from
	}
	factors := []int64{1, 3, 5, 7, 11, 13, 17, 19, 23, 1_000_000, 100_000_000}
	for _, from := range factors {
		for _, to := range factors {
			for _, scaled := range []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 15, 16, 17, 23, 29, 97, 101, 1009} {
				want := llmusage.Rescale(scaled, from, to)
				got := sqlRescale(scaled, from, to)
				if got != want {
					t.Fatalf("sqlRescale(%d,%d→%d)=%d want %d", scaled, from, to, got, want)
				}
			}
		}
	}
	if sqlRescale(9, 0, 7) != llmusage.Rescale(9, 0, 7) {
		t.Fatal("from_factor=0 fallback mismatch")
	}
}

func TestRescale_DoesNotEqualNaiveIntegerDivision(t *testing.T) {
	t.Parallel()
	type trip struct{ v, m, d int64 }
	for _, tc := range []trip{
		{2, 1, 3},
		{3, 1, 5},
		{4, 1, 7},
		{6, 11, 13},
		{10, 3, 7},
	} {
		tc := tc
		rounded := llmusage.MulDivRound(tc.v, tc.m, tc.d)
		floor := (tc.v * tc.m) / tc.d
		rem := (tc.v * tc.m) % tc.d
		if rem*2 >= tc.d && rounded <= floor {
			t.Fatalf("expected half-up for %+v: rounded=%d floor=%d rem=%d", tc, rounded, floor, rem)
		}
		if rounded < floor {
			t.Fatalf("rounded below floor for %+v: rounded=%d floor=%d", tc, rounded, floor)
		}
	}
}
