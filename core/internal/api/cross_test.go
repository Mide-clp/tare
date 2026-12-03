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
	if out.Agree <= 0 || out.Agree > 100 || out.Tare+out.CG-out.Both != out.Both+len(out.OnlyTare)+len(out.OnlyCG) {
		t.Errorf("figures do not add up: %+v", out)
	}
}
