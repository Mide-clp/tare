package api

import (
	"context"
	"testing"
)

// Product review 3, A1: a visitor's report stops at its CoinGecko allowance,
// says "Sign in to check the other N trades", and signing in does that.
func TestSignInChecksTheRest(t *testing.T) {
	old := VisitorMaxCGCalls
	VisitorMaxCGCalls = 15
	t.Cleanup(func() { VisitorMaxCGCalls = old })
	e := setup(t)
	p := e.person(t)
	wl := p.add(e.world.Wallet)
	var before Wallet
	p.get("/api/wallets/"+wl.Token, &before)
	if before.Status != "ready" || before.SwapsUnchecked == 0 {
		t.Fatalf("visitor report: status %s, %d unchecked (want some at a cap of 15 calls)", before.Status, before.SwapsUnchecked)
	}
	p.signIn()
	if err := e.engine.RunUntilIdle(context.Background()); err != nil {
		t.Fatal(err)
	}
	var after Wallet
	p.get("/api/wallets/"+wl.Token, &after)
	if after.SwapsPriced <= before.SwapsPriced || after.SwapsUnchecked >= before.SwapsUnchecked {
		t.Fatalf("after sign-in: priced %d (was %d), unchecked %d (was %d)", after.SwapsPriced, before.SwapsPriced, after.SwapsUnchecked, before.SwapsUnchecked)
	}
	t.Logf("priced %d then %d; unchecked %d then %d", before.SwapsPriced, after.SwapsPriced, before.SwapsUnchecked, after.SwapsUnchecked)
}
