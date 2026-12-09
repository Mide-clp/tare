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

// A token still held with no price from anywhere says so, and counts at zero:
// it is never left out, so its cost is lost until it has a price.
func TestHeldWithNoPrice(t *testing.T) {
	r := Compute([]Event{{At: at(1), Mint: "A", Kind: "buy", Qty: 5, SOL: f(1)}}, d0, at(10), nil, 0)
	if a := find(r, "A"); !a.NoPrice || a.ValuedBy != FallbackNone || a.HeldValue == nil || *a.HeldValue != 0 || r.NoPrice != 1 || !near(r.Total, -1) {
		t.Fatalf("%+v", a)
	}
}

// A held token with no reliable price counts at its fallback, and says which:
// a thin pool's quote, and a token with no pool at zero (its whole cost lost).
func TestHeldNoPriceCountsAtFallback(t *testing.T) {
	evs := []Event{{At: at(1), Mint: "A", Kind: "buy", Qty: 10, SOL: f(2)}, {At: at(1), Mint: "B", Kind: "buy", Qty: 4, SOL: f(1)}}
	marks := map[string]Mark{
		"A": {SOL: 1, ReserveUSD: 10, FallbackSOL: 0.05, FallbackBy: FallbackJupiter}, // thin pools: not reliable
		"B": {FallbackBy: FallbackNoPool},
	}
	r := ComputeMarks(evs, d0, at(10), marks, 150)
	a, b := find(r, "A"), find(r, "B")
	if !a.NoPrice || a.ValuedBy != FallbackJupiter || a.Unrealised == nil || !near(*a.Unrealised, 0.5-2) {
		t.Fatalf("A: %+v", a)
	}
	if !b.NoPrice || b.ValuedBy != FallbackNoPool || b.Unrealised == nil || !near(*b.Unrealised, -1) {
		t.Fatalf("B: %+v", b)
	}
	if !near(r.Total, -2.5) {
		t.Fatalf("total %v, want -2.5", r.Total)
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
	case !c.NoPrice || c.Unrealised == nil || !near(*c.Unrealised, -1.01) || !near(c.Total, -1.01) || !near(c.HeldCost, 1.01):
		t.Fatalf("C: %+v", c)
	case !near(m.Realised, 0.95) || !near(m.Unrealised, -0.52) || !near(m.Total, 0.43) || !near(m.ReceivedSoldSOL, 3.5):
		t.Fatalf("month: sales %v held %v total %v", m.Realised, m.Unrealised, m.Total)
	case m.Wins != 1 || m.Losses != 2 || m.NoPrice != 1 || !near(m.TotalUSD, 43):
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
	if last := m.Days[29]; !near(last.Total, 0.43) || !near(last.Realised, 0.95) {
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
	if !near(w.Total, -2.55) || len(w.Days) != 7 || !near(w.Days[6].Total, -2.55) || !near(w.Days[1].Realised, 0) || !near(w.Days[2].Realised, -2.03) {
		t.Fatalf("week: total %v, %d days, %+v", w.Total, len(w.Days), w.Days)
	}
}

// One transaction's SOL shared by two tokens goes to the one that is not dust
// (a route's leftover), never to both; with no way to tell, to neither.
func TestSharedSOLGoesToOneToken(t *testing.T) {
	ev := []Event{
		{At: at(1), Mint: "A", Kind: "buy", Qty: 20e6, SOL: f(5.87), Sig: "x", Shared: true},
		{At: at(1), Mint: "D", Kind: "buy", Qty: 0.012, SOL: f(5.87), Sig: "x", Shared: true},
		{At: at(2), Mint: "A", Kind: "sell", Qty: 20e6, SOL: f(4.24)},
	}
	marks := map[string]Mark{"D": {SOL: 0.01, ReserveUSD: 20000}, "A": {SOL: 3e-7, ReserveUSD: 20000}}
	r := ComputeMarks(append([]Event(nil), ev...), d0, at(10), marks, 60)
	a, d := find(r, "A"), find(r, "D")
	if !near(a.BoughtSOL, 5.87) || !near(a.Realised, 4.24-5.87) || d.BoughtSOL != 0 || d.Unrealised == nil || *d.Unrealised < 0 {
		t.Fatalf("A %+v\nD %+v", a, d)
	}
	if !near(r.BoughtSOL, 5.87) || r.Unsplit != 0 {
		t.Fatalf("bought %v unsplit %d", r.BoughtSOL, r.Unsplit)
	}
	// A has no price now (sold out), D is dust at its own: A still gets the SOL
	r = ComputeMarks(append([]Event(nil), ev...), d0, at(10), map[string]Mark{"D": marks["D"]}, 60)
	if a = find(r, "A"); !near(a.BoughtSOL, 5.87) || r.Unsplit != 0 {
		t.Fatalf("A without a price: %+v", a)
	}
	// neither has a price now: which one is dust is not known, so neither gets the SOL
	r = ComputeMarks(append([]Event(nil), ev...), d0, at(10), map[string]Mark{}, 60)
	a, d = find(r, "A"), find(r, "D")
	if r.BoughtSOL != 0 || r.Unsplit != 2 || a.Realised != 0 || !near(a.ReceivedSoldSOL, 4.24) {
		t.Fatalf("bought %v unsplit %d A %+v", r.BoughtSOL, r.Unsplit, a)
	}
}

// A sale that leaves only a rounding remainder sells everything: the token
// is not held, so it is not "held with no price".
func TestRoundingRemainderIsNotHeld(t *testing.T) {
	ev := []Event{
		{At: at(1), Mint: "A", Kind: "buy", Qty: 0.1 + 0.2, SOL: f(1)},
		{At: at(2), Mint: "A", Kind: "sell", Qty: 0.3, SOL: f(2)},
		// a real wallet's trades: the sums leave 3.7e-9 in float
		{At: at(1), Mint: "B", Kind: "buy", Qty: 28718728.369853, SOL: f(4.5)},
		{At: at(2), Mint: "B", Kind: "sell", Qty: 3589841.046232, SOL: f(1)},
		{At: at(3), Mint: "B", Kind: "sell", Qty: 10769523.138695, SOL: f(1)},
		{At: at(4), Mint: "B", Kind: "sell", Qty: 14359364.184926, SOL: f(1)},
	}
	r := Compute(ev, d0, at(10), nil, 60)
	for _, x := range r.Tokens {
		if x.HeldQty != 0 || x.NoPrice {
			t.Fatalf("%s held %v no price %v", x.Mint, x.HeldQty, x.NoPrice)
		}
	}
	if r.NoPrice != 0 {
		t.Fatalf("no price %d", r.NoPrice)
	}
}

// A price now from pools with little money in them, or one the holding would
// swamp, is no reliable price: what is held counts at zero until it has one.
func TestPriceNeedsMoneyInPools(t *testing.T) {
	ev := []Event{
		{At: at(1), Mint: "A", Kind: "buy", Qty: 100, SOL: f(1)},
		{At: at(1), Mint: "B", Kind: "buy", Qty: 100, SOL: f(1)},
		{At: at(1), Mint: "C", Kind: "buy", Qty: 100, SOL: f(1)},
	}
	marks := map[string]Mark{
		"A": {SOL: 0.02, ReserveUSD: 50000}, // 2 SOL = $120 of $50,000: fine
		"B": {SOL: 0.02, ReserveUSD: 400},   // a near-empty pool
		"C": {SOL: 0.02, ReserveUSD: 1100},  // $120 is over a tenth of $1,100
	}
	r := ComputeMarks(ev, d0, at(10), marks, 60)
	a, b, c := find(r, "A"), find(r, "B"), find(r, "C")
	if a.Unrealised == nil || !near(*a.Unrealised, 1) || a.NoPrice {
		t.Fatalf("A %+v", a)
	}
	if b.Unrealised == nil || !near(*b.Unrealised, -1) || !b.NoPrice || b.NoPriceWhy != NoPriceThin {
		t.Fatalf("B %+v", b)
	}
	if c.Unrealised == nil || !near(*c.Unrealised, -1) || !c.NoPrice || c.NoPriceWhy != NoPriceLarge {
		t.Fatalf("C %+v", c)
	}
	if r.NoPrice != 2 || !near(r.Unrealised, -1) || !near(r.Total, -1) {
		t.Fatalf("no price %d unrealised %v total %v", r.NoPrice, r.Unrealised, r.Total)
	}
}

// A dead pool's last trade would value a holding far above the money in
// the pool: the holding counts at most at what the pool could pay.
func TestDeadPoolCapsTheHolding(t *testing.T) {
	qty := 10_642_692.0
	lastTrade := 3.13e-6 // SOL per token: 33.3 SOL for the holding
	dead := []PoolSide{{Token: 900_000_000, SOL: 0.05}}
	v := HeldWorth(qty, lastTrade, dead)
	if v >= 0.05 || v <= 0 {
		t.Fatalf("worth %v SOL, want above 0 and under the pool's 0.05 SOL", v)
	}
	if v := HeldWorth(qty, lastTrade, nil); v != 0 {
		t.Fatalf("no pool: worth %v, want 0", v)
	}
	// a deep pool leaves a small holding at about its price
	deep := []PoolSide{{Token: 1e12, SOL: 1e6}}
	if v := HeldWorth(1000, 1e-6, deep); v < 0.9999e-3 || v > 1e-3 {
		t.Fatalf("deep pool: %v", v)
	}
}

// A sale of more than Tare saw arrive is marked: the rest came before the
// history it read. A sale of tokens sent in is not.
func TestSoldUnseenMarksWhatCameBeforeTheHistory(t *testing.T) {
	ev := []Event{
		{At: at(1), Mint: "A", Kind: "sell", Qty: 10, SOL: f(2)},
		{At: at(1), Mint: "B", Kind: "in", Qty: 10},
		{At: at(2), Mint: "B", Kind: "sell", Qty: 10, SOL: f(3)},
	}
	r := Compute(ev, d0, at(10), nil, 0)
	got := map[string]bool{}
	for _, x := range r.Tokens {
		got[x.Mint] = x.SoldUnseen
		if x.ReceivedSoldSOL <= 0 {
			t.Fatalf("%s: its sale is not kept apart", x.Mint)
		}
	}
	if !got["A"] || got["B"] {
		t.Fatalf("sold unseen: %v, want A only", got)
	}
}

// The bridge from what was sold to the result adds up exactly: sold, less
// sales of unknown cost, less bought, less fees, less the cost brought in
// from before the dates, plus cost that left with no sale for SOL, plus what
// is held, worth now. A held token with no price at all is in it at zero:
// never left out.
func TestBridgeAddsUpToTheResult(t *testing.T) {
	ev := []Event{
		{At: at(-5), Mint: "A", Kind: "buy", Qty: 100, SOL: f(1), Fees: 0.01}, // before: cost 1.01 comes in
		{At: at(1), Mint: "A", Kind: "buy", Qty: 100, SOL: f(3), Fees: 0.02},
		{At: at(2), Mint: "A", Kind: "sell", Qty: 50, SOL: f(2), Fees: 0.01},
		{At: at(3), Mint: "A", Kind: "out", Qty: 30}, // sent away: its cost leaves
		{At: at(3), Mint: "B", Kind: "in", Qty: 40},  // sent in: no cost
		{At: at(4), Mint: "B", Kind: "buy", Qty: 10, SOL: f(1), Fees: 0.02},
		{At: at(5), Mint: "B", Kind: "sell", Qty: 50, SOL: f(4), Fees: 0.01}, // 10 bought, 40 of unknown cost
		{At: at(5), Mint: "C", Kind: "buy", Qty: 10, SOL: f(2), Fees: 0.01},
		{At: at(6), Mint: "C", Kind: "sell", Qty: 4, Fees: 0.01},  // for another token: cost leaves
		{At: at(6), Mint: "D", Kind: "buy", Qty: 10, SOL: f(0.5)}, // held, no price at all
		{At: at(-3), Mint: "E", Kind: "buy", Qty: 10, SOL: f(1)},  // before, sold in full in the dates
		{At: at(7), Mint: "E", Kind: "sell", Qty: 10, SOL: f(0.4)},
	}
	r := Compute(ev, d0, at(10), map[string]float64{"A": 0.03, "C": 0.5}, 100)
	bridge := r.SoldSOL - r.ReceivedSoldSOL - r.BoughtSOL - r.FeesSOL - r.CostInSOL + r.CostOutSOL + r.HeldValueSOL
	if !near(bridge, r.Total) {
		t.Fatalf("bridge %v, result %v (%+v)", bridge, r.Total, r)
	}
	if !near(r.CostInSOL, 2.01) || r.CostOutSOL <= 0 {
		t.Fatalf("cost in %v, out %v", r.CostInSOL, r.CostOutSOL)
	}
	// A and E were bought before the dates: their result is the part on earlier buys
	if a, e := find(r, "A"), find(r, "E"); r.EarlierN != 2 || !near(r.EarlierSOL, a.Total+e.Total) {
		t.Fatalf("earlier: %d tokens, %v, want A %v + E %v", r.EarlierN, r.EarlierSOL, a.Total, e.Total)
	}
	for _, x := range r.Tokens {
		if x.Mint == "D" && (x.HeldValue == nil || *x.HeldValue != 0 || x.Unrealised == nil || !near(*x.Unrealised, -0.5) || x.ValuedBy != FallbackNone) {
			t.Fatalf("D, held with no price, is left out: %+v", x)
		}
	}
}

// A token held when the period began carries in its value then, not what it
// first cost: the result is only what was made or lost in the period. The
// difference from the first-cost result is the first cost less the value at
// the start, of the units sold or still held (units sent away leave at cost,
// neither made nor lost). Later buys mix in at average cost; a token with
// no value at the start yet carries in what it first cost.
func TestValueAtTheStart(t *testing.T) {
	ev := []Event{
		{At: at(-30), Mint: "A", Kind: "buy", Qty: 100, SOL: f(10)}, // first cost 0.1 a unit
		{At: at(-20), Mint: "A", Kind: "sell", Qty: 20, SOL: f(1)},  // sold before: 80 held at 8.0
		{At: at(1), Mint: "A", Kind: "buy", Qty: 80, SOL: f(2)},     // worth 0.02 at the start: 160 at 3.6
		{At: at(2), Mint: "A", Kind: "sell", Qty: 80, SOL: f(2.4)},  // takes 1.8: +0.6
		{At: at(3), Mint: "A", Kind: "out", Qty: 40},                // 0.9 leaves, neither made nor lost
		{At: at(-10), Mint: "B", Kind: "buy", Qty: 10, SOL: f(1)},   // no value at the start yet
		{At: at(2), Mint: "B", Kind: "sell", Qty: 10, SOL: f(0.5)},  // -0.5 at first cost
		{At: at(-10), Mint: "C", Kind: "buy", Qty: 10, SOL: f(1)},   // no market at the start: 0
		{At: at(2), Mint: "C", Kind: "sell", Qty: 10, SOL: f(0.2)},  // +0.2
		{At: at(-10), Mint: "D", Kind: "buy", Qty: 10, SOL: f(1)},   // never traded in the period: not in it
	}
	open := map[string]float64{"A": 0.02, "C": 0, "D": 0.5}
	marks := map[string]Mark{"A": {SOL: 0.03, ReserveUSD: math.Inf(1)}}
	n := ComputeOpen(append([]Event(nil), ev...), d0, at(10), marks, open, 0)
	o := ComputeMarks(append([]Event(nil), ev...), d0, at(10), marks, 0)
	a := find(n, "A")
	if !a.Opened || !near(a.OpenQty, 80) || !near(a.FirstCost, 8) || !near(a.CostIn, 1.6) || !near(a.Realised, 0.6) || !near(a.CostOut, 0.9) {
		t.Fatalf("A: %+v", a)
	}
	if !near(*a.HeldValue, 40*0.03) || !near(*a.Unrealised, 1.2-0.9) {
		t.Fatalf("A held: %v %v", *a.HeldValue, *a.Unrealised)
	}
	if b := find(n, "B"); b.Opened || !near(b.CostIn, 1) || !near(b.Realised, -0.5) {
		t.Fatalf("B: %+v", b)
	}
	if c := find(n, "C"); !c.Opened || !near(c.CostIn, 0) || !near(c.Realised, 0.2) {
		t.Fatalf("C: %+v", c)
	}
	if find(n, "D") != nil || n.OpenN != 2 || n.OpenWaiting != 1 || n.EarlierN != 3 || !near(n.FirstCostSOL, 10) || !near(n.CostInSOL, 2.6) {
		t.Fatalf("open %d waiting %d earlier %d first %v in %v", n.OpenN, n.OpenWaiting, n.EarlierN, n.FirstCostSOL, n.CostInSOL)
	}
	// first cost less value at the start, of the units sold or held (A: 120 of
	// 160 units, at 8 and 1.6 of the 80 held then; C: 1 and 0)
	want := (8-1.6)*0.75 + (1 - 0)
	if !near(n.Total-o.Total, want) {
		t.Fatalf("new %v old %v: difference %v, want %v", n.Total, o.Total, n.Total-o.Total, want)
	}
	if !near(n.Total, n.SoldSOL-n.ReceivedSoldSOL-n.BoughtSOL-n.FeesSOL-n.CostInSOL+n.CostOutSOL+n.HeldValueSOL) {
		t.Fatal("the bridge does not make the total")
	}
}
