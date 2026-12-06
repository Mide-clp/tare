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
	"github.com/mide-clp/tare/internal/testdb"
	"github.com/mide-clp/tare/internal/testdb/synth"
)

// A wallet that uses its calls for the day stops as a report of what was
// checked, never as a failure: the rest stay waiting (none is marked as
// having no prices), and the report goes on by itself the next day.
func TestAWalletAtItsDailyCapPausesAndGoesOnTheNextDay(t *testing.T) {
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
	now := synth.Now
	clock := func() time.Time { return now }
	ceil := &sources.Ceiling{Source: sources.CoinGecko, Daily: 100000, PerWallet: 20, Now: clock}
	c.Allow = ceil.Allow
	e := New(db, c, r, store.Hasher{Salt: "test"}, Config{SOLUSDPool: w.SOLPool.Address, Now: clock})
	e.Logf = t.Logf
	ctx := context.Background()
	from, to := synth.Start, synth.End
	id, err := e.AddWallet(ctx, w.Wallet, "Synthetic wallet", &from, &to)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.RunUntilIdle(ctx); err != nil {
		t.Fatal(err)
	}
	state := func() (status string, resume *time.Time, priced, pending, noPrices int) {
		t.Helper()
		if err := db.QueryRow(ctx, `select status, resume_at,
			(select count(*) from swaps where wallet_id = $1 and status = 'priced'),
			(select count(*) from swaps where wallet_id = $1 and status = 'pending'),
			(select count(*) from swaps where wallet_id = $1 and left_out_reason = 'no_prices')
			from wallets where id = $1`, id).Scan(&status, &resume, &priced, &pending, &noPrices); err != nil {
			t.Fatal(err)
		}
		return
	}
	status, resume, priced, pending, noPrices := state()
	t.Logf("day 1: %s, %d checked, %d waiting", status, priced, pending)
	if status != "ready" || resume == nil {
		t.Fatalf("at the cap: status %s, resume_at %v; want a ready report that goes on later", status, resume)
	}
	if !resume.After(now) || resume.Sub(now) > 25*time.Hour {
		t.Errorf("resume_at %v is not just after the next 00:00 UTC from %v", resume, now)
	}
	if priced == 0 || pending == 0 {
		t.Fatalf("%d checked and %d waiting; want some of each", priced, pending)
	}
	if noPrices != 0 {
		t.Errorf("%d trades marked as having no prices at a day's limit", noPrices)
	}
	// nothing moves before the time has come
	if err := e.RunUntilIdle(ctx); err != nil {
		t.Fatal(err)
	}
	if _, _, again, _, _ := state(); again != priced {
		t.Errorf("checked went from %d to %d before the next day", priced, again)
	}
	// the next day it goes on by itself
	now = *resume
	ceil.PerWallet = 0
	if err := e.RunUntilIdle(ctx); err != nil {
		t.Fatal(err)
	}
	status, resume, after, pending, _ := state()
	if status != "ready" || resume != nil || pending != 0 || after <= priced {
		t.Fatalf("the next day: status %s, resume_at %v, %d waiting, %d checked (was %d)", status, resume, pending, after, priced)
	}
}
