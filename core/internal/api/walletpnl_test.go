package api

import (
	"math"
	"testing"
)

// The wallet's profit and loss adds up: on sales plus on what is held makes
// the total, each token's two parts make its total, and the tokens add up to
// the headline. The day-by-day line ends on the headline.
func TestWalletPnLAddsUp(t *testing.T) {
	e := setup(t)
	p := e.person(t)
	wl := p.add(e.world.Wallet)
	var out struct {
		Totals struct {
			Realised   float64 `json:"realised_sol"`
			Unrealised float64 `json:"unrealised_sol"`
			Total      float64 `json:"total_sol"`
			Trades     int     `json:"trades"`
		} `json:"totals"`
		Tokens []struct {
			Mint       string   `json:"mint"`
			Realised   float64  `json:"realised_sol"`
			Unrealised *float64 `json:"unrealised_sol"`
			Total      float64  `json:"total_sol"`
		} `json:"tokens"`
		Days []struct {
			Total float64 `json:"total_sol"`
		} `json:"by_day"`
	}
	p.get("/api/wallets/"+wl.Token+"/pnl", &out)
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-6 }
	if len(out.Tokens) == 0 || out.Totals.Trades == 0 {
		t.Fatalf("no tokens: %+v", out.Totals)
	}
	if !near(out.Totals.Realised+out.Totals.Unrealised, out.Totals.Total) {
		t.Fatalf("parts %v + %v, total %v", out.Totals.Realised, out.Totals.Unrealised, out.Totals.Total)
	}
	sum := 0.0
	for _, x := range out.Tokens {
		u := 0.0
		if x.Unrealised != nil {
			u = *x.Unrealised
		}
		if !near(x.Realised+u, x.Total) {
			t.Fatalf("token %s: %v + %v, total %v", x.Mint[:4], x.Realised, u, x.Total)
		}
		sum += x.Total
	}
	if !near(sum, out.Totals.Total) {
		t.Fatalf("tokens %v, headline %v", sum, out.Totals.Total)
	}
	if n := len(out.Days); n == 0 || !near(out.Days[n-1].Total, out.Totals.Total) {
		t.Fatalf("the line does not end on the headline")
	}
}
