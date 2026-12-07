// Package review turns a wallet's trades into round trips: each time a
// token was bought from nothing and then sold back to nothing is one closed
// trade, with its result after every cost, how long it was held, its size
// and the hour it was opened. Tokens still held are open trades, shown
// apart. A token Tare cannot follow (sold without a buy in the dates read,
// sold past what was bought, or traded against another token) is left out
// of the review with a count, never guessed.
//
// The pairing is a position book: a position opens on the first buy and
// closes when the holding is back to zero, for SOL-quoted trades only.
package review

import (
	"math"
	"sort"
	"time"
)

// Fill is one trade as the review reads it.
type Fill struct {
	Signature string
	At        time.Time
	Mint      string
	Symbol    string
	Side      string  // "buy" or "sell"
	Tokens    float64 // tokens bought or sold, in whole tokens
	// SOL is what went into a buy or came out of a sell, in SOL; SOLQuoted
	// is false for a trade against another token, which the review cannot
	// value.
	SOL       float64
	SOLQuoted bool
	FeesSOL   float64 // fees and tips paid on this trade, in SOL
	App       string  // the trading app paid in this transaction, "" for direct or unknown
	// CostSOL is the trade's full cost (worse price plus fees and tips),
	// nil when its price could not be checked.
	CostSOL *float64
	// Why says why CostSOL is nil: "waiting" (not checked yet, it follows by
	// itself), "later" (left for the next read), "early" (before the dates
	// Tare compares prices over), "too_small" (under 0.01 SOL), else
	// "no_compare" (nothing to compare its price with).
	Why string
	// RulePrice is a buy's token price in SOL 2 hours after it, nil
	// when not known.
	RulePrice *float64
	// Path is a buy's price over the 24 hours after it, nil when not known.
	Path *Path
	// NoPrices: Tare looked and the buy's token has no prices to compare
	// (no SOL pool, or no trade in its 24 hours); it is not waiting.
	NoPrices bool
	// TokenBorn is when the token's first known pool was made, nil when
	// Tare holds no pool for it.
	TokenBorn *time.Time
}

// Trip is one closed trade: a token bought from nothing and sold back to
// nothing, with any buys and sells in between.
type Trip struct {
	Mint      string    `json:"mint"`
	Symbol    string    `json:"symbol"`
	Opened    time.Time `json:"opened_at"`
	Closed    time.Time `json:"closed_at"`
	HoldSec   int64     `json:"hold_s"`
	Buys      int       `json:"buys"`
	Sells     int       `json:"sells"`
	BoughtSOL float64   `json:"bought_sol"` // the size: SOL put in
	SoldSOL   float64   `json:"sold_sol"`
	FeesSOL   float64   `json:"fees_sol"`
	// ResultSOL is what the trade made (above zero) or lost, after every
	// cost: SOL out less SOL in less fees and tips.
	ResultSOL float64 `json:"result_sol"`
	// CostSOL is the full cost when every trade in it was checked, nil
	// ("cost not known") when one was not; the trade still counts in the
	// result.
	CostSOL *float64 `json:"cost_sol"`
	// Why says why CostSOL is nil (see Fill.Why), "" when it is known.
	Why string `json:"why,omitempty"`
	// RuleSOL is what the simple rule would have ended at on this trade's
	// buys (sell each 2 hours after it, same fees), nil when a buy has no
	// price 2 hours later.
	RuleSOL *float64 `json:"rule_sol"`
	// Exits is what each exit (Exits) would have ended at on this buy,
	// same costs, nil when the buy has no price path.
	Exits map[string]float64 `json:"-"`
	// PeakSOL is what the buy would have made, after the same costs, sold at
	// its highest price in its first 24 hours before the sale; nil with no path.
	PeakSOL *float64 `json:"-"`
	// ToHour: the path is known only to the hour.
	ToHour bool `json:"-"`
	// ToDay: the path is known only to the day.
	ToDay bool `json:"-"`
	// NoPrices: the buy has no prices to compare, and never will.
	NoPrices bool `json:"-"`
	// AgeSec is how old the token was at the buy, from its first known
	// pool; nil when no pool is known.
	AgeSec     *int64   `json:"token_age_s"`
	Signatures []string `json:"signatures"`
	// App is the trading app the buy went through, "" for direct or
	// unknown.
	App string `json:"app"`
}

// Win is true when the trade made money after costs.
func (t Trip) Win() bool { return t.ResultSOL > 0 }

// Open is a token still held at the end of the dates read.
type Open struct {
	Mint      string    `json:"mint"`
	Symbol    string    `json:"symbol"`
	Opened    time.Time `json:"opened_at"`
	Buys      int       `json:"buys"`
	Sells     int       `json:"sells"`
	BoughtSOL float64   `json:"bought_sol"`
	SoldSOL   float64   `json:"sold_sol"`
	FeesSOL   float64   `json:"fees_sol"`
	Tokens    float64   `json:"tokens"` // still held
	// ValueSOL is what the tokens held are worth now, nil when no price.
	ValueSOL *float64 `json:"value_sol"`
}

// Why a token is left out of the review.
const (
	NoBuy      = "no_buy"      // sold with nothing bought in these dates: bought earlier or sent in
	OverSold   = "over_sold"   // sold more than was bought: some came in by transfer
	TokenQuote = "token_quote" // traded against another token, not SOL
)

// Unknown is a token the review leaves out, with why and how many trades.
type Unknown struct {
	Mint   string `json:"mint"`
	Symbol string `json:"symbol"`
	Reason string `json:"reason"`
	Trades int    `json:"trades"`
}

// Book is a wallet's trades as round trips.
type Book struct {
	Closed  []Trip    `json:"closed"`
	Open    []Open    `json:"open"`
	Unknown []Unknown `json:"unknown"`
}

// Dust is the share of a trip's bought tokens that may be left when it is
// sold "in full": rounding and tokens that take a fee on every transfer
// leave a few behind.
const Dust = 0.001

// Build pairs the fills into round trips, token by token, in time order.
func Build(fills []Fill) Book {
	by := map[string][]Fill{}
	var mints []string
	for _, f := range fills {
		if _, ok := by[f.Mint]; !ok {
			mints = append(mints, f.Mint)
		}
		by[f.Mint] = append(by[f.Mint], f)
	}
	sort.Strings(mints)
	var b Book
	for _, m := range mints {
		fs := by[m]
		sort.SliceStable(fs, func(i, j int) bool { return fs[i].At.Before(fs[j].At) })
		closed, open, why := walk(fs)
		if why != "" {
			b.Unknown = append(b.Unknown, Unknown{Mint: m, Symbol: symbolOf(fs), Reason: why, Trades: len(fs)})
			continue
		}
		b.Closed = append(b.Closed, closed...)
		if open != nil {
			b.Open = append(b.Open, *open)
		}
	}
	sort.SliceStable(b.Closed, func(i, j int) bool { return b.Closed[i].Opened.Before(b.Closed[j].Opened) })
	sort.SliceStable(b.Open, func(i, j int) bool { return b.Open[i].Opened.Before(b.Open[j].Opened) })
	return b
}

func symbolOf(fs []Fill) string {
	for _, f := range fs {
		if f.Symbol != "" {
			return f.Symbol
		}
	}
	return ""
}

// walk follows one token's fills, first in, first out: each buy is one
// lot, and each sale is shared over the oldest lots still held, by tokens.
// A lot is "sold" (a closed buy) once all but Dust of its tokens are sold;
// what is left at the end is open. A reason is returned when the token
// cannot be followed; then nothing of it counts.
func walk(fs []Fill) ([]Trip, *Open, string) {
	type lot struct {
		t                    Trip
		tokens, left         float64
		ruleOut              float64
		path                 *Path
		noPrices             bool
		costKnown, ruleKnown bool
		why                  string
		cost                 float64
		sellCost, sellSOL    float64
	}
	var lots []*lot
	var out []Trip
	for _, f := range fs {
		if !f.SOLQuoted {
			return nil, nil, TokenQuote
		}
		switch f.Side {
		case "buy":
			l := &lot{t: Trip{Mint: f.Mint, Symbol: f.Symbol, Opened: f.At, Buys: 1, BoughtSOL: f.SOL, FeesSOL: f.FeesSOL,
				Signatures: []string{f.Signature}, App: f.App, AgeSec: ageAt(f)}, tokens: f.Tokens, left: f.Tokens, costKnown: f.CostSOL != nil, ruleKnown: f.RulePrice != nil, path: f.Path, noPrices: f.NoPrices}
			if f.CostSOL != nil {
				l.cost = *f.CostSOL
			} else {
				l.why = firstWhy(l.why, f.Why)
			}
			if f.RulePrice != nil {
				l.ruleOut = f.Tokens * *f.RulePrice
			}
			lots = append(lots, l)
		case "sell":
			if len(lots) == 0 {
				if len(out) == 0 {
					return nil, nil, NoBuy
				}
				return nil, nil, OverSold
			}
			var held float64
			for _, l := range lots {
				held += l.left
			}
			if f.Tokens > held*(1+1e-9)+1e-12 {
				return nil, nil, OverSold
			}
			rest := f.Tokens
			for len(lots) > 0 && rest > 0 {
				l := lots[0]
				q := math.Min(l.left, rest)
				share := q / f.Tokens
				l.left -= q
				rest -= q
				l.t.Sells++
				l.t.SoldSOL += f.SOL * share
				l.t.FeesSOL += f.FeesSOL * share
				l.t.Signatures = append(l.t.Signatures, f.Signature)
				if f.CostSOL == nil {
					l.costKnown = false
					l.why = firstWhy(l.why, f.Why)
				} else {
					l.cost += *f.CostSOL * share
					if f.SOL > 0 {
						l.sellCost += math.Max(0, *f.CostSOL-f.FeesSOL) * share
						l.sellSOL += f.SOL * share
					}
				}
				if l.left <= l.tokens*Dust {
					l.t.Closed = f.At
					l.t.HoldSec = int64(f.At.Sub(l.t.Opened) / time.Second)
					l.t.ResultSOL = round9(l.t.SoldSOL - l.t.BoughtSOL - l.t.FeesSOL)
					l.t.SoldSOL, l.t.FeesSOL = round9(l.t.SoldSOL), round9(l.t.FeesSOL)
					if l.costKnown {
						c := round9(l.cost)
						l.t.CostSOL = &c
					} else {
						l.t.Why = firstWhy(l.why, "no_compare")
					}
					if l.ruleKnown {
						// the rule sells with the same price cost as this
						// buy's own sales (their measured share), and pays
						// the same fees
						haircut := 0.0
						if l.sellSOL > 0 {
							haircut = math.Min(1, l.sellCost/(l.sellSOL+l.sellCost))
						}
						r := round9(l.ruleOut*(1-haircut) - l.t.BoughtSOL - l.t.FeesSOL)
						l.t.RuleSOL = &r
					}
					l.t.NoPrices = l.path == nil && l.noPrices
					if l.path != nil {
						// every exit sells with the same price cost as this
						// buy's own sales and pays the same fees
						haircut := 0.0
						if l.sellSOL > 0 {
							haircut = math.Min(1, l.sellCost/(l.sellSOL+l.sellCost))
						}
						end := func(price float64) float64 {
							return round9(l.tokens*price*(1-haircut) - l.t.BoughtSOL - l.t.FeesSOL)
						}
						l.t.Exits = map[string]float64{}
						for _, x := range Exits {
							if l.path.Has(x) {
								l.t.Exits[x.Key] = end(l.path.Price(x))
							}
						}
						l.t.ToHour = l.path.ToHour()
						l.t.ToDay = l.path.ToDay()
						pk := end(l.path.Peak(f.At))
						l.t.PeakSOL = &pk
					}
					out = append(out, l.t)
					lots = lots[1:]
				}
			}
		}
	}
	if len(lots) == 0 {
		return out, nil, ""
	}
	o := &Open{Mint: lots[0].t.Mint, Symbol: lots[0].t.Symbol, Opened: lots[0].t.Opened}
	for _, l := range lots {
		o.Buys++
		if l.t.Sells > 0 {
			o.Sells += l.t.Sells
		}
		o.BoughtSOL += l.t.BoughtSOL
		o.SoldSOL += l.t.SoldSOL
		o.FeesSOL += l.t.FeesSOL
		o.Tokens += l.left
	}
	return out, o, ""
}

// whyOrder ranks the reasons a cost is not known: the one that will change
// by itself comes first.
var whyOrder = []string{"waiting", "later", "early", "too_small", "no_compare"}

// firstWhy is the reason that ranks first of the two ("" ranks last).
func firstWhy(a, b string) string {
	for _, w := range whyOrder {
		if a == w || b == w {
			return w
		}
	}
	if a != "" {
		return a
	}
	return b
}

func round9(f float64) float64 { return math.Round(f*1e9) / 1e9 }

// Totals sums the closed trades: their count, wins, result after costs,
// and the cost of those whose cost is known.
type Totals struct {
	Closed       int     `json:"closed"`
	Wins         int     `json:"wins"`
	ResultSOL    float64 `json:"result_sol"`
	CostKnown    int     `json:"cost_known"`       // closed trades whose cost is known
	CostSOL      float64 `json:"cost_sol"`         // their cost
	ResultKnown  float64 `json:"result_known"`     // their result, so cost and result share a base
	BeforeCosts  float64 `json:"before_costs_sol"` // ResultKnown + CostSOL
	Open         int     `json:"open"`
	Unknown      int     `json:"unknown"`        // tokens left out
	UnknownTrade int     `json:"unknown_trades"` // their trades
	// Unchecked counts the closed trades whose cost is not known, by reason
	// (Fill.Why); its sum is Closed - CostKnown.
	Unchecked map[string]int `json:"unchecked"`
}

// Sum adds up a book.
func (b Book) Sum() Totals {
	t := Totals{Closed: len(b.Closed), Open: len(b.Open), Unknown: len(b.Unknown)}
	for _, x := range b.Closed {
		t.ResultSOL += x.ResultSOL
		if x.Win() {
			t.Wins++
		}
		if x.CostSOL != nil {
			t.CostKnown++
			t.CostSOL += *x.CostSOL
			t.ResultKnown += x.ResultSOL
		} else {
			if t.Unchecked == nil {
				t.Unchecked = map[string]int{}
			}
			t.Unchecked[firstWhy(x.Why, "no_compare")]++
		}
	}
	for _, u := range b.Unknown {
		t.UnknownTrade += u.Trades
	}
	t.ResultSOL, t.CostSOL, t.ResultKnown = round9(t.ResultSOL), round9(t.CostSOL), round9(t.ResultKnown)
	t.BeforeCosts = round9(t.ResultKnown + t.CostSOL)
	return t
}

// ageAt is the token's age at the fill, in seconds, from its first known
// pool; nil with none, and 0 for a pool dated after the trade (clocks
// differ by a little).
func ageAt(f Fill) *int64 {
	if f.TokenBorn == nil {
		return nil
	}
	a := int64(f.At.Sub(*f.TokenBorn) / time.Second)
	if a < 0 {
		a = 0
	}
	return &a
}
