package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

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
		Venue    string `json:"venue"`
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
	if out.Venue == "" {
		t.Errorf("no venue")
	}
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
	// replay mode answers from recorded trades: see fixture's TestNewestSetReplays
}

func TestPlanLimitHasItsOwnWords(t *testing.T) {
	e := setup(t)
	p := e.person(t)
	var mint string
	for _, pl := range e.world.Pools {
		if pl.Quote == synth.WSOL && pl.Rate >= 1 {
			mint = pl.Token.Mint
			break
		}
	}
	body := map[string]any{"mint": mint, "side": "buy", "size_sol": 1}
	for i := 0; i < VisitorPlanLimits[0].N; i++ {
		if c := p.do("POST", "/api/plan/estimate", body, nil); c != http.StatusOK {
			t.Fatalf("plan %d: %d", i, c)
		}
	}
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/plan/estimate", strings.NewReader(`{"mint":"`+mint+`","side":"buy","size_sol":1}`))
	req.Header.Set("Content-Type", "application/json")
	res, err := p.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out struct {
		Error      string `json:"error"`
		Code       string `json:"code"`
		RetryAfter int    `json:"retry_after_s"`
	}
	_ = json.NewDecoder(res.Body).Decode(&out)
	if res.StatusCode != http.StatusTooManyRequests || out.Code != "rate_limited" || out.RetryAfter <= 0 {
		t.Fatalf("%d %+v", res.StatusCode, out)
	}
	if !strings.HasPrefix(out.Error, "You have planned as many trades as this hour allows. Try again in ") || strings.Contains(out.Error, "report") {
		t.Fatalf("words %q", out.Error)
	}
}

func TestPlanRetryWords(t *testing.T) {
	for d, want := range map[time.Duration]string{
		30 * time.Second:                "You have planned as many trades as this hour allows. Try again in 1 minute.",
		10 * time.Minute:                "You have planned as many trades as this hour allows. Try again in 10 minutes.",
		59*time.Minute + 30*time.Second: "You have planned as many trades as this hour allows. Try again in 60 minutes.",
		5 * time.Hour:                   "You have planned as many trades as today allows. Try again in 5 hours.",
	} {
		if got := planRetryWords(d); got != want {
			t.Errorf("%v: %q", d, got)
		}
	}
}

func TestDexName(t *testing.T) {
	for id, want := range map[string]string{"raydium-clmm": "Raydium CLMM", "pump-fun": "pump.fun", "stonkfun": "Stonkfun", "new-dex": "New dex", "": ""} {
		if got := dexName(id); got != want {
			t.Errorf("%q: %q", id, got)
		}
	}
}
