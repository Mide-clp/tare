package review

import (
	"math"
	"sort"
	"time"
)

// Path is a buy's token price in SOL over the 24 hours after it, in steps:
// each step's highest, lowest and last price, NaN for a step with no trade.
// The steps are 5 minutes, or an hour for a buy priced only to the hour; an
// hourly path may carry Head, the last price of each 5 minutes from
// HeadStart over the first hour or so, for the short exits.
type Path struct {
	Start      time.Time
	Step       time.Duration
	At         time.Time // the buy; zero: Start
	Ref        float64   // the price in the minute of the buy
	Hi, Lo, Cl []float64
	HeadStart  time.Time
	Head       []float64
}

// HeadStep is the step of a path's Head.
const HeadStep = 5 * time.Minute

func (p Path) at() time.Time {
	if p.At.IsZero() {
		return p.Start
	}
	return p.At
}

// ToHour reports whether the path is known only to the hour (no Head).
func (p Path) ToHour() bool { return p.Step >= time.Hour && p.Step < 24*time.Hour && len(p.Head) == 0 }

// ToDay reports whether the path is known only to the day: its pool has
// daily prices only. It prices the price exits, never the time ones.
func (p Path) ToDay() bool { return p.Step >= 24*time.Hour }

// Has reports whether the path can price x: a time exit shorter than two
// steps needs 5-minute prices (the steps' own or Head's).
func (p Path) Has(x Exit) bool {
	if x.After == 0 || x.After >= 2*p.Step || p.Step <= HeadStep {
		return true
	}
	return len(p.Head) > 0 && x.After <= time.Duration(len(p.Head))*HeadStep
}

// counts reports whether step i counts: an hourly step that began before the
// buy holds prices from before it, and is left out.
func (p Path) counts(i int) bool {
	return p.Step <= HeadStep || !p.Start.Add(time.Duration(i)*p.Step).Before(p.at())
}

// An Exit is one way the buy could have been sold.
type Exit struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// After is a time exit's hold; 0 for a price exit, which sells at the
	// 24-hour price when its price is never reached.
	After time.Duration `json:"-"`
	Up    float64       `json:"-"` // take profit at this rise (0.5: +50%), 0 for none
	Down  float64       `json:"-"` // stop loss at this fall (0.3: -30%), 0 for none
}

// Exits are the exits replayed, in the order the page shows them.
var Exits = []Exit{
	{Key: "15m", Label: "Sell after 15 minutes", After: 15 * time.Minute},
	{Key: "1h", Label: "Sell after 1 hour", After: time.Hour},
	{Key: "2h", Label: "Sell after 2 hours", After: 2 * time.Hour},
	{Key: "6h", Label: "Sell after 6 hours", After: 6 * time.Hour},
	{Key: "24h", Label: "Sell after 24 hours", After: 24 * time.Hour},
	{Key: "tp50", Label: "Sell at +50%, or after 24 hours", Up: 0.5},
	{Key: "sl30", Label: "Sell at \u221230%, or after 24 hours", Down: 0.3},
	{Key: "tp50sl30", Label: "Sell at +50% or \u221230%, whichever first", Up: 0.5, Down: 0.3},
}

// priceAt is the price at d after the buy: the last price at or before it,
// else the price at the buy.
func (p Path) priceAt(d time.Duration) float64 {
	t := p.at().Add(d)
	if len(p.Head) > 0 && p.Step > HeadStep && d <= time.Duration(len(p.Head))*HeadStep {
		for i := int(t.Sub(p.HeadStart)/HeadStep) - 1; i >= 0; i-- {
			if i < len(p.Head) && !math.IsNaN(p.Head[i]) {
				return p.Head[i]
			}
		}
		return p.Ref
	}
	// to the hour: the step that ends nearest the time
	i := int(t.Sub(p.Start)/p.Step) - 1
	if p.Step > HeadStep {
		i = int((t.Sub(p.Start)+p.Step/2)/p.Step) - 1
	}
	if i >= len(p.Cl) {
		i = len(p.Cl) - 1
	}
	for ; i >= 0; i-- {
		if !math.IsNaN(p.Cl[i]) {
			return p.Cl[i]
		}
	}
	return p.Ref
}

// Price is what x would have sold at. A price exit sells at its price in the
// first step that reaches it; a step that reaches both is taken as the stop
// (the worse of the two, since the order inside a step is not known).
func (p Path) Price(x Exit) float64 {
	if x.After > 0 {
		return p.priceAt(x.After)
	}
	for i := range p.Cl {
		if !p.counts(i) {
			continue
		}
		if x.Down > 0 && !math.IsNaN(p.Lo[i]) && p.Lo[i] <= p.Ref*(1-x.Down) {
			return p.Ref * (1 - x.Down)
		}
		if x.Up > 0 && !math.IsNaN(p.Hi[i]) && p.Hi[i] >= p.Ref*(1+x.Up) {
			return p.Ref * (1 + x.Up)
		}
	}
	return p.priceAt(24 * time.Hour)
}

// Peak is the highest price in the steps that ended by until.
func (p Path) Peak(until time.Time) float64 {
	best := p.Ref
	for i, h := range p.Hi {
		if !p.counts(i) {
			continue
		}
		if p.Start.Add(time.Duration(i+1) * p.Step).After(until) {
			break
		}
		if !math.IsNaN(h) && h > best {
			best = h
		}
	}
	return best
}

// ExitResult is one exit replayed over the buys whose path can price it.
type ExitResult struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Buys is how many buys it was replayed on (the short exits need prices
	// closer than the hour), ActualSOL what those buys made as sold.
	Buys      int     `json:"buys"`
	ActualSOL float64 `json:"actual_sol"`
	SOL       float64 `json:"result_sol"` // the exit's result on those buys, after the same costs
	DiffSOL   float64 `json:"diff_sol"`   // SOL - ActualSOL: above zero, the exit did better
	// Lo and Hi are the likely range of DiffSOL (95%), from how much the
	// difference varied from buy to buy.
	Lo float64 `json:"lo_sol"`
	Hi float64 `json:"hi_sol"`
	// Sure is "likely" when the range is all on one side of zero, else
	// "cant_tell".
	Sure string `json:"sure"`
	// ToHour: the wallet typically holds under an hour and most of these
	// buys have prices only to the hour, so Sure is never "likely"
	ToHour bool `json:"to_hour,omitempty"`
}

// Habits are patterns in the wallet's own sold buys.
type Habits struct {
	Wins        int   `json:"wins"`
	Losses      int   `json:"losses"`
	WinHoldSec  int64 `json:"win_hold_s"`  // median hold of a buy sold at a profit
	LossHoldSec int64 `json:"loss_hold_s"` // median hold of a buy sold at a loss
	// UpThenLoss of UpOf buys with a price path were up after costs at some
	// point in their first 24 hours (before the sale) and then sold at a loss.
	UpThenLoss int `json:"up_then_loss"`
	UpOf       int `json:"up_of"`
	// GivenBack is the share of the gains at the peak (first 24 hours, before
	// the sale) that was not kept at the sale; nil with no gain at a peak.
	GivenBack *float64 `json:"given_back"`
}

// ExitReport is "What exit would have suited you".
type ExitReport struct {
	// Buys is how many sold buys have a price path; ActualSOL is what they
	// made or lost as they were sold.
	Buys      int          `json:"buys"`
	ActualSOL float64      `json:"actual_sol"`
	Exits     []ExitResult `json:"exits"`
	Best      string       `json:"best"` // the key of the exit with the best result, "" with no buys
	// Waiting is sold buys without a price path yet (their 24 hours are not
	// over, their prices are still to be fetched, or their pool had no trade
	// to price them).
	Waiting int `json:"waiting"`
	// ToHour is how many of Buys are priced only to the hour.
	ToHour int `json:"to_hour"`
	// NoPrices is sold buys whose token has no prices to compare (no SOL
	// pool, or no trade in their 24 hours): left out, not waiting.
	NoPrices int `json:"no_prices"`
	// ToDay is how many of Buys are priced only to the day.
	ToDay  int    `json:"to_day"`
	Habits Habits `json:"habits"`
}

// MinExitBuys is the fewest sold buys with a price path for the exits to
// be compared.
const MinExitBuys = 5

// ExitsOf replays every exit over the closed trips that have a price path.
func ExitsOf(trips []Trip) ExitReport {
	var r ExitReport
	var with []Trip
	for _, t := range trips {
		switch {
		case t.Exits != nil:
			with = append(with, t)
		case t.NoPrices:
			r.NoPrices++
		default:
			r.Waiting++
		}
	}
	r.Buys = len(with)
	for _, t := range with {
		r.ActualSOL += t.ResultSOL
		if t.ToHour {
			r.ToHour++
		}
		if t.ToDay {
			r.ToDay++
		}
	}
	// a wallet that typically holds under an hour, compared mostly on prices
	// known only to the hour, gives an answer Tare can't call likely: the
	// hour hides the moves that decide its sales
	holds := make([]int64, 0, len(with))
	for _, t := range with {
		holds = append(holds, t.HoldSec)
	}
	quick := len(holds) > 0 && median64(holds) < 3600
	bestV, bestN := math.Inf(-1), 0
	for _, x := range Exits {
		e := ExitResult{Key: x.Key, Label: x.Label}
		d := make([]float64, 0, len(with))
		hourOnly := 0
		for _, t := range with {
			v, ok := t.Exits[x.Key]
			if !ok {
				continue
			}
			if t.ToHour {
				hourOnly++
			}
			e.Buys++
			e.SOL += v
			e.ActualSOL += t.ResultSOL
			d = append(d, v-t.ResultSOL)
		}
		e.DiffSOL = e.SOL - e.ActualSOL
		e.Lo, e.Hi = sumRange(d)
		e.Sure = "cant_tell"
		e.ToHour = quick && 2*hourOnly > e.Buys
		if len(d) >= MinExitBuys && (e.Lo > 0 || e.Hi < 0) && !(quick && 2*hourOnly > e.Buys) {
			e.Sure = "likely"
		}
		e.SOL, e.ActualSOL, e.DiffSOL, e.Lo, e.Hi = round9(e.SOL), round9(e.ActualSOL), round9(e.DiffSOL), round9(e.Lo), round9(e.Hi)
		// the best: the most gained over what was done, among the exits
		// replayed on enough buys (on any, when none is)
		enough := min(e.Buys, MinExitBuys)
		if e.Buys > 0 && (enough > bestN || enough == bestN && e.DiffSOL > bestV) {
			bestV, bestN, r.Best = e.DiffSOL, enough, x.Key
		}
		r.Exits = append(r.Exits, e)
	}
	r.ActualSOL = round9(r.ActualSOL)
	r.Habits = habitsOf(trips)
	return r
}

// sumRange is the 95% range of a sum of differences, from their spread.
func sumRange(d []float64) (float64, float64) {
	n := len(d)
	var sum float64
	for _, x := range d {
		sum += x
	}
	if n < 2 {
		return sum, sum
	}
	mean := sum / float64(n)
	var ss float64
	for _, x := range d {
		ss += (x - mean) * (x - mean)
	}
	half := 1.96 * math.Sqrt(ss/float64(n-1)) * math.Sqrt(float64(n))
	return sum - half, sum + half
}

func habitsOf(trips []Trip) Habits {
	var h Habits
	var win, loss []int64
	var peak, kept float64
	for _, t := range trips {
		if t.Win() {
			win = append(win, t.HoldSec)
		} else {
			loss = append(loss, t.HoldSec)
		}
		if t.PeakSOL == nil {
			continue
		}
		h.UpOf++
		g := *t.PeakSOL
		if g <= 0 {
			continue
		}
		if t.ResultSOL < 0 {
			h.UpThenLoss++
		}
		peak += g
		kept += math.Min(g, math.Max(0, t.ResultSOL))
	}
	h.Wins, h.Losses = len(win), len(loss)
	h.WinHoldSec, h.LossHoldSec = median64(win), median64(loss)
	if peak > 0 {
		v := math.Round((1-kept/peak)*1000) / 1000
		h.GivenBack = &v
	}
	return h
}

func median64(v []int64) int64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]int64(nil), v...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	if n := len(s); n%2 == 1 {
		return s[n/2]
	} else {
		return (s[n/2-1] + s[n/2]) / 2
	}
}
