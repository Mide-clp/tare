package planner

import (
	"errors"
	"math"
	"math/rand"
	"testing"
	"time"

	"github.com/mide-clp/tare/internal/benchmark"
)

// world makes n trades a few seconds apart around a flat price, where a
// trade of s SOL pays about k*sqrt(s) bps.
func world(n int, k float64, seed int64) []Trade {
	r := rand.New(rand.NewSource(seed))
	t0 := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	var ts []Trade
	for i := 0; i < n; i++ {
		size := math.Exp(r.Float64()*6 - 3) // about 0.05 to 20 SOL
		cost := k*math.Sqrt(size) + r.NormFloat64()*5
		side := benchmark.Buy
		px := 1e-6 * (1 + cost/1e4)
		if r.Intn(2) == 0 {
			side = benchmark.Sell
			px = 1e-6 * (1 - cost/1e4)
		}
		ts = append(ts, Trade{At: t0.Add(time.Duration(i*5) * time.Second), Side: side, SizeSOL: size, Price: px})
	}
	return ts
}

func TestEstimateHasRangeAndTradeCount(t *testing.T) {
	m, err := Fit(Costs(world(400, 30, 1), benchmark.Buy))
	if err != nil {
		t.Fatal(err)
	}
	e := m.At(5)
	if m.Trades < 150 || !(e.LowBps <= e.CostBps && e.CostBps <= e.HighBps) {
		t.Fatalf("trades %d, estimate %+v", m.Trades, e)
	}
	// k*sqrt(5) is about 67 bps; neighbours carry their own cost, so allow room
	if e.CostBps < 30 || e.CostBps > 110 {
		t.Errorf("5 SOL costs %.1f bps, expected near 67", e.CostBps)
	}
}

func TestTooFewTrades(t *testing.T) {
	_, err := Fit(Costs(world(8, 30, 2), ""))
	if !errors.Is(err, ErrTooFew) {
		t.Fatalf("got %v", err)
	}
}

func TestDoublingNeverLowersTheEstimate(t *testing.T) {
	for seed := int64(1); seed <= 20; seed++ {
		m, err := Fit(Costs(world(120, float64(seed), seed), ""))
		if err != nil {
			t.Fatal(err)
		}
		for s := 0.01; s < 100; s *= 1.3 {
			a, b := m.At(s), m.At(2*s)
			if b.CostBps < a.CostBps-1e-9 || b.LowBps < a.LowBps-1e-9 || b.HighBps < a.HighBps-1e-9 {
				t.Fatalf("seed %d: %.3f SOL %+v, double %+v", seed, s, a, b)
			}
		}
	}
}

func TestPastTheLargestBandIsMarked(t *testing.T) {
	m, _ := Fit(Costs(world(200, 30, 3), ""))
	if !m.At(1000).Beyond || m.At(1).Beyond {
		t.Fatal("beyond_data wrong")
	}
}

func TestIsotonic(t *testing.T) {
	got := isotonic([]float64{1, 3, 2, 4, 0}, []float64{1, 1, 1, 1, 1})
	for i := 1; i < len(got); i++ {
		if got[i] < got[i-1] {
			t.Fatalf("falls: %v", got)
		}
	}
}

func TestBandsHalveTowardsLargeTrades(t *testing.T) {
	for _, n := range []int{10, 11, 37, 120, 1500} {
		cuts := bandCuts(n)
		if cuts[0][0] != 0 || cuts[len(cuts)-1][1] != n {
			t.Fatalf("n %d: %v", n, cuts)
		}
		for i, c := range cuts {
			if c[1]-c[0] < MinBand || (i > 0 && c[0] != cuts[i-1][1]) {
				t.Fatalf("n %d: %v", n, cuts)
			}
		}
		if n >= 120 && len(cuts) < 4 {
			t.Fatalf("n %d: only %d bands", n, len(cuts))
		}
	}
}

// pool makes n trades on a constant-product pool: each trade moves the price
// and the move stays, as on a real AMM, so the trades after a big one carry
// its price.
func pool(n int, seed int64) []Trade {
	r := rand.New(rand.NewSource(seed))
	t0 := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	sol, tok := 200.0, 200e6 // 200 SOL against 200m tokens
	var ts []Trade
	for i := 0; i < n; i++ {
		size := math.Exp(r.Float64()*5 - 3) // about 0.05 to 7 SOL
		at := t0.Add(time.Duration(i*4) * time.Second)
		if r.Intn(2) == 0 {
			got := tok - sol*tok/(sol+size)
			sol, tok = sol+size, tok-got
			ts = append(ts, Trade{At: at, Side: benchmark.Buy, SizeSOL: size, Price: size / got})
		} else {
			give := sol*tok/(sol-size) - tok
			sol, tok = sol-size, tok+give
			ts = append(ts, Trade{At: at, Side: benchmark.Sell, SizeSOL: size, Price: size / give})
		}
	}
	return ts
}

// On a pool where trades move the price, the cost grows with size: a 4 SOL
// buy of a 200 SOL pool pays about 2%, a 0.1 SOL buy almost nothing.
func TestSizeMovesThePriceOnAPool(t *testing.T) {
	m, err := Fit(Costs(pool(1500, 7), benchmark.Buy))
	if err != nil {
		t.Fatal(err)
	}
	small, big := m.At(0.1), m.At(4)
	if !(big.CostBps > small.CostBps+100) || big.CostBps < 100 || big.CostBps > 400 {
		t.Fatalf("0.1 SOL %.0f bps, 4 SOL %.0f bps", small.CostBps, big.CostBps)
	}
}

func TestBeyondIsPastTheLargestTrade(t *testing.T) {
	m, err := Fit(Costs(pool(1500, 8), benchmark.Buy))
	if err != nil {
		t.Fatal(err)
	}
	last := m.Bands[len(m.Bands)-1].SizeSOL
	if !(m.MaxSOL > last) {
		t.Fatalf("largest trade %.2f, last band %.2f", m.MaxSOL, last)
	}
	if mid := (last + m.MaxSOL) / 2; m.At(mid).Beyond {
		t.Errorf("%.2f SOL is smaller than a recent trade of %.2f SOL", mid, m.MaxSOL)
	}
	if !m.At(m.MaxSOL * 1.1).Beyond {
		t.Error("past the largest trade is not marked")
	}
	if m.AllBeyond(m.MaxSOL*0.5, m.MaxSOL*2) || !m.AllBeyond(m.MaxSOL*2, m.MaxSOL*4) {
		t.Error("AllBeyond wrong")
	}
}
