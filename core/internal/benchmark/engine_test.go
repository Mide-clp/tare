package benchmark

import (
	"math"
	"math/rand"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)

// slotAt counts 2.5 slots a second from t0's slot 1_000_000.
func slotAt(t time.Time) int64 { return 1_000_000 + int64(t.Sub(t0).Seconds()*2.5) }

// buy of 1000 tokens for 1.01 SOL: price 0.00101 SOL, about $150 at $150.
func swapAt(at time.Time) Swap {
	return Swap{Signature: "own", Slot: slotAt(at), At: at, Side: Buy, TokenAmt: 1000, QuoteAmt: 1.01,
		QuoteIsSOL: true, SizeUSD: 151.5, FeesLamports: 105000, SolUSD: 150, QuoteUSD: 150}
}

func tr(id string, at time.Time, side Side, px, usd float64) Trade {
	return Trade{ID: id, TxHash: "tx" + id, Block: slotAt(at), At: at, Side: side, TokenAmt: usd / (px * 150),
		PriceQ: px, PriceUSD: px * 150, VolumeUSD: usd}
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestGradeTable(t *testing.T) {
	sw := swapAt(t0)
	cases := []struct {
		name   string
		trades []Trade
		candle *Candle
		multi  bool
		want   Grade
		joined bool
	}{
		{"A: close arrival and five comparables in 5 minutes",
			[]Trade{tr("a", t0.Add(-4*time.Second), Sell, 0.001, 100), tr("1", t0.Add(-60*time.Second), Buy, 0.00102, 150),
				tr("2", t0.Add(-90*time.Second), Buy, 0.00101, 150), tr("3", t0.Add(30*time.Second), Buy, 0.001015, 150),
				tr("4", t0.Add(2*time.Minute), Buy, 0.00102, 150), tr("5", t0.Add(-3*time.Minute), Buy, 0.00101, 150)},
			nil, false, GradeA, false},
		{"A capped at B on a route through two pools, its split joined",
			[]Trade{tr("a", t0.Add(-4*time.Second), Sell, 0.001, 100), tr("1", t0.Add(-60*time.Second), Buy, 0.00102, 150),
				tr("2", t0.Add(-90*time.Second), Buy, 0.00101, 150), tr("3", t0.Add(30*time.Second), Buy, 0.001015, 150),
				tr("4", t0.Add(2*time.Minute), Buy, 0.00102, 150), tr("5", t0.Add(-3*time.Minute), Buy, 0.00101, 150)},
			nil, true, GradeB, true},
		{"B: arrival 40 s before and two comparables in 30 minutes",
			[]Trade{tr("a", t0.Add(-40*time.Second), Sell, 0.001, 100), tr("1", t0.Add(-20*time.Minute), Buy, 0.00102, 150),
				tr("2", t0.Add(25*time.Minute), Buy, 0.00101, 150)},
			nil, false, GradeB, false},
		{"A: trades your size got better than the fair price, so size is not the cause",
			[]Trade{tr("a", t0.Add(-4*time.Second), Sell, 0.001, 100), tr("1", t0.Add(-60*time.Second), Buy, 0.00099, 150),
				tr("2", t0.Add(-90*time.Second), Buy, 0.00098, 150), tr("3", t0.Add(30*time.Second), Buy, 0.00099, 150),
				tr("4", t0.Add(2*time.Minute), Buy, 0.00098, 150), tr("5", t0.Add(-3*time.Minute), Buy, 0.00099, 150)},
			nil, false, GradeA, false},
		{"A: trades your size cost far more than yours did, so size explains all of it",
			[]Trade{tr("a", t0.Add(-4*time.Second), Sell, 0.001, 100), tr("1", t0.Add(-60*time.Second), Buy, 0.0013, 150),
				tr("2", t0.Add(-90*time.Second), Buy, 0.00131, 150), tr("3", t0.Add(30*time.Second), Buy, 0.0013, 150),
				tr("4", t0.Add(2*time.Minute), Buy, 0.00131, 150), tr("5", t0.Add(-3*time.Minute), Buy, 0.0013, 150)},
			nil, false, GradeA, false},
		{"B joined: arrival 40 s before, too few of the same size",
			[]Trade{tr("a", t0.Add(-40*time.Second), Sell, 0.001, 100), tr("1", t0.Add(-20*time.Minute), Buy, 0.00102, 10)},
			nil, false, GradeB, true},
		{"C: nearest trade 5 minutes away, candle present",
			[]Trade{tr("a", t0.Add(-5*time.Minute), Sell, 0.001, 100)},
			&Candle{At: t0.Truncate(time.Minute), Open: 0.001, High: 0.0011, Low: 0.00099, Close: 0.00105}, false, GradeC, true},
		{"none: no trade, no candle", nil, nil, false, GradeNone, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := sw
			s.MultiPool = c.multi
			r := Price(s, c.trades, c.candle, DefaultParams)
			if r.Grade != c.want {
				t.Fatalf("grade %s, want %s (%s)", r.Grade, c.want, r.GradeReason)
			}
			if r.Grade == GradeNone {
				if r.LeftOut != LeftNoBenchmark {
					t.Fatalf("left out %q", r.LeftOut)
				}
				return
			}
			if r.Joined != c.joined {
				t.Fatalf("joined %v, want %v", r.Joined, c.joined)
			}
			if r.GradeReason == "" {
				t.Fatal("no reason given")
			}
			if c.multi && (r.ImpactBps != r.ShortfallBps || r.TimingBps != 0 || strings.Count(r.GradeReason, MultiPoolWords) != 1) {
				t.Fatalf("a route through two pools: impact %v of %v, delay %v, reason %q", r.ImpactBps, r.ShortfallBps, r.TimingBps, r.GradeReason)
			}
			// the parts add up to the total, in bps and in dollars
			if !near(r.ImpactBps+r.TimingBps+r.FeesBps, r.TotalBps) {
				t.Fatalf("parts %v+%v+%v != total %v", r.ImpactBps, r.TimingBps, r.FeesBps, r.TotalBps)
			}
			if !near(r.ImpactUSD+r.TimingUSD+r.FeesUSD, r.TotalUSD) {
				t.Fatalf("dollar parts do not add up")
			}
		})
	}
}

func TestShortfallAgainstArrival(t *testing.T) {
	sw := swapAt(t0) // pays 0.00101
	r := Price(sw, []Trade{tr("a", t0.Add(-4*time.Second), Sell, 0.001, 100)}, nil, DefaultParams)
	// bought 1% above the arrival price: 100 bps of cost
	if !near(r.ShortfallBps, 100) {
		t.Fatalf("shortfall %v, want 100", r.ShortfallBps)
	}
	// fees: 105000 lamports on 1.01 SOL
	if want := 105000 / 1e9 / 1.01 * 1e4; !near(r.FeesBps, want) {
		t.Fatalf("fees %v, want %v", r.FeesBps, want)
	}
	// a sell at a lower price than arrival is a cost too
	s := sw
	s.Side = Sell
	s.QuoteAmt = 0.99
	r = Price(s, []Trade{tr("a", t0.Add(-4*time.Second), Buy, 0.001, 100)}, nil, DefaultParams)
	if !near(r.ShortfallBps, 100) {
		t.Fatalf("sell shortfall %v, want 100", r.ShortfallBps)
	}
}

func TestOwnSwapAndAnomaliesLeftOut(t *testing.T) {
	sw := swapAt(t0)
	own := tr("own", t0, Buy, 0.00101, 150)
	own.TxHash = sw.Signature
	odd := tr("odd", t0.Add(-2*time.Second), Sell, 0.5, 100)
	odd.Anomalous = true
	arr := tr("a", t0.Add(-8*time.Second), Sell, 0.001, 100)
	r := Price(sw, []Trade{own, odd, arr}, nil, DefaultParams)
	if r.Arrival == nil || r.Arrival.ID != "a" {
		t.Fatalf("arrival %+v, want trade a", r.Arrival)
	}
	if len(r.Ties) != 0 {
		t.Fatalf("own swap counted as a tie")
	}
}

func TestSameSlotMakesARange(t *testing.T) {
	sw := swapAt(t0)
	arr := tr("a", t0.Add(-4*time.Second), Sell, 0.001, 100)
	tieLo := tr("t1", t0, Buy, 0.00099, 100)
	tieHi := tr("t2", t0, Buy, 0.00102, 100)
	r := Price(sw, []Trade{arr, tieLo, tieHi}, nil, DefaultParams)
	if r.Arrival.ID != "a" {
		t.Fatalf("a same-slot trade was used as arrival")
	}
	if len(r.Ties) != 2 {
		t.Fatalf("ties %d", len(r.Ties))
	}
	if !(r.ShortfallLo < r.ShortfallBps && r.ShortfallBps < r.ShortfallHi) {
		t.Fatalf("range %v < %v < %v", r.ShortfallLo, r.ShortfallBps, r.ShortfallHi)
	}
	if !near(r.TotalHi-r.TotalLo, r.ShortfallHi-r.ShortfallLo) {
		t.Fatalf("total range differs from the shortfall range")
	}
}

func TestUSDComparisonCapsAtB(t *testing.T) {
	sw := swapAt(t0)
	var ts []Trade
	ts = append(ts, tr("a", t0.Add(-4*time.Second), Sell, 0.001, 100))
	for i := 1; i <= 6; i++ {
		ts = append(ts, tr(strconv.Itoa(i), t0.Add(time.Duration(i*20)*time.Second), Buy, 0.00101, 150))
	}
	for i := range ts {
		ts[i].PriceQ = 0 // pool quoted in USDC: no SOL price per trade
	}
	r := Price(sw, ts, nil, DefaultParams)
	if !r.InUSD || r.Grade != GradeB {
		t.Fatalf("in usd %v grade %s", r.InUSD, r.Grade)
	}
	if !near(r.ShortfallBps, 100) {
		t.Fatalf("usd shortfall %v", r.ShortfallBps)
	}
}

func TestRepeatableWhateverTheOrder(t *testing.T) {
	sw := swapAt(t0)
	var ts []Trade
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 60; i++ {
		at := t0.Add(time.Duration(rng.Intn(3600)-1800) * time.Second)
		side := Buy
		if rng.Intn(2) == 0 {
			side = Sell
		}
		ts = append(ts, tr(strconv.Itoa(i), at, side, 0.001*(1+rng.NormFloat64()*0.01), 50+rng.Float64()*300))
	}
	first := Price(sw, ts, nil, DefaultParams)
	for k := 0; k < 5; k++ {
		rng.Shuffle(len(ts), func(i, j int) { ts[i], ts[j] = ts[j], ts[i] })
		again := Price(sw, append([]Trade(nil), ts...), nil, DefaultParams)
		if !reflect.DeepEqual(first, again) {
			t.Fatalf("result changed with input order")
		}
	}
}

func TestNothingMeasurable(t *testing.T) {
	sw := swapAt(t0)
	sw.TokenAmt = 0
	if r := Price(sw, nil, nil, DefaultParams); r.Grade != GradeNone || r.LeftOut != LeftNoBenchmark {
		t.Fatalf("%+v", r)
	}
}

// N1: no trade Tare is sure about lands in "can't tell which", and no part
// is a size moving the price your way.
func TestSplitByCause(t *testing.T) {
	sw := swapAt(t0)
	arr := tr("a", t0.Add(-4*time.Second), Sell, 0.001, 100)
	at := func(px float64) []Trade {
		return []Trade{arr, tr("1", t0.Add(-60*time.Second), Buy, px, 150), tr("2", t0.Add(-90*time.Second), Buy, px*1.001, 150),
			tr("3", t0.Add(30*time.Second), Buy, px, 150), tr("4", t0.Add(2*time.Minute), Buy, px*1.001, 150)}
	}
	// same size did better than fair: the cost is the wait
	r := Price(sw, at(0.00099), nil, DefaultParams)
	if r.Joined || r.ImpactBps != 0 || !near(r.TimingBps, r.ShortfallBps) {
		t.Fatalf("better than fair: joined %v, size %v, wait %v of %v", r.Joined, r.ImpactBps, r.TimingBps, r.ShortfallBps)
	}
	// same size lost far more: size explains it all, nothing is waiting
	r = Price(sw, at(0.0013), nil, DefaultParams)
	if r.Joined || !near(r.ImpactBps, r.ShortfallBps) || r.TimingBps != 0 {
		t.Fatalf("lost more: joined %v, size %v, wait %v of %v", r.Joined, r.ImpactBps, r.TimingBps, r.ShortfallBps)
	}
	// same size lost a little less: split
	r = Price(sw, at(0.001005), nil, DefaultParams)
	if r.Joined || r.ImpactBps <= 0 || r.TimingBps <= 0 {
		t.Fatalf("split: joined %v, size %v, wait %v", r.Joined, r.ImpactBps, r.TimingBps)
	}
}
