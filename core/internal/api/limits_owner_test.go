package api

import "testing"

// Limits belong to the person who set them: someone else who checks the same
// wallet sees none of them, saves their own, and changes nobody else's. A
// visitor's limits come along when they sign in.
func TestLimitsBelongToThePersonWhoSetThem(t *testing.T) {
	e := setup(t)
	a, b := e.person(t), e.person(t)
	wl := a.add(e.world.Wallet)
	b.add(e.world.Wallet)
	path := "/api/wallets/" + wl.Token + "/limits"
	type view struct {
		Saved  bool `json:"saved"`
		Limits struct {
			Version     int     `json:"version"`
			MaxTradeSOL float64 `json:"max_trade_sol"`
		} `json:"limits"`
		History []struct{ Version int } `json:"history"`
	}
	var va, vb view
	if c := a.do("PUT", path, map[string]any{"max_trade_sol": 7, "max_pool_pct": 2, "daily_loss_sol": 5, "max_impact_pct": 3}, &va); c != 200 || !va.Saved || va.Limits.Version != 1 {
		t.Fatalf("a saves: %d %+v", c, va)
	}
	b.get(path, &vb)
	if vb.Saved || len(vb.History) != 0 || vb.Limits.MaxTradeSOL == 7 {
		t.Fatalf("b sees a's limits: %+v", vb)
	}
	if c := b.do("PUT", path, map[string]any{"max_trade_sol": 3, "max_pool_pct": 2, "daily_loss_sol": 5, "max_impact_pct": 3}, &vb); c != 200 || vb.Limits.Version != 1 || vb.Limits.MaxTradeSOL != 3 {
		t.Fatalf("b saves their own: %d %+v", c, vb)
	}
	a.get(path, &va)
	if !va.Saved || va.Limits.MaxTradeSOL != 7 || va.Limits.Version != 1 || len(va.History) != 1 {
		t.Fatalf("a's limits changed when b saved: %+v", va)
	}
	// signing in keeps what this browser set
	a.signIn()
	a.get(path, &va)
	if !va.Saved || va.Limits.MaxTradeSOL != 7 {
		t.Fatalf("a's limits after signing in: %+v", va)
	}
}

// An exit plan is the person's own too: someone else who checks the same
// wallet sees no plan there.
func TestExitPlansBelongToThePersonWhoMadeThem(t *testing.T) {
	e := setup(t)
	a, b := e.person(t), e.person(t)
	wl := a.add(e.world.Wallet)
	b.add(e.world.Wallet)
	var list struct {
		Tokens []struct {
			Mint string `json:"mint"`
			Plan *struct {
				Version int `json:"version"`
			} `json:"plan"`
		} `json:"tokens"`
	}
	a.get("/api/wallets/"+wl.Token+"/exits", &list)
	if len(list.Tokens) == 0 {
		t.Skip("the synthetic wallet has no token to plan an exit for")
	}
	mint := list.Tokens[0].Mint
	path := "/api/wallets/" + wl.Token + "/exits/" + mint
	steps := map[string]any{"steps": []map[string]any{{"at_multiple": 2, "sell": "share", "share_pct": 50}}}
	if c := a.do("PUT", path, steps, nil); c != 200 {
		t.Fatalf("a saves a plan: %d", c)
	}
	planned := func(p *person) int {
		list.Tokens = nil
		p.get("/api/wallets/"+wl.Token+"/exits", &list)
		n := 0
		for _, tk := range list.Tokens {
			if tk.Plan != nil {
				n++
			}
		}
		return n
	}
	if planned(a) != 1 {
		t.Fatal("a does not see their own plan")
	}
	if n := planned(b); n != 0 {
		t.Fatalf("b sees %d of a's plans", n)
	}
}
