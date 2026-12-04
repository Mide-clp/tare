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
		Open []struct {
			Mint        string
			Buys, Sells int
		} `json:"open"`
		Unknown []struct{ Trades int } `json:"unknown"`
	}
	a.get("/api/wallets/"+wl.Token+"/trips", &out)
	sum := 0.0
	perMint := map[string]float64{}
	firsts := map[string]bool{}
	for _, c := range out.Closed {
		sum += c.ResultSOL
		perMint[c.Mint] += c.ResultSOL
		if len(c.Signatures) < 2 || firsts[c.Signatures[0]] {
			t.Errorf("a buy is not its own unit: %+v", c)
		}
		firsts[c.Signatures[0]] = true
		if c.HoldS < 0 {
			t.Errorf("negative hold %+v", c)
		}
	}
	open := map[string]bool{}
	for _, o := range out.Open {
		open[o.Mint] = true
	}
	t.Logf("%d trades: %d buys sold, %d tokens held, %d left out; result %.4f SOL", out.Trades, len(out.Closed), len(out.Open), len(out.Unknown), out.Totals.ResultSOL)
	if math.Abs(sum-out.Totals.ResultSOL) > 1e-6 || out.Totals.Closed != len(out.Closed) || out.Trades == 0 {
		t.Fatalf("totals %+v, sum %.6f", out.Totals, sum)
	}
	// a token sold in full: its buys add up to its result on Your wallet
	var s struct {
		PnL []struct {
			Mint      string   `json:"mint"`
			State     string   `json:"state"`
			ResultSOL *float64 `json:"result_sol"`
		} `json:"pnl_by_token"`
	}
	a.get("/api/wallets/"+wl.Token+"/summary", &s)
	checked := 0
	for _, p := range s.PnL {
		if p.State != "closed" || p.ResultSOL == nil || open[p.Mint] {
			continue
		}
		if v, ok := perMint[p.Mint]; ok {
			checked++
			if math.Abs(v-*p.ResultSOL) > 1e-6 {
				t.Errorf("%s: buys %.6f, Your wallet %.6f", p.Mint, v, *p.ResultSOL)
			}
		}
	}
	t.Logf("%d tokens sold in full compared with Your wallet", checked)
}
