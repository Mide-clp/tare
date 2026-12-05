package exits

import (
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)

func at(min int) time.Time  { return t0.Add(time.Duration(min) * time.Minute) }
func pc(v float64) *float64 { return &v }

// buy and sell at a price in SOL per token
func buy(min int, tokens, price float64) Trade {
	return Trade{Signature: "b" + at(min).Format("1504"), At: at(min), Side: "buy", Tokens: tokens, SOL: tokens * price}
}
func sell(min int, tokens, price float64) Trade {
	return Trade{Signature: "s" + at(min).Format("1504"), At: at(min), Side: "sell", Tokens: tokens, SOL: tokens * price, CostBps: pc(120)}
}

// Check 1: steps over 100% are refused, with the sum shown.
func TestSumOver100Refused(t *testing.T) {
	steps := []Step{{AtMultiple: 2, Sell: SellShare, SharePct: pc(60)}, {AtMultiple: 3, Sell: SellShare, SharePct: pc(50)}}
	probs := Problems(steps)
	if len(probs) != 1 || !strings.Contains(probs[0], "110%") {
		t.Fatalf("problems %q", probs)
	}
	// a stake step counts 100 / its multiple: 66.7% at 1.5x, plus 40%
	probs = Problems([]Step{{AtMultiple: 1.5, Sell: SellStake}, {AtMultiple: 3, Sell: SellShare, SharePct: pc(40)}})
	if len(probs) != 1 || !strings.Contains(probs[0], "106.7%") {
		t.Fatalf("problems %q", probs)
	}
	if p := Problems(Example()); len(p) != 0 {
		t.Fatalf("the example breaks the rules: %q", p)
	}
	if p := Problems(nil); len(p) != 0 {
		t.Fatalf("no steps takes the plan off: %q", p)
	}
	nine := make([]Step, 9)
	for i := range nine {
		nine[i] = Step{AtMultiple: float64(2 + i), Sell: SellShare, SharePct: pc(5)}
	}
	if p := Problems(nine); len(p) != 1 || !strings.Contains(p[0], "at most 8 steps") {
		t.Fatalf("nine steps: %q", p)
	}
	if p := Problems([]Step{{AtMultiple: 3, Sell: SellShare, SharePct: pc(10)}, {AtMultiple: 2, Sell: SellShare, SharePct: pc(10)}}); len(p) != 1 {
		t.Fatalf("out of order: %q", p)
	}
}

// Check 2: a sell at 1.6x is matched to the 1.5x step and marked FILLED.
func TestSellAt16MatchesThe15Step(t *testing.T) {
	steps := []Step{{AtMultiple: 1.5, Sell: SellShare, SharePct: pc(50)}, {AtMultiple: 3, Sell: SellShare, SharePct: pc(50)}}
	r := Match(steps, []Trade{buy(0, 1000, 0.001), sell(30, 500, 0.0016)})
	if !r.Bought || r.AvgPriceSOL != 0.001 {
		t.Fatalf("avg %v", r.AvgPriceSOL)
	}
	s1, s2 := r.Steps[0], r.Steps[1]
	if s1.Status != Filled || s1.Sold == nil || s1.Sold.Multiple < 1.59 || s1.Sold.Multiple > 1.61 {
		t.Fatalf("step 1 %+v", s1)
	}
	if s1.LateMin == nil || *s1.LateMin != 0 || s1.Sold.CostBps == nil {
		t.Fatalf("step 1 late %v cost %v", s1.LateMin, s1.Sold.CostBps)
	}
	if s1.PlannedPriceSOL < 0.00149 || s1.PlannedPriceSOL > 0.00151 {
		t.Fatalf("planned price %v", s1.PlannedPriceSOL)
	}
	if s2.Status != Waiting {
		t.Fatalf("step 2 %+v", s2)
	}
	if r.Sells[0].Step != 1 || r.Count[Filled] != 1 || r.Count[Waiting] != 1 {
		t.Fatalf("sells %+v count %v", r.Sells, r.Count)
	}
}

// Check 3: a token sold before any step was reached reads SOLD EARLY.
func TestSoldBeforeAnyStepReadsSoldEarly(t *testing.T) {
	r := Match(Example(), []Trade{buy(0, 1000, 0.001), sell(10, 400, 0.0012), sell(20, 600, 0.0009)})
	for _, s := range r.Steps {
		if s.Status != SoldEarly {
			t.Fatalf("step %d: %s", s.N, s.Status)
		}
	}
	for _, s := range r.Sells {
		if s.Step != 0 || s.Off != "early" {
			t.Fatalf("sell %+v", s)
		}
	}
	if r.SoldOutAt == nil || r.Count[SoldEarly] != 2 {
		t.Fatalf("sold out %v, count %v", r.SoldOutAt, r.Count)
	}
}

// A step a trade passed, left without a sell once all was sold, is MISSED;
// a sell after every step is matched is "after"; late counts from the first
// trade at the step's price.
func TestMissedLateAndAfter(t *testing.T) {
	steps := []Step{{AtMultiple: 2, Sell: SellShare, SharePct: pc(30)}, {AtMultiple: 4, Sell: SellShare, SharePct: pc(30)}}
	r := Match(steps, []Trade{
		buy(0, 1000, 0.001),
		sell(10, 100, 0.0025), // 2.5x: step 1
		sell(70, 100, 0.0021), // 2.1x: step 2 is above, so early
		sell(90, 800, 0.0045), // 4.5x: step 2
	})
	if r.Steps[0].Status != Filled || r.Steps[1].Status != Filled || *r.Steps[1].LateMin != 0 {
		t.Fatalf("steps %+v", r.Steps)
	}
	if r.Sells[1].Off != "early" {
		t.Fatalf("sell 2 %+v", r.Sells[1])
	}
	r = Match(steps, []Trade{buy(0, 1000, 0.001), sell(10, 500, 0.005), sell(40, 500, 0.0011)})
	if r.Steps[0].Status != Filled || r.Steps[1].Status != Missed || *r.Steps[0].LateMin != 0 {
		t.Fatalf("missed: %+v", r.Steps)
	}
	// reached at minute 15 by a buy at 2.1x the average, sold at minute 45
	r = Match(steps[:1], []Trade{buy(0, 1000, 0.001), sell(10, 200, 0.0019), buy(15, 10, 0.0021), sell(45, 500, 0.0022), sell(50, 300, 0.0030)})
	if r.Steps[0].Status != Filled || r.Steps[0].LateMin == nil || *r.Steps[0].LateMin != 30 {
		t.Fatalf("late: %+v", r.Steps[0])
	}
	if r.Sells[2].Off != "after" {
		t.Fatalf("after: %+v", r.Sells[2])
	}
}

// Only the trades since the token was last bought with none held count.
func TestLatestBuyFromNothing(t *testing.T) {
	r := Match(Example(), []Trade{buy(0, 100, 0.01), sell(5, 100, 0.03), buy(60, 1000, 0.001), sell(70, 700, 0.0016)})
	if r.Buys != 1 || r.AvgPriceSOL != 0.001 || r.OpenedAt == nil || !r.OpenedAt.Equal(at(60)) {
		t.Fatalf("result %+v", r)
	}
	if r.Steps[0].Status != Filled || r.SoldOutAt != nil || r.HeldTokens != 300 {
		t.Fatalf("steps %+v held %v", r.Steps, r.HeldTokens)
	}
	if r := Match(Example(), []Trade{sell(5, 100, 0.03)}); r.Bought {
		t.Fatal("a sell with no buy has nothing to measure from")
	}
}

func TestDescribe(t *testing.T) {
	for _, c := range []struct {
		steps []Step
		want  string
	}{
		{Example(), "Take your stake back at 1.5×, then sell 25% at 3×."},
		{[]Step{{AtMultiple: 2, Sell: SellShare, SharePct: pc(25)}, {AtMultiple: 3, Sell: SellShare, SharePct: pc(25)}, {AtMultiple: 5, Sell: SellShare, SharePct: pc(50)}}, "Sell 25% at 2×, 25% at 3× and 50% at 5×."},
		{nil, "The plan was taken off."},
	} {
		if got := Describe(c.steps); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}
