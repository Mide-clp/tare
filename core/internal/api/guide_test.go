package api

import (
	"math"
	"net/http"
	"testing"
)

// The Guide follows one priced trade of the report, gives the report's cost
// total as the costs view does, and estimates the trade again without using
// the visitor's plan allowance.
func TestGuideLiveTracesATrade(t *testing.T) {
	e := setup(t)
	a := e.person(t)
	wl := a.add(e.world.Wallet)
	type traced struct {
		Signature string   `json:"signature"`
		Mint      string   `json:"mint"`
		Side      string   `json:"side"`
		SizeSOL   float64  `json:"size_sol"`
		CostBps   *float64 `json:"cost_bps"`
		ImpactBps *float64 `json:"impact_bps"`
		TimingBps *float64 `json:"timing_bps"`
		FeesBps   *float64 `json:"fees_bps"`
		Grade     *string  `json:"grade"`
	}
	var gl struct {
		Trade   *traced  `json:"trade"`
		CostSOL *float64 `json:"cost_sol"`
		Next    *struct {
			Mint         string  `json:"mint"`
			SizeSOL      float64 `json:"size_sol"`
			CostSOL      float64 `json:"cost_sol"`
			SplitCostSOL float64 `json:"split_cost_sol"`
		} `json:"next"`
	}
	var costs struct {
		Totals costTotals `json:"totals"`
	}
	// more Guide visits than the visitor may plan in an hour
	for i := 0; i <= VisitorPlanLimits[0].N; i++ {
		a.get("/api/guide/live?wallet="+wl.Token, &gl)
	}
	a.get("/api/wallets/"+wl.Token+"/costs", &costs)
	if gl.CostSOL == nil || math.Abs(*gl.CostSOL-costs.Totals.CostSOL) > 1e-9 {
		t.Fatalf("cost %v, costs view %v", gl.CostSOL, costs.Totals.CostSOL)
	}
	x := gl.Trade
	if x == nil || x.Signature == "" || x.SizeSOL <= 0 || x.CostBps == nil || x.ImpactBps == nil || x.TimingBps == nil || x.FeesBps == nil || x.Grade == nil {
		t.Fatalf("trade %+v", x)
	}
	// no priced, unjoined swap beats it on the stated order
	var list struct {
		Rows []SwapRow `json:"rows"`
	}
	a.get("/api/wallets/"+wl.Token+"/swaps?status=priced&limit=500", &list)
	allPos := *x.ImpactBps > 0 && *x.TimingBps > 0 && *x.FeesBps > 0
	for _, y := range list.Rows {
		if y.Joined || y.SizeSOL == nil || y.CostBps == nil || y.ImpactBps == nil || y.TimingBps == nil || y.FeesBps == nil {
			continue
		}
		if !allPos && *y.ImpactBps > 0 && *y.TimingBps > 0 && *y.FeesBps > 0 {
			t.Fatalf("%s has all three parts as costs, the traced trade does not", y.Signature)
		}
	}
	t.Logf("traced %s %.3f SOL, %v bps (grade %s), all parts costs %v", x.Side, x.SizeSOL, *x.CostBps, *x.Grade, allPos)
	if gl.Next == nil {
		t.Fatal("no estimate for the traced trade")
	}
	{
		if gl.Next.Mint != x.Mint || gl.Next.SizeSOL != x.SizeSOL || gl.Next.CostSOL <= 0 || gl.Next.SplitCostSOL > gl.Next.CostSOL {
			t.Fatalf("next %+v", gl.Next)
		}
	}
	// the Guide spent none of the visitor's plans
	if c := a.do("POST", "/api/plan/estimate", map[string]any{"mint": x.Mint, "side": x.Side, "size_sol": x.SizeSOL}, nil); c == http.StatusTooManyRequests {
		t.Fatal("the Guide used the plan allowance")
	}
}

func TestTracedTradeOrder(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	sol, notional := 100.0, 1000.0
	g := func(s string) *string { return &s }
	row := func(sig, side, grade string, size, imp, tim float64, joined bool) SwapRow {
		cost := 1.0
		return SwapRow{Signature: sig, Side: side, Grade: g(grade), SizeSOL: f(size), ImpactBps: f(imp), TimingBps: f(tim), FeesBps: f(5),
			CostBps: f(imp + tim + 5), Status: "priced", CostUSD: &cost, SolUSD: &sol, notionalUSD: &notional, Joined: joined}
	}
	rows := []SwapRow{
		row("big-joined", "sell", "A", 50, 10, 10, true),
		row("big-negative-timing", "sell", "A", 40, 10, -3, false),
		row("buy-b", "buy", "B", 30, 10, 10, false),
		row("sell-b", "sell", "B", 2, 10, 10, false),
		row("sell-b-larger", "sell", "B", 3, 10, 10, false),
	}
	if x, _ := tracedTrade(rows); x.Signature != "sell-b-larger" {
		t.Fatalf("picked %s", x.Signature)
	}
	rows = append(rows, row("buy-a", "buy", "A", 1, 10, 10, false))
	if x, _ := tracedTrade(rows); x.Signature != "buy-a" {
		t.Fatalf("picked %s", x.Signature)
	}
	if _, found := tracedTrade(rows[:1]); found {
		t.Fatal("a joined trade was traced")
	}
}
