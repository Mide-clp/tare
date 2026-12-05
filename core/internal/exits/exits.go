// Package exits is H7 Plan your exits: a person writes down where they plan
// to sell a token, in up to 8 steps, and Tare later shows how each step went
// against the wallet's own sells. Tare never sells for anyone.
//
// The plan model, its rules and Describe are ported (code only) from the
// harness's exit ladders (crypto-research-harness meme/core/internal/model
// ladder.go and meme/core/internal/ladder). The harness's watcher, which
// fired sells, is not carried: Match is new. Every price here comes from the
// wallet's own trades (SOL in or out over tokens), never from a market feed.
package exits

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Plan bounds.
const (
	MaxSteps    = 8
	MaxMultiple = 1000.0
)

// What a step sells.
const (
	SellShare = "share" // share_pct percent of what was bought
	SellStake = "stake" // just enough to take the SOL put in back
)

// Step is one planned sell: when the price reaches AtMultiple times the
// average buy price, sell SharePct percent of what was bought, or (Sell
// "stake") enough to take the SOL put in back.
type Step struct {
	AtMultiple float64  `json:"at_multiple"`
	Sell       string   `json:"sell"`
	SharePct   *float64 `json:"share_pct"`
}

// PlannedPct is the share of the tokens bought a step counts for in the
// plan's sum: its share, or 100 / at_multiple for a stake step (what taking
// the SOL put in back sells at that price, before costs).
func (s Step) PlannedPct() float64 {
	if s.Sell == SellStake {
		if s.AtMultiple <= 0 {
			return 100
		}
		return 100 / s.AtMultiple
	}
	if s.SharePct == nil {
		return 0
	}
	return *s.SharePct
}

// PlannedTotal is the sum of the steps' planned shares, in percent.
func PlannedTotal(steps []Step) float64 {
	t := 0.0
	for _, s := range steps {
		t += s.PlannedPct()
	}
	return t
}

// Problems lists what is wrong with the steps, in plain sentences a person
// can act on. No steps is allowed: it takes the plan off.
func Problems(steps []Step) []string {
	var out []string
	if len(steps) > MaxSteps {
		out = append(out, fmt.Sprintf("A plan has at most %d steps. This one has %d.", MaxSteps, len(steps)))
	}
	stakes := 0
	for i, s := range steps {
		n := i + 1
		if math.IsNaN(s.AtMultiple) || !(s.AtMultiple > 1) || s.AtMultiple > MaxMultiple {
			out = append(out, fmt.Sprintf("Step %d: the price must be above 1× your average buy price and at most %s×.", n, Mult(MaxMultiple)))
		} else if i > 0 && !(s.AtMultiple > steps[i-1].AtMultiple) {
			out = append(out, fmt.Sprintf("Step %d: its price must be higher than step %d's.", n, n-1))
		}
		switch s.Sell {
		case SellShare:
			if s.SharePct == nil || math.IsNaN(*s.SharePct) || !(*s.SharePct > 0) || *s.SharePct > 100 {
				out = append(out, fmt.Sprintf("Step %d: say how much to sell, above 0%% and at most 100%% of what you bought.", n))
			}
		case SellStake:
			stakes++
		default:
			out = append(out, fmt.Sprintf("Step %d: choose a share to sell, or enough to take your stake back.", n))
		}
	}
	if stakes > 1 {
		out = append(out, "Only one step can take your stake back.")
	}
	if t := PlannedTotal(steps); t > 100+1e-9 {
		out = append(out, fmt.Sprintf("These steps add up to %s%% of what you bought. A plan can sell at most 100%%.", pctWords(t)))
	}
	return out
}

// Describe says the plan in one sentence: "Take your stake back at 1.5×,
// then sell 25% at 3× and 25% at 5×."
func Describe(steps []Step) string {
	if len(steps) == 0 {
		return "The plan was taken off."
	}
	parts := make([]string, 0, len(steps))
	for i, s := range steps {
		var p string
		switch {
		case s.Sell == SellStake:
			p = "take your stake back at " + Mult(s.AtMultiple) + "×"
		case s.SharePct != nil:
			p = pctWords(*s.SharePct) + "% at " + Mult(s.AtMultiple) + "×"
			if i == 0 || steps[i-1].Sell == SellStake {
				p = "sell " + p
			}
		}
		parts = append(parts, p)
	}
	var b strings.Builder
	for i, p := range parts {
		switch {
		case i == 0:
		case i == len(parts)-1 && steps[i-1].Sell != SellStake:
			b.WriteString(" and ")
		case steps[i-1].Sell == SellStake:
			b.WriteString(", then ")
		default:
			b.WriteString(", ")
		}
		b.WriteString(p)
	}
	s := b.String()
	return strings.ToUpper(s[:1]) + s[1:] + "."
}

// Mult words a multiple: up to 2 decimals, trailing zeros dropped ("1.5",
// "3", "1,000").
func Mult(v float64) string {
	s := strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64)
	if v >= 1000 {
		s = strconv.FormatFloat(math.Round(v), 'f', 0, 64)
		if len(s) > 3 {
			s = s[:len(s)-3] + "," + s[len(s)-3:]
		}
	}
	return s
}

// pctWords words a percent with one decimal at most ("66.7", "25").
func pctWords(v float64) string {
	return strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64)
}

// Example is the plan the sample wallet shows (it is read only): take the
// stake back at 1.5× and let the rest run, with a quarter sold at 3×.
func Example() []Step {
	q := 25.0
	return []Step{{AtMultiple: 1.5, Sell: SellStake}, {AtMultiple: 3, Sell: SellShare, SharePct: &q}}
}
