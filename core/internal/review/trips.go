// Package review turns a wallet's trades into round trips (T1): each time a
// token was bought from nothing and then sold back to nothing is one closed
// trade, with its result after every cost, how long it was held, its size
// and the hour it was opened. Tokens still held are open trades, shown
// apart. A token Tare cannot follow (sold without a buy in the dates read,
// sold past what was bought, or traded against another token) is left out
// of the review with a count, never guessed.
//
// The pairing is the harness's position book idea (crypto-research-harness
// core/internal/portfolio and meme/core/internal/mywallets: a position
// opens on the first buy and closes when the holding is back to zero), ported
// as code only and cut down to SOL-quoted trades.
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
	// CostSOL is the trade's full cost (worse price plus fees and tips),
	// nil when its price could not be checked.
	CostSOL *float64
	// RulePrice is a buy's token price in SOL 2 hours after it (T5), nil
	// when not known.
	RulePrice *float64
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
	// RuleSOL is what the simple rule would have ended at on this trade's
	// buys (sell each 2 hours after it, same fees), nil when a buy has no
	// price 2 hours later.
	RuleSOL    *float64 `json:"rule_sol"`
	Signatures []string `json:"signatures"`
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

// walk follows one token's fills. A reason is returned when the token
// cannot be followed; then nothing of it counts.
func walk(fs []Fill) ([]Trip, *Open, string) {
	var out []Trip
	var cur *Trip
	var held, bought float64
	costKnown, ruleKnown := true, true
	var cost, ruleOut, sellCost, sellSOL float64
	for _, f := range fs {
		if !f.SOLQuoted {
			return nil, nil, TokenQuote
		}
		switch f.Side {
		case "buy":
			if cur == nil {
				cur = &Trip{Mint: f.Mint, Symbol: f.Symbol, Opened: f.At}
				held, bought, cost, costKnown = 0, 0, 0, true
				ruleOut, ruleKnown, sellCost, sellSOL = 0, true, 0, 0
			}
			if f.RulePrice == nil {
				ruleKnown = false
			} else {
				ruleOut += f.Tokens * *f.RulePrice
			}
			cur.Buys++
			cur.BoughtSOL += f.SOL
			held += f.Tokens
			bought += f.Tokens
		case "sell":
			if cur == nil {
				return nil, nil, NoBuy
			}
			if f.Tokens > held*(1+1e-9)+1e-12 {
				return nil, nil, OverSold
			}
			cur.Sells++
			cur.SoldSOL += f.SOL
			held -= f.Tokens
			// the price part of this sale's cost (its full cost less its
			// fees): the rule's sale pays the same share
			if f.CostSOL != nil && f.SOL > 0 {
				sellCost += math.Max(0, *f.CostSOL-f.FeesSOL)
				sellSOL += f.SOL
			}
		default:
			continue
		}
		if cur.Symbol == "" {
			cur.Symbol = f.Symbol
		}
		cur.FeesSOL += f.FeesSOL
		cur.Signatures = append(cur.Signatures, f.Signature)
		if f.CostSOL == nil {
			costKnown = false
		} else {
			cost += *f.CostSOL
		}
		if f.Side == "sell" && held <= bought*Dust {
			cur.Closed = f.At
			cur.HoldSec = int64(f.At.Sub(cur.Opened) / time.Second)
			cur.ResultSOL = round9(cur.SoldSOL - cur.BoughtSOL - cur.FeesSOL)
			if costKnown {
				c := round9(cost)
				cur.CostSOL = &c
			}
			if ruleKnown {
				// the rule sells with the same price cost as this trade's
				// own sales (their measured share), and pays the same fees
				haircut := 0.0
				if sellSOL > 0 {
					haircut = math.Min(1, sellCost/(sellSOL+sellCost))
				}
				r := round9(ruleOut*(1-haircut) - cur.BoughtSOL - cur.FeesSOL)
				cur.RuleSOL = &r
			}
			out = append(out, *cur)
			cur, held = nil, 0
		}
	}
	if cur == nil {
		return out, nil, ""
	}
	return out, &Open{Mint: cur.Mint, Symbol: cur.Symbol, Opened: cur.Opened, Buys: cur.Buys, Sells: cur.Sells,
		BoughtSOL: cur.BoughtSOL, SoldSOL: cur.SoldSOL, FeesSOL: cur.FeesSOL, Tokens: held}, ""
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
		}
	}
	for _, u := range b.Unknown {
		t.UnknownTrade += u.Trades
	}
	t.ResultSOL, t.CostSOL, t.ResultKnown = round9(t.ResultSOL), round9(t.CostSOL), round9(t.ResultKnown)
	t.BeforeCosts = round9(t.ResultKnown + t.CostSOL)
	return t
}
