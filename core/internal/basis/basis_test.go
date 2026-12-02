package basis

import (
	"testing"
	"time"
)

func f(v float64) *float64 { return &v }

// FEATURES.md H14 check 1: buy 10 at 1 and 10 at 3, sell 10 at 4 ->
// realised +20, 10 left at an average of 2.
func TestAverageCost(t *testing.T) {
	t0 := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	es := []Entry{
		{ID: 1, Side: "buy", Qty: 10, USD: f(10), At: t0},
		{ID: 2, Side: "buy", Qty: 10, USD: f(30), At: t0.Add(time.Minute)},
		{ID: 3, Side: "sell", Qty: 10, USD: f(40), At: t0.Add(2 * time.Minute)},
	}
	p := Replay(es)
	if p.RealisedUSD != 20 || p.Qty != 10 || p.CostUSD != 20 || p.State != Open {
		t.Fatalf("got %+v", p)
	}
	// check 3: replaying twice gives the same figures
	if q := Replay(es); q != p {
		t.Fatalf("not repeatable: %+v vs %+v", q, p)
	}
}

// check 2: a token that arrived by transfer has no cost and no profit claim.
func TestInherited(t *testing.T) {
	t0 := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	p := Replay([]Entry{{ID: 1, Side: "in", Qty: 100, At: t0}, {ID: 2, Side: "sell", Qty: 50, USD: f(80), At: t0.Add(time.Hour)}})
	if p.State != Inherited || p.RealisedUSD != 0 || p.CostUSD != 0 {
		t.Fatalf("got %+v", p)
	}
}

func TestClosed(t *testing.T) {
	t0 := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	p := Replay([]Entry{{ID: 1, Side: "buy", Qty: 5, USD: f(10), At: t0}, {ID: 2, Side: "sell", Qty: 5, USD: f(7), At: t0.Add(time.Hour)}})
	if p.State != Closed || p.RealisedUSD > -2.999999 || p.RealisedUSD < -3.000001 || p.Qty != 0 {
		t.Fatalf("got %+v", p)
	}
}
