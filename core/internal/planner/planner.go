// Package planner is the size planner: from a pool's recent trades it fits
// how the cost of a trade grew with its size, and estimates the cost of a
// size before it is sent. Nothing here sends anything.
//
// Each recent trade gets a cost: how far its price was from the median
// price of the few trades just before it, within Neighbour (buying above it
// or selling below it is a cost), the same fair price the wallet's own
// trades are measured against. Trades are put into size bands with about
// the same number in each; a band's middle cost and its quartiles are made
// never to fall as size grows (pool-adjacent violators), and a size is read
// off between bands on a log scale.
package planner

import (
	"errors"
	"math"
	"sort"
	"time"

	"github.com/mide-clp/tare/internal/benchmark"
)

// MinTrades is the fewest priced trades the planner estimates from.
const MinTrades = 10

// Neighbour is how close in time another trade must be to give a price.
const Neighbour = 60 * time.Second

// ErrTooFew is returned when there are fewer than MinTrades usable trades.
var ErrTooFew = errors.New("Too few trades to estimate")

// Trade is one recent trade of the pool, seen from the token, sized in SOL.
type Trade struct {
	At      time.Time
	Side    benchmark.Side
	SizeSOL float64 // the SOL side of the trade
	Price   float64 // SOL per token
}

// Point is one trade's size and cost.
type Point struct {
	SizeSOL float64
	CostBps float64
}

// Before is how many of the trades just before one give its fair price.
const Before = 5

// Costs gives each trade of side (all when side is "") its cost in bps
// against the fair price: the median price of the (up to Before) trades of
// either side just before it, within Neighbour. A trade needs at least two.
// Only earlier trades count: the trades after one already carry the price it
// moved, so measuring against them hides the cost of size (a flat line).
// ts may come in block order; trades at the same time keep that order.
func Costs(ts []Trade, side benchmark.Side) []Point {
	sorted := append([]Trade(nil), ts...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].At.Before(sorted[j].At) })
	var out []Point
	for i, t := range sorted {
		if t.SizeSOL <= 0 || t.Price <= 0 || (side != "" && t.Side != side) {
			continue
		}
		var px []float64
		for j := i - 1; j >= 0 && len(px) < Before; j-- {
			if t.At.Sub(sorted[j].At) > Neighbour {
				break
			}
			if sorted[j].Price > 0 {
				px = append(px, sorted[j].Price)
			}
		}
		if len(px) < 2 {
			continue
		}
		ref := benchmark.Median(px)
		c := benchmark.CostBps(t.Side, ref, t.Price)
		if math.IsNaN(c) || math.IsInf(c, 0) {
			continue
		}
		out = append(out, Point{SizeSOL: t.SizeSOL, CostBps: c})
	}
	return out
}

// Band is one size band of the fit.
type Band struct {
	SizeSOL float64 `json:"size_sol"` // the band's median size
	CostBps float64 `json:"cost_bps"`
	LowBps  float64 `json:"low_bps"`
	HighBps float64 `json:"high_bps"`
	N       int     `json:"trades"`
}

// Model is the fit of one pool.
type Model struct {
	Bands  []Band
	Trades int
	// MaxSOL is the largest trade the fit used: a size above it is bigger
	// than any recent trade. Past the last band's median the figure is held
	// at that band's, but only past MaxSOL is it beyond the data.
	MaxSOL float64
	// PoolFrom is the size from which the line comes from the pool's size
	// (WithPool), 0 when it all comes from recent trades.
	PoolFrom float64
}

// Fit bands the points and makes each band's figures never fall with size.
func Fit(ps []Point) (Model, error) {
	if len(ps) < MinTrades {
		return Model{Trades: len(ps)}, ErrTooFew
	}
	ps = append([]Point(nil), ps...)
	sort.Slice(ps, func(i, j int) bool { return ps[i].SizeSOL < ps[j].SizeSOL })
	var bands []Band
	for _, cut := range bandCuts(len(ps)) {
		part := ps[cut[0]:cut[1]]
		sizes := make([]float64, len(part))
		costs := make([]float64, len(part))
		for i, p := range part {
			sizes[i], costs[i] = p.SizeSOL, p.CostBps
		}
		sort.Float64s(costs)
		bands = append(bands, Band{SizeSOL: benchmark.Median(sizes), CostBps: benchmark.Median(costs),
			LowBps: quantile(costs, 0.25), HighBps: quantile(costs, 0.75), N: len(part)})
	}
	w := make([]float64, len(bands))
	mid, low, high := make([]float64, len(bands)), make([]float64, len(bands)), make([]float64, len(bands))
	for i, b := range bands {
		w[i], mid[i], low[i], high[i] = float64(b.N), b.CostBps, b.LowBps, b.HighBps
	}
	mid, low, high = isotonic(mid, w), isotonic(low, w), isotonic(high, w)
	for i := range bands {
		bands[i].CostBps = mid[i]
		bands[i].LowBps = math.Min(low[i], mid[i])
		bands[i].HighBps = math.Max(high[i], mid[i])
	}
	return Model{Bands: bands, Trades: len(ps), MaxSOL: ps[len(ps)-1].SizeSOL}, nil
}

// MinBand is the fewest trades in one band.
const MinBand = 5

// bandCuts splits n trades sorted by size into bands that halve towards the
// large end (the smaller half, then the next quarter, and so on), since
// trade sizes are heavy-tailed and the large trades are the ones a plan is
// about. The last band takes what is left once a half would be too small.
func bandCuts(n int) [][2]int {
	var cuts [][2]int
	lo := 0
	for {
		rest := n - lo
		half := rest / 2
		if half < MinBand || rest-half < MinBand || len(cuts) == 9 {
			cuts = append(cuts, [2]int{lo, n})
			return cuts
		}
		cuts = append(cuts, [2]int{lo, lo + half})
		lo += half
	}
}

// Estimate is the cost of a size, read off the fit.
type Estimate struct {
	SizeSOL float64 `json:"size_sol"`
	CostBps float64 `json:"cost_bps"`
	LowBps  float64 `json:"low_bps"`
	HighBps float64 `json:"high_bps"`
	// Beyond is true past the largest trade the fit used: the figure is held
	// at the last band's, so it is a floor, not a forecast.
	Beyond bool `json:"beyond_data"`
}

// At reads the model at size (SOL).
func (m Model) At(size float64) Estimate {
	e := Estimate{SizeSOL: size}
	bs := m.Bands
	if len(bs) == 0 || size <= 0 {
		return e
	}
	set := func(b Band) { e.CostBps, e.LowBps, e.HighBps = b.CostBps, b.LowBps, b.HighBps }
	switch {
	case size <= bs[0].SizeSOL:
		set(bs[0])
	case size >= bs[len(bs)-1].SizeSOL:
		set(bs[len(bs)-1])
	default:
		for i := 1; i < len(bs); i++ {
			if size <= bs[i].SizeSOL {
				a, b := bs[i-1], bs[i]
				f := 0.0
				if b.SizeSOL > a.SizeSOL {
					f = (math.Log(size) - math.Log(a.SizeSOL)) / (math.Log(b.SizeSOL) - math.Log(a.SizeSOL))
				}
				e.CostBps = a.CostBps + f*(b.CostBps-a.CostBps)
				e.LowBps = a.LowBps + f*(b.LowBps-a.LowBps)
				e.HighBps = a.HighBps + f*(b.HighBps-a.HighBps)
				break
			}
		}
	}
	e.Beyond = size > m.beyondAt()
	return e
}

// beyondAt is the size past which an estimate is beyond the data: the
// largest trade used, or the last band's median for a model built by hand.
func (m Model) beyondAt() float64 {
	last := m.Bands[len(m.Bands)-1].SizeSOL
	return math.Max(m.MaxSOL, last) * 1.0001
}

// AllBeyond is true when every one of sizes is bigger than any recent trade:
// there is then no estimate to show, only that the pool is too thin.
func (m Model) AllBeyond(sizes ...float64) bool {
	if len(m.Bands) == 0 {
		return true
	}
	for _, s := range sizes {
		if s <= m.beyondAt() {
			return false
		}
	}
	return true
}

// Curve is n points of the fit from the smallest band to max(size, largest band).
func (m Model) Curve(upTo float64, n int) []Estimate {
	if len(m.Bands) == 0 || n < 2 {
		return nil
	}
	lo := m.Bands[0].SizeSOL
	hi := math.Max(upTo, m.Bands[len(m.Bands)-1].SizeSOL)
	if lo <= 0 || hi <= lo {
		return []Estimate{m.At(lo)}
	}
	out := make([]Estimate, n)
	for i := range out {
		s := math.Exp(math.Log(lo) + float64(i)/float64(n-1)*(math.Log(hi)-math.Log(lo)))
		out[i] = m.At(s)
	}
	return out
}

func quantile(sorted []float64, q float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	pos := q * float64(len(sorted)-1)
	i := int(pos)
	if i+1 >= len(sorted) {
		return sorted[len(sorted)-1]
	}
	f := pos - float64(i)
	return sorted[i] + f*(sorted[i+1]-sorted[i])
}

// isotonic is the weighted least-squares fit that never falls (PAV).
func isotonic(y, w []float64) []float64 {
	type block struct {
		v, w float64
		n    int
	}
	var st []block
	for i := range y {
		st = append(st, block{y[i], w[i], 1})
		for len(st) > 1 && st[len(st)-2].v > st[len(st)-1].v {
			a, b := st[len(st)-2], st[len(st)-1]
			tw := a.w + b.w
			st = st[:len(st)-2]
			st = append(st, block{(a.v*a.w + b.v*b.w) / tw, tw, a.n + b.n})
		}
	}
	out := make([]float64, 0, len(y))
	for _, b := range st {
		for k := 0; k < b.n; k++ {
			out = append(out, b.v)
		}
	}
	return out
}

// PoolImpact is the price impact, in percent, of a trade of sizeSOL in a
// pool holding reserveSOL in all, as if its money were spread evenly (half
// on the SOL side, x times y constant): the trade's average price is
// size / (SOL side + size) away from the price before it. It needs no recent
// trade, so it answers for any size; a concentrated pool (CLMM, DLMM) is
// usually cheaper near the price and dearer far from it.
func PoolImpact(reserveSOL, sizeSOL float64) float64 {
	side := reserveSOL / 2
	if side <= 0 || sizeSOL <= 0 {
		return 0
	}
	return 100 * sizeSOL / (side + sizeSOL)
}

// LargestUnder is the largest size, in SOL, whose PoolImpact stays under pct.
func LargestUnder(reserveSOL, pct float64) float64 {
	p := pct / 100
	if reserveSOL <= 0 || p <= 0 || p >= 1 {
		return 0
	}
	return reserveSOL / 2 * p / (1 - p)
}

// WithPool carries a model past its pool's recent trades with the estimate
// from the pool's size (PoolImpact), never below the last band's cost, so
// every size up to upTo has a figure. With no bands at all (too few recent
// trades) the whole line comes from the pool's size. The range around a
// figure from the pool's size is wide: half to twice it. PoolFrom says where
// that part starts; 0 when the pool's money is not known.
func WithPool(m Model, reserveSOL, upTo float64) Model {
	if reserveSOL <= 0 || upTo <= 0 {
		return m
	}
	start, floor := MinPoolSize, 0.0
	if n := len(m.Bands); n > 0 {
		start = math.Max(m.MaxSOL, m.Bands[n-1].SizeSOL) * 1.5
		floor = m.Bands[n-1].CostBps
	}
	if start >= upTo {
		return m
	}
	m.PoolFrom = start
	for x := start; ; x *= 2 {
		if x > upTo {
			x = upTo
		}
		c := math.Max(100*PoolImpact(reserveSOL, x), floor)
		floor = c
		m.Bands = append(m.Bands, Band{SizeSOL: x, CostBps: c, LowBps: c / 2, HighBps: math.Min(c*2, 1e4)})
		if x >= upTo {
			break
		}
	}
	m.MaxSOL = upTo
	return m
}

// MinPoolSize is the smallest size the line from the pool's size starts at.
const MinPoolSize = 0.01

// MinReserveSOL is the least money a pool must hold to be weighed at all. A
// pool that was drained still has an entry with its size near 0 (MARIE's
// only SOL pool held $0.0000014 on 7 Dec), and x times y constant on that
// reads 100% price impact for any trade: an empty pool, not a price.
const MinReserveSOL = 1

// Usable is true when a pool holds enough money to weigh a trade against.
func Usable(reserveSOL float64) bool { return reserveSOL >= MinReserveSOL }

// GapWords is why Jupiter's price impact (jupPct) and the largest single
// pool's (poolPct) differ, "" when they are close enough: within 1 point, or
// one under twice the other. multi is true when Jupiter uses more than one
// pool, or a pool other than this one.
func GapWords(jupPct, poolPct float64, multi bool) string {
	lo, hi := math.Min(jupPct, poolPct), math.Max(jupPct, poolPct)
	if hi-lo <= 1 || hi <= 2*lo {
		return ""
	}
	switch {
	case jupPct < poolPct && multi:
		return "Jupiter splits the trade across several pools, so it moves the price less than the largest pool would alone."
	case jupPct < poolPct:
		return "Most of this pool's money sits near today's price, so it moves less than its size suggests."
	default:
		return "Much of this pool's money sits away from today's price, so the trade moves it more than its size suggests."
	}
}
