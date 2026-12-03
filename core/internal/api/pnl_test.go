package api

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/mide-clp/tare/internal/fixture"
)

func f(v float64) *float64 { return &v }
func n(v int) *int         { return &v }

func TestComparePnLRules(t *testing.T) {
	rows, tot := comparePnL([]pnlRow{
		{Mint: "a", TareBuys: 2, TareSells: 1, TareUSD: f(100), CGBuys: n(2), CGSells: n(1), CGUSD: f(102)}, // 2 % apart: not marked
		{Mint: "b", TareBuys: 1, TareSells: 1, TareUSD: f(50), CGBuys: n(1), CGSells: n(1), CGUSD: f(80)},   // 37.5 %: marked
		{Mint: "c", TareBuys: 1, TareSells: 1, TareUSD: f(0.4), CGBuys: n(1), CGSells: n(1), CGUSD: f(0.1)}, // under $1 apart: not marked
		{Mint: "d", TareBuys: 1, TareSells: 0, TareUSD: f(5), CGBuys: n(4), CGSells: n(2), CGUSD: f(900)},   // traded before the window
		{Mint: "e", TareBuys: 1, TareSells: 1, TareUSD: f(5)},                                               // not in CoinGecko's list
		{Mint: "g", TareBuys: 1, TareSells: 0, CGBuys: n(1), CGSells: n(0), CGUSD: f(0)},                    // Tare has no realised figure
	})
	by := map[string]pnlRow{}
	for _, r := range rows {
		by[r.Mint] = r
	}
	if rows[0].Mint != "b" || !by["b"].Marked || by["a"].Marked || by["c"].Marked {
		t.Fatalf("marks wrong: %+v", rows)
	}
	for _, m := range []string{"d", "e", "g"} {
		if by[m].Comparable || by[m].Why == "" {
			t.Errorf("%s should not be compared: %+v", m, by[m])
		}
	}
	if !strings.Contains(by["d"].Why, "whole history") {
		t.Errorf("d: %s", by["d"].Why)
	}
	if tot.Tokens != 3 || tot.Marked != 1 || tot.TareUSD != 150.4 || tot.GapPct == nil {
		t.Errorf("totals %+v", tot)
	}
}

func TestPnLCheckOnTheSyntheticWallet(t *testing.T) {
	e := setup(t)
	a := e.person(t)
	wl := a.add(e.world.Wallet)
	// read again without the visitor's lookup cap: the refresh retries the
	// swaps the cap left out, so some positions have a complete basis
	ctx := context.Background()
	if _, err := e.engine.DB.Exec(ctx, `update wallets set max_cg_calls = 0 where token = $1`, wl.Token); err != nil {
		t.Fatal(err)
	}
	var id int64
	_ = e.engine.DB.QueryRow(ctx, `select id from wallets where token = $1`, wl.Token).Scan(&id)
	if err := e.engine.Refresh(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := e.engine.RunUntilIdle(ctx); err != nil {
		t.Fatal(err)
	}
	var out struct {
		Status string    `json:"status"`
		Words  string    `json:"words"`
		Tokens []pnlRow  `json:"tokens"`
		Totals pnlTotals `json:"totals"`
	}
	a.get("/api/wallets/"+wl.Token+"/pnl-check", &out)
	t.Logf("%s (%d tokens, %d marked)", out.Words, len(out.Tokens), out.Totals.Marked)
	if out.Status != "done" || len(out.Tokens) == 0 {
		t.Fatalf("%+v", out)
	}
	// CoinGecko's list is found for the listed tokens, and every token not
	// compared says why (the synthetic wallet's tokens each have a swap Tare
	// could not price, so none has a complete cost basis)
	found := 0
	for _, r := range out.Tokens {
		if r.CGBuys != nil {
			found++
		}
		if !r.Comparable && r.Why == "" {
			t.Errorf("%s not compared and no reason", r.Mint)
		}
	}
	if found == 0 || out.Totals.Tokens == 0 {
		t.Fatalf("nothing compared: %s", out.Words)
	}
}

func TestLifetimePnLIsNeverRecorded(t *testing.T) {
	if !fixture.NeverRecorded("pro-api.coingecko.com_api_v3_onchain_wallets_X_pnl_networks_solana.json") ||
		fixture.NeverRecorded("pro-api.coingecko.com_api_v3_onchain_networks_solana_wallets_X_trades_from_1_to_2.json") {
		t.Fatal("NeverRecorded wrong")
	}
	dir := t.TempDir()
	w := &fixture.Writer{Dir: dir}
	w.Save("pro-api.coingecko.com_api_v3_onchain_wallets_X_pnl_networks_solana.json", []byte(`{}`))
	if w.Err() != nil {
		t.Fatal(w.Err())
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 0 {
		t.Fatal("the lifetime P&L reply was written")
	}
}
