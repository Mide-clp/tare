package api

import (
	"strings"
	"testing"

	"github.com/mide-clp/tare/internal/testdb/synth"
)

// Not signed in, a browser checks one wallet: that wallet opens again, a
// second address is refused with the sign-in line, and forgetting the wallet
// frees the place for a different one. Signed in, a second address is read.
func TestVisitorChecksOneWallet(t *testing.T) {
	e := setup(t)
	p := e.person(t)
	other := synth.Key("a second wallet")
	p.add(e.world.Wallet)
	var again Wallet
	if c := p.do("POST", "/api/wallets", map[string]string{"address": e.world.Wallet}, &again); c != 200 {
		t.Fatalf("the same wallet again: %d", c)
	}
	if c, body, _ := p.raw("POST", "/api/wallets", map[string]string{"address": other}); c != 403 || !strings.Contains(string(body), `"sign_in_for_more"`) || !strings.Contains(string(body), OneWalletWords) {
		t.Fatalf("a second address: %d %s", c, body)
	}
	if c := p.do("DELETE", "/api/wallets/"+again.Token, nil, nil); c != 200 {
		t.Fatalf("forget: %d", c)
	}
	// with the first forgotten, a different wallet may be checked, and then the first is the second address
	if c := p.do("POST", "/api/wallets", map[string]string{"address": other}, nil); c != 201 {
		t.Fatalf("a different address after forgetting the first: %d", c)
	}
	if c := p.do("POST", "/api/wallets", map[string]string{"address": e.world.Wallet}, nil); c != 403 {
		t.Fatalf("the first wallet once another is kept: %d", c)
	}
	// another browser has its own one wallet
	q := e.person(t)
	if c := q.do("POST", "/api/wallets", map[string]string{"address": e.world.Wallet}, nil); c != 200 && c != 201 {
		t.Fatalf("another browser's first wallet: %d", c)
	}
	p.signIn()
	if c := p.do("POST", "/api/wallets", map[string]string{"address": e.world.Wallet}, nil); c != 200 && c != 201 {
		t.Fatalf("signed in, a second address: %d", c)
	}
}
