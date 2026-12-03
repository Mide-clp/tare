package pipeline

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/tare/internal/cg"
	"github.com/mide-clp/tare/internal/chain"
	"github.com/mide-clp/tare/internal/secret"
	"github.com/mide-clp/tare/internal/sources"
	"github.com/mide-clp/tare/internal/store"
	"github.com/mide-clp/tare/internal/synth"
	"github.com/mide-clp/tare/internal/testdb"
)

// A report that reaches its CoinGecko call cap still finishes: the swaps not
// priced by then are left out with reason call_budget, and a refresh starts
// a fresh allowance.
func TestCallCapLeavesTheRestOut(t *testing.T) {
	db := testdb.Open(t)
	w := synth.New()
	srv := httptest.NewServer(w.Server())
	t.Cleanup(srv.Close)
	hc := clients.New("")
	hc.SetRate(srv.Listener.Addr().String(), time.Millisecond)
	c := cg.NewLive(hc, secret.Static("test-key-not-real"))
	c.SetBase(srv.URL)
	r := chain.NewLive(srv.URL + "/rpc")
	sources.Counter{DB: db}.Hook(c, r)
	e := New(db, c, r, store.Hasher{Salt: "test"}, Config{SOLUSDPool: w.SOLPool.Address, Now: func() time.Time { return synth.Now }})
	e.Logf = t.Logf
	ctx := context.Background()
	from, to := synth.Start, synth.End
	id, err := e.AddWallet(ctx, w.Wallet, "Synthetic wallet", true, &from, &to)
	if err != nil {
		t.Fatal(err)
	}
	const capCalls = 20
	if _, err := db.Exec(ctx, `update wallets set max_cg_calls = $2 where id = $1`, id, capCalls); err != nil {
		t.Fatal(err)
	}
	if err := e.RunUntilIdle(ctx); err != nil {
		t.Fatal(err)
	}
	var status string
	var spent, priced, capped, pending int
	_ = db.QueryRow(ctx, `select status, cg_calls_this_read,
		(select count(*) from swaps where wallet_id = $1 and status = 'priced'),
		(select count(*) from swaps where wallet_id = $1 and left_out_reason = 'call_budget'),
		(select count(*) from swaps where wallet_id = $1 and status = 'pending')
		from wallets where id = $1`, id).Scan(&status, &spent, &priced, &capped, &pending)
	t.Logf("spent %d calls, %d priced, %d left out at the cap", spent, priced, capped)
	if status != "ready" || pending != 0 {
		t.Fatalf("status %s with %d pending", status, pending)
	}
	if capped == 0 {
		t.Fatal("no swap left out at the cap")
	}
	if spent > capCalls+40 {
		t.Errorf("spent %d calls past a cap of %d", spent, capCalls)
	}
	var basis int
	_ = db.QueryRow(ctx, `select count(*) from position_log p join swaps s on s.signature = p.signature and s.wallet_id = p.wallet_id
		where s.wallet_id = $1 and s.left_out_reason = 'call_budget'`, id).Scan(&basis)
	if basis != capped {
		t.Errorf("%d capped swaps, %d cost-basis rows", capped, basis)
	}
	if err := e.Refresh(ctx, id); err != nil {
		t.Fatal(err)
	}
	_ = db.QueryRow(ctx, `select cg_calls_this_read from wallets where id = $1`, id).Scan(&spent)
	if spent != 0 {
		t.Errorf("refresh kept %d spent calls", spent)
	}
	// with the cap lifted, the refresh prices what the cap left out, and the
	// cost-basis rows get their dollar values
	if _, err := db.Exec(ctx, `update wallets set max_cg_calls = 0 where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if err := e.RunUntilIdle(ctx); err != nil {
		t.Fatal(err)
	}
	var stillCapped, nullBasis, pricedAfter int
	_ = db.QueryRow(ctx, `select (select count(*) from swaps where wallet_id = $1 and left_out_reason = 'call_budget'),
		(select count(*) from position_log p join swaps s on s.wallet_id = p.wallet_id and s.signature = p.signature and s.mint = p.mint
			where p.wallet_id = $1 and s.status = 'priced' and p.usd is null),
		(select count(*) from swaps where wallet_id = $1 and status = 'priced')`, id).Scan(&stillCapped, &nullBasis, &pricedAfter)
	if stillCapped != 0 || nullBasis != 0 || pricedAfter <= priced {
		t.Errorf("after refresh: %d still capped, %d priced swaps with no basis value, %d priced (was %d)", stillCapped, nullBasis, pricedAfter, priced)
	}
}

// With a cap the newest swaps are the ones priced.
func TestCallCapPricesNewestFirst(t *testing.T) {
	db := testdb.Open(t)
	w := synth.New()
	srv := httptest.NewServer(w.Server())
	t.Cleanup(srv.Close)
	hc := clients.New("")
	hc.SetRate(srv.Listener.Addr().String(), time.Millisecond)
	c := cg.NewLive(hc, secret.Static("test-key-not-real"))
	c.SetBase(srv.URL)
	r := chain.NewLive(srv.URL + "/rpc")
	sources.Counter{DB: db}.Hook(c, r)
	e := New(db, c, r, store.Hasher{Salt: "test"}, Config{SOLUSDPool: w.SOLPool.Address, Now: func() time.Time { return synth.Now }})
	e.Logf = t.Logf
	ctx := context.Background()
	from, to := synth.Start, synth.End
	id, err := e.AddWallet(ctx, w.Wallet, "Synthetic wallet", true, &from, &to)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `update wallets set max_cg_calls = 20 where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if err := e.RunUntilIdle(ctx); err != nil {
		t.Fatal(err)
	}
	var newestCapped, oldestDone time.Time
	if err := db.QueryRow(ctx, `select max(block_time) from swaps where wallet_id = $1 and left_out_reason = 'call_budget'`, id).Scan(&newestCapped); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `select min(block_time) from swaps where wallet_id = $1 and (status = 'priced' or left_out_reason in ('pool_not_found','no_benchmark'))`, id).Scan(&oldestDone); err != nil {
		t.Fatal(err)
	}
	if newestCapped.After(oldestDone) {
		t.Errorf("a swap at %s was left at the cap while one at %s was priced", newestCapped, oldestDone)
	}
}
