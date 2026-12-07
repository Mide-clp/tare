package api

import "testing"

func TestCrossCheckWithCoinGecko(t *testing.T) {
	e := setup(t)
	a := e.person(t)
	wl := a.add(e.world.Wallet)
	var out struct {
		Status   string     `json:"status"`
		Tare     int        `json:"found_by_tare"`
		CG       int        `json:"found_by_coingecko"`
		Both     int        `json:"both"`
		Agree    float64    `json:"agree_pct"`
		Words    string     `json:"words"`
		OnlyTare []crossRow `json:"only_tare"`
		OnlyCG   []crossRow `json:"only_coingecko"`
	}
	a.get("/api/wallets/"+wl.Token+"/cross-check", &out)
	t.Logf("%s (%d only Tare, %d only CoinGecko)", out.Words, len(out.OnlyTare), len(out.OnlyCG))
	if out.Status != "done" || out.Tare == 0 || out.CG == 0 || out.Both == 0 {
		t.Fatalf("%+v", out)
	}
	// the synthetic index misses swaps in pools it does not list, as a real one would
	want := 0
	for _, tx := range e.world.Txs {
		if tx.Kind == "swap" && tx.SwapPool != nil && (!tx.SwapPool.Listed || tx.SwapPool.Dark) {
			want++
		}
	}
	if want > 0 && len(out.OnlyTare) == 0 {
		t.Errorf("%d swaps in unlisted pools, none found by Tare only", want)
	}
	// counted in trades: Tare's side is the trade count every other page
	// gives, and CoinGecko's side is the matched trades plus its own
	if out.Agree <= 0 || out.Agree > 100 || out.CG != out.Both+len(out.OnlyCG) || out.Tare < out.Both+len(out.OnlyTare) {
		t.Errorf("figures do not add up: %+v", out)
	}
	var costs struct {
		Totals costTotals `json:"totals"`
	}
	a.get("/api/wallets/"+wl.Token+"/costs", &costs)
	if out.Tare != costs.Totals.Swaps {
		t.Errorf("cross-check counts %d trades, costs %d", out.Tare, costs.Totals.Swaps)
	}
	if out.Words != crossHeadline(out.Tare, out.Both, len(out.OnlyCG)) {
		t.Errorf("words %q", out.Words)
	}
}

func TestCrossHeadline(t *testing.T) {
	for _, c := range []struct {
		trades, matched, cg int
		want                string
	}{
		{56, 56, 1, "All 56 trades Tare found are in GeckoTerminal's list for this wallet, and GeckoTerminal lists 1 more."},
		{57, 55, 0, "55 of the 57 trades Tare found are in GeckoTerminal's list for this wallet."},
		{1, 1, 0, "The 1 trade Tare found is in GeckoTerminal's list for this wallet."},
		{1200, 1, 2, "1 of the 1,200 trades Tare found is in GeckoTerminal's list for this wallet, and GeckoTerminal lists 2 more."},
	} {
		if got := crossHeadline(c.trades, c.matched, c.cg); got != c.want {
			t.Errorf("%q", got)
		}
	}
}
