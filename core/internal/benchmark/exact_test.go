package benchmark

import (
	"testing"
	"time"
)

// How exact a market price is in time follows what it was compared with:
// another trade is exact to the second, a minute candle to the minute, and
// an hourly or daily candle to the hour or day. Against an hourly or daily
// candle the trade is compared with the range of prices paid: inside the
// range there is no slippage to show, outside it the slippage is the
// distance to the nearest end.
func TestExactnessFollowsThePriceUsed(t *testing.T) {
	sw := swapAt(t0) // a buy at 0.00101
	if r := Price(sw, []Trade{tr("a", t0.Add(-4*time.Second), Sell, 0.001, 100)}, nil, DefaultParams); r.Exact != "second" {
		t.Fatalf("against a trade: %q", r.Exact)
	}
	min := &Candle{At: t0.Truncate(time.Minute), Open: 0.001, High: 0.0011, Low: 0.00099, Close: 0.00105}
	if r := Price(sw, nil, min, DefaultParams); r.Exact != "minute" || !near(r.ShortfallBps, 100) {
		t.Fatalf("against a minute candle: %q, %v bps", r.Exact, r.ShortfallBps)
	}
	for _, frame := range []string{"hour", "day"} {
		in := &Candle{At: t0.Truncate(time.Hour), Frame: frame, Open: 0.00095, High: 0.0011, Low: 0.0009, Close: 0.001}
		r := Price(sw, nil, in, DefaultParams)
		if r.Exact != frame || r.Grade != GradeC || !r.Joined {
			t.Fatalf("%s candle: exact %q, grade %v, joined %v", frame, r.Exact, r.Grade, r.Joined)
		}
		if !near(r.ShortfallBps, 0) {
			t.Fatalf("%s candle, price inside the range: %v bps, want 0", frame, r.ShortfallBps)
		}
		if r.GradeReason == "" {
			t.Fatal("no reason given")
		}
		// the buy paid above everything paid in that hour or day: the cost is the distance to the top of the range
		out := &Candle{At: t0.Truncate(time.Hour), Frame: frame, Open: 0.00095, High: 0.001, Low: 0.0009, Close: 0.00098}
		if r := Price(sw, nil, out, DefaultParams); !near(r.ShortfallBps, 100) {
			t.Fatalf("%s candle, price above the range: %v bps, want 100", frame, r.ShortfallBps)
		}
	}
}
