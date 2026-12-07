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

// A wallet worked out by hand, over a month and over its last week.
//
// A: bought 1,000 for 2 SOL (+0.02 fees) before the month and 1,000 for 4
// SOL (+0.02) on day 5: 2,000 at 6.04 SOL. Day 10 sells 500 for 3 SOL (0.01
// fees): cost out 1.51, +1.48. Day 25 sells 1,000 for 1 SOL (0.01): cost out
// 3.02, -2.03. 500 left at 1.51; at 0.004 SOL now they are worth 2.00: +0.49.
// B: 100 sent to the wallet on day 2, 50 bought for 1 SOL on day 3, 120 sold
// for 6 SOL on day 4: the 50 bought sell for 2.50 (+1.50), the 70 sent for
// 3.50, apart; 30 sent are still held.
// C: 10 bought for 1 SOL (+0.01) on day 26, no price now.
// Month: sales 1.48 - 2.03 + 1.50 = 0.95; held +0.49; total 1.44.
// Week (days 23 to 29): sales -2.03; held +0.49; total -1.54.
func TestHandWorkedWallet(t *testing.T) {
	ev := []Event{
		{At: at(-10), Mint: "A", Kind: "buy", Qty: 1000, SOL: f(2), Fees: 0.02},
		{At: at(5), Mint: "A", Kind: "buy", Qty: 1000, SOL: f(4), Fees: 0.02},
		{At: at(10), Mint: "A", Kind: "sell", Qty: 500, SOL: f(3), Fees: 0.01},
		{At: at(25), Mint: "A", Kind: "sell", Qty: 1000, SOL: f(1), Fees: 0.01},
		{At: at(2), Mint: "B", Kind: "in", Qty: 100},
		{At: at(3), Mint: "B", Kind: "buy", Qty: 50, SOL: f(1)},
		{At: at(4), Mint: "B", Kind: "sell", Qty: 120, SOL: f(6)},
		{At: at(26), Mint: "C", Kind: "buy", Qty: 10, SOL: f(1), Fees: 0.01},
	}
	now := map[string]float64{"A": 0.004}
	to := at(29)

	m := Compute(append([]Event(nil), ev...), d0, to, now, 100)
	a, b, c := find(m, "A"), find(m, "B"), find(m, "C")
	switch {
	case !near(a.Realised, -0.55) || a.Unrealised == nil || !near(*a.Unrealised, 0.49) || !near(a.Total, -0.06):
		t.Fatalf("A: %+v", a)
	case !near(a.BoughtSOL, 4) || !near(a.SoldSOL, 4) || a.Trades != 3 || !near(a.HeldQty, 500) || !near(a.HeldCost, 1.51):
		t.Fatalf("A amounts: %+v", a)
	case !near(b.Realised, 1.5) || !near(b.ReceivedSoldSOL, 3.5) || !near(b.ReceivedQty, 30) || !near(b.HeldQty, 0):
		t.Fatalf("B: %+v", b)
	case !c.NoPrice || c.Unrealised != nil || !near(c.Total, 0) || !near(c.HeldCost, 1.01):
		t.Fatalf("C: %+v", c)
	case !near(m.Realised, 0.95) || !near(m.Unrealised, 0.49) || !near(m.Total, 1.44) || !near(m.ReceivedSoldSOL, 3.5):
		t.Fatalf("month: sales %v held %v total %v", m.Realised, m.Unrealised, m.Total)
	case m.Wins != 1 || m.Losses != 1 || m.NoPrice != 1 || !near(m.TotalUSD, 144):
		t.Fatalf("month: wins %d losses %d no price %d dollars %v", m.Wins, m.Losses, m.NoPrice, m.TotalUSD)
	}
	sum := 0.0
	for _, x := range m.Tokens {
		sum += x.Total
	}
	if !near(sum, m.Total) {
		t.Fatalf("tokens add to %v, headline %v", sum, m.Total)
	}
	// the line: the result on sales each day, ending on the headline
	want := map[int]float64{3: 0, 4: 1.5, 9: 1.5, 10: 2.98, 24: 2.98, 25: 0.95, 28: 0.95}
	if len(m.Days) != 30 {
		t.Fatalf("%d days in the month", len(m.Days))
	}
	for i, v := range want {
		if !near(m.Days[i].Realised, v) || !near(m.Days[i].Total, v) {
			t.Fatalf("day %d: %+v, want %v", i, m.Days[i], v)
		}
	}
	if last := m.Days[29]; !near(last.Total, 1.44) || !near(last.Realised, 0.95) {
		t.Fatalf("the line ends at %+v", last)
	}

	w := Compute(append([]Event(nil), ev...), d0.Add(23*24*time.Hour), to, now, 100)
	if len(w.Tokens) != 2 || find(w, "B") != nil {
		t.Fatalf("week tokens: %d", len(w.Tokens))
	}
	wa := find(w, "A")
	if !near(wa.Realised, -2.03) || !near(*wa.Unrealised, 0.49) || wa.Trades != 1 || !near(wa.BoughtSOL, 0) || !near(wa.SoldSOL, 1) {
		t.Fatalf("week A: %+v", wa)
	}
	if !near(w.Total, -1.54) || len(w.Days) != 7 || !near(w.Days[6].Total, -1.54) || !near(w.Days[1].Realised, 0) || !near(w.Days[2].Realised, -2.03) {
		t.Fatalf("week: total %v, %d days, %+v", w.Total, len(w.Days), w.Days)
	}
}
