package api

import (
	"math"
	"testing"
)

// The hand-off's data agreement: one result, named costs.
func TestMoneyFiguresAgree(t *testing.T) {
	e := setup(t)
	a := e.person(t)
	wl := a.add(e.world.Wallet)
	var out struct {
		Money struct {
			All struct {
				NetSOL        float64 `json:"net_sol"`
				CostSOLAll    float64 `json:"cost_sol_all"`
				CostSOLClosed float64 `json:"cost_sol_closed"`
				FailedSOL     float64 `json:"failed_sol"`
			} `json:"all"`
			Closed struct {
				NetSOL float64 `json:"net_sol"`
			} `json:"closed"`
		} `json:"money"`
		Totals struct {
			CostSOL    float64 `json:"cost_sol"`
			CostSOLAll float64 `json:"cost_sol_all"`
		} `json:"totals"`
		PnL []struct {
			State     string   `json:"state"`
			InMoney   bool     `json:"in_money"`
			ResultSOL *float64 `json:"result_sol"`
			CostSOL   *float64 `json:"cost_sol"`
		} `json:"pnl_by_token"`
	}
	a.get("/api/wallets/"+wl.Token+"/summary", &out)
	var sumResult, sumCost, sumClosed float64
	for _, p := range out.PnL {
		if p.State == "inherited" && p.InMoney {
			t.Errorf("a token that arrived by transfer counts in the result")
		}
		// only a token sold in full has a result (copy deck bugs 1 and 2)
		if (p.State == "closed") != (p.ResultSOL != nil) && p.InMoney {
			t.Errorf("token in state %s has result %v", p.State, p.ResultSOL)
		}
		if p.InMoney && p.ResultSOL != nil {
			sumResult += *p.ResultSOL
		}
		if p.CostSOL != nil {
			sumCost += *p.CostSOL
			if p.State == "closed" {
				sumClosed += *p.CostSOL
			}
		}
	}
	m := out.Money.All
	t.Logf("result %.4f SOL over %d tokens; costs all %.4f, closed %.4f", m.NetSOL, len(out.PnL), m.CostSOLAll, m.CostSOLClosed)
	near := func(x, y float64) bool { return math.Abs(x-y) < 1e-6 }
	if !near(sumResult, out.Money.Closed.NetSOL) {
		t.Errorf("tokens add to %.6f, headline %.6f", sumResult, out.Money.Closed.NetSOL)
	}
	// every token's cost plus the failed transactions, which belong to none
	if !near(sumCost+m.FailedSOL, m.CostSOLAll) || !near(m.CostSOLAll, out.Totals.CostSOL) || !near(out.Totals.CostSOLAll, out.Totals.CostSOL) {
		t.Errorf("costs: tokens %.6f, all %.6f, totals %.6f", sumCost, m.CostSOLAll, out.Totals.CostSOL)
	}
	if !near(sumClosed, m.CostSOLClosed) || m.CostSOLClosed > m.CostSOLAll {
		t.Errorf("closed costs: tokens %.6f, named %.6f", sumClosed, m.CostSOLClosed)
	}
}

// The summary's per-token trades, per-day swaps, costs and fees, and its
// volume and impact agree with its totals and with the costs view.
func TestSummaryCountsAgree(t *testing.T) {
	e := setup(t)
	a := e.person(t)
	wl := a.add(e.world.Wallet)
	w := "/api/wallets/" + wl.Token
	var sum struct {
		Totals struct {
			Swaps     int     `json:"swaps"`
			CostSOL   float64 `json:"cost_sol"`
			FeesSOL   float64 `json:"fees_sol"`
			VolumeSOL float64 `json:"volume_sol"`
			ImpactSOL float64 `json:"impact_sol"`
		} `json:"totals"`
		ByDay []struct {
			Day     string   `json:"day"`
			Swaps   *int     `json:"swaps"`
			CostSOL *float64 `json:"cost_sol"`
			FeesSOL *float64 `json:"fees_sol"`
		} `json:"by_day"`
		PnL []struct {
			State     string  `json:"state"`
			BoughtSOL float64 `json:"bought_sol"`
			SoldSOL   float64 `json:"sold_sol"`
			Trades    *int    `json:"trades"`
		} `json:"pnl_by_token"`
	}
	a.get(w+"/summary", &sum)
	var costs struct {
		Totals costTotals `json:"totals"`
	}
	a.get(w+"/costs", &costs)
	near := func(x, y float64) bool { return math.Abs(x-y) < 1e-6 }
	tt := sum.Totals
	if ct := costs.Totals; ct.PricedVolumeSOL <= 0 || ct.PricedVolumeSOL > ct.VolumeSOL+1e-9 {
		t.Errorf("priced volume %v of %v", ct.PricedVolumeSOL, ct.VolumeSOL)
	}
	if tt.VolumeSOL <= 0 || !near(tt.VolumeSOL, costs.Totals.VolumeSOL) || !near(tt.ImpactSOL, costs.Totals.ImpactSOL) {
		t.Errorf("volume %v impact %v; costs %v %v", tt.VolumeSOL, tt.ImpactSOL, costs.Totals.VolumeSOL, costs.Totals.ImpactSOL)
	}
	var swaps int
	var cost, fees float64
	for _, d := range sum.ByDay {
		if d.Swaps == nil || d.CostSOL == nil || d.FeesSOL == nil {
			t.Fatalf("day %s lacks swaps, cost or fees", d.Day)
		}
		swaps += *d.Swaps
		cost += *d.CostSOL
		fees += *d.FeesSOL
	}
	if swaps != tt.Swaps || !near(cost, tt.CostSOL) || !near(fees, tt.FeesSOL) {
		t.Errorf("days add to %d swaps, %.6f cost, %.6f fees; totals %d, %.6f, %.6f", swaps, cost, fees, tt.Swaps, tt.CostSOL, tt.FeesSOL)
	}
	trades := 0
	for _, p := range sum.PnL {
		if p.Trades == nil {
			t.Fatalf("token row lacks trades: %+v", p)
		}
		if (p.BoughtSOL > 0 || p.SoldSOL > 0) && *p.Trades == 0 {
			t.Errorf("a traded token shows 0 trades: %+v", p)
		}
		trades += *p.Trades
	}
	if trades == 0 || trades > tt.Swaps {
		t.Errorf("tokens add to %d trades of %d swaps", trades, tt.Swaps)
	}
}
