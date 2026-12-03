package api

import (
	"net/http"
	"testing"

	"github.com/mide-clp/tare/internal/synth"
)

func TestSizePlanner(t *testing.T) {
	e := setup(t)
	p := e.person(t)
	var mint string
	for _, pl := range e.world.Pools {
		if pl.Quote == synth.WSOL && pl.Rate >= 1 {
			mint = pl.Token.Mint
			break
		}
	}
	if mint == "" {
		t.Fatal("no busy SOL pool in the synthetic world")
	}
	var out struct {
		Enough   bool   `json:"enough"`
		Trades   int    `json:"trades"`
		Partial  bool   `json:"partial"`
		Pool     string `json:"pool"`
		Words    string `json:"words"`
		Estimate struct {
			CostBps float64 `json:"cost_bps"`
			LowBps  float64 `json:"low_bps"`
			HighBps float64 `json:"high_bps"`
		} `json:"estimate"`
		Sizes []struct {
			SizeSOL float64 `json:"size_sol"`
			CostBps float64 `json:"cost_bps"`
		} `json:"sizes"`
	}
	if c := p.do("POST", "/api/plan/estimate", map[string]any{"mint": mint, "side": "buy", "size_sol": 5}, &out); c != http.StatusOK {
		t.Fatalf("estimate: %d", c)
	}
	t.Logf("pool %s: %d trades, partial %v, 5 SOL buy %.1f bps (%.1f to %.1f)", out.Pool[:6], out.Trades, out.Partial,
		out.Estimate.CostBps, out.Estimate.LowBps, out.Estimate.HighBps)
	if !out.Enough {
		t.Fatalf("not enough trades: %d (%s)", out.Trades, out.Words)
	}
	if !(out.Estimate.LowBps <= out.Estimate.CostBps && out.Estimate.CostBps <= out.Estimate.HighBps) || out.Trades < 10 {
		t.Fatalf("estimate %+v from %d trades", out.Estimate, out.Trades)
	}
	var split struct {
		Split struct {
			CostSOL float64 `json:"cost_sol"`
			Saves   float64 `json:"saves_sol"`
		} `json:"split"`
		CostSOL float64 `json:"cost_sol"`
	}
	p.do("POST", "/api/plan/estimate", map[string]any{"mint": mint, "side": "buy", "size_sol": 5}, &split)
	if split.CostSOL <= 0 || split.Split.CostSOL > split.CostSOL || split.Split.Saves < 0 {
		t.Errorf("split %+v", split)
	}
	if len(out.Sizes) != 5 {
		t.Fatalf("%d sizes", len(out.Sizes))
	}
	for i := 1; i < len(out.Sizes); i++ {
		if out.Sizes[i].CostBps < out.Sizes[i-1].CostBps {
			t.Fatalf("a larger size costs less: %+v", out.Sizes)
		}
	}
	if c := p.do("POST", "/api/plan/estimate", map[string]any{"mint": mint, "side": "hold", "size_sol": 5}, nil); c != http.StatusBadRequest {
		t.Errorf("bad side: %d", c)
	}
	if c := p.do("POST", "/api/plan/estimate", map[string]any{"mint": mint, "side": "sell", "size_sol": -1}, nil); c != http.StatusBadRequest {
		t.Errorf("bad size: %d", c)
	}
	e.api.Info.Mode = "replay"
	if c := p.do("POST", "/api/plan/estimate", map[string]any{"mint": mint, "side": "buy", "size_sol": 5}, nil); c != http.StatusConflict {
		t.Errorf("replay: %d", c)
	}
}
