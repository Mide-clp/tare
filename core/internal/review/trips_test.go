package review

import (
	"math"
	"testing"
	"time"
)

var t0 = time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC)

func at(min int) time.Time { return t0.Add(time.Duration(min) * time.Minute) }
func p(v float64) *float64 { return &v }

func buy(min int, mint string, tokens, sol, fees float64, cost *float64) Fill {
	return Fill{Signature: mint + "b" + at(min).Format("1504"), At: at(min), Mint: mint, Symbol: mint, Side: "buy", Tokens: tokens, SOL: sol, SOLQuoted: true, FeesSOL: fees, CostSOL: cost}
}
func sell(min int, mint string, tokens, sol, fees float64, cost *float64) Fill {
	f := buy(min, mint, tokens, sol, fees, cost)
	f.Side, f.Signature = "sell", mint+"s"+at(min).Format("1504")
	return f
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// One buy, one sell, worked by hand: in 1.00 SOL, out 1.20 SOL, fees 0.01 +
// 0.02 SOL: made 0.17 SOL after costs; held 90 minutes.
func TestOneRoundTrip(t *testing.T) {
	b := Build([]Fill{buy(0, "AAA", 1000, 1.00, 0.01, p(0.03)), sell(90, "AAA", 1000, 1.20, 0.02, p(0.04))})
	if len(b.Closed) != 1 || len(b.Open) != 0 || len(b.Unknown) != 0 {
		t.Fatalf("%+v", b)
	}
	x := b.Closed[0]
	if !near(x.ResultSOL, 0.17) || x.HoldSec != 90*60 || !near(x.BoughtSOL, 1) || x.CostSOL == nil || !near(*x.CostSOL, 0.07) || !x.Win() {
		t.Fatalf("%+v", x)
	}
}

// Partial sells stay one trade until the last token goes: buy 300 for 0.30,
// sell 100 for 0.05, sell 200 for 0.20; fees 0.001 each: lost 0.053.
func TestPartialSells(t *testing.T) {
	b := Build([]Fill{buy(0, "BBB", 300, 0.30, 0.001, p(0.01)), sell(5, "BBB", 100, 0.05, 0.001, p(0.01)), sell(20, "BBB", 200, 0.20, 0.001, p(0.01))})
	if len(b.Closed) != 1 {
		t.Fatalf("%+v", b)
	}
	x := b.Closed[0]
	if x.Buys != 1 || x.Sells != 2 || !near(x.ResultSOL, -0.053) || x.HoldSec != 20*60 || x.Win() {
		t.Fatalf("%+v", x)
	}
}

// Each buy is its own unit, matched first in, first out: two buys sold
// together are two buys sold, each with its share of the sale; buying again
// later is a third.
func TestRebuys(t *testing.T) {
	b := Build([]Fill{
		buy(0, "CCC", 100, 1, 0, p(0.01)), buy(10, "CCC", 100, 1, 0, p(0.01)), sell(30, "CCC", 200, 2.5, 0, p(0.01)),
		buy(60, "CCC", 50, 0.5, 0, p(0.01)), sell(61, "CCC", 50, 0.4, 0, p(0.01)),
	})
	if len(b.Closed) != 3 {
		t.Fatalf("%+v", b)
	}
	if a := b.Closed[0]; !near(a.BoughtSOL, 1) || !near(a.ResultSOL, 0.25) || a.HoldSec != 1800 || !near(*a.CostSOL, 0.015) {
		t.Fatalf("first %+v", a)
	}
	if a := b.Closed[1]; !near(a.ResultSOL, 0.25) || a.HoldSec != 1200 {
		t.Fatalf("second %+v", a)
	}
	if c := b.Closed[2]; !near(c.ResultSOL, -0.1) || c.HoldSec != 60 || !c.Opened.Equal(at(60)) {
		t.Fatalf("third %+v", c)
	}
	if s := b.Sum(); s.Closed != 3 || s.Wins != 2 || !near(s.ResultSOL, 0.4) || s.CostKnown != 3 || !near(s.CostSOL, 0.05) {
		t.Fatalf("sum %+v", s)
	}
}

// One buy sold in two parts across a second buy: the oldest buy is sold
// first.
func TestFirstInFirstOut(t *testing.T) {
	b := Build([]Fill{buy(0, "KKK", 100, 1, 0, nil), buy(5, "KKK", 100, 2, 0, nil), sell(10, "KKK", 150, 3, 0, nil), sell(20, "KKK", 50, 1, 0, nil)})
	if len(b.Closed) != 2 || len(b.Open) != 0 {
		t.Fatalf("%+v", b)
	}
	if a := b.Closed[0]; !near(a.SoldSOL, 2) || !near(a.ResultSOL, 1) || a.HoldSec != 600 {
		t.Fatalf("first %+v", a)
	}
	if c := b.Closed[1]; !near(c.SoldSOL, 2) || !near(c.ResultSOL, 0) || c.HoldSec != 900 || c.Sells != 2 {
		t.Fatalf("second %+v", c)
	}
}

// A token still held is open and shown apart, after any closed trades in it.
func TestOpenPosition(t *testing.T) {
	b := Build([]Fill{
		buy(0, "DDD", 10, 1, 0.01, nil), sell(5, "DDD", 10, 2, 0.01, nil),
		buy(10, "DDD", 40, 4, 0.01, nil), sell(15, "DDD", 10, 1.5, 0.01, nil),
	})
	if len(b.Closed) != 1 || len(b.Open) != 1 {
		t.Fatalf("%+v", b)
	}
	o := b.Open[0]
	if !near(o.Tokens, 30) || !near(o.BoughtSOL, 4) || !near(o.SoldSOL, 1.5) || o.Sells != 1 || !o.Opened.Equal(at(10)) {
		t.Fatalf("open %+v", o)
	}
	// a cost not known on one side: the trade counts in the result, not in the cost
	if b.Closed[0].CostSOL != nil {
		t.Fatalf("cost should be unknown: %+v", b.Closed[0])
	}
	if s := b.Sum(); s.CostKnown != 0 || !near(s.ResultSOL, 0.98) || s.Open != 1 {
		t.Fatalf("sum %+v", s)
	}
}

// Tokens the review cannot follow are left out with a count.
func TestLeftOut(t *testing.T) {
	q := sell(30, "GGG", 5, 0.5, 0, nil)
	q.SOLQuoted = false
	b := Build([]Fill{
		sell(0, "EEE", 100, 1, 0, nil),                                // sold, nothing bought
		buy(0, "FFF", 100, 1, 0, nil), sell(9, "FFF", 150, 2, 0, nil), // sold past what was bought
		buy(0, "GGG", 5, 0.5, 0, nil), q, // against another token
		buy(1, "HHH", 1, 0.1, 0, nil), sell(2, "HHH", 1, 0.2, 0, nil),
	})
	if len(b.Closed) != 1 || b.Closed[0].Mint != "HHH" || len(b.Unknown) != 3 {
		t.Fatalf("%+v", b)
	}
	why := map[string]string{}
	for _, u := range b.Unknown {
		why[u.Mint] = u.Reason
	}
	if why["EEE"] != NoBuy || why["FFF"] != OverSold || why["GGG"] != TokenQuote {
		t.Fatalf("%v", why)
	}
	if s := b.Sum(); s.Unknown != 3 || s.UnknownTrade != 5 {
		t.Fatalf("sum %+v", s)
	}
}

// Dust left by rounding or a transfer fee still closes the trade.
func TestDustCloses(t *testing.T) {
	b := Build([]Fill{buy(0, "III", 1000, 1, 0, nil), sell(3, "III", 999.5, 1.1, 0, nil)})
	if len(b.Closed) != 1 || len(b.Open) != 0 {
		t.Fatalf("%+v", b)
	}
	b = Build([]Fill{buy(0, "JJJ", 1000, 1, 0, nil), sell(3, "JJJ", 900, 1.1, 0, nil)})
	if len(b.Closed) != 0 || len(b.Open) != 1 {
		t.Fatalf("10%% left is still held: %+v", b)
	}
}

func trip(holdMin int, size, result float64, cost *float64, opened time.Time) Trip {
	return Trip{Opened: opened, HoldSec: int64(holdMin * 60), BoughtSOL: size, ResultSOL: result, CostSOL: cost}
}

// By hold time, worked by hand: 12 quick trades (10 lost 0.1, 2 made 0.3)
// and 3 long ones; the long cell is too few to judge.
func TestCutByHold(t *testing.T) {
	var ts []Trip
	for i := 0; i < 10; i++ {
		ts = append(ts, trip(1, 1, -0.1, p(0.02), t0))
	}
	ts = append(ts, trip(1, 1, 0.3, p(0.02), t0), trip(1, 1, 0.3, nil, t0))
	ts = append(ts, trip(300, 2, 0.5, p(0.1), t0), trip(300, 2, -0.2, p(0.1), t0), trip(600, 2, 0.1, p(0.1), t0))
	c := ByHold(ts)
	if len(c.Cells) != 4 {
		t.Fatalf("%+v", c)
	}
	q := c.Cells[0]
	if q.Trades != 12 || q.Wins != 2 || !near(q.ResultSOL, -0.4) || q.TooFew || q.CostKnown != 11 || q.CostShare == nil || !near(*q.CostShare, 0.02) {
		t.Fatalf("quick %+v", q)
	}
	if !near(q.AvgSOL, -0.4/12) || !near(q.WinRate(), 2.0/12) {
		t.Fatalf("avg %v rate %v", q.AvgSOL, q.WinRate())
	}
	if l := c.Cells[3]; l.Trades != 3 || !l.TooFew || !near(l.ResultSOL, 0.4) {
		t.Fatalf("long %+v", l)
	}
	if c.Cells[1].Trades != 0 || c.Cells[1].CostShare != nil {
		t.Fatalf("empty cell %+v", c.Cells[1])
	}
}

// By size: bands at the wallet's own quartiles, every trade in exactly one.
func TestCutBySize(t *testing.T) {
	var ts []Trip
	for i := 1; i <= 20; i++ {
		ts = append(ts, trip(5, float64(i)/10, 0, nil, t0)) // 0.1 .. 2.0 SOL
	}
	c := BySize(ts)
	n := 0
	for _, x := range c.Cells {
		n += x.Trades
	}
	if len(c.Cells) != 4 || n != 20 {
		t.Fatalf("%+v", c)
	}
	if c.Cells[0].Label != "Under 0.6 SOL" || c.Cells[3].Label != "1.5 SOL and over" {
		t.Fatalf("labels %q %q %q %q", c.Cells[0].Label, c.Cells[1].Label, c.Cells[2].Label, c.Cells[3].Label)
	}
	// one size only: one band
	one := BySize([]Trip{trip(1, 1, 0, nil, t0), trip(1, 1, 0, nil, t0)})
	if len(one.Cells) != 1 || one.Cells[0].Trades != 2 || one.Cells[0].Label != "Every size" {
		t.Fatalf("one size %+v", one)
	}
}

// By hour, in the reader's time zone.
func TestCutByHour(t *testing.T) {
	lagos := time.FixedZone("UTC+1", 3600)
	ts := []Trip{trip(1, 1, 0, nil, time.Date(2026, 11, 10, 23, 30, 0, 0, time.UTC))} // 00:30 next day in UTC+1
	if c := ByHour(ts, lagos); c.Cells[0].Trades != 1 {
		t.Fatalf("%+v", c.Cells)
	}
	if c := ByHour(ts, time.UTC); c.Cells[3].Trades != 1 {
		t.Fatalf("utc %+v", c.Cells)
	}
}

// Where it went: the largest cells by absolute SOL, never one under MinTrades.
func TestWhereItWent(t *testing.T) {
	var ts []Trip
	for i := 0; i < 12; i++ {
		ts = append(ts, trip(1, 0.5, -0.2, nil, t0)) // quick and small: lost 2.4
	}
	for i := 0; i < 11; i++ {
		ts = append(ts, trip(300, 3, 0.1, nil, t0)) // long and big: made 1.1
	}
	ts = append(ts, trip(60, 9, -50, nil, t0)) // one huge loss: never a finding alone
	cuts := []Cut{ByHold(ts), BySize(ts)}
	f := WhereItWent(cuts, 3)
	if len(f) != 3 || f[0].Sentence != "Buys of 3 SOL and over: 12 buys, lost 48.90 SOL." || f[1].Sentence != "Buys held under 2 minutes: 12 buys, lost 2.40 SOL." {
		t.Fatalf("%+v", f)
	}
	if f[1].Compare != "0 of 12 made money, against 11 of the other 12." {
		t.Fatalf("compare %q", f[1].Compare)
	}
	for _, x := range f {
		if x.Trades < MinTrades {
			t.Fatalf("too few: %+v", x)
		}
	}
	if len(WhereItWent([]Cut{ByHold(ts[:3])}, 3)) != 0 {
		t.Fatal("a light wallet has no findings")
	}
}

// The simple rule by hand: buy 100 tokens for 1 SOL (fee 0.01), sold for 0.8 SOL (fee
// 0.01): -0.22. The rule sells at 0.012 SOL a token 2 hours later: 1.2 -
// 1 - 0.02 = +0.18, so the rule did 0.40 SOL better.
func TestAgainstRule(t *testing.T) {
	b0 := buy(0, "RRR", 100, 1, 0.01, nil)
	b0.RulePrice = p(0.012)
	b := Build([]Fill{b0, sell(30, "RRR", 100, 0.8, 0.01, nil)})
	x := b.Closed[0]
	if x.RuleSOL == nil || !near(*x.RuleSOL, 0.18) || !near(x.ResultSOL, -0.22) {
		t.Fatalf("%+v", x)
	}
	b1 := buy(0, "SSS", 10, 1, 0, nil) // no rule price: left out of the comparison
	r := AgainstRule(append(b.Closed, Build([]Fill{b1, sell(5, "SSS", 10, 1, 0, nil)}).Closed...))
	if r.Trades != 1 || r.Left != 1 || !near(r.DiffSOL, -0.4) || !near(r.RuleSOL, 0.18) {
		t.Fatalf("%+v", r)
	}
}

// The rule's sale pays the same price cost as the trade's own sale: a sale
// of 0.9 SOL whose cost was 0.1 SOL beyond its fees lost 10% of a fair 1.0,
// so the rule's 1.2 becomes 1.08.
func TestRuleSameCosts(t *testing.T) {
	b0 := buy(0, "TTT", 100, 1, 0, p(0))
	b0.RulePrice = p(0.012)
	b := Build([]Fill{b0, sell(30, "TTT", 100, 0.9, 0, p(0.1))})
	if x := b.Closed[0]; x.RuleSOL == nil || !near(*x.RuleSOL, 0.08) {
		t.Fatalf("%+v", x)
	}
}

func TestCutByApp(t *testing.T) {
	var trips []Trip
	for i := 0; i < 12; i++ {
		trips = append(trips, Trip{App: "Pump.fun app", BoughtSOL: 1, ResultSOL: -0.1})
	}
	for i := 0; i < 3; i++ {
		trips = append(trips, Trip{BoughtSOL: 1, ResultSOL: 0.2})
	}
	c := ByApp(trips)
	if c.Key != "app" || len(c.Cells) != 2 {
		t.Fatalf("cells %+v", c.Cells)
	}
	if c.Cells[0].Label != "Pump.fun app" || c.Cells[0].Trades != 12 || c.Cells[0].TooFew {
		t.Errorf("app row %+v", c.Cells[0])
	}
	if c.Cells[1].Label != DirectOrUnknown || c.Cells[1].Trades != 3 || !c.Cells[1].TooFew {
		t.Errorf("direct row %+v", c.Cells[1])
	}
	f := WhereItWent([]Cut{c}, 3)
	if len(f) != 1 || f[0].Lead != "Buys through Pump.fun app" {
		t.Errorf("finding %+v", f)
	}
}

func TestBuildCarriesApp(t *testing.T) {
	t0 := time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)
	b := Build([]Fill{
		{Signature: "a", At: t0, Mint: "M", Side: "buy", Tokens: 100, SOL: 1, SOLQuoted: true, App: "Pump.fun app"},
		{Signature: "b", At: t0.Add(time.Minute), Mint: "M", Side: "sell", Tokens: 100, SOL: 1.2, SOLQuoted: true},
	})
	if len(b.Closed) != 1 || b.Closed[0].App != "Pump.fun app" {
		t.Fatalf("closed %+v", b.Closed)
	}
}

func TestCutByAge(t *testing.T) {
	t0 := time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)
	young, old := t0.Add(-10*time.Minute), t0.Add(-30*24*time.Hour)
	b := Build([]Fill{
		{Signature: "a", At: t0, Mint: "Y", Side: "buy", Tokens: 1, SOL: 1, SOLQuoted: true, TokenBorn: &young},
		{Signature: "b", At: t0.Add(time.Minute), Mint: "Y", Side: "sell", Tokens: 1, SOL: 1, SOLQuoted: true, TokenBorn: &young},
		{Signature: "c", At: t0, Mint: "O", Side: "buy", Tokens: 1, SOL: 1, SOLQuoted: true, TokenBorn: &old},
		{Signature: "d", At: t0.Add(time.Minute), Mint: "O", Side: "sell", Tokens: 1, SOL: 1, SOLQuoted: true, TokenBorn: &old},
		{Signature: "e", At: t0, Mint: "U", Side: "buy", Tokens: 1, SOL: 1, SOLQuoted: true},
		{Signature: "f", At: t0.Add(time.Minute), Mint: "U", Side: "sell", Tokens: 1, SOL: 1, SOLQuoted: true},
	})
	c := ByAge(b.Closed)
	got := map[string]int{}
	for _, x := range c.Cells {
		got[x.Key] = x.Trades
	}
	if got["under_1h"] != 1 || got["over_7d"] != 1 || got["unknown"] != 1 || got["1h_1d"] != 0 {
		t.Fatalf("cells %v", got)
	}
}

func TestNoFindingForEveryBuy(t *testing.T) {
	var trips []Trip
	for i := 0; i < 15; i++ {
		trips = append(trips, Trip{App: "Pump.fun app", BoughtSOL: 1, ResultSOL: -0.1})
	}
	if f := WhereItWent([]Cut{ByApp(trips)}, 3); len(f) != 0 {
		t.Fatalf("a group of every buy made a finding: %+v", f)
	}
}
