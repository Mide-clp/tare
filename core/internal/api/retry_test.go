package api

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// One failed attempt never blocks a retry.
// A refusal at the daily ceiling does not change the visitor's limit.
// A read that fails on Tare's side does not change it either.
// Each failure says what to do in one line.
// The next paste of the same address starts a new read.
func TestAFailedAttemptNeverBlocksTheNext(t *testing.T) {
	for _, signedIn := range []bool{false, true} {
		t.Run(map[bool]string{false: "visitor", true: "signed in"}[signedIn], func(t *testing.T) { failedThenRetry(t, signedIn) })
	}
}

func failedThenRetry(t *testing.T, signedIn bool) {
	e := setup(t)
	ctx := context.Background()
	p := e.person(t)
	if signedIn {
		p.signIn()
	}
	used := func() int {
		var n int
		if err := e.api.DB.QueryRow(ctx, `select coalesce(sum(n), 0) from allowances where kind like 'report_%'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// 1. refused at the ceiling: nothing counted
	e.api.Ceiling = func() bool { return true }
	var no struct {
		Error string `json:"error"`
	}
	if c := rawDo(p, "POST", "/api/wallets", map[string]string{"address": e.world.Wallet}, &no); c != 429 || no.Error != LimitWords {
		t.Fatalf("ceiling: %d %+v", c, no)
	}
	if n := used(); n != 0 {
		t.Fatalf("a refusal counted %d", n)
	}

	// 2. the read fails on Tare's side: the check is given back and the words say so
	e.api.Ceiling = nil
	e.engine.Chain.Allow = func(context.Context) error { return errors.New("rpc down for the test") }
	var wl Wallet
	if c := p.do("POST", "/api/wallets", map[string]string{"address": e.world.Wallet}, &wl); c != 201 && c != 200 {
		t.Fatalf("add after the ceiling: %d", c)
	}
	_ = e.engine.RunUntilIdle(ctx)
	var status, note string
	if err := e.api.DB.QueryRow(ctx, `select status, coalesce(status_note, '') from wallets where token = $1`, wl.Token).Scan(&status, &note); err != nil {
		t.Fatal(err)
	}
	if status != "error" || !strings.Contains(note, "Nothing was counted") {
		t.Fatalf("failed read: %s %q", status, note)
	}
	if n := used(); n != 0 {
		t.Fatalf("a failed read counted %d", n)
	}

	// 3. the source is back: pasting the same address again reads it again at once
	e.engine.Chain.Allow = nil
	if c := p.do("POST", "/api/wallets", map[string]string{"address": e.world.Wallet}, &wl); c != 200 && c != 201 {
		t.Fatalf("retry: %d", c)
	}
	if err := e.engine.RunUntilIdle(ctx); err != nil {
		t.Fatal(err)
	}
	if err := e.api.DB.QueryRow(ctx, `select status from wallets where token = $1`, wl.Token).Scan(&status); err != nil || status != "ready" {
		t.Fatalf("retry ended %s %v", status, err)
	}

	// opening a wallet already read never counts
	if c := p.do("POST", "/api/wallets", map[string]string{"address": e.world.Wallet}, nil); c != 200 && c != 201 {
		t.Fatalf("open again: %d", c)
	}
	if n := used(); n != 0 {
		t.Fatalf("opening a wallet already read counted %d", n)
	}

	// 4. whoever added it may save limits, signed in or not
	var lr limitsResp
	if c := p.do("PUT", "/api/wallets/"+wl.Token+"/limits", map[string]any{"max_trade_sol": 5, "max_pool_pct": 2, "daily_loss_sol": 5, "max_impact_pct": 3}, &lr); c != 200 || !lr.Saved || !lr.CanEdit {
		t.Fatalf("visitor limits: %d %+v", c, lr)
	}
}
