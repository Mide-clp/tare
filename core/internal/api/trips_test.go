package api

import (
	"math"
	"testing"
)

// T1: every trade lands in exactly one place (a closed trade, a token still
// held, or a token left out), and a token sold in full in one go has the
// same result on Your wallet and as a closed trade.
func TestTripsAccountForEveryTrade(t *testing.T) {
	e := setup(t)
	a := e.person(t)
	wl := a.add(e.world.Wallet)
	var out struct {
		Trades int `json:"trades"`
		Totals struct {
			Closed    int     `json:"closed"`
			ResultSOL float64 `json:"result_sol"`
		} `json:"totals"`
		Closed []struct {
			Mint       string   `json:"mint"`
			ResultSOL  float64  `json:"result_sol"`
			HoldS      int64    `json:"hold_s"`
			Signatures []string `json:"signatures"`
		} `json:"closed"`
		Open    []struct{ Buys, Sells int } `json:"open"`
		Unknown []struct{ Trades int }      `json:"unknown"`
	}
	a.get("/api/wallets/"+wl.Token+"/trips", &out)
	n, sum := 0, 0.0
	trips := map[string]int{}
	for _, c := range out.Closed {
		n += len(c.Signatures)
		sum += c.ResultSOL
		trips[c.Mint]++
		if c.HoldS < 0 {
			t.Errorf("negative hold %+v", c)
		}
	}
	for _, o := range out.Open {
		n += o.Buys + o.Sells
	}
	for _, u := range out.Unknown {
		n += u.Trades
	}
	t.Logf("%d trades: %d closed, %d open, %d left out; result %.4f SOL", out.Trades, len(out.Closed), len(out.Open), len(out.Unknown), out.Totals.ResultSOL)
	if n != out.Trades || out.Trades == 0 {
		t.Fatalf("trades placed %d of %d", n, out.Trades)
	}
	if math.Abs(sum-out.Totals.ResultSOL) > 1e-6 || out.Totals.Closed != len(out.Closed) {
		t.Fatalf("totals %+v, sum %.6f", out.Totals, sum)
	}
	var s struct {
		PnL []struct {
			Mint      string   `json:"mint"`
			State     string   `json:"state"`
			ResultSOL *float64 `json:"result_sol"`
		} `json:"pnl_by_token"`
	}
	a.get("/api/wallets/"+wl.Token+"/summary", &s)
	for _, p := range s.PnL {
		if p.State != "closed" || p.ResultSOL == nil || trips[p.Mint] != 1 {
			continue
		}
		for _, c := range out.Closed {
			if c.Mint == p.Mint && math.Abs(c.ResultSOL-*p.ResultSOL) > 1e-6 {
				t.Errorf("%s: trip %.6f, Your wallet %.6f", p.Mint, c.ResultSOL, *p.ResultSOL)
			}
		}
	}
}
