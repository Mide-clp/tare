package review

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// MinTrades is the fewest closed trades a cell needs before Tare reads
// anything into it; below it the cell says "too few to judge" (plan T2).
const MinTrades = 10

// Cell is one row of a cut: the closed trades in one bucket.
type Cell struct {
	Key       string  `json:"key"`
	Label     string  `json:"label"`
	Trades    int     `json:"trades"`
	Wins      int     `json:"wins"`
	ResultSOL float64 `json:"result_sol"` // after costs
	AvgSOL    float64 `json:"avg_sol"`    // result per trade
	BoughtSOL float64 `json:"bought_sol"` // SOL put in
	// CostSOL and CostShare are over the trades whose cost is known
	// (CostKnown of them): their cost, and that cost as a share of the SOL
	// those trades put in. CostShare is nil with none known.
	CostKnown int      `json:"cost_known"`
	CostSOL   float64  `json:"cost_sol"`
	CostShare *float64 `json:"cost_share"`
	// TooFew is set under MinTrades: the cell prints its count and nothing
	// is read into it.
	TooFew bool `json:"too_few"`
}

// WinRate is the share of the cell's trades that made money.
func (c Cell) WinRate() float64 {
	if c.Trades == 0 {
		return 0
	}
	return float64(c.Wins) / float64(c.Trades)
}

// Cut is one way of splitting the closed trades.
type Cut struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Cells []Cell `json:"cells"`
}

type bucket struct {
	key, label string
	in         func(Trip) bool
}

func cut(key, label string, trips []Trip, bs []bucket) Cut {
	c := Cut{Key: key, Label: label}
	for _, b := range bs {
		cell := Cell{Key: b.key, Label: b.label}
		var costIn float64
		for _, t := range trips {
			if !b.in(t) {
				continue
			}
			cell.Trades++
			cell.ResultSOL += t.ResultSOL
			cell.BoughtSOL += t.BoughtSOL
			if t.Win() {
				cell.Wins++
			}
			if t.CostSOL != nil {
				cell.CostKnown++
				cell.CostSOL += *t.CostSOL
				costIn += t.BoughtSOL
			}
		}
		if cell.Trades > 0 {
			cell.AvgSOL = round9(cell.ResultSOL / float64(cell.Trades))
		}
		if cell.CostKnown > 0 && costIn > 0 {
			s := cell.CostSOL / costIn
			cell.CostShare = &s
		}
		cell.ResultSOL, cell.BoughtSOL, cell.CostSOL = round9(cell.ResultSOL), round9(cell.BoughtSOL), round9(cell.CostSOL)
		cell.TooFew = cell.Trades < MinTrades
		c.Cells = append(c.Cells, cell)
	}
	return c
}

// ByHold cuts by how long each trade was held.
func ByHold(trips []Trip) Cut {
	h := func(lo, hi time.Duration) func(Trip) bool {
		return func(t Trip) bool {
			d := time.Duration(t.HoldSec) * time.Second
			return d >= lo && (hi == 0 || d < hi)
		}
	}
	return cut("hold", "How long it was held", trips, []bucket{
		{"under_2m", "Under 2 minutes", h(0, 2*time.Minute)},
		{"2m_30m", "2 to 30 minutes", h(2*time.Minute, 30*time.Minute)},
		{"30m_4h", "30 minutes to 4 hours", h(30*time.Minute, 4*time.Hour)},
		{"over_4h", "Longer than 4 hours", h(4*time.Hour, 0)},
	})
}

// DirectOrUnknown is the app cut's row for trades that paid no fee to an
// app Tare knows: straight to the pool, or an app Tare does not recognise.
const DirectOrUnknown = "Direct or unknown"

// ByApp cuts by the trading app each buy went through (T3), most buys
// first, with direct or unknown last.
func ByApp(trips []Trip) Cut {
	n := map[string]int{}
	for _, t := range trips {
		if t.App != "" {
			n[t.App]++
		}
	}
	names := make([]string, 0, len(n))
	for a := range n {
		names = append(names, a)
	}
	sort.Slice(names, func(i, j int) bool {
		if n[names[i]] != n[names[j]] {
			return n[names[i]] > n[names[j]]
		}
		return names[i] < names[j]
	})
	bs := make([]bucket, 0, len(names)+1)
	for _, a := range names {
		a := a
		bs = append(bs, bucket{a, a, func(t Trip) bool { return t.App == a }})
	}
	bs = append(bs, bucket{"direct", DirectOrUnknown, func(t Trip) bool { return t.App == "" }})
	return cut("app", "Trading app", trips, bs)
}

// ByAge cuts by how old the token was when it was bought, from its first
// known pool (T2 by token age), with a row for buys of a token whose pools
// Tare does not hold.
func ByAge(trips []Trip) Cut {
	a := func(lo, hi time.Duration) func(Trip) bool {
		return func(t Trip) bool {
			if t.AgeSec == nil {
				return false
			}
			d := time.Duration(*t.AgeSec) * time.Second
			return d >= lo && (hi == 0 || d < hi)
		}
	}
	return cut("age", "Token age", trips, []bucket{
		{"under_1h", "Under an hour old", a(0, time.Hour)},
		{"1h_1d", "An hour to a day old", a(time.Hour, 24*time.Hour)},
		{"1d_7d", "A day to a week old", a(24*time.Hour, 7*24*time.Hour)},
		{"over_7d", "Older than a week", a(7*24*time.Hour, 0)},
		{"unknown", "Age not known", func(t Trip) bool { return t.AgeSec == nil }},
	})
}

// BySize cuts by the SOL put in, in four bands cut at the wallet's own
// quartiles, so each band holds about a quarter of its trades. The cut
// points are rounded to two significant figures for the labels, and the
// bands use the rounded points, so a label never misstates its band.
func BySize(trips []Trip) Cut {
	if len(trips) == 0 {
		return Cut{Key: "size", Label: "Size", Cells: []Cell{}}
	}
	s := make([]float64, len(trips))
	for i, t := range trips {
		s[i] = t.BoughtSOL
	}
	sort.Float64s(s)
	q := func(f float64) float64 { return sig2(s[int(math.Floor(f*float64(len(s)-1)+0.5))]) }
	pts := []float64{q(0.25), q(0.5), q(0.75)}
	// equal points, or points at the smallest size (a wallet that always
	// trades one size), merge their bands, so no band is empty by design
	var cuts []float64
	for _, p := range pts {
		if p > s[0] && p <= s[len(s)-1] && (len(cuts) == 0 || p > cuts[len(cuts)-1]) {
			cuts = append(cuts, p)
		}
	}
	var bs []bucket
	lo := 0.0
	for i, p := range cuts {
		lo0, hi := lo, p
		label := fmt.Sprintf("%s to %s SOL", solWords(lo0), solWords(hi))
		if i == 0 {
			label = "Under " + solWords(hi) + " SOL"
		}
		bs = append(bs, bucket{fmt.Sprintf("size_%d", i+1), label, func(t Trip) bool { return t.BoughtSOL >= lo0 && t.BoughtSOL < hi }})
		lo = p
	}
	last := lo
	bs = append(bs, bucket{fmt.Sprintf("size_%d", len(cuts)+1), solWords(last) + " SOL and over", func(t Trip) bool { return t.BoughtSOL >= last }})
	if len(cuts) == 0 {
		bs[0].label = "Every size"
	}
	return cut("size", "Size", trips, bs)
}

// ByHour cuts by the hour each trade was opened, in the reader's time zone
// (loc), in four six-hour parts of the day.
func ByHour(trips []Trip, loc *time.Location) Cut {
	if loc == nil {
		loc = time.UTC
	}
	h := func(lo, hi int) func(Trip) bool {
		return func(t Trip) bool { x := t.Opened.In(loc).Hour(); return x >= lo && x < hi }
	}
	return cut("hour", "Time of day", trips, []bucket{
		{"night", "Night, 00:00 to 06:00", h(0, 6)},
		{"morning", "Morning, 06:00 to 12:00", h(6, 12)},
		{"afternoon", "Afternoon, 12:00 to 18:00", h(12, 18)},
		{"evening", "Evening, 18:00 to 24:00", h(18, 24)},
	})
}

// sig2 rounds to two significant figures.
func sig2(v float64) float64 {
	if v <= 0 {
		return 0
	}
	p := math.Pow(10, math.Floor(math.Log10(v))-1)
	return math.Round(v/p) * p
}

// solWords prints a cut point: "0.9", "1.5", "12", "0.025".
func solWords(v float64) string {
	s := fmt.Sprintf("%.6f", v)
	for len(s) > 1 && s[len(s)-1] == '0' {
		s = s[:len(s)-1]
	}
	if s[len(s)-1] == '.' {
		s = s[:len(s)-1]
	}
	return s
}

// Finding is one line of "where it went" (T4): a group of buys that made or
// lost the most SOL, as a plain sentence with its counts.
type Finding struct {
	Cut       string  `json:"cut"`
	Cell      string  `json:"cell"`
	Trades    int     `json:"trades"`
	Wins      int     `json:"wins"`
	ResultSOL float64 `json:"result_sol"`
	// Others are the buys sold outside this group, for "5 of 14 made
	// money, against 37 of the other 46."
	Others     int    `json:"others"`
	OthersWins int    `json:"others_wins"`
	Lead       string `json:"lead"`     // "Buys held under 2 minutes"
	Sentence   string `json:"sentence"` // "Buys held under 2 minutes: 14 buys, lost 1.55 SOL."
	Compare    string `json:"compare"`  // "5 of 14 made money, against 37 of the other 46."
}

// cutNoun words a cell as the buys it holds (HANDOFF 5 Dec, Where it went).
func cutNoun(cut, cell, label string) string {
	switch cut {
	case "hold":
		return "Buys held " + lower(label)
	case "size":
		if label == "Every size" {
			return "Buys of every size"
		}
		return "Buys of " + lower(label)
	case "hour":
		if name, hours, ok := strings.Cut(label, ", "); ok {
			return "Buys made in the " + lower(name) + " (" + hours + ")"
		}
		return "Buys made " + lower(label)
	case "age":
		if cell == "unknown" {
			return "Buys of tokens of unknown age"
		}
		return "Buys of tokens " + lower(label)
	case "app":
		if cell == "direct" {
			return "Buys with no fee to a known trading app"
		}
		return "Buys through " + label
	}
	return label
}

func lower(s string) string {
	if s == "" {
		return s
	}
	b := []byte(s)
	if b[0] >= 'A' && b[0] <= 'Z' {
		b[0] += 'a' - 'A'
	}
	return string(b)
}

// WhereItWent picks up to n findings: the groups with at least MinTrades
// buys, largest result by absolute SOL first; no AI, only this rule.
func WhereItWent(cuts []Cut, n int) []Finding {
	var all []Finding
	for _, c := range cuts {
		total, wins := 0, 0
		for _, x := range c.Cells {
			total += x.Trades
			wins += x.Wins
		}
		for _, x := range c.Cells {
			// a token of unknown age says nothing about age: no finding
			if x.TooFew || x.Trades == 0 || x.ResultSOL == 0 || (c.Key == "age" && x.Key == "unknown") ||
				// a group holding every buy has nothing to be compared with: no finding
				x.Trades == total {
				continue
			}
			verb := "lost"
			if x.ResultSOL > 0 {
				verb = "made"
			}
			lead := cutNoun(c.Key, x.Key, x.Label)
			f := Finding{Cut: c.Key, Cell: x.Key, Trades: x.Trades, Wins: x.Wins, ResultSOL: x.ResultSOL,
				Others: total - x.Trades, OthersWins: wins - x.Wins, Lead: lead,
				Sentence: fmt.Sprintf("%s: %s, %s %s SOL.", lead, plural(x.Trades, "buy"), verb, solFig(math.Abs(x.ResultSOL)))}
			f.Compare = fmt.Sprintf("%d of %d made money", x.Wins, x.Trades)
			if f.Others > 0 {
				f.Compare += fmt.Sprintf(", against %d of the other %d", f.OthersWins, f.Others)
			}
			f.Compare += "."
			all = append(all, f)
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return math.Abs(all[i].ResultSOL) > math.Abs(all[j].ResultSOL) })
	if len(all) > n {
		all = all[:n]
	}
	return all
}

func plural(n int, w string) string {
	if n == 1 {
		return "1 " + w
	}
	return fmt.Sprintf("%d %ss", n, w)
}

// solFig is the number rule for SOL in a sentence: 2 decimals from 1, 3
// below 1, "under 0.001" below that.
func solFig(v float64) string {
	switch {
	case v >= 1000:
		return fmt.Sprintf("%.0f", v)
	case v >= 1:
		return fmt.Sprintf("%.2f", v)
	case v >= 0.001:
		return fmt.Sprintf("%.3f", v)
	}
	return "under 0.001"
}

// Rule is the comparison with the simple rule (T5) on the closed trades
// whose buys all have a price 2 hours later.
type Rule struct {
	Trades    int     `json:"trades"`     // closed trades compared
	Left      int     `json:"left_out"`   // closed trades with no price 2 hours after a buy
	ActualSOL float64 `json:"actual_sol"` // the wallet's result on them, after costs
	RuleSOL   float64 `json:"rule_sol"`   // the rule's result on the same buys, same fees
	DiffSOL   float64 `json:"diff_sol"`   // ActualSOL - RuleSOL: above zero, the wallet's selling did better
	// Lo and Hi are the likely range of the difference (about 95%, from the
	// spread of the per-trade differences); a range that crosses zero
	// could go either way.
	Lo float64 `json:"lo_sol"`
	Hi float64 `json:"hi_sol"`
}

// AgainstRule compares the closed trades with the simple rule.
func AgainstRule(trips []Trip) Rule {
	var r Rule
	var d []float64
	for _, t := range trips {
		if t.RuleSOL == nil {
			r.Left++
			continue
		}
		r.Trades++
		r.ActualSOL += t.ResultSOL
		r.RuleSOL += *t.RuleSOL
		d = append(d, t.ResultSOL-*t.RuleSOL)
	}
	r.DiffSOL = r.ActualSOL - r.RuleSOL
	if n := len(d); n > 1 {
		mean := r.DiffSOL / float64(n)
		var ss float64
		for _, x := range d {
			ss += (x - mean) * (x - mean)
		}
		sd := math.Sqrt(ss / float64(n-1))
		half := 1.96 * sd * math.Sqrt(float64(n))
		r.Lo, r.Hi = round9(r.DiffSOL-half), round9(r.DiffSOL+half)
	} else {
		r.Lo, r.Hi = r.DiffSOL, r.DiffSOL
	}
	r.ActualSOL, r.RuleSOL, r.DiffSOL = round9(r.ActualSOL), round9(r.RuleSOL), round9(r.DiffSOL)
	return r
}
