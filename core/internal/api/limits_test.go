package api

import (
	"context"
	"testing"
)

type limitsResp struct {
	Limits struct {
		Version     int     `json:"version"`
		MaxTradeSOL float64 `json:"max_trade_sol"`
		MaxPoolPct  float64 `json:"max_pool_pct"`
	} `json:"limits"`
	Saved   bool `json:"saved"`
	Example bool `json:"example"`
	CanEdit bool `json:"can_edit"`
	History []struct {
		Version     int     `json:"version"`
		ReplacedAt  *string `json:"replaced_at"`
		CreatedAt   string  `json:"created_at"`
		MaxTradeSOL float64 `json:"max_trade_sol"`
	} `json:"history"`
	Readings []struct {
		Key     string   `json:"key"`
		Name    string   `json:"name"`
		Cap     float64  `json:"cap"`
		Value   *float64 `json:"value"`
		Over    bool     `json:"over"`
		Breaks  int      `json:"breaks"`
		Counted int      `json:"counted"`
	} `json:"readings"`
	Breaks []struct {
		Key       string  `json:"key"`
		Signature string  `json:"signature"`
		Value     float64 `json:"value"`
		Cap       float64 `json:"cap"`
	} `json:"breaks"`
	Trades int `json:"trades"`
}

// Your limits through the routes: a wallet starts on the example limits, unsaved;
// saving makes a new version and keeps the old one with its dates (check
// 2); the trades over a limit are listed with the limit each broke, and a
// largest trade over the limit reads over with both figures (checks 1 and
// 3); only someone who added the wallet may save.
func TestLimitsVersionedReadAndGuarded(t *testing.T) {
	e := setup(t)
	a := e.person(t)
	wl := a.add(e.world.Wallet)
	path := "/api/wallets/" + wl.Token + "/limits"

	var lr limitsResp
	a.get(path, &lr)
	if lr.Saved || lr.Example || !lr.CanEdit || lr.Limits.Version != 0 || lr.Limits.MaxTradeSOL != 10 || len(lr.History) != 0 || len(lr.Readings) != 4 || lr.Trades == 0 {
		t.Fatalf("start %+v", lr)
	}
	largest := lr.Readings[0]
	if largest.Key != "largest_trade" || largest.Name != "Largest trade" || largest.Value == nil || largest.Counted == 0 {
		t.Fatalf("largest %+v", largest)
	}

	// broken rules are refused, with the words
	var refused struct {
		Error    string   `json:"error"`
		Problems []string `json:"problems"`
	}
	if c := rawDo(a, "PUT", path, map[string]any{"max_trade_sol": 0, "max_pool_pct": 2, "daily_loss_sol": 5, "max_impact_pct": 3}, &refused); c != 422 || refused.Error != "Largest trade must be above 0 SOL." {
		t.Fatalf("refused %d %+v", c, refused)
	}

	// version 1, then version 2: a largest trade just under the wallet's own
	// largest, so that trade reads over with both figures
	if c := a.do("PUT", path, map[string]any{"max_trade_sol": 20, "max_pool_pct": 2, "daily_loss_sol": 5, "max_impact_pct": 3}, &lr); c != 200 || !lr.Saved || lr.Limits.Version != 1 {
		t.Fatalf("save 1: %d %+v", c, lr.Limits)
	}
	cap := *largest.Value * 0.9
	if c := a.do("PUT", path, map[string]any{"max_trade_sol": cap, "max_pool_pct": 100, "daily_loss_sol": 100000, "max_impact_pct": 100}, &lr); c != 200 {
		t.Fatalf("save 2: %d", c)
	}
	if lr.Limits.Version != 2 || len(lr.History) != 2 || lr.History[0].Version != 2 || lr.History[0].ReplacedAt != nil ||
		lr.History[1].Version != 1 || lr.History[1].ReplacedAt == nil || lr.History[1].MaxTradeSOL != 20 {
		t.Fatalf("versions %+v", lr.History)
	}
	var n int
	if err := e.api.DB.QueryRow(context.Background(), `select count(*) from wallet_limits where replaced_at is null`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("in force %d %v", n, err)
	}
	rd := lr.Readings[0]
	if !rd.Over || rd.Cap != cap || *rd.Value != *largest.Value || rd.Breaks == 0 {
		t.Fatalf("over %+v", rd)
	}
	sizeBreaks := 0
	for _, b := range lr.Breaks {
		if b.Key == "largest_trade" {
			sizeBreaks++
			if b.Value <= b.Cap || b.Cap != cap || b.Signature == "" {
				t.Fatalf("break %+v", b)
			}
		}
	}
	if sizeBreaks != rd.Breaks {
		t.Fatalf("breaks listed %d, counted %d", sizeBreaks, rd.Breaks)
	}

	// someone else, who never added this wallet, may not save
	b := e.person(t)
	if c := b.do("PUT", path, map[string]any{"max_trade_sol": 5, "max_pool_pct": 2, "daily_loss_sol": 5, "max_impact_pct": 3}, nil); c != 404 && c != 403 {
		t.Fatalf("stranger: %d", c)
	}
}

// The hosted read-only copy refuses a change of limits.
func TestLimitsRefusedInPublicMode(t *testing.T) {
	e := setup(t)
	a := e.person(t)
	wl := a.add(e.world.Wallet)
	e.api.Info.PublicMode = true
	var no struct{ Code string }
	if c := rawDo(a, "PUT", "/api/wallets/"+wl.Token+"/limits", map[string]any{"max_trade_sol": 5, "max_pool_pct": 2, "daily_loss_sol": 5, "max_impact_pct": 3}, &no); c != 403 || no.Code != "public_mode" {
		t.Fatalf("public write: %d %+v", c, no)
	}
	var lr limitsResp
	a.get("/api/wallets/"+wl.Token+"/limits", &lr)
	if lr.CanEdit {
		t.Fatalf("public can edit %+v", lr)
	}
}

// Opened cold, with nothing saved, the trades are weighed against the
// starting limits at once; with limits in the request (a change not saved
// yet), against those. For every limit, "over" and the trades listed over it
// come from one weighing and agree.
func TestLimitsWeighedOnLoad(t *testing.T) {
	e := setup(t)
	p := e.person(t)
	wl := p.add(e.world.Wallet)
	agree := func(what string, r limitsResp) int {
		t.Helper()
		total := 0
		for _, rd := range r.Readings {
			n := 0
			for _, b := range r.Breaks {
				if b.Key == rd.Key {
					n++
				}
			}
			if rd.Breaks != n || rd.Over != (n > 0) {
				t.Fatalf("%s, %s: over %v, %d breaks counted, %d listed", what, rd.Key, rd.Over, rd.Breaks, n)
			}
			total += n
		}
		return total
	}
	var cold limitsResp
	if c := p.do("GET", "/api/wallets/"+wl.Token+"/limits", nil, &cold); c != 200 || cold.Saved {
		t.Fatalf("cold: %d saved %v", c, cold.Saved)
	}
	agree("starting limits", cold)

	var low limitsResp
	if c := p.do("GET", "/api/wallets/"+wl.Token+"/limits?max_trade_sol=0.000001&max_pool_pct=100&daily_loss_sol=100000&max_impact_pct=100", nil, &low); c != 200 {
		t.Fatalf("draft: %d", c)
	}
	agree("a draft", low)
	for _, rd := range low.Readings {
		if rd.Key == "largest_trade" && rd.Breaks < cold.Trades/2 {
			t.Fatalf("a largest trade of 0.000001 SOL: %d over, %d weighed", rd.Breaks, rd.Counted)
		}
	}
	if low.Saved || low.Limits.MaxTradeSOL == 0.000001 {
		t.Fatal("weighing a draft saved it")
	}
	// out of bounds: the saved or starting limits are used
	var bad limitsResp
	p.do("GET", "/api/wallets/"+wl.Token+"/limits?max_trade_sol=-1&max_pool_pct=100&daily_loss_sol=1&max_impact_pct=1", nil, &bad)
	if len(bad.Breaks) != len(cold.Breaks) {
		t.Fatalf("a bad draft was weighed: %d breaks, %d cold", len(bad.Breaks), len(cold.Breaks))
	}
}
