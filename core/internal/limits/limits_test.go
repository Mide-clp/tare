package limits

import (
	"testing"
	"time"
)

func f(v float64) *float64 { return &v }

var t0 = time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)

// H6 check 1: a size over the largest trade reads over, with both figures.
func TestSizeOverLargestTradeReadsOver(t *testing.T) {
	s := Example()
	cs := CheckSize(s, 12, f(1.5), f(3.5))
	if len(cs) != 3 || cs[0].Key != LargestTrade {
		t.Fatalf("checks %+v", cs)
	}
	if !cs[0].Over || *cs[0].Value != 12 || cs[0].Cap != 10 {
		t.Fatalf("largest trade %+v", cs[0])
	}
	if cs[1].Over || !cs[2].Over {
		t.Fatalf("pool %+v impact %+v", cs[1], cs[2])
	}
	// a size at the limit is inside it
	if c := CheckSize(s, 10, nil, nil); c[0].Over || c[1].Value != nil || c[1].Over {
		t.Fatalf("at the limit %+v", c)
	}
}

// H6 check 3: every past trade over a limit is listed with the limits it
// broke, newest first; a trade over two limits is listed twice.
func TestTradesOverALimitListEachLimitBroken(t *testing.T) {
	s := Set{MaxTradeSOL: 10, MaxPoolPct: 2, DailyLossSOL: 5, MaxImpactPct: 3}
	trades := []Trade{
		{Signature: "a", At: t0, Symbol: "MOSS", SizeSOL: f(4), PoolPct: f(0.5), ImpactPct: f(1)},
		{Signature: "b", At: t0.Add(time.Hour), Symbol: "LARK", SizeSOL: f(11), PoolPct: f(2.4), ImpactPct: f(2), CostSOL: f(0.3)},
		{Signature: "c", At: t0.Add(2 * time.Hour), Symbol: "MOSS", SizeSOL: f(6), ImpactPct: f(4.25)},
		{Signature: "d", At: t0.Add(3 * time.Hour), Symbol: "MOSS", SizeSOL: f(10)},
	}
	rd, br := Read(s, trades, nil)
	if len(rd) != 4 {
		t.Fatalf("readings %+v", rd)
	}
	lt := rd[0]
	if lt.Key != LargestTrade || *lt.Value != 11 || !lt.Over || *lt.Signature != "b" || lt.Breaks != 1 || lt.Counted != 4 {
		t.Fatalf("largest %+v", lt)
	}
	if ps := rd[1]; *ps.Value != 2.4 || !ps.Over || ps.Counted != 2 {
		t.Fatalf("pool %+v", ps)
	}
	if dl := rd[2]; dl.Value != nil || dl.Over || dl.Counted != 0 {
		t.Fatalf("daily loss with no closes %+v", dl)
	}
	if pi := rd[3]; *pi.Value != 4.25 || !pi.Over || *pi.Signature != "c" {
		t.Fatalf("impact %+v", pi)
	}
	want := []struct{ sig, key string }{{"c", PriceImpact}, {"b", LargestTrade}, {"b", PoolShare}}
	if len(br) != len(want) {
		t.Fatalf("breaks %+v", br)
	}
	for i, w := range want {
		if br[i].Signature != w.sig || br[i].Key != w.key {
			t.Fatalf("break %d %+v, want %+v", i, br[i], w)
		}
	}
	if br[1].Value != 11 || br[1].Cap != 10 || br[1].Name != "Largest trade" || br[1].CostSOL == nil {
		t.Fatalf("break figures %+v", br[1])
	}
}

// Daily loss adds up what tokens sold in full made or lost by UTC day; a day
// past the limit is one break, at the sell that took it past.
func TestDailyLossByDay(t *testing.T) {
	s := Example() // 5 SOL
	day2 := t0.Add(24 * time.Hour)
	closes := []Close{
		{Signature: "x1", At: t0, Symbol: "A", ResultSOL: -2},
		{Signature: "x2", At: t0.Add(time.Hour), Symbol: "B", ResultSOL: 1},
		{Signature: "y1", At: day2, Symbol: "A", ResultSOL: -3},
		{Signature: "y2", At: day2.Add(time.Hour), Symbol: "C", ResultSOL: -2.5},
		{Signature: "y3", At: day2.Add(2 * time.Hour), Symbol: "D", ResultSOL: -1},
	}
	rd, br := Read(s, nil, closes)
	dl := rd[2]
	if dl.Value == nil || *dl.Value != 6.5 || !dl.Over || dl.Day != "2026-11-04" || dl.Counted != 2 || *dl.Signature != "y3" {
		t.Fatalf("daily loss %+v", dl)
	}
	if len(br) != 1 || br[0].Signature != "y2" || br[0].Value != 6.5 || br[0].Day != "2026-11-04" {
		t.Fatalf("breaks %+v", br)
	}
	// days that only made money: no loss, not unknown
	rd, _ = Read(s, nil, closes[1:2])
	if rd[2].Value == nil || *rd[2].Value != 0 || rd[2].Over {
		t.Fatalf("no losing day %+v", rd[2])
	}
}

func TestProblems(t *testing.T) {
	if p := Problems(Example()); p != nil {
		t.Fatalf("example %v", p)
	}
	p := Problems(Set{MaxTradeSOL: 0, MaxPoolPct: 120, DailyLossSOL: 5, MaxImpactPct: -1})
	if len(p) != 3 || p[0] != "Largest trade must be above 0 SOL." || p[1] != "Share of a pool can be at most 100%." || p[2] != "Price impact limit must be above 0%." {
		t.Fatalf("problems %q", p)
	}
	if p := Problems(Set{MaxTradeSOL: 200000, MaxPoolPct: 1, DailyLossSOL: 1, MaxImpactPct: 1}); len(p) != 1 || p[0] != "Largest trade can be at most 100,000 SOL." {
		t.Fatalf("too big %q", p)
	}
}
