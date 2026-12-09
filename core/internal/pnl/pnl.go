// Package pnl works out a wallet's trading profit and loss for a period, in
// SOL, at average cost per token.
//
// The package replays each trade and token transfer of the wallet in time order.
// Thus a token bought before the period brings its cost into the period:
// what it first cost, or (ComputeOpen) its value when the period began.
// A buy adds its tokens and its SOL, with fees and tips, to the token's cost.
// A sell removes the average cost of the units it sold. The difference is realised.
// Tokens from a transfer, or from a trade for another token, have no known cost.
// The package keeps them separate. A sell takes the bought units first.
// The sale of the other units is reported separately, never as trading profit.
// Unrealised profit is the value of the bought units still held, less their cost.
// It uses the current price, for tokens traded in the period.
// A current price counts only when the token's pools hold real money (MinReserveUSD).
// The holding must also be a small part of that money (MaxShareOfReserve).
// Else the token has no reliable price, and the total leaves out its holding.
//
// One transaction can trade several tokens against one SOL amount.
// Example: a route that leaves a few units of a token it passed through.
// That SOL goes to the one token that is not dust. When that is not clear, it goes to none.
package pnl

import (
	"math"
	"sort"
	"time"
)

// Event is one trade or token transfer, in whole token units and SOL.
type Event struct {
	At   time.Time
	Mint string
	// Kind is "buy", "sell", "in" (a transfer in) or "out" (a transfer out).
	Kind string
	Qty  float64
	// SOL is what the trade paid or received in SOL; nil when the other side
	// was a token whose value is not known.
	SOL *float64
	// Fees is the trade's network fee, priority fee, tips and app fee, in SOL.
	Fees float64
	// SOLUSD is SOL's dollar price at the trade, 0 when unknown (used to put
	// a trade made in dollars into SOL).
	SOLUSD float64
	// Sig is the transaction; Shared says its SOL is the whole
	// transaction's, shared with the other tokens it traded.
	Sig    string
	Shared bool
}

// Mark is a token's price now in SOL and the money in its pools, in dollars.
type Mark struct {
	SOL        float64
	ReserveUSD float64
	// FallbackSOL is the price per token used when SOL is not reliable, and
	// FallbackBy where it came from (FallbackJupiter, FallbackLastTrade or
	// FallbackNoPool, at zero); "" when there is none.
	FallbackSOL float64
	FallbackBy  string
}

// Where a held token's price comes from when it has no reliable price now.
const (
	FallbackJupiter   = "jupiter"    // Jupiter's quote for selling the holding, or its price capped by what its pool could pay
	FallbackLastTrade = "last_trade" // the token's last trade in a pool, capped by what its pool could pay
	FallbackNoPool    = "no_pool"    // no pool at all: it counts at zero
	FallbackNone      = "none"       // no price yet from anywhere: it counts at zero until it has one
)

// A current price is reliable when the token's pools hold at least MinReserveUSD.
// The holding must also be worth at most MaxShareOfReserve of that money.
// Else the pool is empty or dead, or a sale of the holding moves the price far.
const (
	MinReserveUSD     = 1000.0
	MaxShareOfReserve = 0.1
)

// Why a held token has no reliable price now.
const (
	NoPriceNone  = "none"  // no price now
	NoPriceThin  = "thin"  // its pools hold under MinReserveUSD
	NoPriceLarge = "large" // the holding is over MaxShareOfReserve of its pools
)

// dustShare: a token of a shared transaction worth under this share of the
// transaction's SOL is dust left by the route.
const dustShare = 0.01

// Token is one token's result in the period.
type Token struct {
	Mint       string   `json:"mint"`
	BoughtSOL  float64  `json:"bought_sol"`
	SoldSOL    float64  `json:"sold_sol"`
	FeesSOL    float64  `json:"fees_sol"`
	Trades     int      `json:"trades"`
	HeldQty    float64  `json:"held_qty"`
	HeldCost   float64  `json:"held_cost_sol"`
	HeldValue  *float64 `json:"held_value_sol"`
	Realised   float64  `json:"realised_sol"`
	Unrealised *float64 `json:"unrealised_sol"`
	Total      float64  `json:"total_sol"`
	ReturnPct  *float64 `json:"return_pct"`
	RealUSD    float64  `json:"realised_usd"`
	UnrealUSD  *float64 `json:"unrealised_usd"`
	TotalUSD   float64  `json:"total_usd"`
	NoPrice    bool     `json:"no_price"`
	// NoPriceWhy is NoPriceNone, NoPriceThin or NoPriceLarge when NoPrice.
	NoPriceWhy string `json:"no_price_why,omitempty"`
	// ValuedBy is where the held value came from when NoPrice: a Fallback
	// constant; the token then still counts in the result.
	ValuedBy string `json:"valued_by,omitempty"`
	// Received is for tokens sent to the wallet or got for another token.
	// It is their sale value in the period plus the current value of those still held.
	// It is separate from the trading result.
	ReceivedSoldSOL float64  `json:"received_sold_sol"`
	ReceivedQty     float64  `json:"received_qty"`
	ReceivedValue   *float64 `json:"received_value_sol"`
	// SoldUnseen: a sale in the period sold more than Tare saw arrive (bought
	// or sent) in the history it read: the rest came before that history.
	SoldUnseen bool `json:"sold_unseen,omitempty"`
	// Swapped counts trades for another token in the period (no SOL side).
	Swapped int `json:"swapped"`
	// Unsplit counts trades in the period whose SOL was shared with other
	// tokens and could not be split: counted like Swapped.
	Unsplit int `json:"unsplit"`
	// CostIn is the cost on the token's books when the period began: buys
	// before the dates, for units sold or held in them. CostOut is cost that
	// left in the period with no sale for SOL: tokens sent away, or traded
	// for another token.
	CostIn  float64 `json:"cost_in_sol"`
	CostOut float64 `json:"cost_out_sol"`
	// OpenQty is what the token's books held (of known cost) when the period
	// began; FirstCost what those units first cost. With a value at the start
	// (ComputeOpen), CostIn is that value instead, and Opened is true.
	OpenQty   float64 `json:"open_qty"`
	FirstCost float64 `json:"first_cost_sol"`
	Opened    bool    `json:"opened"`
	base      float64
	opened    bool
}

// Day is the running result on sales at the end of one UTC day; the last
// day's Total adds what is held, at the price now.
type Day struct {
	Day      string  `json:"day"`
	Realised float64 `json:"realised_sol"`
	Total    float64 `json:"total_sol"`
}

// Result is the period's profit and loss.
type Result struct {
	Tokens     []*Token `json:"tokens"`
	Realised   float64  `json:"realised_sol"`
	Unrealised float64  `json:"unrealised_sol"`
	Total      float64  `json:"total_sol"`
	RealUSD    float64  `json:"realised_usd"`
	UnrealUSD  float64  `json:"unrealised_usd"`
	TotalUSD   float64  `json:"total_usd"`
	FeesSOL    float64  `json:"fees_sol"`
	BoughtSOL  float64  `json:"bought_sol"`
	SoldSOL    float64  `json:"sold_sol"`
	Trades     int      `json:"trades"`
	Wins       int      `json:"wins"`
	Losses     int      `json:"losses"`
	NoPrice    int      `json:"no_price"`
	// HeldCostSOL and HeldValueSOL are the cost and the value now of what is
	// still held, every held token in (the ones with no reliable price at
	// their fallback); FallbackN of them, worth FallbackSOL, have no reliable
	// price.
	HeldCostSOL  float64 `json:"held_cost_sol"`
	HeldValueSOL float64 `json:"held_value_sol"`
	FallbackN    int     `json:"fallback_n"`
	FallbackSOL  float64 `json:"fallback_sol"`
	// ReceivedSoldSOL is what tokens sent to the wallet sold for in the
	// period, not counted as trading profit.
	ReceivedSoldSOL float64 `json:"received_sold_sol"`
	// CostInSOL and CostOutSOL are the tokens' sums (see Token). With them
	// the result is: sold, less sales of unknown cost, less bought, less
	// fees, less CostIn, plus CostOut, plus what is held, worth now (Bridge).
	// A held token is never left out: with no price at all it is worth 0.
	CostInSOL  float64 `json:"cost_in_sol"`
	CostOutSOL float64 `json:"cost_out_sol"`
	// FirstCostSOL is what the units held at the start first cost; OpenN of
	// the tokens held then count at their value at the start, OpenWaiting
	// have none yet and count at what they first cost.
	FirstCostSOL float64 `json:"first_cost_sol"`
	OpenN        int     `json:"open_n"`
	OpenWaiting  int     `json:"open_waiting"`
	// EarlierSOL is the result on the EarlierN tokens held when the dates
	// began (OpenQty above zero): sold in them or still held. It is part of Total.
	EarlierSOL float64 `json:"earlier_sol"`
	EarlierN   int     `json:"earlier_n"`
	// Swapped and Unsplit count the period's trades with no SOL value.
	Swapped int   `json:"swapped"`
	Unsplit int   `json:"unsplit"`
	Days    []Day `json:"by_day"`
}

const eps = 1e-12

type book struct {
	qty, cost, recv float64
}

// Compute is ComputeMarks with every price now taken as reliable.
func Compute(events []Event, from, to time.Time, priceNow map[string]float64, solUSDNow float64) Result {
	marks := make(map[string]Mark, len(priceNow))
	for m, p := range priceNow {
		marks[m] = Mark{SOL: p, ReserveUSD: math.Inf(1)}
	}
	return ComputeMarks(events, from, to, marks, solUSDNow)
}

// reliable is the mark's price in SOL for a holding of qty units, or 0 and why
// it has none.
func reliable(mk Mark, ok bool, qty, solUSDNow float64) (float64, string) {
	switch {
	case !ok || mk.SOL <= 0:
		return 0, NoPriceNone
	case mk.ReserveUSD < MinReserveUSD:
		return 0, NoPriceThin
	case solUSDNow > 0 && !math.IsInf(mk.ReserveUSD, 1) && qty*mk.SOL*solUSDNow > MaxShareOfReserve*mk.ReserveUSD:
		return 0, NoPriceLarge
	}
	return mk.SOL, ""
}

// Reliable reports whether mk is a reliable price now for a holding of qty units.
func Reliable(mk Mark, ok bool, qty, solUSDNow float64) bool {
	p, _ := reliable(mk, ok, qty, solUSDNow)
	return p > 0
}

// splitShared gives a shared transaction's SOL to its one token that is not
// shown to be dust at the price now; when there is none or more than one, no
// token gets it (its value is not known).
func splitShared(events []Event, marks map[string]Mark) {
	bySig := map[string][]int{}
	for i, e := range events {
		if e.Shared && e.Sig != "" && (e.Kind == "buy" || e.Kind == "sell") {
			bySig[e.Sig] = append(bySig[e.Sig], i)
		}
	}
	for _, ix := range bySig {
		if len(ix) < 2 {
			events[ix[0]].Shared = false // one token: the SOL is all its own
			continue
		}
		var sol *float64
		for _, i := range ix {
			if events[i].SOL != nil {
				sol = events[i].SOL
				break
			}
		}
		// the one token not shown to be dust at its price now (a token with no
		// price now may be the main one, never shown to be dust)
		main := -1
		known := sol != nil && *sol > 0
		for _, i := range ix {
			if !known {
				break
			}
			mk, ok := marks[events[i].Mint]
			if ok && mk.SOL > 0 && events[i].Qty*mk.SOL < dustShare**sol {
				continue
			}
			if main >= 0 {
				known = false
				break
			}
			main = i
		}
		for _, i := range ix {
			switch {
			case known && main >= 0 && i == main:
				v := *sol
				events[i].SOL = &v
				events[i].Shared = false
			case known && main >= 0:
				z := 0.0
				events[i].SOL = &z
				events[i].Shared = false
			default:
				events[i].SOL = nil
			}
		}
	}
}

// settle zeroes what is left of a holding when it is a rounding remainder of
// the units that just left it.
func settle(left, moved float64) bool { return left <= eps || left < moved*1e-9 }

// ComputeMarks replays events (any order; they are sorted) and reports the
// period from..to. marks are the tokens' prices now (missing: no price);
// solUSDNow is SOL's dollar price now (0: unknown). A token held when the
// period began carries in what it first cost.
func ComputeMarks(events []Event, from, to time.Time, marks map[string]Mark, solUSDNow float64) Result {
	return ComputeOpen(events, from, to, marks, nil, solUSDNow)
}

// ComputeOpen is ComputeMarks with open, each token's value per token in SOL
// when the period began: a token held then carries in that value instead of
// what it first cost, so the result is only what was made or lost in the
// period. A token held then that is missing from open carries in what it
// first cost. Average cost goes on from there.
func ComputeOpen(events []Event, from, to time.Time, marks map[string]Mark, open map[string]float64, solUSDNow float64) Result {
	sort.SliceStable(events, func(i, j int) bool { return events[i].At.Before(events[j].At) })
	splitShared(events, marks)
	books := map[string]*book{}
	toks := map[string]*Token{}
	var order []string
	tokenOf := func(m string) *Token {
		t := toks[m]
		if t == nil {
			t = &Token{Mint: m}
			toks[m] = t
			order = append(order, m)
		}
		return t
	}
	var res Result
	in := func(e Event) bool { return !e.At.Before(from) && !e.At.After(to) }

	// the daily line: the running result on sales. What is held is valued
	// only at the end, at the price now (there is no price for each day), so
	// the last day's total is the headline.
	var day time.Time
	if !from.IsZero() {
		day = from.UTC().Truncate(24 * time.Hour)
	}
	running := 0.0
	snapshot := func(d time.Time) {
		res.Days = append(res.Days, Day{Day: d.Format("2006-01-02"), Realised: running, Total: running})
	}
	flushTo := func(at time.Time) {
		for !day.IsZero() && !at.Before(day.Add(24*time.Hour)) && !day.After(to) {
			snapshot(day)
			day = day.Add(24 * time.Hour)
		}
	}

	for _, e := range events {
		if e.Qty <= 0 || e.At.After(to) {
			continue
		}
		period := in(e)
		if period {
			flushTo(e.At)
		}
		b := books[e.Mint]
		if b == nil {
			b = &book{}
			books[e.Mint] = b
		}
		var t *Token
		if period {
			t = tokenOf(e.Mint)
			if !t.opened {
				t.opened, t.OpenQty, t.FirstCost = true, b.qty, b.cost
				if p, ok := open[e.Mint]; ok && b.qty > eps {
					b.cost, t.Opened = b.qty*max(0, p), true
				}
				t.CostIn = b.cost
			}
		}
		switch e.Kind {
		case "buy":
			if e.SOL == nil {
				b.recv += e.Qty
				if t != nil {
					if e.Shared {
						t.Unsplit++
					} else {
						t.Swapped++
					}
					t.Trades++
					t.FeesSOL += e.Fees
					t.Realised -= e.Fees
					running -= e.Fees
				}
				continue
			}
			b.qty += e.Qty
			b.cost += *e.SOL + e.Fees
			if t != nil {
				t.BoughtSOL += *e.SOL
				t.FeesSOL += e.Fees
				t.Trades++
			}
		case "sell":
			qb := math.Min(e.Qty, b.qty)
			costOut := 0.0
			if b.qty > eps {
				costOut = b.cost * qb / b.qty
			}
			b.qty -= qb
			b.cost -= costOut
			if settle(b.qty, qb) {
				if t != nil {
					t.CostOut += b.cost // a rounding remainder leaves with the last units
				}
				b.qty, b.cost = 0, 0
			}
			qr := math.Min(e.Qty-qb, b.recv)
			b.recv -= qr
			if settle(b.recv, qr) {
				b.recv = 0
			}
			if t == nil {
				continue
			}
			t.Trades++
			t.FeesSOL += e.Fees
			if e.SOL == nil {
				// traded for another token: its cost leaves with it, nothing is realised
				t.CostOut += costOut
				if e.Shared {
					t.Unsplit++
				} else {
					t.Swapped++
				}
				t.Realised -= e.Fees
				running -= e.Fees
				continue
			}
			t.SoldSOL += *e.SOL
			fromBought := *e.SOL * qb / e.Qty
			r := fromBought - costOut - e.Fees
			t.Realised += r
			t.base += costOut
			running += r
			t.ReceivedSoldSOL += *e.SOL - fromBought
			if e.Qty-qb-qr > math.Max(eps, e.Qty*1e-6) {
				t.SoldUnseen = true
			}
		case "in":
			b.recv += e.Qty
		case "out":
			qb := math.Min(e.Qty, b.qty)
			cut := 0.0
			if b.qty > eps {
				cut = b.cost * qb / b.qty
			}
			b.cost -= cut
			b.qty -= qb
			if settle(b.qty, qb) {
				cut += b.cost
				b.qty, b.cost = 0, 0
			}
			if t != nil {
				t.CostOut += cut // sent away: its cost leaves, neither made nor lost
			}
			b.recv = math.Max(0, b.recv-(e.Qty-qb))
			if settle(b.recv, e.Qty-qb) {
				b.recv = 0
			}
		}
	}
	flushTo(to.Add(24 * time.Hour))

	for _, m := range order {
		t, b := toks[m], books[m]
		if t.Trades == 0 {
			continue
		}
		t.HeldQty, t.HeldCost, t.ReceivedQty = b.qty, b.cost, b.recv
		mk, has := marks[m]
		p, why := reliable(mk, has, b.qty+b.recv, solUSDNow)
		if p <= 0 && b.qty > eps {
			t.NoPrice, t.NoPriceWhy = true, why
			// it still counts, at the best price there is; with none yet, at zero
			p, t.ValuedBy = 0, FallbackNone
			if has && mk.FallbackBy != "" {
				p, t.ValuedBy = max(0, mk.FallbackSOL), mk.FallbackBy
			}
		}
		if p > 0 || t.ValuedBy != "" {
			if b.qty > eps {
				v := b.qty * p
				u := v - b.cost
				t.HeldValue, t.Unrealised = &v, &u
				if solUSDNow > 0 {
					uu := u * solUSDNow
					t.UnrealUSD = &uu
				}
			}
			if b.recv > eps {
				rv := b.recv * p
				t.ReceivedValue = &rv
			}
		}
		// dollars are the SOL figures at SOL's price now, so they add up the same way
		if solUSDNow > 0 {
			t.RealUSD = t.Realised * solUSDNow
		}
		t.Total = t.Realised
		t.TotalUSD = t.RealUSD
		if t.Unrealised != nil {
			t.Total += *t.Unrealised
			res.Unrealised += *t.Unrealised
		}
		if t.UnrealUSD != nil {
			t.TotalUSD += *t.UnrealUSD
			res.UnrealUSD += *t.UnrealUSD
		}
		if base := t.base + b.cost; base > eps {
			pct := t.Total / base * 100
			t.ReturnPct = &pct
		}
		res.Realised += t.Realised
		res.RealUSD += t.RealUSD
		res.FeesSOL += t.FeesSOL
		res.BoughtSOL += t.BoughtSOL
		res.SoldSOL += t.SoldSOL
		res.Trades += t.Trades
		res.ReceivedSoldSOL += t.ReceivedSoldSOL
		res.Swapped += t.Swapped
		res.Unsplit += t.Unsplit
		res.CostInSOL += t.CostIn
		if t.OpenQty > eps {
			res.FirstCostSOL += t.FirstCost
			res.EarlierSOL += t.Total
			res.EarlierN++
			if t.Opened {
				res.OpenN++
			} else {
				res.OpenWaiting++
			}
		}
		res.CostOutSOL += t.CostOut
		if t.NoPrice {
			res.NoPrice++
		}
		if t.HeldValue != nil {
			res.HeldCostSOL += t.HeldCost
			res.HeldValueSOL += *t.HeldValue
			if t.ValuedBy != "" {
				res.FallbackN++
				res.FallbackSOL += *t.HeldValue
			}
		}
		switch {
		case t.Total >= 5e-4: // under 0.0005 SOL either way is neither a win nor a loss
			res.Wins++
		case t.Total <= -5e-4:
			res.Losses++
		}
		res.Tokens = append(res.Tokens, t)
	}
	res.Total = res.Realised + res.Unrealised
	res.TotalUSD = res.RealUSD + res.UnrealUSD
	// the last day adds what is held at the price now, so the line ends on the headline
	if n := len(res.Days); n > 0 {
		res.Days[n-1].Total = res.Total
	}
	sort.SliceStable(res.Tokens, func(i, j int) bool { return res.Tokens[i].Total > res.Tokens[j].Total })
	return res
}

// PoolSide is one pool's money now: the token's side and the SOL side,
// in tokens and in SOL.
type PoolSide struct{ Token, SOL float64 }

// PoolSale is what selling qty tokens into the best of pools would pay in
// SOL, by the pool's own money (constant product): always less than the
// pool's SOL side. No pool pays nothing.
func PoolSale(qty float64, pools []PoolSide) float64 {
	best := 0.0
	for _, p := range pools {
		if p.Token > 0 && p.SOL > 0 && qty > 0 {
			best = max(best, p.SOL*qty/(p.Token+qty))
		}
	}
	return best
}

// HeldWorth is a holding's value when its price is not reliable: its
// price times the holding, never more than its pools could pay for it.
func HeldWorth(qty, priceSOL float64, pools []PoolSide) float64 {
	return max(0, min(qty*priceSOL, PoolSale(qty, pools)))
}
