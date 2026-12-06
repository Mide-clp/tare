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
