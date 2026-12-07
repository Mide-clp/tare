// Package benchmark is the market price engine (fair price) and the cost
// split: one swap against its pool's CoinGecko trades.
//
// The method: trades of the same token, on the same side, in a window around
// the trade and in a size band of 0.25x to 4x, give a median and its spread.
// It needs no pool reserves and works for any pool.
//
// Everything here is pure: the same inputs give the same output, to the bit.
package benchmark

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// EngineVersion is stored with every benchmark row.
const EngineVersion = "fp-bench-6"

// MultiPoolWords ends the reason of a trade routed through more than one pool.
const MultiPoolWords = "The trade went through more than one pool, so price impact and delay can't be split."

// Swap is one priced leg of a wallet's transaction.
type Swap struct {
	Signature string
	Slot      int64
	At        time.Time
	Side      Side
	TokenAmt  float64 // whole token units
	QuoteAmt  float64 // whole quote units, before fees
	// QuoteIsSOL is true when the quote leg was SOL or wrapped SOL.
	QuoteIsSOL bool
	SizeUSD    float64 // 0 when unknown
	// FeesLamports are the explicit fees of the transaction carried by this
	// leg: base, priority, tip and front-end fee.
	FeesLamports int64
	SolUSD       float64 // SOL's price at the swap's minute; 0 when unknown
	QuoteUSD     float64 // the quote token's USD price; 1 for USDC/USDT, SolUSD for SOL
	MultiPool    bool    // the route crossed more than one pool
}

// Price is the swap's own price in quote per token.
func (s Swap) Price() float64 {
	if s.TokenAmt <= 0 {
		return 0
	}
	return s.QuoteAmt / s.TokenAmt
}

// Trade is one CoinGecko trade in the swap's pool, seen from the token.
type Trade struct {
	ID        string
	TxHash    string
	Block     int64 // the slot
	At        time.Time
	Side      Side    // buy or sell of the token
	TokenAmt  float64 // whole units of the token
	PriceQ    float64 // price in the swap's quote token; 0 when the pool's other side is not that quote
	PriceUSD  float64 // the token's USD price in this trade
	VolumeUSD float64
	Anomalous bool
}

// Candle is one 1-minute candle of the pool, in the swap's quote token (or
// USD when the pool's other side is not that quote).
type Candle struct {
	At              time.Time
	Open, High, Low float64
	Close           float64
	InUSD           bool
	// Frame is the candle's length: "" or "minute", "hour" or "day". An older
	// trade has no minute candle left, so its hour or day stands in.
	Frame string
}

// Grade is how sure the market price is.
type Grade string

const (
	GradeA    Grade = "A"
	GradeB    Grade = "B"
	GradeC    Grade = "C"
	GradeNone Grade = "none"
)

// Rank orders grades, best first.
func (g Grade) Rank() int {
	switch g {
	case GradeA:
		return 0
	case GradeB:
		return 1
	case GradeC:
		return 2
	}
	return 3
}

// Params are the method's thresholds (fair price).
type Params struct {
	AGapS, BGapS     float64       // arrival trade at most this many seconds before
	AWindow, BWindow time.Duration // comparables within this of the swap
	AMinComp         int
	BMinComp         int
	SizeLo, SizeHi   float64 // comparable size band, as a multiple of the swap's
}

// DefaultParams are the thresholds the app uses.
var DefaultParams = Params{AGapS: 10, BGapS: 60, AWindow: 5 * time.Minute, BWindow: 30 * time.Minute,
	AMinComp: 5, BMinComp: 2, SizeLo: 0.25, SizeHi: 4}

// Comparable is one trade the swap was compared with.
type Comparable struct {
	Trade   Trade
	CostBps float64 // its price against the swap's market price, signed like a cost
}

// Result is a priced swap.
type Result struct {
	Method string // "trades", "candles" or ""
	// Exact is how exact the market price is in time: "second" (another trade
	// in the pool just before), "minute" (the minute's candle), "hour" or
	// "day" (that candle's price range).
	Exact       string
	Grade       Grade
	GradeReason string
	InUSD       bool // compared in USD because the pool's other side is not the swap's quote

	Arrival   *Trade
	ArrivalPx float64
	GapS      float64
	Ties      []Trade // other trades in the swap's own slot: the order is not known

	ShortfallBps, ShortfallLo, ShortfallHi float64 // the swap's price against the market price, fees not included

	Comparables []Comparable
	MedianBps   float64
	MADBps      float64

	// The split. Impact + Timing + Fees = Total, to the float.
	ImpactBps, TimingBps, FeesBps, TotalBps float64
	TotalLo, TotalHi                        float64
	Joined                                  bool // under 2 comparables: impact and timing as one figure (in ImpactBps, Timing 0)

	// The same in USD, at the swap's size.
	ImpactUSD, TimingUSD, FeesUSD, TotalUSD float64
	NotionalUSD                             float64

	LeftOut string // reason code when Grade is none
}

// Left-out reasons.
const (
	LeftNoBenchmark = "no_benchmark"
)

// Price prices one swap. trades are the pool's trades around the swap (any
// order, may include the swap's own); candle is the 1-minute candle the swap
// fell in, or nil.
func Price(sw Swap, trades []Trade, candle *Candle, p Params) Result {
	var r Result
	if sw.TokenAmt <= 0 || sw.QuoteAmt <= 0 {
		r.Grade, r.LeftOut, r.GradeReason = GradeNone, LeftNoBenchmark, "The swap moved no measurable amount."
		return r
	}
	// Compare in the swap's own quote when every trade has that price; else
	// in USD.
	native := len(trades) > 0
	for _, t := range trades {
		if t.PriceQ <= 0 {
			native = false
			break
		}
	}
	px := func(t Trade) float64 {
		if native {
			return t.PriceQ
		}
		return t.PriceUSD
	}
	swapPx := sw.Price()
	if !native && len(trades) > 0 {
		if sw.QuoteUSD <= 0 {
			trades = nil // no way to put the swap in USD
		} else {
			swapPx = swapPx * sw.QuoteUSD
			r.InUSD = true
		}
	}

	// Usable trades: not the swap's own, not anomalous, with a price, sorted
	// by slot then time then id so the order never depends on input order.
	var ts []Trade
	for _, t := range trades {
		if t.TxHash == sw.Signature || t.Anomalous || px(t) <= 0 {
			continue
		}
		ts = append(ts, t)
	}
	sort.Slice(ts, func(i, j int) bool {
		if ts[i].Block != ts[j].Block {
			return ts[i].Block < ts[j].Block
		}
		if !ts[i].At.Equal(ts[j].At) {
			return ts[i].At.Before(ts[j].At)
		}
		return ts[i].ID < ts[j].ID
	})

	// Arrival: the last trade strictly before the swap's slot. Trades in the
	// same slot cannot be ordered against the swap: they make the range.
	var arrival *Trade
	for i := range ts {
		t := ts[i]
		switch {
		case t.Block < sw.Slot:
			arrival = &ts[i]
		case t.Block == sw.Slot:
			r.Ties = append(r.Ties, t)
		}
	}
	gap := math.Inf(1)
	if arrival != nil {
		gap = sw.At.Sub(arrival.At).Seconds()
		if gap < 0 {
			gap = 0
		}
	}

	// Comparables: same side, size in the band, within the B window.
	size := sw.SizeUSD
	var compA, compB []Comparable
	if arrival != nil && gap <= p.BGapS {
		fair := px(*arrival)
		for _, t := range ts {
			if t.Side != sw.Side {
				continue
			}
			if size > 0 {
				if t.VolumeUSD < size*p.SizeLo || t.VolumeUSD > size*p.SizeHi {
					continue
				}
			}
			d := t.At.Sub(sw.At)
			if d < 0 {
				d = -d
			}
			if d > p.BWindow {
				continue
			}
			c := Comparable{Trade: t, CostBps: CostBps(sw.Side, fair, px(t))}
			compB = append(compB, c)
			if d <= p.AWindow {
				compA = append(compA, c)
			}
		}
	}

	switch {
	case arrival != nil && gap <= p.AGapS && len(compA) >= p.AMinComp:
		r.Grade = GradeA
		r.Comparables = compA
		r.GradeReason = fmt.Sprintf("Exact to the second: a trade in the same pool seconds before yours, and %d others within 5 minutes.", len(compA))
	case arrival != nil && gap <= p.BGapS && len(compB) >= p.BMinComp:
		r.Grade = GradeB
		r.Comparables = compB
		r.GradeReason = fmt.Sprintf("Exact to the second: another trade %s before yours, and %d of about your size within 30 minutes.", secs(gap), len(compB))
	case arrival != nil && gap <= p.BGapS:
		// A close trade but too few of your size: the price stands, the split joins.
		r.Grade = GradeB
		r.Comparables = compB
		r.GradeReason = fmt.Sprintf("Exact to the second: another trade %s before yours, but only %d of about your size, so price impact and delay can't be split.", secs(gap), len(compB))
	case candle != nil && candle.Open > 0:
		r.Grade = GradeC
		r.Method = "candles"
		switch candle.Frame {
		case "hour":
			r.Exact = "hour"
			r.GradeReason = "Exact to the hour: this trade is older than minute prices go, so it is compared with the prices paid in that hour. The slippage is a guide."
		case "day":
			r.Exact = "day"
			r.GradeReason = "Exact to the day: this trade is older than hourly prices go, so it is compared with the prices paid on that day. The slippage is a guide."
		default:
			r.Exact = "minute"
			r.GradeReason = "Exact to the minute: no other trade close enough, so the market price is the price at the start of that minute."
		}
	default:
		r.Grade, r.LeftOut = GradeNone, LeftNoBenchmark
		r.GradeReason = "Could not be checked: no other trade in this pool within 30 minutes of yours."
		return r
	}

	var fair float64
	if r.Grade == GradeC {
		fair = candle.Open
		cs := swapPx
		if candle.InUSD && !r.InUSD {
			if sw.QuoteUSD <= 0 {
				r.Grade, r.LeftOut = GradeNone, LeftNoBenchmark
				r.GradeReason = "Could not be checked: the price that minute is in dollars, and this trade has no dollar price."
				return r
			}
			cs = swapPx * sw.QuoteUSD
			r.InUSD = true
		}
		swapPx = cs
		r.ShortfallBps = CostBps(sw.Side, fair, swapPx)
		r.ShortfallLo, r.ShortfallHi = r.ShortfallBps, r.ShortfallBps
		// An hour or a day holds many prices: a trade inside that range
		// cannot be said to have paid more or less than the market, so its
		// price cost is 0 and the range says how far off that may be. Only
		// what lies outside the range is counted.
		if (r.Exact == "hour" || r.Exact == "day") && candle.Low > 0 && candle.High >= candle.Low {
			fair = math.Min(math.Max(swapPx, candle.Low), candle.High)
			r.ShortfallBps = CostBps(sw.Side, fair, swapPx)
			a, b := CostBps(sw.Side, candle.Low, swapPx), CostBps(sw.Side, candle.High, swapPx)
			r.ShortfallLo, r.ShortfallHi = math.Min(a, b), math.Max(a, b)
		}
		r.Comparables = nil
	} else {
		r.Method = "trades"
		r.Exact = "second"
		r.Arrival = arrival
		r.GapS = gap
		fair = px(*arrival)
		r.ShortfallBps = CostBps(sw.Side, fair, swapPx)
		lo, hi := r.ShortfallBps, r.ShortfallBps
		for _, t := range r.Ties {
			v := CostBps(sw.Side, px(t), swapPx)
			lo, hi = math.Min(lo, v), math.Max(hi, v)
		}
		r.ShortfallLo, r.ShortfallHi = lo, hi
	}
	r.ArrivalPx = fair

	// Caps: a route through several pools, or a comparison in USD, is at
	// best grade B; same-slot ties keep their range but do not change the grade.
	if r.Grade == GradeA && (sw.MultiPool || r.InUSD) {
		r.Grade = GradeB
		if !sw.MultiPool {
			r.GradeReason += " Capped at B: compared in dollars, the pool's other side is not your quote."
		}
	}
	if sw.MultiPool && !strings.Contains(r.GradeReason, MultiPoolWords) {
		r.GradeReason += " " + MultiPoolWords
	}

	// Comparable statistics.
	var cb []float64
	for _, c := range r.Comparables {
		cb = append(cb, c.CostBps)
	}
	if len(cb) > 0 {
		r.MedianBps = Median(cb)
		r.MADBps = MADOf(cb)
	}

	// Fees in bps of the swap's notional.
	r.FeesBps = feesBps(sw)
	r.TotalBps = r.ShortfallBps + r.FeesBps
	r.TotalLo = r.ShortfallLo + r.FeesBps
	r.TotalHi = r.ShortfallHi + r.FeesBps
	// The split by cause. Only a trade with fewer
	// than 2 trades of about its size nearby keeps its cost as one figure,
	// not sure which. Otherwise the trades of its size say what price
	// impact alone costs here:
	//   - they did not lose to the market price: size is not the cause, and
	//     the whole slippage is delay;
	//   - they lost more than this trade's whole cost (beyond their spread,
	//     2 MADs or half the size part, 1% always allowed): size explains
	//     all of it, and the rest is delay in this trade's favour;
	//   - else size is their median and waiting the rest.
	//   - a route through more than one pool joins too: the trade moved the
	//     price in each pool it crossed, and the trades in this one pool,
	//     priced against this trade's arrival, cannot say how much of the
	//     slippage that was (13 Nov, RWA: a sell 0 s after its arrival price
	//     read as all delay because the pool's price rose in the minutes around it).
	switch {
	case len(cb) < 2 || sw.MultiPool:
		r.Joined = true
		r.ImpactBps = r.ShortfallBps
		r.TimingBps = 0
	case r.MedianBps <= 0:
		r.ImpactBps = 0
		r.TimingBps = r.ShortfallBps
	case r.ShortfallBps-r.MedianBps < -math.Max(100, math.Min(2*r.MADBps, r.MedianBps/2)):
		r.ImpactBps = math.Max(0, r.ShortfallBps)
		r.TimingBps = r.ShortfallBps - r.ImpactBps
	default:
		r.ImpactBps = r.MedianBps
		r.TimingBps = r.ShortfallBps - r.ImpactBps
	}

	// Dollars at the swap's size.
	r.NotionalUSD = notionalUSD(sw)
	if r.NotionalUSD > 0 {
		k := r.NotionalUSD / 1e4
		r.ImpactUSD, r.TimingUSD, r.FeesUSD = r.ImpactBps*k, r.TimingBps*k, r.FeesBps*k
		r.TotalUSD = r.ImpactUSD + r.TimingUSD + r.FeesUSD
	}
	return r
}

func notionalUSD(sw Swap) float64 {
	if sw.SizeUSD > 0 {
		return sw.SizeUSD
	}
	if sw.QuoteUSD > 0 {
		return sw.QuoteAmt * sw.QuoteUSD
	}
	return 0
}

func feesBps(sw Swap) float64 {
	if sw.FeesLamports == 0 {
		return 0
	}
	feeSOL := float64(sw.FeesLamports) / 1e9
	if sw.QuoteIsSOL {
		return feeSOL / sw.QuoteAmt * 1e4
	}
	n := notionalUSD(sw)
	if n > 0 && sw.SolUSD > 0 {
		return feeSOL * sw.SolUSD / n * 1e4
	}
	return 0
}

func secs(s float64) string {
	if s < 1 {
		return "under a second"
	}
	if s < 1.5 {
		return "1 second"
	}
	return fmt.Sprintf("%.0f seconds", s)
}
