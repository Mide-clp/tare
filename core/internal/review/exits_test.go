package review

import (
	"math"
	"testing"
	"time"
)

// flat path at ref, with set closes (and highs, lows) at given steps
func pathOf(start time.Time, ref float64, set map[int][3]float64) *Path {
	n := int(24 * time.Hour / (5 * time.Minute))
	p := &Path{Start: start, Step: 5 * time.Minute, Ref: ref, Hi: make([]float64, n), Lo: make([]float64, n), Cl: make([]float64, n)}
	for i := range p.Cl {
		p.Hi[i], p.Lo[i], p.Cl[i] = math.NaN(), math.NaN(), math.NaN()
	}
	for i, v := range set {
		p.Hi[i], p.Lo[i], p.Cl[i] = v[0], v[1], v[2]
	}
	return p
}

func TestExitPrices(t *testing.T) {
	t0 := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	// up to 1.6 in the step ending at 40 min, down to 0.5 by 5 h
	p := pathOf(t0, 1, map[int][3]float64{
		2:  {1.2, 1.0, 1.1},  // ends 15 min
		7:  {1.6, 1.3, 1.4},  // ends 40 min
		11: {1.3, 1.2, 1.25}, // ends 1 h
		59: {0.6, 0.5, 0.5},  // ends 5 h
	})
	want := map[string]float64{"15m": 1.1, "1h": 1.25, "2h": 1.25, "6h": 0.5, "24h": 0.5, "tp50": 1.5, "sl30": 0.7, "tp50sl30": 1.5}
	for _, x := range Exits {
		if got := p.Price(x); math.Abs(got-want[x.Key]) > 1e-9 {
			t.Errorf("%s: %.3f, want %.3f", x.Key, got, want[x.Key])
		}
	}
	if pk := p.Peak(t0.Add(30 * time.Minute)); pk != 1.2 {
		t.Errorf("peak before 30 min %.2f, want 1.2", pk)
	}
	// a step that reaches both is taken as the stop
	q := pathOf(t0, 1, map[int][3]float64{3: {1.7, 0.6, 1.0}})
	if got := q.Price(Exits[7]); got != 0.7 {
		t.Errorf("both in one step: %.2f, want the stop 0.7", got)
	}
}

// A hand-worked wallet: 1,000 tokens bought for 1 SOL (fees 0.01) and sold
// 3 hours later for 0.8 SOL with no price cost; the path has the price at 1.6
// in the first hour and at 0.8 from 2 hours on.
func TestExitsReplayHandWorked(t *testing.T) {
	t0 := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	p := pathOf(t0, 0.001, map[int][3]float64{
		11: {0.0016, 0.001, 0.0015},  // ends 1 h
		23: {0.0009, 0.0008, 0.0008}, // ends 2 h
	})
	zero := 0.0
	fills := []Fill{
		{Signature: "b", At: t0, Mint: "M", Side: "buy", Tokens: 1000, SOL: 1, SOLQuoted: true, FeesSOL: 0.01, CostSOL: &zero, Path: p},
		{Signature: "s", At: t0.Add(3 * time.Hour), Mint: "M", Side: "sell", Tokens: 1000, SOL: 0.8, SOLQuoted: true, FeesSOL: 0, CostSOL: &zero},
	}
	b := Build(fills)
	if len(b.Closed) != 1 {
		t.Fatalf("closed %d", len(b.Closed))
	}
	tr := b.Closed[0]
	// done: 0.8 - 1 - 0.01 = -0.21; 1 h: 1.5 - 1.01 = 0.49; take profit: 1.5 - 1.01 = 0.49; 24 h: 0.8 - 1.01 = -0.21
	for k, v := range map[string]float64{"1h": 0.49, "tp50": 0.49, "24h": -0.21, "sl30": -0.21, "15m": -0.01} {
		if math.Abs(tr.Exits[k]-v) > 1e-9 {
			t.Errorf("%s: %.4f, want %.4f", k, tr.Exits[k], v)
		}
	}
	if tr.PeakSOL == nil || math.Abs(*tr.PeakSOL-0.59) > 1e-9 {
		t.Fatalf("peak %v, want 0.59 (1.6 - 1.01)", tr.PeakSOL)
	}
	r := ExitsOf(b.Closed)
	if r.Buys != 1 || r.ActualSOL != -0.21 || r.Best != "1h" {
		t.Fatalf("report %+v", r)
	}
	if r.Habits.UpThenLoss != 1 || r.Habits.UpOf != 1 || r.Habits.GivenBack == nil || *r.Habits.GivenBack != 1 {
		t.Fatalf("habits %+v", r.Habits)
	}
	for _, e := range r.Exits {
		if e.Sure != "cant_tell" {
			t.Fatalf("one buy can never be sure: %+v", e)
		}
	}
}

// A path known to the hour prices the exits of 2 hours and over at the hour
// nearest the time, leaves out the hour that began before the buy, and
// prices the 15-minute and 1-hour exits only with a 5-minute first hour.
func TestExitPricesToTheHour(t *testing.T) {
	start := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	at := start.Add(40 * time.Minute)
	n := 26
	p := Path{Start: start, Step: time.Hour, At: at, Ref: 1, Hi: make([]float64, n), Lo: make([]float64, n), Cl: make([]float64, n)}
	for i := range p.Cl {
		p.Hi[i], p.Lo[i], p.Cl[i] = 1, 1, 1
	}
	// the buy's own hour spiked before the buy; 2 h 20 after, the price is 1.3
	p.Hi[0], p.Lo[0] = 2, 0.5
	p.Cl[2] = 1.3 // ends 13:00, nearest to 12:40
	if !p.ToHour() || p.Has(Exits[0]) || p.Has(Exits[1]) || !p.Has(Exits[2]) || !p.Has(Exits[5]) {
		t.Fatalf("to the hour: ToHour %v, 15m %v, 1h %v, 2h %v, tp50 %v", p.ToHour(), p.Has(Exits[0]), p.Has(Exits[1]), p.Has(Exits[2]), p.Has(Exits[5]))
	}
	if got := p.Price(Exits[2]); got != 1.3 {
		t.Errorf("2h: %.2f, want 1.3", got)
	}
	if got := p.Price(Exits[7]); got != 1 {
		t.Errorf("+50%% or -30%%: %.2f, want the 24-hour price 1 (the spike was before the buy)", got)
	}
	head := make([]float64, 13)
	for i := range head {
		head[i] = math.NaN()
	}
	head[2], head[11] = 1.1, 0.9 // end 15 min and 1 h after the buy
	p.HeadStart, p.Head = at, head
	if p.ToHour() || !p.Has(Exits[0]) || !p.Has(Exits[1]) {
		t.Fatal("a 5-minute first hour prices the short exits")
	}
	if a, b := p.Price(Exits[0]), p.Price(Exits[1]); a != 1.1 || b != 0.9 {
		t.Errorf("15m %.2f, 1h %.2f; want 1.1 and 0.9", a, b)
	}
}

// Exits that cover fewer buys are compared on those buys only.
func TestExitsOnTheirOwnBuys(t *testing.T) {
	trips := []Trip{
		{ResultSOL: 1, Exits: map[string]float64{"2h": 2, "15m": 0}},
		{ResultSOL: -1, Exits: map[string]float64{"2h": 0}, ToHour: true},
	}
	r := ExitsOf(trips)
	if r.Buys != 2 || r.ToHour != 1 {
		t.Fatalf("buys %d, to the hour %d", r.Buys, r.ToHour)
	}
	for _, e := range r.Exits {
		switch e.Key {
		case "15m":
			if e.Buys != 1 || e.ActualSOL != 1 || e.DiffSOL != -1 {
				t.Errorf("15m %+v", e)
			}
		case "2h":
			if e.Buys != 2 || e.ActualSOL != 0 || e.DiffSOL != 2 {
				t.Errorf("2h %+v", e)
			}
		}
	}
	if r.Best != "2h" {
		t.Errorf("best %s", r.Best)
	}
}
