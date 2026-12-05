package exits

import (
	"math"
	"sort"
	"time"
)

// How a step went.
const (
	Filled    = "FILLED"     // a sell at or above its price was matched to it
	Waiting   = "WAITING"    // not matched yet, and some of the token is still held
	SoldEarly = "SOLD EARLY" // everything was sold before any trade reached its price
	Missed    = "MISSED"     // a trade reached its price, but everything was sold without a sell for it
)

// Dust is the share of the tokens bought that may be left when a token
// counts as sold in full (the review's rule).
const Dust = 0.001

// Trade is one of the wallet's own trades of the token, quoted in SOL.
type Trade struct {
	Signature string
	At        time.Time
	Side      string  // "buy" or "sell"
	Tokens    float64 // whole tokens
	SOL       float64 // SOL paid on a buy, got on a sell
	// CostBps is the trade's trading cost (slippage plus fees and tips) in
	// basis points of its size, nil when its price could not be checked.
	CostBps *float64
}

// Price is the trade's own price, SOL per token (0 when it moved no tokens).
func (t Trade) Price() float64 {
	if t.Tokens <= 0 {
		return 0
	}
	return t.SOL / t.Tokens
}

// Sell is one sell as the plan sees it.
type Sell struct {
	Signature string    `json:"signature"`
	At        time.Time `json:"at"`
	Tokens    float64   `json:"tokens"`
	SOL       float64   `json:"sol"`
	PriceSOL  float64   `json:"price_sol"` // SOL per token the sell got
	// Multiple is the sell's price over the average buy price at the time.
	Multiple float64 `json:"multiple"`
	// SharePct is the tokens sold as a percent of the tokens bought so far.
	SharePct float64  `json:"share_pct"`
	CostBps  *float64 `json:"cost_bps"`
	// Step is the step (1 based) the sell was matched to, 0 for none.
	Step int `json:"step"`
	// Why a sell matched no step: "early" (below every step still open) or
	// "after" (every step at or below its price was already matched).
	Off string `json:"off,omitempty"`
}

// StepResult is one step and how it went.
type StepResult struct {
	N int `json:"n"`
	Step
	PlannedPct float64 `json:"planned_pct"`
	// PlannedPriceSOL is the step's price: AtMultiple times the average buy
	// price, SOL per token.
	PlannedPriceSOL float64 `json:"planned_price_sol"`
	Status          string  `json:"status"`
	Sold            *Sell   `json:"sold"`
	// ReachedAt is the first of the wallet's own trades at or above the
	// step's price; LateMin is how long after it the matched sell came.
	ReachedAt *time.Time `json:"reached_at"`
	LateMin   *float64   `json:"late_min"`
}

// Result is a plan matched against the wallet's trades of the token since it
// last bought from nothing.
type Result struct {
	// Bought is false when the wallet has no buy of the token to measure
	// from (nothing else is set then).
	Bought       bool       `json:"bought"`
	OpenedAt     *time.Time `json:"opened_at"`
	SoldOutAt    *time.Time `json:"sold_out_at"` // when all of it was sold, nil while some is held
	Buys         int        `json:"buys"`
	BoughtTokens float64    `json:"bought_tokens"`
	BoughtSOL    float64    `json:"bought_sol"`
	HeldTokens   float64    `json:"held_tokens"`
	// AvgPriceSOL is the average buy price, SOL per token, over every buy
	// since the token was last bought from nothing.
	AvgPriceSOL float64 `json:"avg_price_sol"`
	// LastMultiple is the price of the wallet's latest trade of the token
	// over the average buy price; LastAt is when it was.
	LastMultiple float64        `json:"last_multiple"`
	LastAt       *time.Time     `json:"last_at"`
	Steps        []StepResult   `json:"steps"`
	Sells        []Sell         `json:"sells"`
	Count        map[string]int `json:"count"`
}

// Match follows the token's trades (any order; sorted here by time) from the
// latest buy made with none held, and matches each sell to the first step
// not yet matched whose price it reached: the lowest step at or below the
// sell's multiple of the average buy price. A sell below every open step is
// early; a step left unmatched reads WAITING while some is held, then
// MISSED if a trade reached its price and SOLD EARLY if none did.
func Match(steps []Step, trades []Trade) Result {
	ts := append([]Trade(nil), trades...)
	sort.SliceStable(ts, func(i, j int) bool { return ts[i].At.Before(ts[j].At) })
	// the latest start: a buy made with nothing held
	start := -1
	held, bought := 0.0, 0.0
	for i, t := range ts {
		switch t.Side {
		case "buy":
			if held <= bought*Dust {
				start, held, bought = i, 0, 0
			}
			held += t.Tokens
			bought += t.Tokens
		case "sell":
			held = math.Max(0, held-t.Tokens)
		}
	}
	r := Result{Count: map[string]int{Filled: 0, Waiting: 0, SoldEarly: 0, Missed: 0}, Steps: []StepResult{}, Sells: []Sell{}}
	if start < 0 {
		return r
	}
	ts = ts[start:]
	r.Bought = true
	op := ts[0].At
	r.OpenedAt = &op

	type seen struct {
		at time.Time
		m  float64
	}
	var marks []seen
	filled := make([]int, len(steps)) // index into r.Sells plus 1, 0 while unmatched
	for _, t := range ts {
		switch t.Side {
		case "buy":
			r.Buys++
			r.BoughtTokens += t.Tokens
			r.BoughtSOL += t.SOL
			r.HeldTokens += t.Tokens
		case "sell":
			r.HeldTokens = math.Max(0, r.HeldTokens-t.Tokens)
		default:
			continue
		}
		if r.BoughtTokens <= 0 || t.Tokens <= 0 {
			continue
		}
		avg := r.BoughtSOL / r.BoughtTokens
		m := t.Price() / avg
		marks = append(marks, seen{t.At, m})
		at := t.At
		r.LastMultiple, r.LastAt = m, &at
		if t.Side != "sell" {
			continue
		}
		s := Sell{Signature: t.Signature, At: t.At, Tokens: t.Tokens, SOL: t.SOL, PriceSOL: t.Price(), Multiple: m,
			SharePct: 100 * t.Tokens / r.BoughtTokens, CostBps: t.CostBps}
		open := false
		for i, st := range steps {
			if filled[i] != 0 {
				continue
			}
			open = true
			if st.AtMultiple <= m+1e-9 {
				s.Step = i + 1
				break
			}
		}
		if s.Step == 0 {
			// below every step still open, or no step left to match
			s.Off = "after"
			if open {
				s.Off = "early"
			}
		}
		r.Sells = append(r.Sells, s)
		if s.Step > 0 {
			filled[s.Step-1] = len(r.Sells)
		}
		if r.HeldTokens <= r.BoughtTokens*Dust && r.SoldOutAt == nil {
			out := t.At
			r.SoldOutAt = &out
		}
	}
	if r.HeldTokens > r.BoughtTokens*Dust {
		r.SoldOutAt = nil
	}
	r.AvgPriceSOL = r.BoughtSOL / r.BoughtTokens
	for i, st := range steps {
		x := StepResult{N: i + 1, Step: st, PlannedPct: st.PlannedPct(), PlannedPriceSOL: st.AtMultiple * r.AvgPriceSOL}
		for _, mk := range marks {
			if mk.m+1e-9 >= st.AtMultiple {
				at := mk.at
				x.ReachedAt = &at
				break
			}
		}
		switch {
		case filled[i] != 0:
			sell := r.Sells[filled[i]-1]
			x.Status, x.Sold = Filled, &sell
			if x.ReachedAt != nil {
				late := math.Max(0, sell.At.Sub(*x.ReachedAt).Minutes())
				x.LateMin = &late
			}
		case r.SoldOutAt == nil:
			x.Status = Waiting
		case x.ReachedAt != nil:
			x.Status = Missed
		default:
			x.Status = SoldEarly
		}
		r.Count[x.Status]++
		r.Steps = append(r.Steps, x)
	}
	return r
}
