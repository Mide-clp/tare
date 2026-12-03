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
			} `json:"all"`
		} `json:"money"`
		Totals struct {
			CostSOL    float64 `json:"cost_sol"`
			CostSOLAll float64 `json:"cost_sol_all"`
		} `json:"totals"`
		PnL []struct {
			State     string   `json:"state"`
			InMoney   bool     `json:"in_money"`
			ResultSOL float64  `json:"result_sol"`
			CostSOL   *float64 `json:"cost_sol"`
		} `json:"pnl_by_token"`
	}
	a.get("/api/wallets/"+wl.Token+"/summary", &out)
	var sumResult, sumCost, sumClosed float64
	for _, p := range out.PnL {
		if p.State == "inherited" && p.InMoney {
			t.Errorf("a token that arrived by transfer counts in the result")
		}
		if p.InMoney || p.State == "other" {
			sumResult += p.ResultSOL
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
	if !near(sumResult, m.NetSOL) {
		t.Errorf("tokens add to %.6f, headline %.6f", sumResult, m.NetSOL)
	}
	if !near(sumCost, m.CostSOLAll) || !near(m.CostSOLAll, out.Totals.CostSOL) || !near(out.Totals.CostSOLAll, out.Totals.CostSOL) {
		t.Errorf("costs: tokens %.6f, all %.6f, totals %.6f", sumCost, m.CostSOLAll, out.Totals.CostSOL)
	}
	if !near(sumClosed, m.CostSOLClosed) || m.CostSOLClosed > m.CostSOLAll {
		t.Errorf("closed costs: tokens %.6f, named %.6f", sumClosed, m.CostSOLClosed)
	}
}
