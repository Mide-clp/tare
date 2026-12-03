package api

import (
	"net/http"
	"testing"
)

func TestOneToken(t *testing.T) {
	e := setup(t)
	a := e.person(t)
	wl := a.add(e.world.Wallet)
	var mint string
	if err := e.engine.DB.QueryRow(t.Context(), `select mint from swaps s join wallets w on w.id = s.wallet_id
		where w.token = $1 and s.status = 'priced' group by mint order by count(*) desc limit 1`, wl.Token).Scan(&mint); err != nil {
		t.Fatal(err)
	}
	var out struct {
		Symbol    string         `json:"symbol"`
		Trades    int            `json:"trades"`
		Buys      int            `json:"buys"`
		Sells     int            `json:"sells"`
		Totals    costTotals     `json:"totals"`
		Position  map[string]any `json:"position"`
		PriceMove map[string]any `json:"price_move"`
	}
	a.get("/api/wallets/"+wl.Token+"/tokens/"+mint, &out)
	t.Logf("%s: %d trades (%d buys, %d sells), cost %.4f SOL, move %v", out.Symbol, out.Trades, out.Buys, out.Sells, out.Totals.CostSOL, out.PriceMove["pct"])
	if out.Symbol == "" || out.Trades == 0 || out.Buys+out.Sells != out.Trades || out.Position == nil || out.PriceMove == nil {
		t.Fatalf("%+v", out)
	}
	// the costs of one token match the costs filtered by its mint
	var c struct{ Totals costTotals }
	a.get("/api/wallets/"+wl.Token+"/costs?mint="+mint, &c)
	if c.Totals.CostSOL != out.Totals.CostSOL {
		t.Errorf("costs?mint %.6f vs token %.6f", c.Totals.CostSOL, out.Totals.CostSOL)
	}
	if code := a.do("GET", "/api/wallets/"+wl.Token+"/tokens/NotATradedMint111111111111111111111111111", nil, nil); code != http.StatusNotFound {
		t.Errorf("untraded token: %d", code)
	}
}
