package api

import "testing"

// A trade stored as checked but without SOL's dollar price is never counted
// at zero and never dropped unsaid: the totals count it as left out, and the
// period's reasons name why.
func TestTotalsCountATradeWithNoSOLPrice(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	size := f(2)
	ok := SwapRow{Status: "priced", CostUSD: f(3), CostBps: f(100), SolUSD: f(150), notionalUSD: f(300), SizeSOL: size, impactUSD: f(3)}
	noSOL := SwapRow{Status: "priced", CostUSD: f(0), CostBps: f(80), SizeSOL: size, notionalUSD: f(0)}
	waiting := SwapRow{Status: "pending", SizeSOL: size}
	tt := totals([]SwapRow{ok, noSOL, waiting})
	if tt.Swaps != 3 || tt.Priced != 1 || tt.LeftOut != 1 || tt.Pending != 1 {
		t.Fatalf("swaps %d, checked %d, left out %d, waiting %d: want 3, 1, 1, 1", tt.Swaps, tt.Priced, tt.LeftOut, tt.Pending)
	}
	if tt.Priced+tt.LeftOut+tt.Pending != tt.Swaps {
		t.Fatal("a trade is in none of checked, left out or waiting")
	}
}
