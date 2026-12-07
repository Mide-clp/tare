// Package pnl works out a wallet's trading profit and loss for a period, in
// SOL, at average cost per token.
//
// Every trade and token transfer of the wallet's history is replayed in time
// order, so a token bought before the period carries its cost into it. A buy
// adds its tokens and its SOL (with its fees and tips) to the token's cost; a
// sell releases the average cost of the units it sold, and the difference is
// realised. Tokens that arrived by transfer, or from a trade for another
// token, have no cost Tare knows: they are kept apart, a sell takes the
// bought units first, and what the rest sells for is reported apart, never as
// trading profit. Unrealised profit is the bought units still held, valued at
// the price now, less their cost, for tokens traded in the period.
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
}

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
	// Received is what tokens sent to the wallet (or got for another token)
	// sold for in the period, and the value now of those still held: apart
	// from the trading result.
	ReceivedSoldSOL float64  `json:"received_sold_sol"`
	ReceivedQty     float64  `json:"received_qty"`
	ReceivedValue   *float64 `json:"received_value_sol"`
	// Swapped counts trades for another token in the period (no SOL side).
	Swapped int `json:"swapped"`
	base    float64
	last    float64 // the token's last own trade price in SOL, for the daily line
}

// Day is the running result at the end of one UTC day.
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
	// ReceivedSoldSOL is what tokens sent to the wallet sold for in the
	// period, not counted as trading profit.
	ReceivedSoldSOL float64 `json:"received_sold_sol"`
	Days            []Day   `json:"by_day"`
}

const eps = 1e-12

type book struct {
	qty, cost, recv float64
}

// Compute replays events (any order; they are sorted) and reports the period
// from..to. priceNow is each token's price now in SOL (missing: no price);
// solUSDNow is SOL's dollar price now (0: unknown).
func Compute(events []Event, from, to time.Time, priceNow map[string]float64, solUSDNow float64) Result {
	sort.SliceStable(events, func(i, j int) bool { return events[i].At.Before(events[j].At) })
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

	// the daily line: the running realised result, and the total with the
	// tokens held valued at their last own trade price that day
	var day time.Time
	if !from.IsZero() {
		day = from.UTC().Truncate(24 * time.Hour)
	}
	running := 0.0
	snapshot := func(d time.Time) {
		total := running
		for _, m := range order {
			b, t := books[m], toks[m]
			if b != nil && b.qty > eps && t.last > 0 {
				total += b.qty*t.last - b.cost
			}
		}
		res.Days = append(res.Days, Day{Day: d.Format("2006-01-02"), Realised: running, Total: total})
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
		}
		switch e.Kind {
		case "buy":
			if e.SOL == nil {
				b.recv += e.Qty
				if t != nil {
					t.Swapped++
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
				t.last = *e.SOL / e.Qty
			}
		case "sell":
			qb := math.Min(e.Qty, b.qty)
			costOut := 0.0
			if b.qty > eps {
				costOut = b.cost * qb / b.qty
			}
			b.qty -= qb
			b.cost -= costOut
			if b.qty <= eps {
				b.qty, b.cost = 0, 0
			}
			qr := math.Min(e.Qty-qb, b.recv)
			b.recv -= qr
			if t == nil {
				continue
			}
			t.Trades++
			t.FeesSOL += e.Fees
			if e.SOL == nil {
				// traded for another token: its cost leaves with it, nothing is realised
				t.Swapped++
				t.Realised -= e.Fees
				running -= e.Fees
				continue
			}
			t.SoldSOL += *e.SOL
			t.last = *e.SOL / e.Qty
			fromBought := *e.SOL * qb / e.Qty
			r := fromBought - costOut - e.Fees
			t.Realised += r
			t.base += costOut
			running += r
			t.ReceivedSoldSOL += *e.SOL - fromBought
		case "in":
			b.recv += e.Qty
		case "out":
			qb := math.Min(e.Qty, b.qty)
			if b.qty > eps {
				b.cost -= b.cost * qb / b.qty
			}
			b.qty -= qb
			if b.qty <= eps {
				b.qty, b.cost = 0, 0
			}
			b.recv = math.Max(0, b.recv-(e.Qty-qb))
		}
	}
	flushTo(to.Add(24 * time.Hour))

	for _, m := range order {
		t, b := toks[m], books[m]
		if t.Trades == 0 {
			continue
		}
		t.HeldQty, t.HeldCost, t.ReceivedQty = b.qty, b.cost, b.recv
		if p, ok := priceNow[m]; ok && p > 0 {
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
		} else if b.qty > eps {
			t.NoPrice = true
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
		if t.NoPrice {
			res.NoPrice++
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
	// the last day ends at the price now, so the line ends on the headline
	if n := len(res.Days); n > 0 {
		res.Days[n-1].Total = res.Total
	}
	sort.SliceStable(res.Tokens, func(i, j int) bool { return res.Tokens[i].Total > res.Tokens[j].Total })
	return res
}
