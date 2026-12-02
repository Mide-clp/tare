package benchmark

// Three helpers copied from the harness's
// meme/core/internal/retro/reconcile/reconcile.go (ErrorBps :442, Median
// :469, MADBps :485) at commit 6053522e. ErrorBps is renamed BetterBps: it
// is positive when the booked price was better than the reference. The
// engine reports cost (positive when worse) and negates it in one place,
// CostBps. See docs/COPIED.md.

import (
	"math"
	"sort"
)

// Side is buy or sell of the token.
type Side string

const (
	Buy  Side = "buy"
	Sell Side = "sell"
)

// BetterBps is the signed gap, positive when booked was better than ref:
// on a buy (ref - booked) / ref, on a sell (booked - ref) / ref.
func BetterBps(side Side, ref, booked float64) float64 {
	if side == Buy {
		return (ref - booked) / ref * 1e4
	}
	return (booked - ref) / ref * 1e4
}

// CostBps is the cost of booking at booked against ref, positive when
// booked was worse: you paid more on a buy, or received less on a sell.
func CostBps(side Side, ref, booked float64) float64 { return -BetterBps(side, ref, booked) }

// Median of xs (the mean of the middle two for an even count); 0 for none.
func Median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

// MADBps is the median absolute deviation of xs around their median, in
// bps of the median. It needs two values.
func MADBps(xs []float64) (float64, bool) {
	if len(xs) < 2 {
		return 0, false
	}
	m := Median(xs)
	if m <= 0 {
		return 0, false
	}
	dev := make([]float64, len(xs))
	for i, x := range xs {
		dev[i] = math.Abs(x-m) / m * 1e4
	}
	return Median(dev), true
}

// MADOf is the median absolute deviation of values already in bps.
func MADOf(xs []float64) float64 {
	if len(xs) < 2 {
		return 0
	}
	m := Median(xs)
	dev := make([]float64, len(xs))
	for i, x := range xs {
		dev[i] = math.Abs(x - m)
	}
	return Median(dev)
}
