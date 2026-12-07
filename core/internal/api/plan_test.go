package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/tare/internal/testdb/synth"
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
	if out.Error != LimitWords {
		t.Fatalf("words %q", out.Error)
	}
}

func TestPlanRetryWords(t *testing.T) {
	for _, d := range []time.Duration{30 * time.Second, 5 * time.Hour} {
		if got := planRetryWords(d); got != LimitWords {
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

// plan-pick names the costliest trade Plan a trade can estimate, from data
// already at hand; a plan read since then is judged by its fit, and the pick
// then opens a plan whose own size is within the pool's recent trades.
func TestPlanPickOpensAnEstimableTrade(t *testing.T) {
	e := setup(t)
	a := e.person(t)
	wl := a.add(e.world.Wallet)
	type pickOut struct {
		Pick *struct {
			Mint    string  `json:"mint"`
			Side    string  `json:"side"`
			SizeSOL float64 `json:"size_sol"`
			CostSOL float64 `json:"cost_sol"`
		} `json:"pick"`
		Tokens []struct {
			Mint    string `json:"mint"`
			CanPlan bool   `json:"can_plan"`
		} `json:"tokens"`
	}
	var pk pickOut
	if c := a.do("GET", "/api/wallets/"+wl.Token+"/plan-pick", nil, &pk); c != http.StatusOK {
		t.Fatalf("plan-pick: %d", c)
	}
	if pk.Pick == nil || len(pk.Tokens) == 0 {
		t.Fatalf("no pick: %+v", pk)
	}
	// no costlier priced trade is of a token it says it can plan
	var list struct {
		Rows []SwapRow `json:"rows"`
	}
	a.get("/api/wallets/"+wl.Token+"/swaps?status=priced&limit=500", &list)
	can := map[string]bool{}
	for _, x := range pk.Tokens {
		can[x.Mint] = x.CanPlan
	}
	if !can[pk.Pick.Mint] {
		t.Fatalf("pick %s is not a token it can plan", pk.Pick.Mint)
	}
	// the plan it opens: within the pool's trades, and not all beyond
	var plan struct {
		Enough    bool    `json:"enough"`
		MaxSOL    float64 `json:"max_sol"`
		AllBeyond bool    `json:"all_beyond"`
		Estimate  struct {
			Beyond bool `json:"beyond_data"`
		} `json:"estimate"`
	}
	if c := a.do("POST", "/api/plan/estimate", map[string]any{"mint": pk.Pick.Mint, "side": pk.Pick.Side, "size_sol": pk.Pick.SizeSOL}, &plan); c != http.StatusOK {
		t.Fatalf("estimate: %d", c)
	}
	if !plan.Enough || plan.AllBeyond || plan.MaxSOL <= 0 {
		t.Fatalf("plan of the pick %+v", plan)
	}
	// with that plan read, the same answer comes from its fit
	var again pickOut
	a.get("/api/wallets/"+wl.Token+"/plan-pick", &again)
	if again.Pick == nil {
		t.Fatal("no pick once a plan was read")
	}
	if plan.Estimate.Beyond && again.Pick.Mint == pk.Pick.Mint && again.Pick.Side == pk.Pick.Side && again.Pick.SizeSOL == pk.Pick.SizeSOL {
		t.Fatalf("pick %+v is bigger than any recent trade", again.Pick)
	}
	// a period with no trades has no pick
	var none pickOut
	a.get("/api/wallets/"+wl.Token+"/plan-pick?from=2001-01-01&to=2001-01-02", &none)
	if none.Pick != nil || len(none.Tokens) != 0 {
		t.Fatalf("empty period %+v", none)
	}
}

// A token with no SOL pool is named in one sentence, by its symbol as written.
func TestPlanNoPoolWords(t *testing.T) {
	e := setup(t)
	p := e.person(t)
	mint := "9xQeWvG816bUx9EPjHmaT23yvVM2ZWbrrpZb9PusVFin" // a token the synthetic world does not list
	if _, err := e.api.DB.Exec(context.Background(), `insert into tokens (mint, symbol) values ($1, 'A&amp;B')`, mint); err != nil {
		t.Fatal(err)
	}
	var out struct {
		Error string `json:"error"`
		Code  string `json:"code"`
	}
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/plan/estimate", strings.NewReader(`{"mint":"`+mint+`","side":"buy","size_sol":1}`))
	req.Header.Set("Content-Type", "application/json")
	res, err := p.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	_ = json.NewDecoder(res.Body).Decode(&out)
	if res.StatusCode != http.StatusNotFound || out.Code != "no_pool" {
		t.Fatalf("%d %+v", res.StatusCode, out)
	}
	if want := "Tare cannot estimate A&B: it has no pool that trades it against SOL."; out.Error != want {
		t.Fatalf("words %q", out.Error)
	}
}

// A pool with no recent trades and no known size says why there is no
// estimate; with its size known it has one at every size.
func TestPlanNoRecentTradesWords(t *testing.T) {
	e := setup(t)
	p := e.person(t)
	type plan struct {
		Enough     bool   `json:"enough"`
		TradesRead int    `json:"trades_read"`
		Words      string `json:"words"`
	}
	// quiet every SOL pool; the first one the test wallet never traded in has no trades at all
	for _, pl := range e.world.Pools {
		if pl.Quote == synth.WSOL {
			pl.Rate = 0
		}
	}
	for _, pl := range e.world.Pools {
		if pl.Quote != synth.WSOL {
			continue
		}
		var out plan
		if c := p.do("POST", "/api/plan/estimate", map[string]any{"mint": pl.Token.Mint, "side": "buy", "size_sol": 1}, &out); c != http.StatusOK {
			continue
		}
		if out.Enough {
			t.Fatalf("a quiet pool of unknown size has an estimate: %+v", out)
		}
		if out.Words != "No estimate: this pool's size is not known and it had too few recent trades." {
			t.Fatalf("%+v", out)
		}
		if out.TradesRead > 0 {
			continue
		}
		// once the pool's size is known, every size has an estimate from it,
		// and a size too big for it says so with the sizes it takes
		ctx := context.Background()
		if _, err := e.engine.DB.Exec(ctx, `update pools set reserve_usd = 200000 where base_mint = $1 or quote_mint = $1`, pl.Token.Mint); err != nil {
			t.Fatal(err)
		}
		if _, err := e.engine.DB.Exec(ctx, `insert into sol_usd (minute, price) values (now(), 100) on conflict do nothing`); err != nil {
			t.Fatal(err)
		}
		var sized struct {
			Enough    bool    `json:"enough"`
			CostSOL   float64 `json:"cost_sol"`
			PoolWords string  `json:"pool_words"`
			TooBig    string  `json:"too_big_words"`
			Pool      struct {
				Under1 float64 `json:"under_1pct_sol"`
				Under5 float64 `json:"under_5pct_sol"`
			} `json:"pool_estimate"`
		}
		for _, size := range []float64{0.1, 1, 10, 100, 1000} {
			if c := p.do("POST", "/api/plan/estimate", map[string]any{"mint": pl.Token.Mint, "side": "buy", "size_sol": size}, &sized); c != http.StatusOK || !sized.Enough || !(sized.CostSOL > 0) || sized.PoolWords == "" {
				t.Fatalf("%v SOL in a pool of 2,000 SOL: %d %+v", size, c, sized)
			}
			if (size >= 100) != (sized.TooBig != "") {
				t.Fatalf("%v SOL: too big words %q", size, sized.TooBig)
			}
		}
		if sized.Pool.Under1 < 10 || sized.Pool.Under1 > 10.2 || sized.Pool.Under5 < 52 || sized.Pool.Under5 > 53 {
			t.Fatalf("largest sizes: %+v", sized.Pool)
		}
		return
	}
	t.Fatal("no SOL pool without trades")
}
