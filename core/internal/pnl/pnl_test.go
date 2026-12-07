package pnl

import (
	"math"
	"testing"
	"time"
)

var d0 = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

func at(days int) time.Time  { return d0.Add(time.Duration(days)*24*time.Hour + time.Hour) }
func f(v float64) *float64   { return &v }
func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// Average cost on a partial sell, fees in the cost, the rest valued now; a
// token bought before the period carries its cost in; the totals add up.
func TestAverageCostAndTotals(t *testing.T) {
	ev := []Event{
		{At: at(-5), Mint: "A", Kind: "buy", Qty: 100, SOL: f(1), Fees: 0},   // before the period: cost 0.01 a unit
		{At: at(1), Mint: "A", Kind: "buy", Qty: 100, SOL: f(3), Fees: 0},    // average now 0.02
		{At: at(2), Mint: "A", Kind: "sell", Qty: 50, SOL: f(2), Fees: 0.01}, // releases 1.0 of cost: +0.99
		{At: at(3), Mint: "B", Kind: "buy", Qty: 10, SOL: f(1), Fees: 0.02},
		{At: at(4), Mint: "B", Kind: "sell", Qty: 10, SOL: f(0.5)}, // -0.52
	}
	r := Compute(ev, d0, at(10), map[string]float64{"A": 0.03}, 100)
	a, b := find(r, "A"), find(r, "B")
	if !near(a.Realised, 0.99) || a.Unrealised == nil || !near(*a.Unrealised, 150*0.03-3) {
		t.Fatalf("A: realised %v unrealised %v", a.Realised, a.Unrealised)
	}
	if !near(b.Realised, -0.52) || b.Unrealised != nil || b.NoPrice {
		t.Fatalf("B: %+v", b)
	}
	if !near(r.Realised+r.Unrealised, r.Total) {
		t.Fatal("realised and unrealised do not make the total")
	}
	sum := 0.0
	for _, x := range r.Tokens {
		sum += x.Total
		if x.Unrealised != nil && !near(x.Realised+*x.Unrealised, x.Total) {
			t.Fatalf("%s does not add up", x.Mint)
		}
	}
	if !near(sum, r.Total) {
		t.Fatalf("tokens %v, headline %v", sum, r.Total)
	}
	if r.Wins != 1 || r.Losses != 1 || r.Tokens[0].Mint != "A" {
		t.Fatalf("wins %d losses %d first %s", r.Wins, r.Losses, r.Tokens[0].Mint)
	}
	if n := len(r.Days); n != 11 || !near(r.Days[n-1].Total, r.Total) || !near(r.Days[n-1].Realised, r.Realised) {
		t.Fatalf("days %d, last %+v", n, r.Days[len(r.Days)-1])
	}
}

// Tokens sent to the wallet are kept apart: selling them is not a profit,
// and a sell takes the bought units first.
func TestTransfersInAreApart(t *testing.T) {
	ev := []Event{
		{At: at(1), Mint: "A", Kind: "in", Qty: 100},
		{At: at(2), Mint: "A", Kind: "buy", Qty: 10, SOL: f(1)},
		{At: at(3), Mint: "A", Kind: "sell", Qty: 60, SOL: f(6)}, // 10 bought (1 SOL in, 1 SOL out), 50 sent
	}
	r := Compute(ev, d0, at(10), nil, 0)
	a := find(r, "A")
	if !near(a.Realised, 0) || !near(a.ReceivedSoldSOL, 5) || !near(a.ReceivedQty, 50) || !near(r.ReceivedSoldSOL, 5) {
		t.Fatalf("%+v", a)
	}
}

// A token still held with no price now says so, and counts nothing unrealised.
func TestHeldWithNoPrice(t *testing.T) {
	r := Compute([]Event{{At: at(1), Mint: "A", Kind: "buy", Qty: 5, SOL: f(1)}}, d0, at(10), nil, 0)
	if a := find(r, "A"); !a.NoPrice || a.Unrealised != nil || r.NoPrice != 1 || !near(r.Total, 0) {
		t.Fatalf("%+v", a)
	}
}

// A token traded only before the period is not in it.
func TestOnlyTheTokensOfThePeriod(t *testing.T) {
	r := Compute([]Event{{At: at(-3), Mint: "A", Kind: "buy", Qty: 5, SOL: f(1)}}, d0, at(10), map[string]float64{"A": 1}, 0)
	if len(r.Tokens) != 0 || r.Total != 0 {
		t.Fatalf("%+v", r.Tokens)
	}
}

func find(r Result, m string) *Token {
	for _, x := range r.Tokens {
		if x.Mint == m {
			return x
		}
	}
	return nil
}
