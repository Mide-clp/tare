package review

import (
	"math"
	"sort"
	"time"
)

// Money is the Profit and loss page's figures (H8), from the same closed
// trades as the review: the result, how steady it is, and the deepest fall
// of the running total.
type Money struct {
	Closed int     `json:"closed"`
	Wins   int     `json:"wins"`
	NetSOL float64 `json:"net_sol"` // every closed trade, after slippage, fees and tips
	// Typical is the average result of one closed trade; TypicalLo and
	// TypicalHi its likely range (about 95%). A range that crosses zero
	// cannot be told from breaking even.
	Typical   float64 `json:"typical_sol"`
	TypicalLo float64 `json:"typical_lo_sol"`
	TypicalHi float64 `json:"typical_hi_sol"`
	// Fall is the deepest fall of the running total, in order of when each
	// trade closed: from a high to the lowest point after it (0 when it
	// never fell). FallFrom and FallTo are the trade numbers (1 is the first
	// to close) and dates of that high and that low.
	Fall       float64    `json:"fall_sol"`
	FallFromN  int        `json:"fall_from_n"`
	FallToN    int        `json:"fall_to_n"`
	FallFromAt *time.Time `json:"fall_from_at"`
	FallToAt   *time.Time `json:"fall_to_at"`
}

// MoneyOf works the Profit and loss figures out from closed trades.
func MoneyOf(trips []Trip) Money {
	m := Money{Closed: len(trips)}
	if len(trips) == 0 {
		return m
	}
	ts := append([]Trip(nil), trips...)
	sort.SliceStable(ts, func(i, j int) bool { return ts[i].Closed.Before(ts[j].Closed) })
	run, high, highN := 0.0, 0.0, 0
	var highAt *time.Time
	for i, t := range ts {
		if t.Win() {
			m.Wins++
		}
		m.NetSOL += t.ResultSOL
		run += t.ResultSOL
		if run > high {
			high, highN = run, i+1
			at := t.Closed
			highAt = &at
		}
		if f := high - run; f > m.Fall {
			at := t.Closed
			m.Fall, m.FallFromN, m.FallToN, m.FallFromAt, m.FallToAt = f, highN, i+1, highAt, &at
		}
	}
	n := float64(len(ts))
	m.Typical = m.NetSOL / n
	if len(ts) > 1 {
		var ss float64
		for _, t := range ts {
			ss += (t.ResultSOL - m.Typical) * (t.ResultSOL - m.Typical)
		}
		half := 1.96 * math.Sqrt(ss/(n-1)) / math.Sqrt(n)
		m.TypicalLo, m.TypicalHi = m.Typical-half, m.Typical+half
	} else {
		m.TypicalLo, m.TypicalHi = m.Typical, m.Typical
	}
	m.NetSOL, m.Typical, m.TypicalLo, m.TypicalHi, m.Fall = round9(m.NetSOL), round9(m.Typical), round9(m.TypicalLo), round9(m.TypicalHi), round9(m.Fall)
	return m
}
