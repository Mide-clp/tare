// Package limits is H6 Your limits: four numbers a person sets for a wallet
// (the largest trade, the largest share of a pool, the most lost in a day
// and the most price impact), the wallet's own trades weighed against them,
// and the trades that went over. Carried from the harness's rails, cut from
// its 21 limits to these 4. Nothing here blocks a trade or an estimate: a
// limit only warns.
package limits

import (
	"fmt"
	"math"
	"sort"
	"time"
)

// Set is one set of the four limits.
type Set struct {
	MaxTradeSOL  float64 `json:"max_trade_sol"`  // the largest single trade, SOL
	MaxPoolPct   float64 `json:"max_pool_pct"`   // the largest share of a pool one trade may be, percent
	DailyLossSOL float64 `json:"daily_loss_sol"` // the most lost in one day (the reader's) on tokens sold in full, SOL
	MaxImpactPct float64 `json:"max_impact_pct"` // the most price impact one trade may have, percent
}

// The four limits, in the order the page lists them.
const (
	LargestTrade = "largest_trade"
	PoolShare    = "pool_share"
	DailyLoss    = "daily_loss"
	PriceImpact  = "price_impact"
)

// Keys is the four limits in order.
var Keys = []string{LargestTrade, PoolShare, DailyLoss, PriceImpact}

// Names are the limits as the screens name them (cost terms deck, 5 Dec).
var Names = map[string]string{
	LargestTrade: "Largest trade",
	PoolShare:    "Share of a pool",
	DailyLoss:    "Daily loss",
	PriceImpact:  "Price impact limit",
}

// Units of each limit.
var Units = map[string]string{LargestTrade: "SOL", PoolShare: "%", DailyLoss: "SOL", PriceImpact: "%"}

// Cap is the limit's value in the set.
func (s Set) Cap(key string) float64 {
	switch key {
	case LargestTrade:
		return s.MaxTradeSOL
	case PoolShare:
		return s.MaxPoolPct
	case DailyLoss:
		return s.DailyLossSOL
	case PriceImpact:
		return s.MaxImpactPct
	}
	return 0
}

// Example is the set the sample wallet shows, and the one a wallet starts
// from before its reader saves any.
func Example() Set {
	return Set{MaxTradeSOL: 10, MaxPoolPct: 2, DailyLossSOL: 5, MaxImpactPct: 3}
}

// Bounds of each limit: above zero, and no more than these.
const (
	MaxSOL = 100000
	MaxPct = 100
)

// Problems says, in plain words, what is wrong with a set (nil: nothing).
func Problems(s Set) []string {
	var out []string
	check := func(key string, v, hi float64) {
		unit := " SOL"
		if Units[key] == "%" {
			unit = "%"
		}
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			out = append(out, Names[key]+" must be above 0"+unit+".")
		} else if v > hi {
			out = append(out, fmt.Sprintf("%s can be at most %s%s.", Names[key], groupInt(hi), unit))
		}
	}
	check(LargestTrade, s.MaxTradeSOL, MaxSOL)
	check(PoolShare, s.MaxPoolPct, MaxPct)
	check(DailyLoss, s.DailyLossSOL, MaxSOL)
	check(PriceImpact, s.MaxImpactPct, MaxPct)
	return out
}

func groupInt(v float64) string {
	n := int64(v)
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// over is true when v goes past the cap (a value at the cap is inside it).
func over(v, cap float64) bool { return v > cap*(1+1e-9) }

// Over says whether a value goes over the set's limit of that key.
func (s Set) Over(key string, v float64) bool { return over(v, s.Cap(key)) }

// Trade is one of the wallet's trades, with what the limits weigh.
type Trade struct {
	Signature string
	At        time.Time
	Mint      string
	Symbol    string
	// SizeSOL is the trade's size in SOL, nil when not known.
	SizeSOL *float64
	// PoolPct is the trade's size as a percent of its pool's money, nil when
	// the pool's size is not known.
	PoolPct *float64
	// ImpactPct is the trade's price impact in percent, nil when it was not
	// checked or could not be told from delay.
	ImpactPct *float64
	// CostSOL is the trade's trading cost (slippage, fees and tips), nil when
	// its price was not checked.
	CostSOL *float64
}

// Close is a token sold in full: the result of its buys and sells, at the
// sell that sold the last of it.
type Close struct {
	Signature string
	At        time.Time
	Mint      string
	Symbol    string
	ResultSOL float64 // made (above zero) or lost, after slippage, fees and tips
}

// Reading is one limit against the wallet's trades over the dates read.
type Reading struct {
	Key  string  `json:"key"`
	Name string  `json:"name"`
	Unit string  `json:"unit"`
	Cap  float64 `json:"cap"`
	// Value is the most the trades reached: the largest trade, the largest
	// share of a pool, the worst day's loss, the largest price impact. Nil
	// when no trade had the figure; 0 for daily loss when no day lost.
	Value *float64 `json:"value"`
	Over  bool     `json:"over"`
	// The trade that reached Value (the sell that took the worst day to its
	// loss for daily loss), when there is one.
	Signature *string    `json:"signature"`
	At        *time.Time `json:"at"`
	Mint      *string    `json:"mint"`
	Symbol    *string    `json:"symbol"`
	// Day is the worst day (daily loss only), YYYY-MM-DD in the sales' zone.
	Day string `json:"day,omitempty"`
	// Counted is how many trades (days, for daily loss) Value is worked from.
	Counted int `json:"counted"`
	// Breaks is how many trades went over this limit.
	Breaks int `json:"breaks"`
}

// Break is one trade that went over one limit. A trade over two limits is
// two breaks.
type Break struct {
	Key       string    `json:"key"`
	Name      string    `json:"name"`
	Unit      string    `json:"unit"`
	Value     float64   `json:"value"`
	Cap       float64   `json:"cap"`
	Signature string    `json:"signature"`
	At        time.Time `json:"at"`
	Mint      string    `json:"mint"`
	Symbol    string    `json:"symbol"`
	CostSOL   *float64  `json:"cost_sol"`
	// Day is the day lost past the limit (daily loss only), YYYY-MM-DD in
	// UTC; Value is that whole day's loss and the trade is the sell that
	// took it past the limit.
	Day string `json:"day,omitempty"`
}

// Read weighs the trades and the tokens sold in full against the set: each
// limit's highest point and every trade that went over. Breaks come newest
// first.
func Read(s Set, trades []Trade, closes []Close) ([]Reading, []Break) {
	rd := map[string]*Reading{}
	for _, k := range Keys {
		rd[k] = &Reading{Key: k, Name: Names[k], Unit: Units[k], Cap: s.Cap(k)}
	}
	var breaks []Break
	top := func(r *Reading, v float64, t Trade) {
		r.Counted++
		if r.Value == nil || v > *r.Value {
			vv, sig, at, m, sym := v, t.Signature, t.At, t.Mint, t.Symbol
			r.Value, r.Signature, r.At, r.Mint, r.Symbol = &vv, &sig, &at, &m, &sym
		}
		if over(v, r.Cap) {
			r.Breaks++
			breaks = append(breaks, Break{Key: r.Key, Name: r.Name, Unit: r.Unit, Value: v, Cap: r.Cap,
				Signature: t.Signature, At: t.At, Mint: t.Mint, Symbol: t.Symbol, CostSOL: t.CostSOL})
		}
	}
	for _, t := range trades {
		if t.SizeSOL != nil {
			top(rd[LargestTrade], *t.SizeSOL, t)
		}
		if t.PoolPct != nil {
			top(rd[PoolShare], *t.PoolPct, t)
		}
		if t.ImpactPct != nil {
			top(rd[PriceImpact], *t.ImpactPct, t)
		}
	}
	readDays(s, rd[DailyLoss], closes, trades, &breaks)
	out := make([]Reading, 0, len(Keys))
	for _, k := range Keys {
		r := rd[k]
		if r.Value != nil {
			r.Over = over(*r.Value, r.Cap)
		}
		out = append(out, *r)
	}
	sort.SliceStable(breaks, func(i, j int) bool {
		if !breaks[i].At.Equal(breaks[j].At) {
			return breaks[i].At.After(breaks[j].At)
		}
		return keyOrder(breaks[i].Key) < keyOrder(breaks[j].Key)
	})
	if breaks == nil {
		breaks = []Break{}
	}
	return out, breaks
}

func keyOrder(k string) int {
	for i, x := range Keys {
		if x == k {
			return i
		}
	}
	return len(Keys)
}

// readDays adds up what the tokens sold in full made or lost by the day
// they were sold, in the zone each sale's time carries (the API puts them in
// the reader's time zone, HANDOFF 5 Dec E5; UTC when it does not), in order: the worst day is the daily loss reading, and a
// day that lost past the limit is a break at the sell that took it past.
func readDays(s Set, r *Reading, closes []Close, trades []Trade, breaks *[]Break) {
	cs := append([]Close{}, closes...)
	sort.SliceStable(cs, func(i, j int) bool { return cs[i].At.Before(cs[j].At) })
	cost := map[string]*float64{}
	for _, t := range trades {
		cost[t.Signature] = t.CostSOL
	}
	type day struct {
		net     float64
		crossed *Close
	}
	days := map[string]*day{}
	var order []string
	for i := range cs {
		c := cs[i]
		k := c.At.Format("2006-01-02")
		d, found := days[k]
		if !found {
			d = &day{}
			days[k] = d
			order = append(order, k)
		}
		was := d.net
		d.net += c.ResultSOL
		if d.crossed == nil && !over(-was, r.Cap) && over(-d.net, r.Cap) {
			d.crossed = &cs[i]
		}
	}
	r.Counted = len(order)
	if len(order) == 0 {
		return
	}
	worst, worstDay := 0.0, ""
	var worstClose *Close
	for _, k := range order {
		d := days[k]
		if loss := -d.net; loss > worst {
			worst, worstDay = loss, k
			worstClose = nil
			// the sell that took the day lowest
			run, low := 0.0, math.Inf(1)
			for i := range cs {
				if cs[i].At.UTC().Format("2006-01-02") != k {
					continue
				}
				run += cs[i].ResultSOL
				if run < low {
					low, worstClose = run, &cs[i]
				}
			}
		}
		if d.crossed != nil && over(-d.net, r.Cap) {
			c := d.crossed
			r.Breaks++
			*breaks = append(*breaks, Break{Key: DailyLoss, Name: Names[DailyLoss], Unit: Units[DailyLoss], Value: -d.net, Cap: r.Cap,
				Signature: c.Signature, At: c.At, Mint: c.Mint, Symbol: c.Symbol, CostSOL: cost[c.Signature], Day: k})
		}
	}
	w := worst
	r.Value = &w
	if worstClose != nil {
		sig, at, m, sym := worstClose.Signature, worstClose.At, worstClose.Mint, worstClose.Symbol
		r.Signature, r.At, r.Mint, r.Symbol, r.Day = &sig, &at, &m, &sym, worstDay
	}
}

// Check is a planned trade weighed against the set: each limit a size can
// be checked against, with the planned trade's figure (nil when it is not
// known). Daily loss is about trades already made, so it is not here.
type Check struct {
	Key   string   `json:"key"`
	Name  string   `json:"name"`
	Unit  string   `json:"unit"`
	Cap   float64  `json:"cap"`
	Value *float64 `json:"value"`
	Over  bool     `json:"over"`
}

// CheckSize weighs a planned size, its share of the pool and its price
// impact (either nil when not known) against the set.
func CheckSize(s Set, sizeSOL float64, poolPct, impactPct *float64) []Check {
	out := []Check{}
	add := func(key string, v *float64) {
		c := Check{Key: key, Name: Names[key], Unit: Units[key], Cap: s.Cap(key), Value: v}
		c.Over = v != nil && over(*v, c.Cap)
		out = append(out, c)
	}
	add(LargestTrade, &sizeSOL)
	add(PoolShare, poolPct)
	add(PriceImpact, impactPct)
	return out
}
