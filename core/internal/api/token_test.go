package api

import (
	"net/http"
	"net/url"
	"strings"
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

	// the page may name the token by its symbol, in any case, or its name
	type named struct {
		Mint   string            `json:"mint"`
		Label  string            `json:"label"`
		Symbol *string           `json:"symbol"`
		Trades int               `json:"trades"`
		Links  map[string]string `json:"links"`
		Ever   struct {
			Trades int `json:"trades"`
		} `json:"ever"`
	}
	var bySym, byName named
	a.get("/api/wallets/"+wl.Token+"/tokens/"+strings.ToLower(out.Symbol), &bySym)
	if bySym.Mint != mint || bySym.Trades != out.Trades || bySym.Label != out.Symbol {
		t.Errorf("by symbol: %+v", bySym)
	}
	var tokName string
	_ = e.engine.DB.QueryRow(t.Context(), `select name from tokens where mint = $1`, mint).Scan(&tokName)
	a.get("/api/wallets/"+wl.Token+"/tokens/"+url.PathEscape(tokName), &byName)
	if byName.Mint != mint {
		t.Errorf("by name %q: %+v", tokName, byName)
	}

	// a token whose name and symbol print as nothing (U+3164) is "Unnamed token", with its links
	if _, err := e.engine.DB.Exec(t.Context(), `update tokens set symbol = 'ㅤ', name = 'ㅤ' where mint = $1`, mint); err != nil {
		t.Fatal(err)
	}
	var blank named
	a.get("/api/wallets/"+wl.Token+"/tokens/"+mint, &blank)
	if blank.Symbol != nil || blank.Label != "Unnamed token "+mint[:4]+"…"+mint[len(mint)-4:] ||
		!strings.HasSuffix(blank.Links["explorer"], "/token/"+mint) || !strings.HasSuffix(blank.Links["geckoterminal"], "/tokens/"+mint) {
		t.Errorf("unnamed: %+v", blank)
	}

	// traded only outside the period: no trades in it, and how many ever
	var outside named
	a.get("/api/wallets/"+wl.Token+"/tokens/"+mint+"?from=2001-01-01&to=2001-01-02", &outside)
	if outside.Trades != 0 || outside.Ever.Trades < out.Trades || outside.Mint != mint {
		t.Errorf("outside the period: %+v", outside)
	}
}
