package api

import "testing"

// Looking at a wallet signed in lists it as checked but does not keep it in
// the account; keeping it is a choice, made with save or afterwards.
func TestAWalletOnlyLookedAtIsNotSaved(t *testing.T) {
	e := setup(t)
	p := e.person(t)
	p.signIn()
	wl := p.add(e.world.Wallet)
	if !wl.Yours || wl.Saved {
		t.Fatalf("after a look: yours %v, saved %v; want listed and not saved", wl.Yours, wl.Saved)
	}
	var got Wallet
	p.get("/api/wallets/"+wl.Token, &got)
	if got.Saved || got.Private {
		t.Fatalf("after a look: saved %v, private %v", got.Saved, got.Private)
	}
	if c := p.do("PUT", "/api/wallets/"+wl.Token+"/saved", map[string]bool{"saved": true}, &got); c != 200 || !got.Saved {
		t.Fatalf("save: %d, saved %v", c, got.Saved)
	}
	// looking again never undoes a save
	if again := p.add(e.world.Wallet); !again.Saved {
		t.Fatal("a second look undid the save")
	}
	if c := p.do("PUT", "/api/wallets/"+wl.Token+"/saved", map[string]bool{"saved": false}, &got); c != 200 || got.Saved || !got.Yours {
		t.Fatalf("stop keeping: %d, saved %v, yours %v", c, got.Saved, got.Yours)
	}
	// a visitor has no account to save to
	v := e.person(t)
	v.add(e.world.Wallet)
	if c := v.do("PUT", "/api/wallets/"+wl.Token+"/saved", map[string]bool{"saved": true}, nil); c != 401 {
		t.Fatalf("a visitor saving: %d, want 401", c)
	}
	// adding with save keeps it at once
	q := e.person(t)
	q.signIn()
	var kept Wallet
	if c := q.do("POST", "/api/wallets", map[string]any{"address": e.world.Wallet, "save": true}, &kept); (c != 200 && c != 201) || !kept.Saved {
		t.Fatalf("add with save: %d, saved %v", c, kept.Saved)
	}
}
