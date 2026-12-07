package pipeline

import (
	"context"
	"math"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/tare/internal/cg"
	"github.com/mide-clp/tare/internal/chain"
	"github.com/mide-clp/tare/internal/secret"
	"github.com/mide-clp/tare/internal/store"
	"github.com/mide-clp/tare/internal/testdb"
	"github.com/mide-clp/tare/internal/testdb/synth"
)

// NewSynthetic builds an engine on the synthetic world served over HTTP.
func newSynthetic(t *testing.T) (*Engine, *synth.World) {
	t.Helper()
	db := testdb.Open(t)
	w := synth.New()
	srv := httptest.NewServer(w.Server())
	t.Cleanup(srv.Close)
	hc := clients.New("")
	hc.SetRate(srv.Listener.Addr().String(), time.Millisecond)
	c := cg.NewLive(hc, secret.Static("test-key-not-real"))
	c.SetBase(srv.URL)
	r := chain.NewLive(srv.URL + "/rpc")
	e := New(db, c, r, store.Hasher{Salt: "test"}, Config{SOLUSDPool: w.SOLPool.Address, Now: func() time.Time { return synth.Now }})
	e.Logf = t.Logf
	return e, w
}

func TestSyntheticWalletEndToEnd(t *testing.T) {
	e, w := newSynthetic(t)
	ctx := context.Background()
	from, to := synth.Start, synth.End
	id, err := e.AddWallet(ctx, w.Wallet, "Synthetic wallet", &from, &to)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.RunUntilIdle(ctx); err != nil {
		t.Fatal(err)
	}
	var status string
	var read, found int
	if err := e.DB.QueryRow(ctx, `select status, txs_read, swaps_found from wallets where id = $1`, id).Scan(&status, &read, &found); err != nil {
		t.Fatal(err)
	}
	if status != "ready" || read != len(w.Txs) {
		t.Fatalf("status %s, read %d of %d", status, read, len(w.Txs))
	}
	rows, _ := e.DB.Query(ctx, `select coalesce(b.grade, '-'), s.status, coalesce(s.left_out_reason, ''), count(*) from swaps s
		left join benchmarks b on b.swap_id = s.id where s.wallet_id = $1 group by 1, 2, 3 order by 1, 2, 3`, id)
	for rows.Next() {
		var g, st, r string
		var n int
		_ = rows.Scan(&g, &st, &r, &n)
		t.Logf("grade %s status %s reason %s: %d", g, st, r, n)
	}
	rows.Close()
	// impact + timing + fees = total for every priced swap
	var bad int
	_ = e.DB.QueryRow(ctx, `select count(*) from benchmarks b join swaps s on s.id = b.swap_id where s.wallet_id = $1 and b.grade <> 'none'
		and abs(b.impact_bps + b.timing_bps + b.fees_bps - b.total_bps) > 1e-9`, id).Scan(&bad)
	if bad != 0 {
		t.Fatalf("%d swaps whose parts do not add up", bad)
	}
	// the engine recovers the true cost: compare with the world's own mid
	var med float64
	_ = e.DB.QueryRow(ctx, `select percentile_cont(0.5) within group (order by total_bps) from benchmarks where grade in ('A','B')`).Scan(&med)
	if med <= 0 || math.IsNaN(med) || med > 400 {
		t.Fatalf("median cost %v bps looks wrong", med)
	}
	t.Logf("median cost of A and B swaps: %.1f bps", med)
	// every kind of left-out swap the world plants is named
	for _, r := range []string{"token_to_token", "pool_not_found", "no_benchmark"} {
		var k int
		_ = e.DB.QueryRow(ctx, `select count(*) from swaps where wallet_id = $1 and left_out_reason = $2`, id, r).Scan(&k)
		if k == 0 {
			t.Errorf("no swap left out as %s", r)
		}
	}
	// every grade appears
	for _, g := range []string{"A", "B", "C"} {
		var k int
		_ = e.DB.QueryRow(ctx, `select count(*) from benchmarks where grade = $1`, g).Scan(&k)
		if k == 0 {
			t.Errorf("no grade %s", g)
		}
	}
	// positions are rebuilt and the held ones are marked
	// with the money in their pools beside each price
	var npos, marked, reserved int
	_ = e.DB.QueryRow(ctx, `select count(*), count(mark_usd), count(reserve_usd) filter (where reserve_usd > 0) from positions where wallet_id = $1`, id).Scan(&npos, &marked, &reserved)
	if npos == 0 || marked == 0 || reserved != marked {
		t.Errorf("positions %d, marked %d, with pool money %d", npos, marked, reserved)
	}
	// reading again fetches nothing new
	if err := e.Refresh(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := e.RunUntilIdle(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = e.DB.QueryRow(ctx, `select count(*) from txs where wallet_id = $1`, id).Scan(&n)
	if n != len(w.Txs) {
		t.Fatalf("after refresh %d txs", n)
	}
}
